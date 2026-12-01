const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const path = require('node:path');

const script = require('./section.cjs').load('volumes.js');

function setup(initialSounds) {
  const player = { key: null, getPlayingSoundStickerKey: () => player.key };

  class HTMLMediaElement {
    constructor() {
      this.src = '';
      this.currentSrc = '';
      this.volume = 1;
      this.paused = true;
    }
  }
  HTMLMediaElement.prototype.play = function () {
    this.paused = false;
    return Promise.resolve();
  };
  HTMLMediaElement.prototype.pause = function () {
    this.paused = true;
  };

  const window = {
    __workspaceNotificationSounds: initialSounds,
    require: (name) => {
      assert.equal(name, 'WAWebSoundStickerAudioPlayer');
      return player;
    },
  };
  window.top = window;

  vm.runInNewContext(script, {
    window,
    HTMLMediaElement,
    location: { hostname: 'web.whatsapp.com' },
    console: { error: () => {} },
  });

  const makeAudio = (src) => {
    const el = new HTMLMediaElement();
    el.src = src;
    el.currentSrc = src;
    return el;
  };

  return { window, player, makeAudio, HTMLMediaElement };
}

const STICKER = 'blob:https://web.whatsapp.com/2f4e7d9a';
const VOICE_NOTE = 'blob:https://web.whatsapp.com/8c1b0e55';

test('lowers volume of a playing sound sticker', async () => {
  const { player, makeAudio } = setup({ volumes: { sticker: 40 } });
  player.key = 'abc123';
  const sticker = makeAudio(STICKER);
  await sticker.play();
  assert.equal(sticker.volume, 0.4);
});

test('leaves voice notes and notification audio untouched', async () => {
  const { player, makeAudio } = setup({ volumes: { sticker: 40 } });
  const voice = makeAudio(VOICE_NOTE);
  await voice.play();
  assert.equal(voice.volume, 1);

  player.key = 'abc123';
  const notification = makeAudio('https://static.whatsapp.net/rsrc.php/yv/r/BS_BUUXbKq5.mp3');
  await notification.play();
  assert.equal(notification.volume, 1);
});

test('volume at 100 keeps WhatsApp default', async () => {
  const { player, makeAudio } = setup({ volumes: { sticker: 100 } });
  player.key = 'abc123';
  const sticker = makeAudio(STICKER);
  await sticker.play();
  assert.equal(sticker.volume, 1);
});

test('live update re-applies volume to the sticker already playing', async () => {
  const { window, player, makeAudio } = setup({ volumes: { sticker: 100 } });
  player.key = 'abc123';
  const sticker = makeAudio(STICKER);
  await sticker.play();
  assert.equal(sticker.volume, 1);

  window.__workspaceApplyNotificationSounds({ volumes: { sticker: 25 }, message: { mode: 'default', volume: 100 }, call: { mode: 'default', volume: 100 } });
  assert.equal(sticker.volume, 0.25);
});

test('0 percent mutes the sticker', async () => {
  const { player, makeAudio } = setup({ volumes: { sticker: 0 } });
  player.key = 'abc123';
  const sticker = makeAudio(STICKER);
  await sticker.play();
  assert.equal(sticker.volume, 0);
});
