const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').load('linked_device.js');

function page({ withModules = true, safeMode = false } = {}) {
  const timers = [];
  const env = { isWindows: false };
  const clients = {
    getCompanionWebClientFromBrowser: () => (env.isWindows ? 'DESKTOP' : 'OTHER'),
  };
  const record = {
    defaultExport: () => ({ os: 'Windows', name: 'Chrome', version: '140', ua: 'ua' }),
  };
  record.exports = { default: record.defaultExport };
  const modules = withModules
    ? { WAWebBrowserInfo: record, WAWebCompanionRegClientUtils: {}, WAWebEnvironment: {} }
    : {};
  const window = {
    __workspaceSafeMode: safeMode,
    require(name) {
      if (name === '__debug') return { modulesMap: modules };
      if (name === 'WAWebBrowserInfo') return record;
      if (name === 'WAWebCompanionRegClientUtils') return clients;
      if (name === 'WAWebEnvironment') return env;
      throw new Error(`unknown module ${name}`);
    },
  };
  window.top = window;
  vm.runInNewContext(script, {
    window,
    location: { origin: 'https://web.whatsapp.com' },
    setTimeout: (fn) => { timers.push(fn); return timers.length; },
    console: { error: () => {} },
  });
  return { window, env, clients, record, modules, timers, runTimer: () => timers.shift()?.() };
}

test('linked device name and icon are reported as WhatsGUI for Windows', () => {
  const p = page();
  assert.equal(p.window.__whatsguiLinkedNameHooked, true);
  assert.equal(p.window.__whatsguiLinkedIconHooked, true);
  const info = p.record.defaultExport();
  assert.equal(info.os, 'WhatsGUI for Windows');
  assert.equal(info.name, 'WhatsGUI');
  assert.equal(p.clients.getCompanionWebClientFromBrowser(), 'DESKTOP');
  assert.equal(p.env.isWindows, false);
});

test('safe mode does not rewrite the linked-device identity', () => {
  const p = page({ safeMode: true });
  assert.equal(p.window.__whatsguiLinkedNameHooked, undefined);
  assert.equal(p.window.__whatsguiLinkedIconHooked, undefined);
  assert.equal(p.record.defaultExport().os, 'Windows');
  assert.deepEqual(p.timers, []);
});

test('linked device hook retries until WhatsApp modules appear', () => {
  const p = page({ withModules: false });
  assert.equal(p.window.__whatsguiLinkedNameHooked, undefined);
  Object.assign(p.modules, {
    WAWebBrowserInfo: p.record,
    WAWebCompanionRegClientUtils: {},
    WAWebEnvironment: {},
  });
  p.runTimer();
  assert.equal(p.window.__whatsguiLinkedNameHooked, true);
  assert.equal(p.record.defaultExport().os, 'WhatsGUI for Windows');
});
