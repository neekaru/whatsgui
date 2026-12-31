const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const loader = require('./section.cjs');

function page() {
  const calls = [];
  const timers = new Map();
  const observers = [];
  const queries = { header: 0, messages: 0 };
  let next = 0;
  let title = 'Budi';
  let messages = [{ classList: { contains: (name) => name === 'message-in' }, querySelector: () => ({ textContent: 'halo' }) }];
  let hasMain = true;
  const main = { isConnected: true };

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

  const titleNode = { textContent: title };
  const header = {
    querySelector: (selector) => (selector === '[dir="auto"]' ? titleNode : null),
    getAttribute: () => null,
  };
  const document = {
    body: {},
    documentElement: {},
    querySelector: (selector) => {
      if (selector === '#main') return hasMain ? main : null;
      if (selector === '#main header') {
        queries.header++;
        return hasMain ? header : null;
      }
      return null;
    },
    querySelectorAll: (selector) => {
      if (selector.includes('.message-')) {
        queries.messages++;
        return messages;
      }
      return [];
    },
    addEventListener: () => {},
  };
  const window = {
    __workspaceSafeMode: false,
    mygo: { call: (...args) => { calls.push(args); return Promise.resolve(); } },
    addEventListener: () => {},
  };
  window.top = window;
  const context = {
    window,
    document,
    location: { origin: 'https://web.whatsapp.com' },
    MutationObserver: FakeObserver,
    setTimeout: (fn) => {
      const id = ++next;
      timers.set(id, fn);
      return id;
    },
    clearTimeout: (id) => timers.delete(id),
    setInterval: () => { throw new Error('active chat and waiting must not poll'); },
    console,
  };
  vm.runInNewContext(loader.load('active_chat.js'), context);
  vm.runInNewContext(loader.load('waiting_and_export.js'), context);

  const runTimers = () => {
    for (const [id, fn] of [...timers]) {
      timers.delete(id);
      fn();
    }
  };
  const fire = (predicate) => {
    for (const observer of observers) {
      if (observer.active && predicate(observer)) observer.callback([]);
    }
  };

  return {
    window, calls, queries, runTimers,
    setTitle(value) { title = value; titleNode.textContent = value; },
    setMessages(value) { messages = value; },
    touchMain() { fire((observer) => observer.target === main); },
    removeMain() {
      hasMain = false;
      main.isConnected = false;
      fire((observer) => observer.target === document.body);
    },
  };
}

test('one debounced scan reports active chat and waiting without polling or duplicate work', async () => {
  const p = page();
  p.runTimers();
  assert.deepEqual(p.calls, [
    ['ProfileBridge.SetActiveChat', 'Budi'],
    ['ProfileBridge.SetWaiting', 'Budi', false],
  ]);
  assert.equal(p.queries.header, 1);
  assert.equal(p.queries.messages, 1);

  await p.window.__workspaceExportCurrentChat();
  assert.deepEqual(p.calls.at(-1), ['ProfileBridge.ExportChat', 'Budi', 'Mereka: halo']);

  p.setTitle('Sari');
  p.setMessages([
    { classList: { contains: () => false } },
    { classList: { contains: (name) => name === 'message-out' } },
  ]);
  p.touchMain();
  p.runTimers();
  assert.deepEqual(p.calls.slice(-2), [
    ['ProfileBridge.SetActiveChat', 'Sari'],
    ['ProfileBridge.SetWaiting', 'Sari', true],
  ]);

  const count = p.calls.length;
  p.touchMain();
  p.runTimers();
  assert.equal(p.calls.length, count, 'unchanged chat state is not reported twice');

  p.removeMain();
  p.runTimers();
  assert.deepEqual(p.calls.at(-1), ['ProfileBridge.SetActiveChat', '']);
});
