const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const loader = require('./section.cjs');

function createPage({ safeMode = false, pane = true, main = true, filter = 'blur(7px)' } = {}) {
  const timers = new Map();
  const observers = [];
  let nextTimer = 0;
  let paneElement = pane ? { id: 'pane-side' } : null;
  const mainElement = main ? { id: 'main' } : null;
  let paneFilter = filter;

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

  const makeClassList = () => {
    const values = new Set();
    return {
      add: (...names) => names.forEach((name) => values.add(name)),
      remove: (...names) => names.forEach((name) => values.delete(name)),
      contains: (name) => values.has(name),
    };
  };

  const makeElement = (tag) => ({
    tagName: tag,
    nodeType: 1,
    id: '',
    textContent: '',
    children: [],
    parentNode: null,
    attributes: new Map(),
    appendChild(child) {
      child.parentNode = this;
      this.children.push(child);
      return child;
    },
    removeChild(child) {
      this.children = this.children.filter((item) => item !== child);
      child.parentNode = null;
    },
    setAttribute(name, value) {
      this.attributes.set(name, String(value));
      if (name === 'id') this.id = String(value);
    },
    getAttribute(name) {
      return this.attributes.get(name) ?? null;
    },
    hasAttribute(name) {
      return this.attributes.has(name);
    },
    removeAttribute(name) {
      this.attributes.delete(name);
    },
  });

  const root = makeElement('HTML');
  root.classList = makeClassList();
  const head = makeElement('HEAD');

  const findId = (nodes, id) => {
    for (const node of nodes) {
      if (node.id === id) return node;
      const nested = findId(node.children || [], id);
      if (nested) return nested;
    }
    return null;
  };

  const document = {
    documentElement: root,
    head,
    body: {},
    createElement: makeElement,
    getElementById: (id) => findId([head, root], id),
    querySelector: (selector) => {
      if (selector === '#pane-side') return paneElement;
      if (selector === '#main') return mainElement;
      return null;
    },
  };

  const window = { __workspaceSafeMode: safeMode };
  window.top = window;

  const run = (filename) => vm.runInNewContext(loader.loadUserscript(filename), {
    window,
    document,
    location: { origin: 'https://web.whatsapp.com' },
    getComputedStyle: () => ({ filter: paneElement ? paneFilter : 'none' }),
    MutationObserver: FakeObserver,
    setTimeout: (fn, delay) => {
      const id = ++nextTimer;
      timers.set(id, { fn, delay });
      return id;
    },
    clearTimeout: (id) => timers.delete(id),
    console,
  });

  const runTimers = () => {
    for (const [id, timer] of [...timers]) {
      timers.delete(id);
      timer.fn();
    }
  };

  const fire = (predicate, mutations = []) => {
    for (const observer of observers) {
      if (observer.active && predicate(observer)) observer.callback(mutations);
    }
  };

  return {
    window, document, root, head, run, runTimers, fire, observers,
    setPane(value) { paneElement = value; },
    setFilter(value) { paneFilter = value; },
  };
}

test('privacy blur is always-on, restores its class, and fails closed on layout drift', () => {
  const p = createPage();
  p.run('privacy-blur.user.js');

  assert.equal(p.root.classList.contains('__workspace-blur'), true);
  assert.ok(p.document.getElementById('__workspace_privacy_blur').textContent.includes('blur(7px)'));
  assert.equal(p.window.__workspaceBlurState(), 'ok');
  assert.equal(p.root.classList.contains('__workspace-blur-fallback'), false);

  p.root.classList.remove('__workspace-blur');
  p.fire((observer) => observer.options.attributes);
  p.runTimers();
  assert.equal(p.root.classList.contains('__workspace-blur'), true);

  p.setPane(null);
  p.fire(
    (observer) => observer.options.childList,
    [{ addedNodes: [], removedNodes: [{ nodeType: 1, id: 'pane-side', querySelector: () => null }] }],
  );
  p.runTimers();
  assert.equal(p.root.classList.contains('__workspace-blur-fallback'), true);
  assert.equal(p.window.__workspaceBlurState(), 'drift');
  assert.equal(p.window.__workspaceBlurFallback(), true);

  const moved = createPage();
  moved.run('privacy-blur.user.js');
  moved.setPane(null);
  moved.fire((observer) => observer.options.attributes && observer.options.attributeFilter?.[0] === 'id', [
    { type: 'attributes', target: moved.root },
  ]);
  moved.runTimers();
  assert.equal(moved.root.classList.contains('__workspace-blur-fallback'), true);
});

test('privacy blur fails closed when the injected filter is not active', () => {
  const p = createPage({ filter: 'none' });
  p.run('privacy-blur.user.js');
  assert.equal(p.root.classList.contains('__workspace-blur'), true);
  assert.equal(p.root.classList.contains('__workspace-blur-fallback'), true);
  assert.equal(p.window.__workspaceBlurState(), 'drift');
});

test('privacy blur stays pending on the login page without exposing a fallback', () => {
  const p = createPage({ pane: false, main: false });
  p.run('privacy-blur.user.js');
  assert.equal(p.window.__workspaceBlurState(), 'pending');
  assert.equal(p.root.classList.contains('__workspace-blur-fallback'), false);
});

test('privacy blur does nothing in safe mode', () => {
  const p = createPage({ safeMode: true });
  p.run('privacy-blur.user.js');
  assert.equal(p.root.classList.contains('__workspace-blur'), false);
  assert.equal(p.document.getElementById('__workspace_privacy_blur'), null);
});

test('focus mode masks chat rows and survives WhatsApp class rewrites', () => {
  const p = createPage();
  p.run('focus-mode.user.js');
  assert.equal(p.root.classList.contains('__workspace-focus'), true);
  const style = p.document.getElementById('__workspace_focus_mode');
  assert.ok(style.textContent.includes('#pane-side [role="listitem"]'));
  assert.ok(style.textContent.includes(':hover { filter: none; }'));

  p.root.classList.remove('__workspace-focus');
  p.fire((observer) => observer.options.attributes);
  assert.equal(p.root.classList.contains('__workspace-focus'), true);
});

test('compact chat list applies and restores its attribute and stylesheet', () => {
  const p = createPage();
  p.run('compact-chat-list.user.js');
  assert.equal(p.root.hasAttribute('data-wg-compact'), true);
  const style = p.document.getElementById('__workspace_compact_chat_list');
  assert.ok(style.textContent.includes('width: 280px !important'));

  p.root.removeAttribute('data-wg-compact');
  p.fire((observer) => observer.options.attributes);
  assert.equal(p.root.hasAttribute('data-wg-compact'), true);
});

test('focus mode and compact chat list do nothing in safe mode', () => {
  const focus = createPage({ safeMode: true });
  focus.run('focus-mode.user.js');
  assert.equal(focus.root.classList.contains('__workspace-focus'), false);
  assert.equal(focus.document.getElementById('__workspace_focus_mode'), null);

  const compact = createPage({ safeMode: true });
  compact.run('compact-chat-list.user.js');
  assert.equal(compact.root.hasAttribute('data-wg-compact'), false);
  assert.equal(compact.document.getElementById('__workspace_compact_chat_list'), null);
});
