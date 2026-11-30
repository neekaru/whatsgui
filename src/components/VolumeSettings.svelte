<script lang="ts">
  import { onMount } from "svelte";
  import { Check, Volume2 } from "@lucide/svelte";
  import { Workspace, events, type NotificationSoundSettings } from "../lib/mygo";

  let sounds = $state<NotificationSoundSettings | null>(null);
  let draft = $state(100);
  let error = $state("");
  let saving = $state(false);
  let saved = $state(false);
  let savedTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    let live = true;
    const off = events.notificationSoundsChanged.on((value) => {
      sounds = value;
      if (!saving) draft = value.stickerVolume;
    });
    void Workspace.getNotificationSounds()
      .then((value) => {
        if (!live) return;
        sounds = value;
        draft = value.stickerVolume;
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

  async function apply() {
    if (!sounds || saving) return;
    const clamped = Math.min(100, Math.max(5, Math.round(draft)));
    const next: NotificationSoundSettings = { ...sounds, stickerVolume: clamped };
    draft = clamped;
    saving = true;
    error = "";
    try {
      await Workspace.setNotificationSounds(next);
      sounds = next;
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
        <div class="settings-section-actions">
          {#if saved}
            <span class="status-badge success" role="status">
              <Check size={12} strokeWidth={2.3} />
              <span>Tersimpan</span>
            </span>
          {/if}
          <button class="btn btn-primary btn-sm" type="button" onclick={apply} disabled={saving}>
            {saving ? "Menyimpan…" : "Terapkan"}
          </button>
        </div>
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
              value={draft}
              disabled={saving}
              oninput={(e) => {
                draft = Number(e.currentTarget.value);
              }}
            />
            <span>{draft}%</span>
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
