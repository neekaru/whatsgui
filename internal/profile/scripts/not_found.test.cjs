const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const script = require('./section.cjs').load('not_found.js');

function navigate(status, framed = false) {
  const window = { __workspaceAppearance: { theme: 'dark' } };
  window.top = framed ? {} : window;
  const document = Object.assign(new EventTarget(), {
    documentElement: { style: {} },
    createElement: tag => ({ tag, children: [], append(node) { this.children.push(node); } }),
    head: { replaceChildren() {} },
    body: { replaceChildren(node) { this.content = node; } },
  });
  const location = { origin: 'https://web.whatsapp.com', reload() { this.retried = true; } };
  const performance = { getEntriesByType: type => [{ responseStatus: type === 'navigation' ? status : 404 }] };
  vm.runInNewContext(script, { window, document, location, performance });
  document.dispatchEvent(new Event('DOMContentLoaded'));
  return { window, document, location };
}

test('only a top-level 404 replaces the page, not missing resources or frames', () => {
  for (const status of [200, 403, 500, 0]) assert.equal(navigate(status).document.body.content, undefined);
  assert.equal(navigate(404, true).document.body.content, undefined);
  const { document, window, location } = navigate(404);
  const controls = document.body.content.children;
  assert.deepEqual(controls.filter(node => ['a', 'button'].includes(node.tag)).map(node => node.textContent), ['Refresh']);
  assert.match(controls.find(node => node.tag === 'p').textContent, /koneksi internet/);
  controls.find(node => node.tag === 'button').onclick();
  assert.equal(location.retried, true);
  assert.equal(document.documentElement.style.colorScheme, 'dark');
  window.__workspaceApplyAppearance({ theme: 'light' });
  assert.equal(document.documentElement.style.colorScheme, 'light');
});
