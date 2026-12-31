// --- passive_events.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || globalThis.__workspaceSafeMode) return;

  const native = EventTarget.prototype.addEventListener;
  // Idempotent: this preload may be loaded by more than one document/iframe.
  if (native.__workspaceNonPassiveReact) return;

  // React delegates these three to its root container with `passive: true`, so
  // a component's onWheel/onTouchStart/onTouchMove cannot cancel the default
  // (Chrome warns "Unable to preventDefault inside passive event listener").
  const install = function (type, listener, options) {
    if (
      (type === 'wheel' || type === 'touchstart' || type === 'touchmove') &&
      options?.passive === true &&
      // React marks both application and portal containers before registration.
      Object.keys(this).some(key => key.startsWith('_reactListening') || key.startsWith('__reactContainer$'))
    ) {
      // Preserve inherited capture/once/signal options as well as listener identity.
      options = Object.create(options, { passive: { value: false } });
    }
    return native.call(this, type, listener, options);
  };

  Object.defineProperty(install, '__workspaceNonPassiveReact', { value: true });

  EventTarget.prototype.addEventListener = install;
})();

// --- preload_guard.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspacePreloadGuardInstalled) return;
  window.__workspacePreloadGuardInstalled = true;

  const isWhatsAppStaticAsset = (rawHref) => {
    if (!rawHref) return false;
    try {
      const url = new URL(String(rawHref), location.href);
      return /(^|\.)whatsapp\.net$/i.test(url.hostname) && url.pathname.includes('/rsrc.php');
    } catch {
      return false;
    }
  };

  // Convert redundant WhatsApp static rsrc.php link preloads into prefetch before
  // insertion so Chromium does not spam unused-preload console warnings.
  const normalizePreloadLink = (node) => {
    if (!node || node.nodeType !== 1 || node.tagName !== 'LINK') return;
    const rel = typeof node.getAttribute === 'function'
      ? node.getAttribute('rel')
      : node.rel;
    if (!rel || !/\bpreload\b/i.test(rel)) return;
    const href = typeof node.getAttribute === 'function'
      ? (node.getAttribute('href') || node.href)
      : node.href;
    if (!isWhatsAppStaticAsset(href)) return;
    const nextRel = rel.replace(/\bpreload\b/gi, 'prefetch').trim();
    if (typeof node.setAttribute === 'function') {
      nativeSetAttribute.call(node, 'rel', nextRel || 'prefetch');
    } else {
      node.rel = nextRel || 'prefetch';
    }
  };

  const nativeSetAttribute = Element.prototype.setAttribute;
  Element.prototype.setAttribute = function (name, value) {
    if (
      this.tagName === 'LINK' &&
      typeof name === 'string' &&
      name.toLowerCase() === 'rel' &&
      typeof value === 'string' &&
      /\bpreload\b/i.test(value)
    ) {
      const href = this.getAttribute?.('href') || this.href;
      if (isWhatsAppStaticAsset(href)) {
        value = value.replace(/\bpreload\b/gi, 'prefetch').trim() || 'prefetch';
      }
    } else if (
      this.tagName === 'LINK' &&
      typeof name === 'string' &&
      name.toLowerCase() === 'href' &&
      isWhatsAppStaticAsset(value)
    ) {
      const rel = this.getAttribute?.('rel') || this.rel;
      if (rel && /\bpreload\b/i.test(rel)) {
        nativeSetAttribute.call(this, 'rel', rel.replace(/\bpreload\b/gi, 'prefetch').trim() || 'prefetch');
      }
    }
    return nativeSetAttribute.call(this, name, value);
  };

  if (typeof HTMLLinkElement !== 'undefined' && HTMLLinkElement.prototype) {
    const relDesc = Object.getOwnPropertyDescriptor(HTMLLinkElement.prototype, 'rel');
    if (relDesc?.set && relDesc.configurable) {
      Object.defineProperty(HTMLLinkElement.prototype, 'rel', {
        configurable: true,
        enumerable: relDesc.enumerable,
        get: relDesc.get,
        set(value) {
          if (typeof value === 'string' && /\bpreload\b/i.test(value) && isWhatsAppStaticAsset(this.href)) {
            value = value.replace(/\bpreload\b/gi, 'prefetch').trim() || 'prefetch';
          }
          return relDesc.set.call(this, value);
        },
      });
    }
    const hrefDesc = Object.getOwnPropertyDescriptor(HTMLLinkElement.prototype, 'href');
    if (hrefDesc?.set && hrefDesc.configurable) {
      Object.defineProperty(HTMLLinkElement.prototype, 'href', {
        configurable: true,
        enumerable: hrefDesc.enumerable,
        get: hrefDesc.get,
        set(value) {
          const res = hrefDesc.set.call(this, value);
          if (isWhatsAppStaticAsset(value)) normalizePreloadLink(this);
          return res;
        },
      });
    }
  }

  for (const method of ['appendChild', 'insertBefore', 'replaceChild']) {
    const nativeMethod = Node.prototype[method];
    if (typeof nativeMethod !== 'function') continue;
    Node.prototype[method] = function (node, ...rest) {
      normalizePreloadLink(node);
      return nativeMethod.call(this, node, ...rest);
    };
  }

  if (typeof Element !== 'undefined' && Element.prototype) {
    for (const method of ['append', 'prepend']) {
      const nativeMethod = Element.prototype[method];
      if (typeof nativeMethod !== 'function') continue;
      Element.prototype[method] = function (...nodes) {
        for (const node of nodes) normalizePreloadLink(node);
        return nativeMethod.apply(this, nodes);
      };
    }
  }

  if (typeof MutationObserver === 'function' && document) {
    const observer = new MutationObserver((mutations) => {
      for (const mutation of mutations) {
        for (const node of mutation.addedNodes || []) {
          normalizePreloadLink(node);
          if (node?.querySelectorAll) {
            for (const link of node.querySelectorAll('link[rel~="preload"]')) {
              normalizePreloadLink(link);
            }
          }
        }
      }
    });
    const root = document.documentElement || document;
    if (root) {
      observer.observe(root, { childList: true, subtree: true });
    }
  }
})();

// --- not_found.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  document.addEventListener('DOMContentLoaded', () => {
    // Only the document's response counts, never a missing avatar or script.
    if (performance.getEntriesByType('navigation')[0]?.responseStatus !== 404) return;

    const main = document.createElement('main');
    const add = (tag, text) => {
      const node = document.createElement(tag);
      node.textContent = text;
      main.append(node);
      return node;
    };
    add('strong', '404');
    add('h1', 'Halaman tidak ditemukan');
    add('p', 'Periksa koneksi internet Anda, lalu muat ulang halaman.');
    add('button', 'Refresh').onclick = () => location.reload();

    const style = document.createElement('style');
    style.textContent = `
      :root { --bg: light-dark(#fafafa, #121316); --ink: light-dark(#18181b, #f4f4f5);
        --muted: light-dark(#52525b, #a1a1aa); --font: "Segoe UI", system-ui, sans-serif; }
      html, body { overflow-x: clip; }
      body { margin: 0; background: var(--bg); color: var(--ink); font: 14px var(--font); }
      main { display: block; max-width: 480px; margin: auto; text-align: center; padding: 24px;
        box-sizing: border-box; min-height: 100vh; align-content: center; }
      strong { font-size: clamp(60px, 12vh, 96px); letter-spacing: -.06em; color: var(--muted); }
      h1 { margin: 0; font-size: 21px; overflow-wrap: break-word; }
      p { color: var(--muted); margin: 8px 0 20px; }
      button { cursor: pointer; border: 0; padding: 7px 18px; border-radius: 5px;
        font: 600 13px var(--font); color: var(--bg); background: var(--ink); }
      button:hover { opacity: .8; }
      :focus-visible { outline: 2px solid var(--ink); outline-offset: 3px; }`;
    document.head.replaceChildren(style);
    document.title = '404 — Halaman tidak ditemukan';
    document.documentElement.lang = 'id';
    document.body.replaceChildren(main);
    const apply = ({ theme }) => {
      document.documentElement.style.colorScheme = theme === 'system' ? 'light dark' : theme;
    };
    window.__workspaceApplyAppearance = apply;
    apply(window.__workspaceAppearance);
  }, { once: true });
})();

// --- appearance.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com') return;
  const config = window.__workspaceAppearance || { theme: 'system' };

  const systemTheme = window.matchMedia('(prefers-color-scheme: dark)');
  let themeContext;
  let themeObserver;
  let themeTimer;
  let searchTimer;
  const checkedFibers = new WeakSet();

  const findFiber = (element) => {
    for (const key of Object.keys(element)) {
      if (
        key.startsWith('__reactFiber$') ||
        key.startsWith('__reactInternalInstance$') ||
        key.startsWith('__reactContainer$')
      ) {
        return element[key];
      }
    }
    return null;
  };

  const findThemeContextIn = (element) => {
    for (let fiber = findFiber(element); fiber && !checkedFibers.has(fiber); fiber = fiber.return) {
      checkedFibers.add(fiber);
      const value = (fiber.memoizedProps || fiber.pendingProps)?.value;
      if (typeof value?.setTheme === 'function' && typeof value?.setSystemThemeMode === 'function') {
        return value;
      }
    }
  };

  // ThemeContext updates React, loads theme assets and persists WA preferences.
  // Writing storage alone leaves the already-rendered UI on its old theme.
  const findThemeContext = (roots) => {
    if (!roots) {
      for (const element of document.querySelectorAll('*')) {
        const found = findThemeContextIn(element);
        if (found) return found;
      }
      return;
    }
    for (const root of roots) {
      if (!root || (root.nodeType !== 1 && root.nodeType !== 11)) continue;
      if (root.nodeType === 1) {
        const found = findThemeContextIn(root);
        if (found) return found;
      }
      if (!root.querySelectorAll) continue;
      for (const element of root.querySelectorAll('*')) {
        const found = findThemeContextIn(element);
        if (found) return found;
      }
    }
  };

  const stopThemeSearch = () => {
    themeObserver?.disconnect();
    themeObserver = null;
    clearTimeout(themeTimer);
    clearTimeout(searchTimer);
    searchTimer = null;
  };

  const syncTheme = () => {
    const wanted = config.theme === 'system' ? (systemTheme.matches ? 'dark' : 'light') : config.theme;
    if (!themeContext && !themeObserver) themeContext = findThemeContext();
    if (!themeContext || typeof window.require !== 'function') return false;
    let prefs;
    let reactDOM;
    try {
      prefs = window.require('WAWebUserPrefsGeneral');
      reactDOM = window.require('ReactDOM');
    } catch (_) {
      return false; // The module may not be registered until WhatsApp finishes booting.
    }
    if (typeof prefs?.getTheme !== 'function' || typeof prefs?.getSystemThemeMode !== 'function' ||
        typeof reactDOM?.flushSync !== 'function') {
      throw new Error('WhatsApp theme API is unavailable');
    }
    // Commit each selection before another can hit WA's state-based early return.
    reactDOM.flushSync(() => {
      // Resolve system mode ourselves, as ZapZap does, so OS changes update React too.
      if (prefs.getSystemThemeMode() || themeContext.systemThemeMode) themeContext.setSystemThemeMode(false);
      if (prefs.getTheme() !== wanted || themeContext.theme !== wanted) themeContext.setTheme(wanted);
    });
    stopThemeSearch();
    return true;
  };

  const applyTheme = () => {
    try {
      if (syncTheme() || themeObserver || !document.documentElement) return;
      themeObserver = new MutationObserver((mutations) => {
        if (searchTimer) return;
        for (const mutation of mutations) {
          themeContext ||= findThemeContext(mutation.addedNodes);
          if (themeContext) break;
        }
        if (!themeContext) return;
        // Timers also run in background profiles, unlike animation frames.
        searchTimer = setTimeout(() => {
          searchTimer = null;
          applyTheme();
        }, 100);
      });
      themeObserver.observe(document.documentElement, { childList: true, subtree: true });
      // Call popups may never mount ThemeContext; stop scanning without an error.
      themeTimer = setTimeout(stopThemeSearch, 60000);
    } catch (error) {
      stopThemeSearch();
      console.error('[Workspace theme]', error);
    }
  };

  // Seed the bootloader before React is ready; later changes use ThemeContext.
  const initialTheme = config.theme === 'system' ? (systemTheme.matches ? 'dark' : 'light') : config.theme;
  localStorage.setItem('theme', JSON.stringify(initialTheme));
  localStorage.setItem('system-theme-mode', 'false');
  systemTheme.addEventListener('change', () => {
    if (config.theme === 'system') applyTheme();
  });

  const apply = (next) => {
    Object.assign(config, next || {});
    applyTheme();
  };
  window.__workspaceApplyAppearance = apply;

  const start = () => applyTheme();
  if (document.documentElement) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();

// --- notification.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  const notifications = new Map();
  let sequence = 0;
  // Keep PNG bytes <= 24 KiB: small enough for a photo notification, well
  // inside the profile IPC line limit (MaxLineBytes) even with escaped text.
  const notificationImage = (source) => new Promise((resolve) => {
    if (!source || source.length > 512 * 1024) return resolve('');
    let url;
    try { url = new URL(source, location.href); } catch { return resolve(''); }
    if (url.username || url.password ||
        !['blob:', 'data:', 'https:'].includes(url.protocol) ||
        (url.protocol === 'blob:' && url.origin !== location.origin) ||
        (url.protocol === 'data:' && !/^data:image\/(?:png|jpeg|webp);base64,/i.test(url.href))) return resolve('');
    const image = new Image();
    const finish = (data = '') => {
      clearTimeout(timer);
      image.onload = image.onerror = null;
      image.src = '';
      resolve(data);
    };
    const timer = setTimeout(() => finish(), 1500);
    image.crossOrigin = 'anonymous';
    image.referrerPolicy = 'no-referrer';
    image.onerror = () => finish();
    image.onload = () => {
      try {
        if (!image.naturalWidth || !image.naturalHeight) return finish();
        const canvas = document.createElement('canvas');
        const ctx = canvas.getContext('2d');
        for (const size of [128, 64]) {
          canvas.width = canvas.height = size;
          // Fill the square icon edge-to-edge so non-square group/contact photos do not shrink.
          const scale = Math.max(size / image.naturalWidth, size / image.naturalHeight);
          const width = image.naturalWidth * scale;
          const height = image.naturalHeight * scale;
          ctx.clearRect(0, 0, size, size);
          ctx.drawImage(image, (size - width) / 2, (size - height) / 2, width, height);
          const png = canvas.toDataURL('image/png').split(',')[1];
          if (png && png.length <= 32 * 1024) return finish(png);
          ctx.globalCompositeOperation = 'destination-over';
          ctx.fillStyle = '#111b21';
          ctx.fillRect(0, 0, size, size);
          ctx.globalCompositeOperation = 'source-over';
          const jpeg = canvas.toDataURL('image/jpeg', 0.9).split(',')[1];
          if (jpeg && jpeg.length <= 32 * 1024) return finish(jpeg);
        }
      } catch {
        // CSP/CORS, a revoked blob or a failed decode must not hide the text.
      }
      finish();
    };
    image.src = url.href;
  });
  class DesktopNotification extends EventTarget {
    static get permission() { return 'granted'; }
    static get maxActions() { return 0; }
    static requestPermission(callback) {
      callback?.('granted');
      return Promise.resolve('granted');
    }
    constructor(title, options = {}) {
      super();
      this.title = String(title);
      this.body = String(options.body ?? '');
      this.tag = String(options.tag ?? '');
      this.icon = String(options.icon ?? '');
      this.data = options.data ?? null;
      this.silent = Boolean(options.silent);
      this.onclick = null;
      this.onclose = null;
      this.onerror = null;
      this.onshow = null;
      this.token = `${Date.now()}-${++sequence}`;
      notifications.set(this.token, this);
      this.ready = notificationImage(this.icon)
        .then((image) => {
          if (notifications.has(this.token)) {
            // WhatsApp plays the message sound. A Windows chime would bypass its queue.
            return window.mygo.call('ProfileBridge.Notify', this.title, this.body, this.token, true, image);
          }
        })
        .then(() => { if (notifications.has(this.token)) this.emit('show'); });
      this.ready.catch((error) => {
        notifications.delete(this.token);
        console.error('Notifikasi Windows gagal', error);
        this.emit('error');
      });
    }
    emit(type) {
      const event = new Event(type);
      this.dispatchEvent(event);
      this[`on${type}`]?.call(this, event);
    }
    close() {
      notifications.delete(this.token);
      window.mygo.call('ProfileBridge.Dismiss', this.token).catch(console.error);
      this.emit('close');
    }
  }
  Object.defineProperty(window, 'Notification', { configurable: true, writable: true, value: DesktopNotification });
  // WhatsApp versions that request notifications through a service-worker registration
  // still use the same native desktop channel while this app is running.
  if (typeof ServiceWorkerRegistration !== 'undefined') {
    ServiceWorkerRegistration.prototype.showNotification = function(title, options) {
      return new DesktopNotification(title, options).ready;
    };
  }
  window.__workspaceNotificationClick = (token) => {
    const notification = notifications.get(token);
    if (notification) { notification.emit('click'); notification.close(); }
  };
})();

// --- sound.js ---
(() => {
  if (!/(^|\.)whatsapp\.(net|com)$/.test(location.hostname) || window !== window.top) return;
  if (HTMLMediaElement.prototype.play?.__workspaceSoundHooked) return;

  const MESSAGE_SOUND_FILES = new Set(['BS_BUUXbKq5.mp3']);
  const HOSTNAME = /(^|\.)whatsapp\.(net|com)$/;
  const SAMPLE_RATE = 22050;

  const PRESET_NOTES = {
    'message:chime': [
      { start: 0, dur: 0.14, freq: 659.25, gain: 0.28 },
      { start: 0.11, dur: 0.26, freq: 987.77, gain: 0.26 },
    ],
    'message:crystal': [
      { start: 0, dur: 0.12, freq: 880, gain: 0.24 },
      { start: 0.08, dur: 0.14, freq: 1174.66, gain: 0.24 },
      { start: 0.17, dur: 0.28, freq: 1567.98, gain: 0.22 },
    ],
    'message:pop': [
      { start: 0, dur: 0.09, freq: 523.25, freqEnd: 880, gain: 0.30 },
    ],
    'message:bell': [
      { start: 0, dur: 0.42, freq: 1046.5, harmonic: 2, gain: 0.26 },
    ],
    'call:classic': [
      { start: 0.0, dur: 0.14, freq: 783.99, gain: 0.28 },
      { start: 0.16, dur: 0.14, freq: 987.77, gain: 0.28 },
      { start: 0.32, dur: 0.14, freq: 783.99, gain: 0.28 },
      { start: 0.48, dur: 0.28, freq: 987.77, gain: 0.28 },
      { start: 1.0, dur: 0.05, freq: 0, gain: 0 },
    ],
    'call:marimba': [
      { start: 0.0, dur: 0.16, freq: 523.25, gain: 0.30 },
      { start: 0.14, dur: 0.16, freq: 659.25, gain: 0.28 },
      { start: 0.28, dur: 0.16, freq: 783.99, gain: 0.28 },
      { start: 0.44, dur: 0.30, freq: 1046.5, gain: 0.26 },
      { start: 1.15, dur: 0.05, freq: 0, gain: 0 },
    ],
    'call:pulse': [
      { start: 0.0, dur: 0.18, freq: 698.46, gain: 0.28 },
      { start: 0.26, dur: 0.18, freq: 698.46, gain: 0.28 },
      { start: 0.52, dur: 0.22, freq: 880.0, gain: 0.28 },
      { start: 1.15, dur: 0.05, freq: 0, gain: 0 },
    ],
    'call:gentle': [
      { start: 0.0, dur: 0.28, freq: 440, gain: 0.22 },
      { start: 0.24, dur: 0.30, freq: 554.37, gain: 0.22 },
      { start: 0.50, dur: 0.42, freq: 659.25, gain: 0.20 },
      { start: 1.35, dur: 0.05, freq: 0, gain: 0 },
    ],
  };

  const presetUrlCache = new Map();
  const customUrlCache = new Map();
  const pendingCustomLoads = new Map();
  const channelAudios = { message: null, call: null };
  const activeCustom = new WeakMap();
  let messages = { idle: Promise.resolve() };

  const defaultConfig = () => ({
    message: { mode: 'default', preset: 'chime', dataUrl: '', customKey: '', volume: 100 },
    call: { mode: 'default', preset: 'classic', dataUrl: '', customKey: '', volume: 100 },
  });

  const config = defaultConfig();

  function encodeWavUrl(notes) {
    let totalSec = 0.2;
    for (const n of notes) totalSec = Math.max(totalSec, n.start + n.dur);
    const totalSamples = Math.max(1, Math.ceil(totalSec * SAMPLE_RATE));
    const buffer = new ArrayBuffer(44 + totalSamples * 2);
    const view = new DataView(buffer);
    const writeStr = (offset, text) => {
      for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
    };
    writeStr(0, 'RIFF');
    view.setUint32(4, 36 + totalSamples * 2, true);
    writeStr(8, 'WAVE');
    writeStr(12, 'fmt ');
    view.setUint32(16, 16, true);
    view.setUint16(20, 1, true);
    view.setUint16(22, 1, true);
    view.setUint32(24, SAMPLE_RATE, true);
    view.setUint32(28, SAMPLE_RATE * 2, true);
    view.setUint16(32, 2, true);
    view.setUint16(34, 16, true);
    writeStr(36, 'data');
    view.setUint32(40, totalSamples * 2, true);

    for (let i = 0; i < totalSamples; i++) {
      const t = i / SAMPLE_RATE;
      let sample = 0;
      for (const note of notes) {
        if (!note.freq || t < note.start || t > note.start + note.dur) continue;
        const local = t - note.start;
        const progress = local / note.dur;
        const env = Math.min(1, local / 0.012) * Math.exp(-3.4 * progress);
        const freq = note.freqEnd
          ? note.freq + (note.freqEnd - note.freq) * progress
          : note.freq;
        sample += Math.sin(2 * Math.PI * freq * local) * note.gain * env;
        if (note.harmonic) {
          sample += Math.sin(2 * Math.PI * freq * note.harmonic * local) * (note.gain * 0.35) * env;
        }
      }
      const clamped = Math.max(-1, Math.min(1, sample));
      view.setInt16(44 + i * 2, Math.round(clamped * 32767), true);
    }
    return URL.createObjectURL(new Blob([buffer], { type: 'audio/wav' }));
  }

  function dataUrlToBlobUrl(dataUrl, cacheKey = dataUrl) {
    if (customUrlCache.has(cacheKey)) return customUrlCache.get(cacheKey);
    const match = /^data:([^;,]*)(?:;[^,]*)?;base64,(.*)$/s.exec(dataUrl);
    if (!match) throw new Error('Not a base64 data URL');
    const binary = atob(match[2]);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    const blobUrl = URL.createObjectURL(new Blob([bytes], { type: match[1] || 'audio/mpeg' }));
    customUrlCache.set(cacheKey, blobUrl);
    return blobUrl;
  }

  function channelCacheKey(ch) {
    return ch?.customKey || ch?.dataUrl || '';
  }

  function fetchCustomAudio(kind, ch) {
    const key = channelCacheKey(ch);
    if (!ch || ch.mode !== 'custom' || !key) return Promise.resolve(null);
    if (customUrlCache.has(key)) return Promise.resolve(ensureChannelAudio(kind));
    if (ch.dataUrl) {
      try {
        return Promise.resolve(ensureChannelAudio(kind));
      } catch (err) {
        return Promise.reject(err);
      }
    }
    const existing = pendingCustomLoads.get(kind);
    if (existing && existing.key === key) return existing.promise;
    if (typeof window.mygo?.call !== 'function') return Promise.resolve(null);
    const promise = window.mygo
      .call('ProfileBridge.NotificationSoundData', kind)
      .then((dataUrl) => {
        if (!dataUrl) return null;
        dataUrlToBlobUrl(dataUrl, key);
        if (config[kind]?.mode === 'custom' && channelCacheKey(config[kind]) === key) {
          return ensureChannelAudio(kind);
        }
        return null;
      })
      .finally(() => {
        const cur = pendingCustomLoads.get(kind);
        if (cur && cur.key === key) pendingCustomLoads.delete(kind);
      });
    pendingCustomLoads.set(kind, { key, promise });
    return promise;
  }

  function resolveChannelUrl(kind, ch) {
    if (!ch || ch.mode === 'default' || ch.mode === 'mute') return '';
    if (ch.mode === 'custom') {
      const key = channelCacheKey(ch);
      if (!key) return '';
      if (customUrlCache.has(key)) return customUrlCache.get(key);
      if (ch.dataUrl) return dataUrlToBlobUrl(ch.dataUrl, key);
      return '';
    }
    if (ch.mode === 'preset') {
      const key = `${kind}:${ch.preset || (kind === 'call' ? 'classic' : 'chime')}`;
      if (presetUrlCache.has(key)) return presetUrlCache.get(key);
      const notes = PRESET_NOTES[key] || PRESET_NOTES[kind === 'call' ? 'call:classic' : 'message:chime'];
      const url = encodeWavUrl(notes);
      presetUrlCache.set(key, url);
      return url;
    }
    return '';
  }

  function isOutgoingCall(element, parsed) {
    const path = parsed.pathname.toLowerCase();
    if (/ringback|outgoing|dial/.test(path)) return true;
    if (typeof document === 'undefined' || !document.querySelector) return false;
    if (document.querySelector('[data-testid*="incoming"], button[aria-label*="Terima"], button[aria-label*="Tolak"], button[aria-label*="Accept"], button[aria-label*="Decline"]')) {
      return false;
    }
    if (document.querySelector('[data-testid="outgoing-call"], [data-testid*="ringing"]')) {
      return true;
    }
    return false;
  }

  function classify(element) {
    const raw = element.currentSrc || element.src;
    if (!raw) return null;
    let parsed;
    try {
      parsed = new URL(raw, location.href);
    } catch {
      return null;
    }
    if (!HOSTNAME.test(parsed.hostname)) return null;
    const file = parsed.pathname.split('/').pop() || '';
    if (!element.loop) {
      if (MESSAGE_SOUND_FILES.has(file) || /^(?:notification|incoming[_-]?message)/i.test(file)) {
        return { kind: 'message', url: raw };
      }
      return { kind: null, url: raw };
    }
    if (isOutgoingCall(element, parsed)) {
      return { kind: null, url: raw };
    }
    return { kind: 'call', url: raw };
  }

  function clampVolume(vol) {
    const n = Number(vol);
    if (!Number.isFinite(n) || n <= 0) return 1;
    return Math.min(1, Math.max(0.05, n / 100));
  }

  function stopChannelAudio(kind) {
    const audio = channelAudios[kind];
    if (!audio) return;
    try {
      originalPause.call(audio);
      audio.currentTime = 0;
    } catch {}
  }

  function resetMessages() {
    const previous = messages;
    messages = { idle: Promise.resolve() };
    if (previous.audio) originalPause.call(previous.audio);
    previous.finish?.();
  }

  function stopAllCustomSounds() {
    resetMessages();
    stopChannelAudio('call');
  }

  function ensureChannelAudio(kind) {
    const ch = config[kind];
    if (!ch || ch.mode === 'default' || ch.mode === 'mute') {
      stopChannelAudio(kind);
      channelAudios[kind] = null;
      return null;
    }
    const url = resolveChannelUrl(kind, ch);
    if (!url) {
      channelAudios[kind] = null;
      return null;
    }
    let audio = channelAudios[kind];
    if (!audio) {
      audio = new Audio(url);
      channelAudios[kind] = audio;
    } else if (audio.src !== url) {
      stopChannelAudio(kind);
      audio.src = url;
    }
    audio.loop = kind === 'call';
    audio.volume = clampVolume(ch.volume);
    return audio;
  }

  function applyConfig(next) {
    if (!next || typeof next !== 'object') return;
    for (const kind of ['message', 'call']) {
      if (!next[kind] || typeof next[kind] !== 'object') continue;
      const incoming = next[kind];
      const previous = config[kind];
      const prevKey = channelCacheKey(previous);
      config[kind] = {
        mode: incoming.mode || 'default',
        preset: incoming.preset || (kind === 'call' ? 'classic' : 'chime'),
        dataUrl: incoming.dataUrl || '',
        customKey: incoming.customKey || '',
        volume: incoming.volume ?? 100,
      };
      const nextKey = channelCacheKey(config[kind]);
      if (kind === 'message' && (previous.mode !== config.message.mode ||
          previous.preset !== config.message.preset || prevKey !== nextKey)) {
        resetMessages();
        channelAudios.message = null;
      }
      if (prevKey && prevKey !== nextKey && customUrlCache.has(prevKey)) {
        const stillUsed = channelCacheKey(config.message) === prevKey || channelCacheKey(config.call) === prevKey;
        if (!stillUsed) {
          URL.revokeObjectURL?.(customUrlCache.get(prevKey));
          customUrlCache.delete(prevKey);
        }
      }
      if (config[kind].mode === 'default' || config[kind].mode === 'mute') {
        stopChannelAudio(kind);
        channelAudios[kind] = null;
      } else if (config[kind].mode === 'custom' && !config[kind].dataUrl && config[kind].customKey && !customUrlCache.has(config[kind].customKey)) {
        stopChannelAudio(kind);
        channelAudios[kind] = null;
        void fetchCustomAudio(kind, config[kind]).catch((err) => {
          console.error('[Workspace Sound] invalid custom sound:', err);
          channelAudios[kind] = null;
        });
      } else {
        try {
          ensureChannelAudio(kind);
        } catch (err) {
          console.error('[Workspace Sound] invalid custom sound:', err);
          channelAudios[kind] = null;
        }
      }
    }
  }

  const originalPlay = HTMLMediaElement.prototype.play;
  const originalPause = HTMLMediaElement.prototype.pause;

  async function playSound(element, kind, queue) {
    const ch = config[kind];
    if (ch.mode !== 'default') {
      try {
        const custom = ensureChannelAudio(kind) || await fetchCustomAudio(kind, ch);
        if (queue && queue !== messages) return;
        if (custom) {
          custom.currentTime = 0;
          if (queue) queue.audio = custom;
          else activeCustom.set(element, custom);
          await originalPlay.call(custom);
          return;
        }
      } catch {
        // A failed replacement falls back to the original within the same slot.
        if (!queue) activeCustom.delete(element);
      }
    }
    if (queue && queue !== messages) return;
    if (queue) queue.audio = element;
    element.volume = clampVolume(config[kind].volume);
    await originalPlay.call(element);
  }

  const playbackEndEvents = ['ended', 'pause', 'error', 'abort'];

  function enqueueMessage(element) {
    const queue = messages;
    // play() resolves at startup, but the next message must wait for completion.
    const started = queue.idle.then(() => {
      if (queue === messages) return playSound(element, 'message', queue);
    });
    queue.idle = started.then(() => {
      if (queue !== messages) return;
      const audio = queue.audio;
      return new Promise((resolve) => {
        const finish = () => {
          for (const event of playbackEndEvents) audio.removeEventListener(event, finish);
          queue.audio = queue.finish = null;
          resolve();
        };
        queue.finish = finish;
        for (const event of playbackEndEvents) audio.addEventListener(event, finish);
      });
    }, () => { queue.audio = null; });
    return started;
  }

  function playWrapper(...args) {
    try {
      const sound = classify(this);
      if (sound?.kind) {
        if (config[sound.kind].mode === 'mute') return Promise.resolve();
        if (sound.kind === 'message') return enqueueMessage(this);
        return playSound(this, sound.kind);
      }
      if (sound?.url) console.debug('[Workspace Sound] unmatched WhatsApp audio:', sound.url);
    } catch {
      // Fall back to WhatsApp's original audio playback.
    }
    return originalPlay.apply(this, args);
  }

  function pauseWrapper(...args) {
    const custom = activeCustom.get(this);
    if (custom) {
      try {
        originalPause.call(custom);
        custom.currentTime = 0;
      } catch {}
      activeCustom.delete(this);
    }
    return originalPause.apply(this, args);
  }

  Object.defineProperty(playWrapper, '__workspaceSoundHooked', { value: true });
  HTMLMediaElement.prototype.play = playWrapper;
  HTMLMediaElement.prototype.pause = pauseWrapper;

  window.__workspaceApplyNotificationSounds = applyConfig;
  window.__workspaceStopNotificationSounds = stopAllCustomSounds;

  if (window.__workspaceNotificationSounds) {
    applyConfig(window.__workspaceNotificationSounds);
  }
})();

// --- volumes.js ---
(() => {
  if (!/(^|\.)whatsapp\.(net|com)$/.test(location.hostname) || window !== window.top) return;
  if (HTMLMediaElement.prototype.play?.__workspaceVolumesHooked) return;

  // 0-100. 100 keeps WhatsApp's own behaviour, 0 mutes; anything between scales
  // the element's volume on every play of that source.
  const volumes = { sticker: 100 };
  let playerModule;

  // WhatsApp plays sound stickers with a plain `new Audio()` and never sets a
  // volume. Its player module exposes the key of the sticker currently playing,
  // which is how a sticker play is told apart from a voice note.
  function isStickerPlayback() {
    if (!playerModule) {
      try {
        if (typeof window.require === 'function') {
          playerModule = window.require('WAWebSoundStickerAudioPlayer');
        }
      } catch {
        // Module not loaded yet; retry on the next playback.
      }
    }
    return Boolean(playerModule && playerModule.getPlayingSoundStickerKey() != null);
  }

  // One entry per controllable audio source. Adding a volume is one key here,
  // one key in profile.VolumeKeys and one row in VolumeSettings.svelte.
  const targets = {
    sticker: { match: (src) => src.startsWith('blob:') && isStickerPlayback(), element: null },
  };

  function clampVolume(percent) {
    const n = Number(percent);
    if (!Number.isFinite(n)) return 1;
    return Math.min(1, Math.max(0, n / 100));
  }

  const originalPlay = HTMLMediaElement.prototype.play;

  function playWrapper(...args) {
    try {
      const src = this.currentSrc || this.src;
      if (typeof src === 'string') {
        for (const key of Object.keys(targets)) {
          const target = targets[key];
          if (!target.match(src)) continue;
          target.element = this;
          this.volume = clampVolume(volumes[key]);
        }
      }
    } catch {
      // Never break WhatsApp playback.
    }
    return originalPlay.apply(this, args);
  }

  Object.defineProperty(playWrapper, '__workspaceVolumesHooked', { value: true });
  HTMLMediaElement.prototype.play = playWrapper;

  function applyVolumes(next) {
    const incoming = next && typeof next === 'object' ? next.volumes : null;
    if (incoming && typeof incoming === 'object') {
      for (const key of Object.keys(targets)) {
        const n = Number(incoming[key]);
        if (Number.isFinite(n)) volumes[key] = Math.min(100, Math.max(0, n));
      }
    }
    for (const key of Object.keys(targets)) {
      const element = targets[key].element;
      if (element && !element.paused) element.volume = clampVolume(volumes[key]);
    }
  }

  // Reuse the sounds live-update channel: the workspace sends the whole sounds
  // payload, volumes included.
  const originalApplyConfig = window.__workspaceApplyNotificationSounds;
  window.__workspaceApplyNotificationSounds = function (next) {
    applyVolumes(next);
    return originalApplyConfig ? originalApplyConfig.apply(this, arguments) : undefined;
  };

  if (window.__workspaceNotificationSounds) applyVolumes(window.__workspaceNotificationSounds);
})();

// --- media.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  const media = navigator.mediaDevices;
  if (!media || typeof media.getUserMedia !== 'function') return;

  // localStorage is profile-scoped and shared with popups, including their
  // first document where WebView2 cannot deliver MyGo bridge replies.
  const key = '__workspace_media_devices_v1';
  const selection = () => JSON.parse(localStorage.getItem(key) || '{"audio":"","video":""}');
  window.__workspaceSetMediaDevices = (audio, video) => {
    localStorage.setItem(key, JSON.stringify({ audio, video }));
    return true;
  };

  // Chromium treats a bare deviceId as a preference and may open another
  // device, so the selected one is always exact.
  const constrain = (value, id) => {
    if (!id || value === undefined || value === null || value === false) return null;
    if (value === true) return { deviceId: { exact: id } };
    if (typeof value !== 'object') return null;
    return { ...value, deviceId: { exact: id } };
  };

  const original = media.getUserMedia.bind(media);
  media.getUserMedia = async (constraints) => {
    if (!constraints || typeof constraints !== 'object') return original(constraints);
    const chosen = selection();
    const request = { ...constraints };
    const audio = constrain(request.audio, chosen.audio);
    const video = constrain(request.video, chosen.video);
    if (!audio && !video) return original(constraints);
    if (audio) request.audio = audio;
    if (video) request.video = video;
    return original(request);
  };

  window.__workspaceMediaDevices = async () => {
    let list = Array.from(await media.enumerateDevices());
    // Request only kinds whose labels are hidden, then stop the probe.
    for (const kind of ['audio', 'video']) {
      const devices = list.filter((device) => device.kind === `${kind}input`);
      if (devices.length && devices.every((device) => !device.label)) {
        try {
          const stream = await original({ [kind]: true });
          stream.getTracks().forEach((track) => track.stop());
        } catch {}
      }
    }
    list = Array.from(await media.enumerateDevices());
    const audio = [];
    const video = [];
    for (const device of list) {
      if (!device.deviceId) continue;
      if (device.kind === 'audioinput') audio.push({ id: device.deviceId, label: device.label });
      else if (device.kind === 'videoinput') video.push({ id: device.deviceId, label: device.label });
    }
    const chosen = selection();
    return { audio, video, audioId: chosen.audio || '', videoId: chosen.video || '' };
  };
})();

// --- status_background.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;

  const statusVideo = video => video instanceof HTMLVideoElement &&
    video.closest('[data-animate-status-viewer], [data-testid="status-video"]');
  let pending = new Set();
  let expiry;

  const rememberPlaying = () => {
    clearTimeout(expiry);
    for (const video of document.querySelectorAll('video')) {
      if (statusVideo(video) && !video.paused && !video.ended) pending.add(video);
    }
    // ponytail: only the immediate background pause is resumed; not a later user pause.
    expiry = setTimeout(() => pending.clear(), 1500);
  };
  window.addEventListener('blur', rememberPlaying);
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) rememberPlaying();
  });
  window.addEventListener('focus', () => {
    clearTimeout(expiry);
    pending.clear();
  });
  document.addEventListener('pause', event => {
    const video = event.target;
    if (!pending.delete(video)) return;
    setTimeout(() => {
      if (!document.hasFocus() && video.isConnected && statusVideo(video) && video.paused && !video.ended) {
        video.play().catch(error => console.warn('Tidak dapat melanjutkan status di background:', error));
      }
    }, 0);
  }, true);
})();

// --- unread.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;

  // The chat list proves WhatsApp finished signing in and painting the app: on
  // the login page the title is plain "WhatsApp" too, and reporting that would
  // fake a zero. The title's "(N) WhatsApp" is WhatsApp's own aggregate of the
  // chats with unread messages, so nothing of a conversation is read here.
  const chatList = '#pane-side, [data-testid="chat-list"], [role="grid"][aria-label]';
  let last = -1;
  let headObserver;
  let listObserver;
  let headTarget;

  const count = () => {
    const match = /\(\s*([\d.,\s]+)\s*\)/.exec(document.title);
    if (!match) return 0;
    const digits = match[1].replace(/\D/g, '');
    return digits ? Math.min(Number(digits), 9999) : 0;
  };

  const report = () => {
    if (!document.querySelector(chatList)) return false;
    const unread = count();
    if (unread === last) return true;
    last = unread;
    window.mygo.call('ProfileBridge.SetUnread', unread).catch((error) => {
      console.error('Jumlah pesan belum dibaca gagal dikirim', error);
    });
    return true;
  };

  // While signed out there is no chat list to observe. Watch mutations only
  // until it appears, then rely on title changes; both fire in hidden windows.
  const watchChatList = () => {
    if (listObserver || document.querySelector(chatList) || !document.documentElement) return;
    listObserver = new MutationObserver(() => {
      if (!document.querySelector(chatList)) return;
      listObserver?.disconnect();
      listObserver = null;
      report();
    });
    listObserver.observe(document.body || document.documentElement, { childList: true, subtree: true });
  };

  const watchTitle = () => {
    const head = document.head;
    if (!head || head === headTarget) return;
    headObserver?.disconnect();
    headTarget = head;
    headObserver = new MutationObserver(() => {
      if (!report()) watchChatList();
    });
    headObserver.observe(head, { childList: true, subtree: true, characterData: true });
  };

  const check = () => {
    watchTitle();
    if (!report()) watchChatList();
  };

  check();
  document.addEventListener('DOMContentLoaded', check);
  window.addEventListener('load', check);
})();

// --- ctrl_arrow_nav.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__workspaceCtrlArrowNav) return;
  window.__workspaceCtrlArrowNav = true;

  // WhatsApp Web treats Ctrl+Left/Right in the composer as logical movement,
  // which jumps against the visual line direction in RTL text. Replay it as
  // visual word movement instead.
  document.addEventListener('keydown', (event) => {
    if (!event.ctrlKey || event.altKey || event.metaKey) return;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const selection = window.getSelection();
    if (!selection || selection.rangeCount === 0) return;
    const anchor = selection.anchorNode;
    const element = anchor && (anchor.nodeType === 1 ? anchor : anchor.parentElement);
    if (!element || typeof element.closest !== 'function' || !element.closest('[contenteditable="true"]')) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    selection.modify(event.shiftKey ? 'extend' : 'move', event.key === 'ArrowLeft' ? 'left' : 'right', 'word');
  }, true);
})();

// --- linked_device.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;

  // WhatsApp Web builds the linked-device name from WAWebBrowserInfo, whose
  // default export returns {os, name, version, ua}. The phone renders an
  // unknown browser name as just the os text, so a small wrapper makes the
  // phone list this client as "WhatsGUI for Windows". The icon comes from the
  // companion client type, which we report as WhatsApp's desktop client.
  const DEVICE_NAME = 'WhatsGUI for Windows';
  const BROWSER_NAME = 'WhatsGUI';
  let tries = 0;

  const hook = () => {
    let nameDone = window.__whatsguiLinkedNameHooked === true;
    let iconDone = window.__whatsguiLinkedIconHooked === true;
    try {
      if (typeof window.require === 'function') {
        const modules = window.require('__debug')?.modulesMap;
        if (modules) {
          if (!nameDone) {
            const record = modules.WAWebBrowserInfo;
            if (record && typeof record.defaultExport === 'function') {
              const original = record.defaultExport;
              const wrapped = function (...args) {
                const info = original.apply(this, args);
                try {
                  if (info) {
                    info.os = DEVICE_NAME;
                    info.name = BROWSER_NAME;
                  }
                } catch (error) { /* keep the stock label */ }
                return info;
              };
              record.defaultExport = wrapped;
              if (record.exports && typeof record.exports.default === 'function') record.exports.default = wrapped;
              window.__whatsguiLinkedNameHooked = true;
              nameDone = true;
            }
          }
          if (!iconDone && modules.WAWebCompanionRegClientUtils && modules.WAWebEnvironment) {
            const clients = window.require('WAWebCompanionRegClientUtils');
            const env = window.require('WAWebEnvironment');
            if (clients && env && typeof clients.getCompanionWebClientFromBrowser === 'function') {
              const saved = env.isWindows;
              let desktop;
              try {
                env.isWindows = true;
                desktop = clients.getCompanionWebClientFromBrowser();
              } finally {
                env.isWindows = saved;
              }
              clients.getCompanionWebClientFromBrowser = function () { return desktop; };
              window.__whatsguiLinkedIconHooked = true;
              iconDone = true;
            }
          }
        }
      }
    } catch (error) { /* module registry is still loading */ }
    if ((!nameDone || !iconDone) && ++tries < 120) setTimeout(hook, 250);
  };
  hook();
})();

// --- connection_watchdog.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__workspaceConnectionWatchdog) return;
  window.__workspaceConnectionWatchdog = true;

  const RETRY_DELAYS = [5000, 10000, 20000, 40000, 60000];
  const STUCK_TEXT = /^(connecting|menghubungkan|menyambungkan|tidak terhubung|offline|no internet)/i;
  let failures = 0;
  let timer = null;
  let toast = null;

  const connecting = () => {
    if (navigator.onLine === false) return true;
    for (const node of document.querySelectorAll('[role="status"], [role="alert"], [data-testid*="connection"]')) {
      const text = (node.textContent || '').trim();
      if (text && text.length < 80 && STUCK_TEXT.test(text)) return true;
    }
    return false;
  };

  const clearToast = () => {
    if (toast && toast.parentNode) toast.parentNode.removeChild(toast);
    toast = null;
  };

  const showToast = () => {
    if (toast) return;
    toast = document.createElement('div');
    toast.setAttribute('data-workspace-connection', '');
    toast.style.cssText = [
      'position:fixed', 'top:16px', 'left:50%', 'transform:translateX(-50%)',
      'z-index:99999', 'display:flex', 'align-items:center', 'gap:12px',
      'padding:8px 12px', 'border-radius:8px', 'font:13px/1.4 system-ui, sans-serif',
      'background:rgba(17,27,33,0.94)', 'color:#e9edef', 'box-shadow:0 4px 16px rgba(0,0,0,0.35)',
    ].join(';');
    const text = document.createElement('span');
    text.textContent = 'Koneksi WhatsApp terputus — mencoba lagi…';
    const retry = document.createElement('button');
    retry.type = 'button';
    retry.textContent = 'Coba lagi';
    retry.style.cssText = 'background:transparent;border:0;color:#00a884;font:inherit;font-weight:600;cursor:pointer;padding:0';
    retry.addEventListener('click', () => {
      failures = 0;
      location.reload();
    });
    toast.appendChild(text);
    toast.appendChild(retry);
    if (document.body) document.body.appendChild(toast);
  };

  const check = () => {
    if (window.__workspaceSafeMode === true) {
      clearTimeout(timer);
      timer = null;
      clearToast();
      return;
    }
    if (!connecting()) {
      failures = 0;
      clearTimeout(timer);
      timer = null;
      clearToast();
      return;
    }
    showToast();
    if (navigator.onLine === false) {
      // Offline: WhatsApp can queue drafts while disconnected, so only offer
      // the manual retry button and wait for the online event.
      clearTimeout(timer);
      timer = null;
      return;
    }
    // Connecting is normal during boot and pairing. Reloading there can
    // restart the same handshake every five seconds, indefinitely.
    if (timer || !document.querySelector('#pane-side')) return;
    const delay = RETRY_DELAYS[Math.min(failures, RETRY_DELAYS.length - 1)];
    failures++;
    timer = setTimeout(() => {
      timer = null;
      if (!window.__workspaceSafeMode && navigator.onLine !== false && document.querySelector('#pane-side') && connecting()) location.reload();
    }, delay);
  };

  window.addEventListener('offline', check);
  window.addEventListener('online', check);
  setInterval(check, 5000);
  document.addEventListener('DOMContentLoaded', check);
  check();
})();

// --- active_chat.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceActiveChat) return;
  window.__workspaceActiveChat = true;

  let lastChat = '';
  let lastWaitingKey = '';
  let main = null;
  let mainObserver = null;
  let timer = null;

  const send = (method, ...args) => {
    window.mygo?.call(method, ...args).catch(() => {});
  };

  const report = () => {
    const header = document.querySelector('#main header');
    if (!header) {
      if (lastChat !== '') {
        lastChat = '';
        send('ProfileBridge.SetActiveChat', '');
      }
      return;
    }
    const titleNode = header.querySelector('[dir="auto"]');
    const chat = (titleNode?.textContent || header.getAttribute('aria-label') || '').trim().split('\n')[0].slice(0, 80);
    if (chat !== lastChat) {
      lastChat = chat;
      send('ProfileBridge.SetActiveChat', chat);
    }
    if (!chat) return;
    const msgs = document.querySelectorAll('#main .message-in, #main .message-out');
    if (!msgs.length) return;
    const waiting = msgs[msgs.length - 1].classList.contains('message-out');
    const key = chat + '\u0000' + (waiting ? '1' : '0');
    if (key === lastWaitingKey) return;
    lastWaitingKey = key;
    send('ProfileBridge.SetWaiting', chat, waiting);
  };

  const scheduleReport = () => {
    if (timer) return;
    timer = setTimeout(() => {
      timer = null;
      report();
    }, 500);
  };

  const watchMain = () => {
    const current = document.querySelector('#main');
    if (current === main) return;
    mainObserver?.disconnect();
    main = current;
    if (main) {
      mainObserver = new MutationObserver(scheduleReport);
      mainObserver.observe(main, {
        childList: true,
        subtree: true,
        characterData: true,
        attributes: true,
        attributeFilter: ['class', 'aria-label'],
      });
    }
    scheduleReport();
  };

  const start = () => {
    const shell = document.body || document.documentElement;
    if (!shell) return;
    watchMain();
    new MutationObserver(() => {
      if (!main || !main.isConnected) watchMain();
    }).observe(shell, { childList: true, subtree: true });
  };

  if (document.body) start();
  else document.addEventListener('DOMContentLoaded', start, { once: true });
})();

// --- waiting_and_export.js ---
(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceWaitingExportHooked) return;
  window.__workspaceWaitingExportHooked = true;

  const scrapeActiveChat = () => {
    const header = document.querySelector('#main header');
    const title = (header?.querySelector('[dir="auto"]')?.textContent || '').trim().split('\n')[0].slice(0, 80) || 'chat';
    const nodes = document.querySelectorAll('#main .message-in, #main .message-out');
    const lines = [];
    for (const node of nodes) {
      const outgoing = node.classList.contains('message-out');
      const textNode = node.querySelector('span.selectable-text.copyable-text') || node;
      const text = (textNode.innerText || textNode.textContent || '').trim();
      if (text) lines.push((outgoing ? 'Saya' : 'Mereka') + ': ' + text);
    }
    if (!lines.length) return null;
    return { title, content: lines.join('\n') };
  };

  window.__workspaceExportCurrentChat = async () => {
    const data = scrapeActiveChat();
    if (!data) return;
    await window.mygo?.call('ProfileBridge.ExportChat', data.title, data.content).catch(() => {});
  };

  window.__workspaceBulkExportChats = async () => {
    if (window.__workspaceBulkRunning) return;
    window.__workspaceBulkRunning = true;
    try {
      const rows = Array.from(document.querySelectorAll('#pane-side [role="listitem"]')).slice(0, 100);
      for (const row of rows) {
        row.click();
        await new Promise((resolve) => setTimeout(resolve, 1800));
        await window.__workspaceExportCurrentChat?.();
        await new Promise((resolve) => setTimeout(resolve, 300));
      }
    } finally {
      window.__workspaceBulkRunning = false;
    }
  };
})();
