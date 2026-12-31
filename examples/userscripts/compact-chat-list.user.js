// ==UserScript==
// @name         WhatsGUI Compact Chat List
// @namespace    whatsgui
// @version      1.0.0
// @description  Mempersempit panel daftar chat menjadi 280 piksel agar area percakapan lebih lega.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waCompactChatListLoaded) return;
  window.__waCompactChatListLoaded = true;

  const STYLE_ID = '__workspace_compact_chat_list';
  const ATTR = 'data-wg-compact';
  const CSS = 'html[data-wg-compact] #side { width: 280px !important; min-width: 280px !important; max-width: 280px !important; flex: 0 0 280px !important; }';

  const apply = () => {
    const root = document.documentElement;
    if (!root) return;
    let style = document.getElementById(STYLE_ID);
    if (!style) {
      style = document.createElement('style');
      style.id = STYLE_ID;
      (document.head || root).appendChild(style);
    }
    if (style.textContent !== CSS) style.textContent = CSS;
    root.setAttribute(ATTR, '');
  };

  const start = () => {
    const root = document.documentElement;
    if (!root) return;
    apply();
    new MutationObserver(apply).observe(root, { attributes: true, attributeFilter: [ATTR] });
  };

  if (document.documentElement) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();
