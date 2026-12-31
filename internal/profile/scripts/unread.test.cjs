const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('unread.js');

function run({ title, hasChatList = false, hidden = false }) {
  const calls = [];
  const observers = [];
  let currentTitle = title;
  let chatListPresent = hasChatList;

  class FakeObserver {
    constructor(callback) {
      this.callback = callback;
      this.active = false;
      observers.push(this);
    }
    observe(target, options) {
      this.target = target;
      this.options = options || {};
      this.active = true;
    }
    disconnect() {
      this.active = false;
    }
  }

  const head = {};
  const body = {};
  const document = {
    head,
    body,
    documentElement: {},
    hidden,
    get title() { return currentTitle; },
    addEventListener: () => {},
    querySelector: (selector) => {
      if (selector.includes('pane-side')) return chatListPresent ? {} : null;
      return null;
    },
  };
  const window = {
    addEventListener: () => {},
    mygo: { call: (method, count) => { calls.push([method, count]); return Promise.resolve(); } },
  };
  window.top = window;

  vm.runInNewContext(script, {
    window,
    document,
    location: { origin: 'https://web.whatsapp.com' },
    MutationObserver: FakeObserver,
    setInterval: () => { throw new Error('unread must not poll'); },
    console,
  });

  const fire = (target) => {
    for (const observer of observers) {
      if (observer.active && observer.target === target) observer.callback([]);
    }
  };

  return {
    calls,
    setTitle(next) {
      currentTitle = next;
      fire(head);
    },
    showChatList() {
      chatListPresent = true;
      fire(body);
    },
    listWatching: () => observers.some((observer) => observer.active && observer.target === body),
  };
}

test('event-driven unread reporting preserves login gating and hidden updates', () => {
  const login = run({ title: 'WhatsApp' });
  assert.deepEqual(login.calls, [], 'login page must not report a zero');
  assert.equal(login.listWatching(), true);

  login.showChatList();
  assert.deepEqual(login.calls, [['ProfileBridge.SetUnread', 0]]);
  assert.equal(login.listWatching(), false);

  login.setTitle('(3) WhatsApp');
  assert.deepEqual(login.calls.at(-1), ['ProfileBridge.SetUnread', 3]);
  login.setTitle('(3) WhatsApp');
  assert.equal(login.calls.length, 2, 'an unchanged count is not sent again');
});

test('unread updates arrive through title mutations even while hidden', () => {
  const page = run({ title: '(3) WhatsApp', hasChatList: true, hidden: true });
  assert.deepEqual(page.calls, [['ProfileBridge.SetUnread', 3]]);

  page.setTitle('(1.234) WhatsApp');
  assert.deepEqual(page.calls.at(-1), ['ProfileBridge.SetUnread', 1234]);
  page.setTitle('WhatsApp');
  assert.deepEqual(page.calls.at(-1), ['ProfileBridge.SetUnread', 0]);
});
