const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('ctrl_arrow_nav.js');

function install({ composer = true, safeMode = false } = {}) {
  const handlers = [];
  const calls = [];
  const selection = {
    rangeCount: 1,
    anchorNode: { nodeType: 1, closest: (selector) => (composer && selector === '[contenteditable="true"]' ? {} : null) },
    modify: (...args) => calls.push(args),
  };
  const window = { getSelection: () => selection, __workspaceSafeMode: safeMode };
  window.top = window;
  const document = { addEventListener: (type, fn, capture) => handlers.push({ type, fn, capture }) };
  vm.runInNewContext(script, {
    window,
    document,
    location: { origin: 'https://web.whatsapp.com' },
  });
  const keydown = (event) => {
    let prevented = false;
    let stopped = false;
    for (const h of handlers.filter((h) => h.type === 'keydown')) {
      h.fn({
        preventDefault: () => { prevented = true; },
        stopImmediatePropagation: () => { stopped = true; },
        ...event,
      });
    }
    return { prevented, stopped };
  };
  return { window, keydown, calls };
}

test('ctrl+arrow in the composer uses visual word movement', () => {
  const p = install();
  const result = p.keydown({ ctrlKey: true, shiftKey: false, key: 'ArrowRight', altKey: false, metaKey: false });
  assert.equal(result.prevented, true);
  assert.equal(result.stopped, true);
  assert.deepEqual(p.calls, [['move', 'right', 'word']]);
});

test('safe mode leaves Ctrl+Arrow alone', () => {
  const p = install({ safeMode: true });
  const result = p.keydown({ ctrlKey: true, shiftKey: false, key: 'ArrowRight', altKey: false, metaKey: false });
  assert.equal(result.prevented, false);
  assert.deepEqual(p.calls, []);
});

test('shift extends and non-composer keystrokes pass through', () => {
  const p = install();
  p.keydown({ ctrlKey: true, shiftKey: true, key: 'ArrowLeft', altKey: false, metaKey: false });
  assert.deepEqual(p.calls, [['extend', 'left', 'word']]);

  const outside = install({ composer: false });
  const result = outside.keydown({ ctrlKey: true, shiftKey: false, key: 'ArrowLeft', altKey: false, metaKey: false });
  assert.equal(result.prevented, false);
  assert.deepEqual(outside.calls, []);
});
