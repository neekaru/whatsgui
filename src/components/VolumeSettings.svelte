<script lang="ts">
  import { onMount } from "svelte";
  import { Check, Volume2 } from "@lucide/svelte";
  import { Workspace, events, type NotificationSoundSettings, type Tab } from "../lib/mygo";

  let { profile }: { profile: Tab } = $props();

  /**
   * One row per in-page audio source the workspace can control. Adding a volume
   * is one entry here plus its key in internal/profile/sounds.go and a target in
   * the preload `volumes` section.
   */
  const CONTROLS = [
    { key: "message", label: "Pesan Masuk", desc: "Nada notifikasi pesan." },
    { key: "call", label: "Telepon Masuk", desc: "Nada dering panggilan." },
    {
      key: "sticker",
      label: "Volume Stiker Audio",
      desc: "Stiker bersuara di WhatsApp.",
    },
  ] as const;

  let sounds = $state<NotificationSoundSettings | null>(null);
  let draft = $state({ message: 100, call: 100, sticker: 100 });
  const dirty = $derived(sounds !== null && (
    draft.message !== sounds.message.volume ||
    draft.call !== sounds.call.volume ||
    draft.sticker !== (sounds.volumes?.sticker ?? 100)
  ));
  let error = $state("");
  let saving = $state(false);
  let saved = $state(false);
  let savedTimer: ReturnType<typeof setTimeout> | undefined;

  const seedDraft = (value: NotificationSoundSettings) => {
    draft = {
      message: value.message.volume,
      call: value.call.volume,
      sticker: value.volumes?.sticker ?? 100,
    };
  };

  onMount(() => {
    let live = true;
    const off = events.notificationSoundsChanged.on((update) => {
      if (update.profileId !== profile.id) return;
      sounds = update.settings;
      if (!saving) seedDraft(sounds);
    });
    void Workspace.getNotificationSounds(profile.id)
      .then((value) => {
        if (!live || sounds) return;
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
    if (!sounds || saving || !dirty) return;
    const next: NotificationSoundSettings = {
      ...sounds,
      message: { ...sounds.message, volume: draft.message },
      call: { ...sounds.call, volume: draft.call },
      volumes: { ...sounds.volumes, sticker: draft.sticker },
    };
    saving = true;
    error = "";
    try {
      sounds = await Workspace.setNotificationSounds(profile.id, next);
      seedDraft(sounds);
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
          <p class="settings-section-desc">Perubahan hanya berlaku untuk <strong>{profile.name}</strong>.</p>
        </div>
        <div class="settings-section-actions">
          {#if saved}
            <span class="status-badge success" role="status">
              <Check size={12} strokeWidth={2.3} />
              <span>Tersimpan</span>
            </span>
          {/if}
          <button class="btn btn-primary btn-sm" type="button" onclick={apply} disabled={saving || !dirty}>
            {saving ? "Menyimpan…" : "Terapkan"}
          </button>
        </div>
      </header>

      <div class="setting-list">
        {#each CONTROLS as control (control.key)}
          {@const muted = control.key !== "sticker" && sounds[control.key].mode === "mute"}
          <div class="setting-item">
            <div class="setting-item-info">
              <label class="setting-item-label" for={`volume-${control.key}`}>{control.label}</label>
              <p class="setting-item-desc">{muted ? "Senyap di menu Notifikasi." : control.desc}</p>
            </div>
            <div class="sound-volume-inline">
              <Volume2 size={14} aria-hidden="true" />
              <input
                id={`volume-${control.key}`}
                type="range"
                min={control.key === "sticker" ? 0 : 10}
                max="100"
                step={control.key === "sticker" ? 1 : 5}
                aria-label={control.label}
                bind:value={draft[control.key]}
                disabled={saving || muted}
                oninput={() => (saved = false)}
              />
              <span>{draft[control.key]}%</span>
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
