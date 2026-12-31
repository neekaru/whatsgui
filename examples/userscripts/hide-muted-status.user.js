// ==UserScript==
// @name         WhatsGUI Hide Muted Status
// @namespace    whatsgui
// @version      1.0.0
// @description  Menyembunyikan bagian Pembaruan Dibisukan di tab Status WhatsApp.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waHideMutedStatusLoaded) return;
  window.__waHideMutedStatusLoaded = true;

  const hidden = new Set();
  const labels = /^(muted updates|pembaruan dibisukan|pembaruan bisu)$/i;
  let timer;

  const restore = () => {
    for (const node of hidden) {
      node.style.removeProperty('display');
      node.removeAttribute('data-workspace-hidden-muted');
    }
    hidden.clear();
  };

  const apply = () => {
    for (const node of hidden) {
      if (node.isConnected === false) hidden.delete(node);
    }
    for (const node of document.querySelectorAll('[aria-label], [data-testid], h1, h2, h3, h4')) {
      if (node.hasAttribute?.('data-workspace-hidden-muted')) continue;
      const label = (node.getAttribute('aria-label') || node.textContent || '').trim();
      if (label.length > 40 || !labels.test(label)) continue;
      const target = node.closest('section') || node.parentElement || node;
      if (!target) continue;
      target.setAttribute('data-workspace-hidden-muted', '');
      target.style.setProperty('display', 'none', 'important');
      hidden.add(target);
    }
  };

  const schedule = () => {
    clearTimeout(timer);
    timer = setTimeout(apply, 150);
  };

  const start = () => {
    apply();
    new MutationObserver(schedule).observe(document.body || document.documentElement, {
      childList: true,
      subtree: true,
    });
  };

  if (document.body) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();
