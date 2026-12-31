<script lang="ts">
  import { onDestroy } from "svelte";
  import { Camera, Mic, Monitor, Volume2 } from "@lucide/svelte";

  const devices = [
    { id: "camera", label: "Kamera", icon: Camera },
    { id: "microphone", label: "Mikrofon", icon: Mic },
    { id: "screen", label: "Berbagi layar", icon: Monitor },
  ] as const;
  type Device = typeof devices[number]["id"];
  const streams = $state<Partial<Record<Device, MediaStream>>>({});
  let pending = $state<Device | null>(null);
  let message = $state("");
  let level = $state(0);
  let meter: number | undefined;
  let microphone: AudioContext | undefined;
  let speaker = $state<AudioContext>();
  let closed = false;

  function stop(id: Device) {
    streams[id]?.getTracks().forEach(track => track.stop());
    delete streams[id];
    if (id === "microphone") {
      clearInterval(meter);
      void microphone?.close();
      microphone = undefined;
      level = 0;
    }
  }

  onDestroy(() => {
    closed = true;
    for (const { id } of devices) stop(id);
    void speaker?.close();
  });

  function measure(stream: MediaStream) {
    microphone = new AudioContext();
    const analyser = microphone.createAnalyser();
    analyser.fftSize = 512;
    microphone.createMediaStreamSource(stream).connect(analyser);
    const samples = new Uint8Array(analyser.fftSize);
    meter = window.setInterval(() => {
      analyser.getByteTimeDomainData(samples);
      let peak = 0;
      for (const sample of samples) peak = Math.max(peak, Math.abs(sample - 128));
      level = Math.round(peak * 100 / 128);
    }, 100);
  }

  async function toggle(id: Device) {
    message = "";
    if (streams[id]) return stop(id);
    pending = id;
    try {
      const stream = id === "screen"
        ? await navigator.mediaDevices.getDisplayMedia({ video: true })
        : await navigator.mediaDevices.getUserMedia({ video: id === "camera", audio: id === "microphone" });
      streams[id] = stream;
      // The native picker can finish after the user has already left this tab.
      if (closed) return stop(id);
      const track = stream.getTracks()[0];
      if (!track) return stop(id);
      track.onended = () => stop(id);
      if (id === "microphone") measure(stream);
    } catch (e) {
      stop(id);
      message = e instanceof Error ? e.message : String(e);
    } finally {
      pending = null;
    }
  }

  function playTone() {
    try {
      const ctx = new AudioContext();
      speaker = ctx;
      const tone = ctx.createOscillator();
      const gain = ctx.createGain();
      gain.gain.value = 0.15;
      tone.connect(gain).connect(ctx.destination);
      tone.onended = () => {
        if (!closed) void ctx.close();
        speaker = undefined;
      };
      tone.start();
      tone.stop(ctx.currentTime + 0.6);
      message = "Nada tes diputar selama 0,6 detik.";
    } catch (e) {
      void speaker?.close();
      speaker = undefined;
      message = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<section class="settings-section">
  <div>
    <h3 class="settings-section-title">Tes perangkat</h3>
    <p class="settings-section-desc">Uji perangkat bawaan Windows di sini. Tes berhenti saat Anda meninggalkan tab ini.</p>
  </div>
  <div class="settings-inline-actions">
    {#each devices as { id, label, icon: Icon }}
      <button class="btn btn-secondary" type="button" disabled={!!pending && !streams[id]} aria-pressed={!!streams[id]} onclick={() => toggle(id)}>
        <Icon size={14} /> {pending === id ? "Menunggu…" : streams[id] ? `Stop: ${label}` : label}
      </button>
    {/each}
    <button class="btn btn-secondary" type="button" disabled={!!speaker} onclick={playTone}><Volume2 size={14} /> Speaker</button>
  </div>
  {#if streams.microphone}
    <label>Level mikrofon <meter min="0" max="100" value={level}></meter> {level}%</label>
  {/if}
  {#if streams.camera || streams.screen}
    <div class="previews">
      {#if streams.camera}<video aria-label="Pratinjau kamera" srcObject={streams.camera} autoplay playsinline muted></video>{/if}
      {#if streams.screen}<video aria-label="Pratinjau layar" srcObject={streams.screen} autoplay playsinline muted></video>{/if}
    </div>
  {/if}
  {#if message}<p class="settings-section-desc" role="status">{message}</p>{/if}
</section>

<style>
  button[aria-pressed="true"] { background: var(--accent); color: var(--accent-fg); }
  label, .previews { display: flex; align-items: center; gap: 8px; font-size: 12px; }
  meter { flex: 1; }
  video { flex: 1; min-width: 0; max-height: 210px; background: black; border-radius: var(--r-sm); }
</style>
