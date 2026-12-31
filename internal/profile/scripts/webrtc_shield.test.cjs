const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');

const script = require('./section.cjs').loadUserscript('webrtc-shield.user.js');

function install({ safeMode = false } = {}) {
  const instances = [];
  const addedCandidates = [];
  const listeners = [];
  class FakeRTC {
    constructor() { instances.push(this); }
    addEventListener(type, fn) { listeners.push({ type, fn }); }
    addIceCandidate(candidate) { addedCandidates.push(candidate); return Promise.resolve(); }
  }
  FakeRTC.generateCertificate = () => 'cert';
  const window = {
    RTCPeerConnection: FakeRTC,
    __workspaceSafeMode: safeMode,
  };
  window.top = window;
  vm.runInNewContext(script, {
    window,
    location: { origin: 'https://web.whatsapp.com' },
    console: { error: () => {} },
  });
  return { window, instances, addedCandidates, listeners, Native: FakeRTC };
}

const hostCandidate = 'candidate:1 1 udp 2122260223 192.168.1.5 54321 typ host generation 0';
const srflxCandidate = 'candidate:2 1 udp 1686052607 203.0.113.9 54321 typ srflx raddr 192.168.1.5 rport 54321';

test('WebRTC shield masks host and srflx addresses in icecandidate events', () => {
  const p = install();
  const pc = new p.window.RTCPeerConnection();
  let seen = '';
  pc.onicecandidate = (event) => { seen = event.candidate.candidate; };
  pc.onicecandidate({ candidate: { candidate: hostCandidate } });
  assert.equal(seen.includes('192.168.1.5'), false);
  assert.equal(seen.includes('0.0.0.0'), true);

  let viaListener = '';
  pc.addEventListener('icecandidate', (event) => { viaListener = event.candidate.candidate; });
  p.instances[0].dispatchIce = p.listeners.at(-1).fn;
  p.instances[0].dispatchIce({ candidate: { candidate: srflxCandidate } });
  assert.equal(viaListener.includes('203.0.113.9'), false);
  assert.equal(viaListener.includes('192.168.1.5'), false);

  pc.addIceCandidate({ candidate: srflxCandidate });
  assert.equal(p.addedCandidates[0].candidate.includes('203.0.113.9'), false);
});

test('WebRTC shield leaves candidates alone when safe mode is enabled at runtime or boot', () => {
  const native = install({ safeMode: true });
  assert.equal(native.window.RTCPeerConnection, native.Native);
  assert.equal(native.instances.length, 0);

  const p = install();
  p.window.__workspaceSafeMode = true;
  const pc = new p.window.RTCPeerConnection();
  let seen = '';
  pc.onicecandidate = (event) => { seen = event.candidate.candidate; };
  pc.onicecandidate({ candidate: { candidate: hostCandidate } });
  assert.equal(seen, hostCandidate);
  pc.addIceCandidate({ candidate: srflxCandidate });
  assert.equal(p.addedCandidates[0].candidate, srflxCandidate);
});
