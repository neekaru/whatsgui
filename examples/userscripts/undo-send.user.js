// ==UserScript==
// @name         WhatsGUI Undo Send
// @namespace    whatsgui
// @version      1.0.0
// @description  Menahan pesan yang dikirim dengan Enter selama 5 detik agar masih bisa dibatalkan.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waUndoSendLoaded) return;
  window.__waUndoSendLoaded = true;

  const SEND_DELAY_MS = 5000;
  let pending = null;
  const enabled = () => window.__workspaceSafeMode !== true;

  const composerOf = (node) => {
    const element = node && (node.nodeType === 1 ? node : node.parentElement);
    if (!element || typeof element.closest !== 'function') return null;
    return element.closest('[contenteditable="true"][data-tab]') || element.closest('[contenteditable="true"]');
  };

  const sendButton = () => {
    const direct = document.querySelector('[data-testid="send"]') ||
      document.querySelector('button[aria-label="Send"]') ||
      document.querySelector('button[aria-label="Kirim"]');
    if (direct) return direct;
    for (const icon of document.querySelectorAll('span[data-icon="send"], span[data-icon="send-light"]')) {
      const button = icon.closest && icon.closest('button');
      if (button) return button;
    }
    return null;
  };

  const clearToast = (item) => {
    if (item && item.toast && item.toast.parentNode) item.toast.parentNode.removeChild(item.toast);
  };

  const cancel = () => {
    if (!pending) return;
    clearTimeout(pending.timer);
    clearToast(pending);
    pending = null;
  };

  const sendNow = () => {
    const item = pending;
    if (!item) return;
    if (!enabled()) {
      cancel();
      return;
    }
    // The draft changed or the composer went away while waiting: never send
    // whatever text happens to be there now.
    if (!item.composer.isConnected || (item.composer.textContent || '').trim() !== item.text) {
      cancel();
      return;
    }
    clearTimeout(item.timer);
    clearToast(item);
    pending = null;
    const button = sendButton();
    if (button) {
      button.click();
      return;
    }
    const fallback = new KeyboardEvent('keydown', {
      key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true, cancelable: true,
    });
    // Marked so our capture listener lets this replay reach WhatsApp.
    fallback.__workspaceUndoFlush = true;
    item.target.dispatchEvent(fallback);
  };

  const showToast = () => {
    const toast = document.createElement('div');
    toast.setAttribute('data-workspace-undo-send', '');
    toast.style.cssText = [
      'position:fixed', 'left:50%', 'bottom:24px', 'transform:translateX(-50%)',
      'z-index:99999', 'display:flex', 'align-items:center', 'gap:12px',
      'padding:8px 12px', 'border-radius:8px', 'font:13px/1.4 system-ui, sans-serif',
      'background:rgba(17,27,33,0.94)', 'color:#e9edef', 'box-shadow:0 4px 16px rgba(0,0,0,0.35)',
    ].join(';');
    const text = document.createElement('span');
    text.textContent = 'Pesan akan dikirim…';
    const undo = document.createElement('button');
    undo.type = 'button';
    undo.textContent = 'Batalkan';
    undo.style.cssText = 'background:transparent;border:0;color:#00a884;font:inherit;font-weight:600;cursor:pointer;padding:0';
    undo.addEventListener('click', cancel);
    toast.appendChild(text);
    toast.appendChild(undo);
    if (document.body) document.body.appendChild(toast);
    return toast;
  };

  document.addEventListener('keydown', (event) => {
    if (event.__workspaceUndoFlush) return;
    if (!enabled()) return;
    if (event.key !== 'Enter' || event.shiftKey || event.altKey || event.metaKey || event.ctrlKey || event.isComposing) return;
    const composer = composerOf(event.target);
    if (!composer) return;
    if (pending) {
      // A second Enter sends at once.
      event.preventDefault();
      event.stopImmediatePropagation();
      sendNow();
      return;
    }
    const text = (composer.textContent || '').trim();
    if (!text) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    pending = {
      timer: setTimeout(sendNow, SEND_DELAY_MS),
      target: event.target,
      composer,
      text,
      toast: showToast(),
    };
  }, true);

  // Clicking WhatsApp's own send button before the timer fires counts as a
  // manual send: drop the pending timer so it cannot send a newer draft.
  document.addEventListener('click', (event) => {
    if (!pending) return;
    const button = sendButton();
    if (!button) return;
    const node = event.target;
    if (node === button || (button.contains && button.contains(node))) cancel();
  }, true);

  window.addEventListener('pagehide', cancel);
})();
