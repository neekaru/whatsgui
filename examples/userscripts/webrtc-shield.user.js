// ==UserScript==
// @name         WhatsGUI WebRTC Shield
// @namespace    whatsgui
// @version      1.0.0
// @description  Menyamarkan alamat IP lokal dan publik pada kandidat ICE WebRTC.
// @author       WhatsApp GUI
// @match        https://web.whatsapp.com/*
// @run-at       document-start
// @grant        none
// ==/UserScript==

(() => {
  if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return;
  if (window.__workspaceSafeMode === true) return;
  if (window.__waWebRTCShieldLoaded) return;
  window.__waWebRTCShieldLoaded = true;

  const Native = window.RTCPeerConnection || window.webkitRTCPeerConnection;
  if (!Native) return;

  const enabled = () => window.__workspaceSafeMode !== true;

  const maskCandidate = (candidate) => {
    const raw = typeof candidate === 'string' ? candidate : candidate?.candidate;
    if (typeof raw !== 'string' || !/\btyp\s+(host|srflx)\b/.test(raw)) return candidate;
    const masked = raw
      .replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, '0.0.0.0')
      .replace(/\b[0-9a-fA-F]{0,4}(?::[0-9a-fA-F]{0,4}){2,7}\b/g, '::');
    return typeof candidate === 'string' ? masked : { ...candidate, candidate: masked };
  };

  const wrapEvent = (event) => {
    if (!enabled() || !event || !event.candidate) return event;
    return new Proxy(event, {
      get(target, prop) {
        if (prop === 'candidate') return maskCandidate(target.candidate);
        const value = Reflect.get(target, prop, target);
        return typeof value === 'function' ? value.bind(target) : value;
      },
    });
  };

  function Shielded(...args) {
    const pc = new Native(...args);
    let onice = null;
    try {
      Object.defineProperty(pc, 'onicecandidate', {
        configurable: true,
        get() { return onice; },
        set(fn) {
          onice = typeof fn === 'function'
            ? function (event) { return fn.call(this, wrapEvent(event)); }
            : fn;
        },
      });
    } catch (error) { /* keep the native property */ }
    const addEventListener = pc.addEventListener.bind(pc);
    pc.addEventListener = function (type, listener, options) {
      if (type === 'icecandidate' && typeof listener === 'function') {
        const wrapped = function (event) { return listener.call(this, wrapEvent(event)); };
        return addEventListener(type, wrapped, options);
      }
      return addEventListener(type, listener, options);
    };
    const addIceCandidate = pc.addIceCandidate.bind(pc);
    pc.addIceCandidate = function (candidate, ...rest) {
      return addIceCandidate(enabled() && candidate ? maskCandidate(candidate) : candidate, ...rest);
    };
    return pc;
  }
  Shielded.prototype = Native.prototype;
  for (const key of ['generateCertificate']) {
    if (key in Native) Shielded[key] = Native[key];
  }
  window.RTCPeerConnection = Shielded;
  if (window.webkitRTCPeerConnection === Native) window.webkitRTCPeerConnection = Shielded;
})();
