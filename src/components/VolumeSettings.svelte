<script lang="ts">
  import { onMount } from "svelte";
  import { Check, Volume2 } from "@lucide/svelte";
  import { Workspace, events, type NotificationSoundSettings } from "../lib/mygo";

  let sounds = $state<NotificationSoundSettings | null>(null);
  let error = $state("");
  let saving = $state(false);
  let saved = $state(false);
  let savedTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    let live = true;
    const off = events.notificationSoundsChanged.on((value) => {
      sounds = value;
    });
    void Workspace.getNotificationSounds()
      .then((value) => {
        if (live) sounds = value;
      })
      .catch((e: unknown) => {
        if (live) error = e instanceof Error ? e.message : String(e);
      });
    return () => {
      live = false;
      clearTimeout(savedTimer);
      off();
    };
  });

  async function commit(volume: number) {
    if (!sounds || saving) return;
    const clamped = Math.min(100, Math.max(5, Math.round(volume)));
    const next: NotificationSoundSettings = { ...sounds, stickerVolume: clamped };
    sounds = next;
    saving = true;
    error = "";
    try {
      await Workspace.setNotificationSounds(next);
      saved = true;
      clearTimeout(savedTimer);
      savedTimer = setTimeout(() => {
        saved = false;
      }, 2500);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      saving = false;
    }
  }
</script>

<div class="settings-sections" aria-label="Pengaturan Volume">
  {#if sounds}
    <section class="settings-section">
      <header class="settings-section-head">
        <div>
          <h3 class="settings-section-title">Volume Stiker Audio</h3>
          <p class="settings-section-desc">Volume stiker bersuara saat diputar di WhatsApp. Berlaku langsung ke semua profil.</p>
        </div>
        {#if saved}
          <span class="status-badge success" role="status">
            <Check size={12} strokeWidth={2.3} />
            <span>Diterapkan</span>
          </span>
        {/if}
      </header>

      <div class="setting-list">
        <div class="setting-item">
          <div class="setting-item-info">
            <span class="setting-item-label">Volume putar stiker</span>
            <p class="setting-item-desc">5%–100%. Pesan suara dan panggilan tetap memakai volume WhatsApp.</p>
          </div>
          <div class="sound-volume-inline">
            <Volume2 size={14} aria-hidden="true" />
            <input
              id="sticker-volume"
              type="range"
              min="5"
              max="100"
              step="5"
              aria-label="Volume stiker audio"
              value={sounds.stickerVolume}
              disabled={saving}
              oninput={(e) => {
                if (sounds) sounds = { ...sounds, stickerVolume: Number(e.currentTarget.value) };
              }}
              onchange={(e) => void commit(Number(e.currentTarget.value))}
            />
            <span>{sounds.stickerVolume}%</span>
          </div>
        </div>
      </div>
    </section>
  {:else if !error}
    <div class="loading-state">
      <p>Memuat pengaturan volume…</p>
    </div>
  {/if}

  {#if error}
    <div class="status-badge error" role="alert">
      <span>{error}</span>
    </div>
  {/if}
</div>
