const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('connection_watchdog.js');

function page({ online = true, status = '', safeMode = false, signedIn = true } = {}) {
  const timers = [];
  let intervals = 0;
  let reloads = 0;
  const listeners = {};
  const body = {
    children: [],
    appendChild(node) { node.parentNode = this; this.children.push(node); return node; },
    removeChild(node) { this.children = this.children.filter((c) => c !== node); node.parentNode = null; },
  };
  function element() {
    const handlers = {};
    return {
      style: {},
      textContent: '',
      children: [],
      parentNode: null,
      appendChild(child) { child.parentNode = this; this.children.push(child); return child; },
      addEventListener(type, fn) { handlers[type] = fn; },
      click() { handlers.click?.({}); },
      setAttribute() {},
    };
  }
  const document = {
    body,
    querySelector: () => signedIn ? {} : null,
    querySelectorAll: () => (status ? [{ textContent: status }] : []),
    createElement: () => element(),
    addEventListener: (type, fn) => { listeners['doc:' + type] = fn; },
  };
  const navigator = { onLine: online };
  const window = {
    addEventListener: (type, fn) => { listeners[type] = fn; },
    __workspaceSafeMode: safeMode,
  };
  window.top = window;
  vm.runInNewContext(script, {
    window,
    document,
    navigator,
    location: { origin: 'https://web.whatsapp.com', reload: () => { reloads++; } },
    setTimeout: (fn, delay) => { timers.push({ fn, delay }); return timers.length; },
    clearTimeout: () => {},
    setInterval: () => { intervals++; return 1; },
  });
  return {
    body, listeners, timers, navigator,
    get intervals() { return intervals; },
    get reloads() { return reloads; },
    runTimers() { for (const t of timers.splice(0)) t.fn(); },
  };
}

test('offline shows the retry banner but never auto-reloads while offline', () => {
  const p = page({ online: false });
  assert.equal(p.body.children.length, 1);
  const toast = p.body.children[0];
  assert.equal(toast.children[1].textContent, 'Coba lagi');
  assert.equal(p.timers.length, 0);
  toast.children[1].click();
  assert.equal(p.reloads, 1);
});

test('slow startup and pairing never trigger a reload loop', () => {
  const p = page({ status: 'Menghubungkan…', signedIn: false });
  p.runTimers();
  assert.equal(p.reloads, 0);
});

test('stuck connecting while online reloads with backoff', () => {
  const p = page({ online: true, status: 'Menghubungkan…' });
  assert.equal(p.timers.length, 1);
  assert.equal(p.timers[0].delay, 5000);
  p.runTimers();
  assert.equal(p.reloads, 1);
});

test('online clears the banner and retry button reloads immediately', () => {
  const p = page({ online: false });
  p.navigator.onLine = true;
  p.listeners.online();
  assert.equal(p.body.children.length, 0);
  assert.equal(p.reloads, 0);

  const q = page({ online: false });
  q.body.children[0].children[1].click();
  assert.equal(q.reloads, 1);
});

test('connecting status text counts as stuck', () => {
  const p = page({ online: true, status: 'Menghubungkan…' });
  assert.equal(p.body.children.length, 1);
});

test('safe mode shows no connection UI and schedules no reload', () => {
  const p = page({ online: true, status: 'Menghubungkan…', safeMode: true });
  assert.equal(p.body.children.length, 0);
  assert.equal(p.timers.length, 0);
  assert.equal(p.intervals, 0);
});
