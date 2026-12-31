// ==UserScript==
// @name         WhatsGUI Privacy Blur
// @namespace    whatsgui
// @version      1.0.0
// @description  Selalu memburamkan daftar chat dan header agar layar aman dibagikan; gagal-tertutup bila tata letak WhatsApp berubah.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waPrivacyBlurLoaded) return;
  window.__waPrivacyBlurLoaded = true;

  const STYLE_ID = '__workspace_privacy_blur';
  const ON_CLASS = '__workspace-blur';
  const FALLBACK_CLASS = '__workspace-blur-fallback';
  const CSS = `
html.${ON_CLASS} #pane-side,
html.${ON_CLASS} #side header,
html.${ON_CLASS} #main header { filter: blur(7px); transition: filter .12s ease-out; }
html.${ON_CLASS} #pane-side:hover,
html.${ON_CLASS} #side header:hover,
html.${ON_CLASS} #main header:hover { filter: none; }
html.${FALLBACK_CLASS} #app { filter: blur(12px); transition: filter .12s ease-out; }
html.${FALLBACK_CLASS} #app:hover { filter: none; }`;

  let timer = 0;

  const root = () => document.documentElement;

  const ensureStyle = () => {
    let style = document.getElementById(STYLE_ID);
    if (!style) {
      style = document.createElement('style');
      style.id = STYLE_ID;
      (document.head || root())?.appendChild(style);
    }
    if (style.textContent !== CSS) style.textContent = CSS;
  };

  // 'pending' means there is no signed-in UI yet, so nothing is exposed.
  const blurState = () => {
    const pane = document.querySelector('#pane-side');
    if (!pane) return document.querySelector('#main') ? 'drift' : 'pending';
    if (typeof getComputedStyle !== 'function') return 'ok';
    const filtered = getComputedStyle(pane).filter;
    return filtered && filtered !== 'none' ? 'ok' : 'drift';
  };

  const fallback = () => {
    root()?.classList.add(FALLBACK_CLASS);
    return true;
  };

  const sync = () => {
    const html = root();
    if (!html) return;
    ensureStyle();
    html.classList.add(ON_CLASS);
    const state = blurState();
    if (state === 'drift') fallback();
    else if (state === 'ok') html.classList.remove(FALLBACK_CLASS);
    else html.classList.remove(FALLBACK_CLASS);
  };

  const schedule = () => {
    if (timer) return;
    timer = setTimeout(() => {
      timer = 0;
      sync();
    }, 50);
  };

  const touchesLayout = (mutations) => {
    for (const mutation of mutations) {
      // WhatsApp moving a panel to a different id changes which CSS can blur it.
      if (mutation.type === 'attributes') return true;
      for (const node of mutation.addedNodes || []) {
        if (node.nodeType === 1 && (node.id === 'pane-side' || node.id === 'main' ||
            node.id === STYLE_ID || node.querySelector?.('#pane-side, #main'))) return true;
      }
      for (const node of mutation.removedNodes || []) {
        if (node.nodeType === 1 && (node.id === 'pane-side' || node.id === 'main' ||
            node.id === STYLE_ID || node.querySelector?.('#pane-side, #main'))) return true;
      }
    }
    return false;
  };

  const start = () => {
    const html = root();
    if (!html) return;
    sync();
    new MutationObserver(schedule).observe(html, { attributes: true, attributeFilter: ['class'] });
    new MutationObserver((mutations) => {
      if (touchesLayout(mutations)) schedule();
    }).observe(html, { childList: true, subtree: true, attributes: true, attributeFilter: ['id'] });
  };

  window.__workspaceBlurState = blurState;
  window.__workspaceBlurFallback = fallback;

  if (document.documentElement) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();
