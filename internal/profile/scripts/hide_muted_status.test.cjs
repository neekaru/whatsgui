const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').loadUserscript('hide-muted-status.user.js');

function node({ label = '', closest = null } = {}) {
  const attributes = new Map();
  const styles = new Map();
  return {
    isConnected: true,
    textContent: label,
    parentElement: null,
    style: {
      setProperty: (key, value) => styles.set(key, value),
      removeProperty: (key) => styles.delete(key),
    },
    getAttribute: (name) => (name === 'aria-label' ? label : attributes.get(name) ?? null),
    hasAttribute: (name) => attributes.has(name),
    setAttribute: (name, value) => attributes.set(name, value),
    removeAttribute: (name) => attributes.delete(name),
    closest: () => closest,
    styles,
  };
}

function install({ safeMode = false } = {}) {
  const section = node();
  const header = node({ label: 'Muted updates', closest: section });
  const other = node({ label: 'Recent updates', closest: section });
  const long = node({ label: 'Muted updates ' + 'x'.repeat(40), closest: section });
  const nodes = [header, other, long];
  const window = { __workspaceSafeMode: safeMode };
  window.top = window;
  const document = {
    body: {},
    querySelectorAll: () => nodes,
    addEventListener: () => {},
  };
  class FakeObserver {
    observe() {}
  }
  vm.runInNewContext(script, {
    window,
    document,
    MutationObserver: FakeObserver,
    location: { origin: 'https://web.whatsapp.com' },
    setTimeout: (fn) => { fn(); return 1; },
    clearTimeout: () => {},
  });
  return { section, nodes };
}

test('hides only the muted updates section and leaves other sections alone', () => {
  const p = install();
  assert.equal(p.section.styles.get('display'), 'none');
  assert.equal(p.section.getAttribute('data-workspace-hidden-muted'), '');
  for (const node of p.nodes.slice(1)) {
    assert.equal(node.styles.has('display'), false);
    assert.equal(node.hasAttribute('data-workspace-hidden-muted'), false);
  }
});

test('safe mode does not install the hiding behavior', () => {
  const p = install({ safeMode: true });
  assert.equal(p.section.styles.has('display'), false);
  assert.equal(p.section.hasAttribute('data-workspace-hidden-muted'), false);
});
