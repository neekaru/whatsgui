const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('appearance.js');

function page({ theme = 'system', dark = false, ready = true } = {}) {
  const values = new Map();
  const timers = new Map();
  const observers = [];
  const errors = [];
  const classOps = [];
  let sequence = 0;
  let mediaChanged;
  let documentQueries = 0;
  let createdElements = 0;
  let available = ready;
  const state = { theme: 'light', system: true };
  let pending = {};
  const context = {
    // This value can lag behind preferences while bootstrapping React.
    theme: 'light', systemThemeMode: true,
    setTheme(value) {
      if (state.theme === value) return;
      pending.theme = value;
      values.set('theme', JSON.stringify(value));
    },
    setSystemThemeMode(value) {
      pending.system = value;
      values.set('system-theme-mode', JSON.stringify(value));
    },
  };
  const element = { nodeType: 1, __reactFiber$test: { memoizedProps: { value: context }, return: null } };
  let wrapperQueries = 0;
  const wrapper = {
    nodeType: 1,
    querySelectorAll: () => {
      wrapperQueries++;
      return [element];
    },
  };
  const media = { matches: dark, addEventListener: (_, callback) => { mediaChanged = callback; } };
  const window = {
    __workspaceAppearance: { theme, privacyBlur: true, focusMode: true },
    matchMedia: () => media,
    require: name => name === 'ReactDOM' ? {
      flushSync(callback) { callback(); Object.assign(state, pending); pending = {}; },
    } : ({
      getTheme: () => JSON.parse(values.get('theme') || '"light"'),
      getSystemThemeMode: () => JSON.parse(values.get('system-theme-mode') || 'true'),
    }),
  };
  const document = {
    documentElement: {
      classList: {
        toggle(...args) { classOps.push(['toggle', ...args]); },
        remove(...args) { classOps.push(['remove', ...args]); },
        add(...args) { classOps.push(['add', ...args]); },
        contains: () => true,
      },
    },
    querySelectorAll: () => {
      documentQueries++;
      return available ? [element] : [];
    },
    createElement: () => { createdElements++; return {}; },
    getElementById: () => null,
  };
  vm.runInNewContext(script, {
    window, document, location: { origin: 'https://web.whatsapp.com' },
    localStorage: { setItem: (key, value) => values.set(key, value) },
    MutationObserver: class {
      constructor(callback) { this.callback = callback; observers.push(this); }
      observe(_, options) { this.active = true; this.children = options.childList; }
      disconnect() { this.active = false; }
    },
    setTimeout: (callback, delay) => { const id = ++sequence; timers.set(id, { callback, delay }); return id; },
    clearTimeout: id => timers.delete(id),
    console: { error: (...args) => errors.push(args.join(' ')) },
  });
  return {
    state, values, errors, classOps,
    get createdElements() { return createdElements; },
    get documentQueries() { return documentQueries; },
    get wrapperQueries() { return wrapperQueries; },
    apply: theme => window.__workspaceApplyAppearance({ theme }),
    osTheme(dark) { media.matches = dark; mediaChanged(); },
    mountAdded() {
      available = true;
      for (const observer of observers.filter(o => o.active && o.children)) {
        observer.callback([{ addedNodes: [wrapper] }]);
      }
      for (const [id, timer] of [...timers]) {
        if (timer.delay !== 100) continue;
        timers.delete(id);
        timer.callback();
      }
    },
    removeOnly() {
      for (const observer of observers.filter(o => o.active && o.children)) {
        observer.callback([{ addedNodes: [] }]);
      }
    },
    searching: () => observers.some(o => o.active && o.children),
  };
}

test('updates rendered theme even when boot preferences already match; explicit mode overrides OS', () => {
  const p = page({ theme: 'dark' });
  assert.equal(p.state.theme, 'dark');
  assert.equal(p.state.system, false);
  p.osTheme(true);
  p.apply('light');
  assert.equal(p.state.theme, 'light');
  p.osTheme(false);
  p.osTheme(true);
  assert.equal(p.state.theme, 'light');
  p.apply('system');
  assert.equal(p.state.theme, 'dark');
  p.osTheme(false);
  assert.equal(p.state.theme, 'light');
  assert.deepEqual(p.errors, []);
  assert.deepEqual(p.classOps, [], 'appearance no longer owns privacy or focus classes');
  assert.equal(p.createdElements, 0, 'appearance no longer injects privacy or focus styles');
});

test('delayed theme mount scans only the added subtree, not the whole document', () => {
  const p = page({ theme: 'light', ready: false });
  p.apply('dark');
  assert.equal(p.searching(), true);
  const fullScansBeforeMount = p.documentQueries;
  p.removeOnly();
  assert.equal(p.documentQueries, fullScansBeforeMount, 'removals must not trigger a full scan');

  p.mountAdded();
  assert.equal(p.state.theme, 'dark');
  assert.equal(p.searching(), false);
  assert.equal(p.values.get('theme'), '"dark"');
  assert.equal(p.documentQueries, fullScansBeforeMount, 'mutation must not rescan every DOM element');
  assert.equal(p.wrapperQueries, 1);
  assert.deepEqual(p.errors, []);
});
