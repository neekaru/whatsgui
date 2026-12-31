const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('undo_send.js');

function element() {
  const handlers = {};
  return {
    nodeType: 1,
    isConnected: true,
    style: {},
    children: [],
    parentNode: null,
    textContent: '',
    appendChild(child) {
      child.parentNode = this;
      this.children.push(child);
      return child;
    },
    removeChild(child) {
      this.children = this.children.filter((item) => item !== child);
      child.parentNode = null;
    },
    addEventListener(type, fn) { handlers[type] = fn; },
    click() { if (handlers.click) handlers.click({}); },
    setAttribute() {},
  };
}

function page({ withSendButton = true } = {}) {
  const handlers = [];
  const timeouts = new Map();
  let sequence = 0;
  let sendClicks = 0;
  const send = element();
  send.click = () => { sendClicks++; };
  const body = element();
  const editor = element();
  editor.textContent = 'halo';
  editor.closest = () => editor;
  const dispatched = [];
  editor.dispatchEvent = (event) => { dispatched.push(event); return true; };
  const document = {
    body,
    addEventListener: (type, fn, capture) => handlers.push({ type, fn, capture }),
    querySelector: (selector) => (withSendButton && selector === '[data-testid="send"]' ? send : null),
    querySelectorAll: () => [],
    createElement: () => element(),
  };
  const window = { addEventListener: () => {} };
  const listeners = [];
  window.__workspaceFeatures = { undoSend: true };
  window.__workspaceFeatureListeners = listeners;
  window.__workspaceApplyFeatures = (next) => {
    Object.assign(window.__workspaceFeatures, next || {});
    for (const fn of listeners) fn(window.__workspaceFeatures);
  };
  window.top = window;
  class FakeKeyboardEvent {
    constructor(type, init) { Object.assign(this, init, { type }); }
  }
  vm.runInNewContext(script, {
    window,
    document,
    location: { origin: 'https://web.whatsapp.com' },
    KeyboardEvent: FakeKeyboardEvent,
    setTimeout: (fn) => { const id = ++sequence; timeouts.set(id, fn); return id; },
    clearTimeout: (id) => { timeouts.delete(id); },
  });

  const keydown = (overrides = {}) => {
    let prevented = false;
    let stopped = false;
    const event = {
      key: 'Enter', shiftKey: false, altKey: false, metaKey: false, ctrlKey: false,
      isComposing: false, target: editor,
      preventDefault: () => { prevented = true; },
      stopImmediatePropagation: () => { stopped = true; },
      ...overrides,
    };
    for (const h of handlers.filter((h) => h.type === 'keydown')) h.fn(event);
    return { prevented, stopped };
  };

  const runTimers = () => {
    for (const [id, fn] of [...timeouts]) {
      timeouts.delete(id);
      fn();
    }
  };

  const documentClick = (target) => {
    for (const h of handlers.filter((h) => h.type === 'click')) {
      h.fn({ target });
    }
  };

  return {
    body, editor, send, keydown, runTimers, window, documentClick, dispatched,
    get sendClicks() { return sendClicks; },
    get pendingTimers() { return timeouts.size; },
  };
}

test('Enter waits five seconds and then sends through the send button', () => {
  const p = page();
  const result = p.keydown();
  assert.equal(result.prevented, true);
  assert.equal(result.stopped, true);
  assert.equal(p.sendClicks, 0);
  assert.equal(p.pendingTimers, 1);
  const toast = p.body.children[0];
  assert.ok(toast, 'undo toast is shown');
  assert.equal(toast.children[1].textContent, 'Batalkan');

  p.runTimers();
  assert.equal(p.sendClicks, 1);
  assert.equal(p.body.children.length, 0);
});

test('undo keeps the message unsent and removes the toast', () => {
  const p = page();
  p.keydown();
  const toast = p.body.children[0];
  const undo = toast.children[1];
  undo.click();
  assert.equal(p.pendingTimers, 0);
  assert.equal(p.body.children.length, 0);
  assert.equal(p.sendClicks, 0);
});

test('a second Enter sends at once', () => {
  const p = page();
  p.keydown();
  const second = p.keydown();
  assert.equal(second.prevented, true);
  assert.equal(p.pendingTimers, 0);
  assert.equal(p.sendClicks, 1);
});

test('the toggle is off by default and turning it off cancels a pending send', () => {
  const p = page();
  p.window.__workspaceFeatures = {};
  assert.equal(p.keydown().prevented, false);
  assert.equal(p.pendingTimers, 0);

  p.window.__workspaceFeatures = { undoSend: true };
  p.keydown();
  assert.equal(p.pendingTimers, 1);
  p.window.__workspaceApplyFeatures({ undoSend: false });
  assert.equal(p.pendingTimers, 0);
  assert.equal(p.body.children.length, 0);
  assert.equal(p.sendClicks, 0);
  assert.equal(p.keydown().prevented, false);
});

test('manual send button click cancels the pending timer', () => {
  const p = page();
  p.keydown();
  p.documentClick(p.send);
  assert.equal(p.pendingTimers, 0);
  assert.equal(p.body.children.length, 0);
  p.runTimers();
  assert.equal(p.sendClicks, 0);
});

test('editing the draft or losing the composer cancels the pending send', () => {
  const p = page();
  p.keydown();
  p.editor.textContent = 'halo lagi';
  p.runTimers();
  assert.equal(p.sendClicks, 0);
  assert.equal(p.body.children.length, 0);

  p.keydown();
  p.editor.isConnected = false;
  p.runTimers();
  assert.equal(p.sendClicks, 0);
});

test('without a send button the replay Enter is marked so it reaches WhatsApp', () => {
  const p = page({ withSendButton: false });
  p.keydown();
  p.runTimers();
  assert.equal(p.sendClicks, 0);
  assert.equal(p.dispatched.length, 1);
  const fallback = p.dispatched[0];
  assert.equal(fallback.key, 'Enter');
  assert.equal(fallback.__workspaceUndoFlush, true);
  const result = p.keydown(fallback);
  assert.equal(result.prevented, false);
  assert.equal(result.stopped, false);
  assert.equal(p.pendingTimers, 0);
});

test('empty composer, shift+enter and non-composer keys are left alone', () => {
  const p = page();
  p.editor.textContent = '   ';
  assert.equal(p.keydown().prevented, false);
  p.editor.textContent = 'halo';
  assert.equal(p.keydown({ shiftKey: true }).prevented, false);
  const outside = { nodeType: 1, closest: () => null };
  assert.equal(p.keydown({ target: outside }).prevented, false);
  assert.equal(p.pendingTimers, 0);
});
