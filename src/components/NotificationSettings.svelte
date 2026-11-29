<script lang="ts">
  import { onMount } from "svelte";
  import { Select, Switch } from "bits-ui";
  import { Check, ChevronDown, Play, Square, Trash, Upload, Volume2 } from "@lucide/svelte";
  import {
    Workspace,
    events,
    type DNDSettings,
    type NotificationSoundChoice,
    type NotificationSoundSettings,
  } from "../lib/mygo";
  import {
    CALL_SOUND_PRESETS,
    MESSAGE_SOUND_PRESETS,
    createPresetWavUrl,
    type SoundKind,
  } from "../lib/notificationSounds";

  let settings = $state<DNDSettings | null>(null);
  let sounds = $state<NotificationSoundSettings | null>(null);
  let saving = $state(false);
  let soundSaving = $state(false);
  let error = $state("");
  let saved = $state(false);
  let soundSaved = $state(false);
  let playingKind = $state<SoundKind | null>(null);

  let previewAudio: HTMLAudioElement | null = null;
  let previewObjectUrl = "";
  let soundSavedTimer: ReturnType<typeof setTimeout> | undefined;

  const channels = [
    {
      kind: "message" as const,
      title: "Pesan Masuk",
      presets: MESSAGE_SOUND_PRESETS,
    },
    {
      kind: "call" as const,
      title: "Telepon Masuk",
      presets: CALL_SOUND_PRESETS,
    },
  ];

  function stopPreview() {
    if (previewAudio) {
      previewAudio.pause();
      previewAudio.currentTime = 0;
      previewAudio = null;
    }
    if (previewObjectUrl) {
      URL.revokeObjectURL(previewObjectUrl);
      previewObjectUrl = "";
    }
    playingKind = null;
  }

  onMount(() => {
    let live = true;
    const offDnd = events.dndChanged.on((value) => {
      settings = value;
    });
    const offSounds = events.notificationSoundsChanged.on((value) => {
      sounds = value;
    });
    void Promise.all([Workspace.getDND(), Workspace.getNotificationSounds()])
      .then(([dndValue, soundValue]) => {
        if (!live) return;
        settings = dndValue;
        sounds = soundValue;
      })
      .catch((e: unknown) => {
        if (live) error = e instanceof Error ? e.message : String(e);
      });
    return () => {
      live = false;
      clearTimeout(soundSavedTimer);
      stopPreview();
      offDnd();
      offSounds();
    };
  });

  function showSoundSaved() {
    soundSaved = true;
    clearTimeout(soundSavedTimer);
    soundSavedTimer = setTimeout(() => {
      soundSaved = false;
    }, 2500);
  }

  async function save() {
    if (!settings || saving) return;
    saving = true;
    error = "";
    saved = false;
    try {
      await Workspace.setDND(settings);
      saved = true;
      setTimeout(() => {
        saved = false;
      }, 3000);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      saving = false;
    }
  }

  async function commitSounds(next: NotificationSoundSettings) {
    if (soundSaving) return;
    soundSaving = true;
    error = "";
    try {
      await Workspace.setNotificationSounds(next);
      sounds = next;
      showSoundSaved();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      soundSaving = false;
    }
  }

  async function onModeChange(kind: SoundKind, mode: string) {
    if (!sounds) return;
    stopPreview();
    if (mode === "custom" && !sounds[kind].fileName) {
      await chooseCustomSound(kind);
      return;
    }
    const next: NotificationSoundSettings = {
      ...sounds,
      [kind]: { ...sounds[kind], mode },
    };
    sounds = next;
    await commitSounds(next);
  }

  async function onPresetChange(kind: SoundKind, preset: string) {
    if (!sounds) return;
    stopPreview();
    const next: NotificationSoundSettings = {
      ...sounds,
      [kind]: { ...sounds[kind], mode: "preset", preset },
    };
    sounds = next;
    await commitSounds(next);
  }

  async function onVolumeCommit(kind: SoundKind, volume: number) {
    if (!sounds) return;
    const clamped = Math.min(100, Math.max(10, Math.round(volume)));
    const next: NotificationSoundSettings = {
      ...sounds,
      [kind]: { ...sounds[kind], volume: clamped },
    };
    sounds = next;
    if (previewAudio && playingKind === kind) {
      previewAudio.volume = clamped / 100;
    }
    await commitSounds(next);
  }

  async function chooseCustomSound(kind: SoundKind) {
    if (soundSaving) return;
    stopPreview();
    soundSaving = true;
    error = "";
    try {
      const updated = await Workspace.chooseNotificationSound(kind);
      sounds = updated;
      if (updated[kind].mode === "custom") {
        showSoundSaved();
      }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      soundSaving = false;
    }
  }

  async function clearCustomSound(kind: SoundKind) {
    if (soundSaving) return;
    stopPreview();
    soundSaving = true;
    error = "";
    try {
      sounds = await Workspace.clearNotificationSound(kind);
      showSoundSaved();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      soundSaving = false;
    }
  }

  async function togglePreview(kind: SoundKind, choice: NotificationSoundChoice) {
    if (playingKind === kind) {
      stopPreview();
      return;
    }
    stopPreview();
    error = "";
    try {
      let src = "";
      if (choice.mode === "custom") {
        src = await Workspace.notificationSoundPreview(kind);
        if (!src) {
          error = "Berkas audio kustom belum tersedia.";
          return;
        }
      } else {
        const fallbackPreset = kind === "call" ? "classic" : "chime";
        previewObjectUrl = createPresetWavUrl(kind, choice.preset || fallbackPreset);
        src = previewObjectUrl;
      }
      const audio = new Audio(src);
      audio.volume = Math.min(1, Math.max(0.1, (choice.volume || 100) / 100));
      audio.loop = kind === "call";
      audio.onended = () => {
        if (previewAudio === audio) stopPreview();
      };
      previewAudio = audio;
      playingKind = kind;
      await audio.play();
    } catch (e) {
      stopPreview();
      error = e instanceof Error ? e.message : String(e);
    }
  }
  const SOUND_MODES = [
    { value: "default", label: "Bawaan WhatsApp" },
    { value: "preset", label: "Nada Aplikasi" },
    { value: "custom", label: "File Audio…" },
    { value: "mute", label: "Senyap" },
  ] as const;

  function modeLabel(mode: string): string {
    return SOUND_MODES.find((m) => m.value === mode)?.label ?? "Bawaan WhatsApp";
  }

  function presetLabel(kind: SoundKind, presetId?: string): string {
    const list = kind === "call" ? CALL_SOUND_PRESETS : MESSAGE_SOUND_PRESETS;
    return list.find((p) => p.id === presetId)?.label ?? list[0]?.label ?? "";
  }
</script>

<div class="settings-sections" aria-label="Pengaturan Notifikasi">
  {#if settings}
    <section class="settings-section">
      <header class="settings-section-head">
        <div>
          <h3 class="settings-section-title">Jangan Ganggu (DND)</h3>
          <p class="settings-section-desc">Senyapkan notifikasi pop-up dan suara masuk. Angka belum dibaca tetap diperbarui.</p>
        </div>
        <div class="settings-section-actions">
          {#if saved}
            <span class="status-badge success" role="status">
              <Check size={12} strokeWidth={2.3} />
              <span>Tersimpan</span>
            </span>
          {/if}
          <button class="btn btn-primary btn-sm" type="button" onclick={save} disabled={saving}>
            {saving ? "Menyimpan…" : "Simpan DND"}
          </button>
        </div>
      </header>

      <div class="setting-list">
        <div class="setting-item">
          <div class="setting-item-info">
            <span class="setting-item-label">Aktifkan Jangan Ganggu</span>
            <p class="setting-item-desc">Blokir semua pop-up dan suara notifikasi sementara.</p>
          </div>
          <Switch.Root
            class="bits-switch"
            bind:checked={settings.enabled}
            disabled={saving}
            aria-label="Aktifkan Jangan Ganggu"
          >
            <Switch.Thumb class="bits-switch-thumb" />
          </Switch.Root>
        </div>

        <div class="setting-item">
          <div class="setting-item-info">
            <span class="setting-item-label">Jadwal otomatis harian</span>
            <p class="setting-item-desc">Aktifkan DND otomatis di rentang jam tertentu.</p>
          </div>
          <div class="setting-item-control">
            {#if settings.scheduleEnabled}
              <div class="prop-inline-times">
                <input
                  id="dnd-start"
                  type="time"
                  class="time-input compact"
                  aria-label="Waktu mulai DND"
                  bind:value={settings.start}
                  disabled={saving}
                  required
                />
                <span>–</span>
                <input
                  id="dnd-end"
                  type="time"
                  class="time-input compact"
                  aria-label="Waktu selesai DND"
                  bind:value={settings.end}
                  disabled={saving}
                  required
                />
              </div>
            {/if}
            <Switch.Root
              class="bits-switch"
              bind:checked={settings.scheduleEnabled}
              disabled={saving}
              aria-label="Jadwal otomatis harian"
            >
              <Switch.Thumb class="bits-switch-thumb" />
            </Switch.Root>
          </div>
        </div>
      </div>
    </section>

    {#if sounds}
      <section class="settings-section">
        <header class="settings-section-head">
          <div>
            <h3 class="settings-section-title">Suara Notifikasi &amp; Telepon</h3>
            <p class="settings-section-desc">Mendukung berkas MP3, WAV, OGG, M4A, dan FLAC (maks. 7 MB).</p>
          </div>
          {#if soundSaved}
            <span class="status-badge success" role="status">
              <Check size={12} strokeWidth={2.3} />
              <span>Diterapkan</span>
            </span>
          {/if}
        </header>

        <div class="setting-list">
          {#each channels as ch (ch.kind)}
            {@const choice = sounds[ch.kind]}
            <div class="sound-row">
              <div class="sound-row-head">
                <span class="sound-row-title">{ch.title}</span>
                <span class="sound-row-file" title={choice.fileName || ""}>
                  {#if choice.mode === "custom" && choice.fileName}
                    {choice.fileName}
                  {:else if choice.mode === "mute"}
                    Disenyapkan
                  {:else if choice.mode === "preset"}
                    Nada aplikasi
                  {:else}
                    Bawaan WhatsApp
                  {/if}
                </span>
              </div>

              <div class="sound-row-controls">
                <Select.Root
                  type="single"
                  value={choice.mode}
                  disabled={soundSaving}
                  onValueChange={(value) => { if (value) void onModeChange(ch.kind, value); }}
                >
                  <Select.Trigger class="bits-select-trigger compact" aria-label="Sumber suara {ch.title}">
                    <span class="bits-select-value">{modeLabel(choice.mode)}</span>
                    <ChevronDown size={13} class="bits-select-chevron" />
                  </Select.Trigger>
                  <Select.Portal>
                    <Select.Content class="bits-select-content" sideOffset={4}>
                      {#each SOUND_MODES as mode (mode.value)}
                        <Select.Item class="bits-select-item" value={mode.value} label={mode.label}>
                          {#snippet children({ selected })}
                            <span>{mode.label}</span>
                            {#if selected}<Check size={13} />{/if}
                          {/snippet}
                        </Select.Item>
                      {/each}
                    </Select.Content>
                  </Select.Portal>
                </Select.Root>

                {#if choice.mode === "preset"}
                  <Select.Root
                    type="single"
                    value={choice.preset || ch.presets[0]?.id || ""}
                    disabled={soundSaving}
                    onValueChange={(value) => { if (value) void onPresetChange(ch.kind, value); }}
                  >
                    <Select.Trigger class="bits-select-trigger compact" aria-label="Preset {ch.title}">
                      <span class="bits-select-value">{presetLabel(ch.kind, choice.preset)}</span>
                      <ChevronDown size={13} class="bits-select-chevron" />
                    </Select.Trigger>
                    <Select.Portal>
                      <Select.Content class="bits-select-content" sideOffset={4}>
                        {#each ch.presets as preset (preset.id)}
                          <Select.Item class="bits-select-item" value={preset.id} label={preset.label}>
                            {#snippet children({ selected })}
                              <span>{preset.label}</span>
                              {#if selected}<Check size={13} />{/if}
                            {/snippet}
                          </Select.Item>
                        {/each}
                      </Select.Content>
                    </Select.Portal>
                  </Select.Root>
                {/if}

                <button
                  class="btn btn-secondary btn-xs"
                  type="button"
                  disabled={soundSaving}
                  onclick={() => void chooseCustomSound(ch.kind)}
                >
                  <Upload size={12} />
                  <span>{choice.fileName ? "Ganti Audio" : "Pilih Audio"}</span>
                </button>

                {#if choice.fileName}
                  <button
                    class="btn btn-secondary btn-icon-only"
                    type="button"
                    disabled={soundSaving}
                    onclick={() => void clearCustomSound(ch.kind)}
                    title="Hapus file audio kustom"
                    aria-label="Hapus file audio kustom"
                  >
                    <Trash size={14} strokeWidth={1.9} />
                  </button>
                {/if}

                {#if choice.mode === "preset" || choice.mode === "custom"}
                  <div class="sound-volume-inline">
                    <Volume2 size={14} aria-hidden="true" />
                    <input
                      id="sound-vol-{ch.kind}"
                      type="range"
                      min="10"
                      max="100"
                      step="5"
                      aria-label="Volume {ch.title}"
                      value={choice.volume}
                      disabled={soundSaving}
                      oninput={(e) => {
                        const val = Number(e.currentTarget.value);
                        if (sounds) {
                          sounds = { ...sounds, [ch.kind]: { ...sounds[ch.kind], volume: val } };
                        }
                        if (previewAudio && playingKind === ch.kind) {
                          previewAudio.volume = val / 100;
                        }
                      }}
                      onchange={(e) => void onVolumeCommit(ch.kind, Number(e.currentTarget.value))}
                    />
                    <span>{choice.volume}%</span>
                    <button
                      class="btn btn-secondary btn-icon-only"
                      type="button"
                      disabled={soundSaving || (choice.mode === "custom" && !choice.fileName)}
                      onclick={() => void togglePreview(ch.kind, choice)}
                      title={playingKind === ch.kind ? "Hentikan pratinjau" : "Uji suara"}
                      aria-label={playingKind === ch.kind ? "Hentikan pratinjau" : "Uji suara"}
                    >
                      {#if playingKind === ch.kind}
                        <Square size={13} strokeWidth={2} />
                      {:else}
                        <Play size={13} strokeWidth={2} />
                      {/if}
                    </button>
                  </div>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </section>
    {/if}
  {:else if !error}
    <div class="loading-state">
      <p>Memuat pengaturan notifikasi…</p>
    </div>
  {/if}

  {#if error}
    <div class="status-badge error" role="alert">
      <span>{error}</span>
    </div>
  {/if}
</div>
