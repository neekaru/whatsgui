// ==UserScript==
// @name         WhatsGUI Focus Mode
// @namespace    whatsgui
// @version      1.0.0
// @description  Memburamkan nama dan pratinjau di daftar chat; baris yang disorot dan percakapan aktif tetap terbaca.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waFocusModeLoaded) return;
  window.__waFocusModeLoaded = true;

  const STYLE_ID = '__workspace_focus_mode';
  const ON_CLASS = '__workspace-focus';
  const CSS = `
html.${ON_CLASS} #pane-side [role="listitem"] { filter: blur(6px); transition: filter .12s ease-out; }
html.${ON_CLASS} #pane-side [role="listitem"]:hover { filter: none; }`;

  const apply = () => {
    const root = document.documentElement;
    if (!root) return;
    root.classList.add(ON_CLASS);
    let style = document.getElementById(STYLE_ID);
    if (!style) {
      style = document.createElement('style');
      style.id = STYLE_ID;
      (document.head || root).appendChild(style);
    }
    if (style.textContent !== CSS) style.textContent = CSS;
  };

  const start = () => {
    const root = document.documentElement;
    if (!root) return;
    apply();
    // WhatsApp rewrites <html>'s class as it switches its own theme; keep ours.
    new MutationObserver(apply).observe(root, { attributes: true, attributeFilter: ['class'] });
  };

  if (document.documentElement) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();
