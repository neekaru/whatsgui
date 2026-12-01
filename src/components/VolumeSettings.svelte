<script lang="ts">
  import { onMount } from "svelte";
  import { Check, Volume2 } from "@lucide/svelte";
  import { Workspace, events, type NotificationSoundSettings } from "../lib/mygo";

  /**
   * One row per in-page audio source the workspace can control. Adding a volume
   * is one entry here plus its key in internal/profile/sounds.go and a target in
   * the preload `volumes` section.
   */
  const CONTROLS: { key: string; label: string; desc: string }[] = [
    {
      key: "sticker",
      label: "Volume Stiker Audio",
      desc: "Stiker bersuara saat diputar di WhatsApp. Pesan suara dan panggilan tetap memakai volume WhatsApp.",
    },
  ];

  const clamp = (value: number) => Math.min(100, Math.max(0, Math.round(value)));

  let sounds = $state<NotificationSoundSettings | null>(null);
  let draft = $state<Record<string, number>>({});
  let error = $state("");
  let saving = $state(false);
  let saved = $state(false);
  let savedTimer: ReturnType<typeof setTimeout> | undefined;

  const seedDraft = (value: NotificationSoundSettings) => {
    const next: Record<string, number> = {};
    for (const control of CONTROLS) next[control.key] = clamp(value.volumes?.[control.key] ?? 100);
    draft = next;
  };

  onMount(() => {
    let live = true;
    const off = events.notificationSoundsChanged.on((value) => {
      sounds = value;
      if (!saving) seedDraft(value);
    });
    void Workspace.getNotificationSounds()
      .then((value) => {
        if (!live) return;
        sounds = value;
        seedDraft(value);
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
    const volumes: Record<string, number> = { ...sounds.volumes };
    for (const control of CONTROLS) volumes[control.key] = clamp(draft[control.key] ?? 100);
    const next: NotificationSoundSettings = { ...sounds, volumes };
    draft = { ...volumes };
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
          <h3 class="settings-section-title">Volume</h3>
          <p class="settings-section-desc">Volume audio yang diputar di WhatsApp. Berlaku langsung ke semua profil.</p>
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
        {#each CONTROLS as control (control.key)}
          <div class="setting-item">
            <div class="setting-item-info">
              <span class="setting-item-label">{control.label}</span>
              <p class="setting-item-desc">0%–100%. {control.desc}</p>
            </div>
            <div class="sound-volume-inline">
              <Volume2 size={14} aria-hidden="true" />
              <input
                id={`volume-${control.key}`}
                type="range"
                min="0"
                max="100"
                step="1"
                aria-label={control.label}
                value={draft[control.key] ?? 100}
                disabled={saving}
                oninput={(e) => {
                  draft = { ...draft, [control.key]: Number(e.currentTarget.value) };
                }}
              />
              <span>{draft[control.key] ?? 100}%</span>
            </div>
          </div>
        {/each}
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
