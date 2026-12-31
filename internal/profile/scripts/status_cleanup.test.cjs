const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('status_cleanup.js');

function node({ label = '', closest = null } = {}) {
  const attributes = new Map();
  const styles = new Map();
  return {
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

function install() {
  const listeners = [];
  const section = node();
  const header = node({ label: 'Muted updates', closest: section });
  const nodes = [header];
  const window = {
    __workspaceFeatures: { hideMutedStatus: true },
    __workspaceFeatureListeners: listeners,
  };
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
  return { window, section, header, nodes, listeners };
}

test('muted updates section is hidden and restored with the toggle', () => {
  const p = install();
  assert.equal(p.section.styles.get('display'), 'none');
  assert.equal(p.section.getAttribute('data-workspace-hidden-muted'), '');

  p.window.__workspaceFeatures.hideMutedStatus = false;
  for (const fn of p.listeners) fn(p.window.__workspaceFeatures);
  assert.equal(p.section.styles.has('display'), false);
  assert.equal(p.section.hasAttribute('data-workspace-hidden-muted'), false);
});
