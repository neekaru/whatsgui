// ==UserScript==
// @name         Stiker Audio WhatsApp (WA-audio-stickers)
// @namespace    whatsgui
// @version      0.8.1
// @description  Menambahkan pilihan Stiker Biasa atau Stiker Audio saat menekan tombol Buat (ic-add) di panel stiker WhatsApp Web.
// @author       Shirtep (extension) & WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-idle
// @require      ./wa-audio-stickers/logger.js
// @require      ./wa-audio-stickers/convert.js
// @require      ./wa-audio-stickers/wa.js
// @require      ./wa-audio-stickers/ui.js
// @require      ./wa-audio-stickers/main.js
// ==/UserScript==
//
// Required Notice: Copyright Shirtep (https://github.com/Shirtep/WA-audio-stickers)
// License: PolyForm Noncommercial License 1.0.0 (https://polyformproject.org/licenses/noncommercial/1.0.0)

(() => {
  if (location.origin !== "https://web.whatsapp.com" || window !== window.top) return;
  if (window.__waStickerChooserLoaded) return;
  window.__waStickerChooserLoaded = true;

  let bypassIntercept = false;
  let activeButton = null;
  let host = null;
  let backdrop = null;
  let menu = null;
  let domObserver = null;
  let checkRaf = 0;
  let downOnBackdrop = false;

  function isChooserOpen() {
    return Boolean(backdrop && backdrop.style.display !== "none");
  }

  function isEventInsideHost(ev) {
    if (!host) return false;
    if (ev.target === host || (ev.target instanceof Node && host.contains(ev.target))) return true;
    if (typeof ev.composedPath === "function") {
      const path = ev.composedPath();
      return path.includes(host) || (backdrop ? path.includes(backdrop) : false) || (menu ? path.includes(menu) : false);
    }
    return false;
  }

  function isDarkTheme() {
    try {
      if (document.body.classList.contains("dark") || document.documentElement.classList.contains("dark")) return true;
      const saved = localStorage.getItem("theme");
      if (saved === '"light"' || saved === "light") return false;
      if (saved === '"dark"' || saved === "dark") return true;
      return window.matchMedia("(prefers-color-scheme: dark)").matches;
    } catch (_) {
      return false;
    }
  }

  function ensureChooser() {
    if (host && host.isConnected && menu) return;
    host = document.createElement("div");
    host.id = "wagui-sticker-chooser-root";
    const shadow = host.attachShadow({ mode: "open" });

    const style = document.createElement("style");
    style.textContent = `
      :host { all: initial; }
      * { box-sizing: border-box; font-family: "Segoe UI", system-ui, sans-serif; }
      .backdrop {
        position: fixed;
        inset: 0;
        z-index: 2147483002;
        background: transparent;
        display: none;
      }
      .menu {
        position: fixed;
        z-index: 1;
        min-width: 220px;
        max-width: 260px;
        max-height: calc(100vh - 24px);
        overflow-y: auto;
        padding: 6px;
        border-radius: 12px;
        background: #ffffff;
        color: #111b21;
        border: 1px solid #d1d7db;
        box-shadow: 0 10px 30px rgba(0, 0, 0, 0.22);
        display: flex;
        flex-direction: column;
        gap: 4px;
        outline: none;
      }
      .menu.dark {
        background: #233138;
        color: #e9edef;
        border-color: #2f3e46;
        box-shadow: 0 10px 30px rgba(0, 0, 0, 0.45);
      }
      .title {
        padding: 6px 10px 4px;
        font-size: 11px;
        font-weight: 700;
        letter-spacing: 0.03em;
        text-transform: uppercase;
        color: #667781;
      }
      .menu.dark .title {
        color: #8696a0;
      }
      .item {
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: 2px;
        width: 100%;
        padding: 9px 10px;
        border: none;
        border-radius: 8px;
        background: transparent;
        color: inherit;
        text-align: left;
        cursor: pointer;
        transition: background-color 0.12s ease;
      }
      .item:hover {
        background: #f0f2f5;
      }
      .menu.dark .item:hover {
        background: #182229;
      }
      .label {
        font-size: 13px;
        font-weight: 600;
      }
      .sub {
        font-size: 11.5px;
        color: #667781;
        line-height: 1.3;
      }
      .menu.dark .sub {
        color: #8696a0;
      }
    `;

    backdrop = document.createElement("div");
    backdrop.className = "backdrop";

    menu = document.createElement("div");
    menu.className = "menu";
    menu.tabIndex = -1;
    menu.setAttribute("role", "menu");
    menu.setAttribute("aria-label", "Pilih jenis stiker");

    const titleEl = document.createElement("div");
    titleEl.className = "title";
    titleEl.textContent = "Buat Stiker";

    function makeItem(labelText, subText, onSelect) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "item";
      btn.setAttribute("role", "menuitem");

      const lbl = document.createElement("span");
      lbl.className = "label";
      lbl.textContent = labelText;

      const sub = document.createElement("span");
      sub.className = "sub";
      sub.textContent = subText;

      btn.append(lbl, sub);
      btn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        onSelect();
      });
      return btn;
    }

    const normalBtn = makeItem(
      "Stiker Biasa",
      "Buat stiker gambar bawaan WhatsApp",
      () => {
        const target = activeButton;
        closeChooser();
        if (!target || !target.isConnected) return;
        bypassIntercept = true;
        try {
          target.click();
        } finally {
          bypassIntercept = false;
        }
      },
    );

    const audioBtn = makeItem(
      "Stiker Audio",
      "Buat stiker bersuara dari video, GIF, atau gambar",
      () => {
        closeChooser();
        if (window.WAAS && typeof window.WAAS.togglePanel === "function") {
          window.WAAS.togglePanel();
        } else {
          window.postMessage({ __waas: "togglePanel" }, location.origin);
        }
      },
    );

    menu.append(titleEl, normalBtn, audioBtn);
    backdrop.append(menu);
    shadow.append(style, backdrop);
    host.style.display = "none";
    document.body.append(host);

    const items = [normalBtn, audioBtn];
    menu.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        closeChooser(true);
        return;
      }
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp" || ev.key === "Tab") {
        ev.preventDefault();
        ev.stopPropagation();
        const cur = shadow.activeElement;
        const idx = items.indexOf(cur);
        const step = ev.key === "ArrowUp" || (ev.key === "Tab" && ev.shiftKey) ? -1 : 1;
        const next = idx === -1 ? (step > 0 ? 0 : items.length - 1) : (idx + step + items.length) % items.length;
        items[next].focus({ preventScroll: true });
      }
    });

    for (const evtName of ["pointerdown", "mousedown", "pointerup", "mouseup"]) {
      backdrop.addEventListener(evtName, (ev) => {
        if (ev.target !== backdrop) return;
        ev.preventDefault();
        ev.stopPropagation();
        if (evtName === "pointerdown" || evtName === "mousedown") {
          downOnBackdrop = true;
        } else {
          setTimeout(() => {
            if (downOnBackdrop && isChooserOpen()) {
              downOnBackdrop = false;
              closeChooser();
            }
          }, 0);
        }
      });
    }
    backdrop.addEventListener("click", (ev) => {
      if (ev.target !== backdrop) return;
      ev.preventDefault();
      ev.stopPropagation();
      downOnBackdrop = false;
      closeChooser();
    });
    backdrop.addEventListener("contextmenu", (ev) => {
      if (ev.target !== backdrop) return;
      ev.preventDefault();
      ev.stopPropagation();
      downOnBackdrop = false;
      closeChooser();
    });
    backdrop.addEventListener("wheel", (ev) => {
      if (ev.target !== backdrop) return;
      ev.preventDefault();
      ev.stopPropagation();
      downOnBackdrop = false;
      closeChooser();
    }, { passive: false });
  }

  function isButtonVisibleInFrame(el) {
    if (!el || !el.isConnected) return false;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return false;
    if (rect.bottom <= 0 || rect.top >= window.innerHeight || rect.right <= 0 || rect.left >= window.innerWidth) {
      return false;
    }
    for (let p = el.parentElement; p && p !== document.documentElement; p = p.parentElement) {
      const style = getComputedStyle(p);
      const overflow = style.overflow + " " + style.overflowX + " " + style.overflowY;
      if (!/(auto|scroll|hidden|clip)/.test(overflow)) continue;
      const pr = p.getBoundingClientRect();
      if (pr.width <= 0 || pr.height <= 0) return false;
      const overlapX = Math.min(rect.right, pr.right) - Math.max(rect.left, pr.left);
      const overlapY = Math.min(rect.bottom, pr.bottom) - Math.max(rect.top, pr.top);
      if (overlapX < 8 || overlapY < 8) return false;
    }
    return true;
  }

  function stopObserving() {
    if (domObserver) {
      domObserver.disconnect();
      domObserver = null;
    }
    if (checkRaf) {
      cancelAnimationFrame(checkRaf);
      checkRaf = 0;
    }
  }

  function scheduleVisibilityCheck() {
    if (checkRaf || !isChooserOpen()) return;
    checkRaf = requestAnimationFrame(() => {
      checkRaf = 0;
      if (!isChooserOpen()) return;
      if (!positionChooser(activeButton)) closeChooser();
    });
  }

  function startObserving() {
    stopObserving();
    if (!document.body || typeof MutationObserver !== "function") return;
    domObserver = new MutationObserver(scheduleVisibilityCheck);
    domObserver.observe(document.body, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["style", "class", "hidden", "aria-hidden"],
    });
  }

  function closeChooser(restoreFocus) {
    stopObserving();
    downOnBackdrop = false;
    const prevButton = activeButton;
    if (backdrop) backdrop.style.display = "none";
    if (host) host.style.display = "none";
    activeButton = null;
    if (restoreFocus && prevButton && prevButton.isConnected && typeof prevButton.focus === "function") {
      prevButton.focus({ preventScroll: true });
    }
  }

  function positionChooser(buttonEl) {
    if (!menu || !isButtonVisibleInFrame(buttonEl)) return false;
    const rect = buttonEl.getBoundingClientRect();
    const mw = menu.offsetWidth || 236;
    const mh = menu.offsetHeight || 126;
    const margin = 12;

    let left = rect.left;
    if (left + mw > window.innerWidth - margin) left = window.innerWidth - mw - margin;
    if (left < margin) left = margin;

    let top;
    if (rect.top - mh - 8 >= margin) {
      top = rect.top - mh - 8;
    } else if (rect.bottom + 8 + mh <= window.innerHeight - margin) {
      top = rect.bottom + 8;
    } else {
      top = Math.max(margin, Math.min(window.innerHeight - mh - margin, rect.top - mh - 8));
    }

    menu.style.left = Math.round(left) + "px";
    menu.style.top = Math.round(top) + "px";
    return true;
  }

  function openChooser(buttonEl) {
    if (!isButtonVisibleInFrame(buttonEl)) {
      closeChooser();
      return;
    }
    ensureChooser();
    activeButton = buttonEl;
    menu.classList.toggle("dark", isDarkTheme());
    host.style.display = "";
    backdrop.style.display = "block";
    menu.style.visibility = "hidden";

    if (!positionChooser(buttonEl)) {
      closeChooser();
      return;
    }
    menu.style.visibility = "visible";
    menu.focus({ preventScroll: true });
    startObserving();
  }

  function findCreateStickerButton(target) {
    const node = target && target.nodeType === 1 ? target : target && target.parentElement;
    if (!node || typeof node.closest !== "function") return null;
    const btn = node.closest("button") || node.closest('[role="button"]');
    if (!btn || btn.disabled || btn.getAttribute("aria-disabled") === "true") return null;
    const title = btn.querySelector("svg > title");
    if (!title || !title.textContent || title.textContent.trim() !== "ic-add") return null;
    const text = (btn.textContent || "").replace(/ic-add/g, "").trim();
    return /^(Buat|Create|Crear)$/i.test(text) ? btn : null;
  }

  function handleOutsideEvent(ev, shouldClose) {
    if (!isChooserOpen()) return;
    if (isEventInsideHost(ev)) return;
    ev.preventDefault();
    ev.stopPropagation();
    ev.stopImmediatePropagation();
    if (shouldClose) closeChooser();
  }

  window.addEventListener("pointerdown", (ev) => handleOutsideEvent(ev, false), true);
  window.addEventListener("mousedown", (ev) => handleOutsideEvent(ev, false), true);
  window.addEventListener("pointerup", (ev) => handleOutsideEvent(ev, false), true);
  window.addEventListener("mouseup", (ev) => handleOutsideEvent(ev, false), true);
  window.addEventListener("contextmenu", (ev) => handleOutsideEvent(ev, true), true);

  window.addEventListener("click", (ev) => {
    if (bypassIntercept) return;
    if (isEventInsideHost(ev)) return;
    if (isChooserOpen()) {
      ev.preventDefault();
      ev.stopPropagation();
      ev.stopImmediatePropagation();
      closeChooser();
      return;
    }

    const btn = findCreateStickerButton(ev.target);
    if (btn) {
      ev.preventDefault();
      ev.stopPropagation();
      ev.stopImmediatePropagation();
      openChooser(btn);
    }
  }, true);

  window.addEventListener("focusin", (ev) => {
    if (!isChooserOpen()) return;
    if (isEventInsideHost(ev)) return;
    if (menu && typeof menu.focus === "function") {
      menu.focus({ preventScroll: true });
    }
  }, true);

  window.addEventListener("scroll", (ev) => {
    if (isChooserOpen() && !isEventInsideHost(ev)) closeChooser();
  }, true);

  window.addEventListener("resize", () => {
    if (isChooserOpen()) closeChooser();
  });

  window.addEventListener("blur", () => {
    if (isChooserOpen()) closeChooser();
  });

  window.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && isChooserOpen()) {
      ev.preventDefault();
      ev.stopPropagation();
      ev.stopImmediatePropagation();
      closeChooser(true);
    }
  }, true);
})();
