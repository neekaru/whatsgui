<script lang="ts">
  import { onMount } from "svelte";
  import { Switch, Tabs } from "bits-ui";
  import { Workspace, type FeatureSettings } from "../lib/mygo";

  let { tab, activeId }: { tab: string; activeId: string } = $props();
  let features = $state<FeatureSettings>();
  let saving = $state(false);
  let error = $state("");
  let directory = $state("");

  onMount(async () => {
    try {
      features = await Workspace.features();
    } catch (e) {
      error = String(e);
    }
  });

  $effect(() => {
    if (tab !== "downloads" || !activeId) return;
    let cancelled = false;
    directory = "";
    void Workspace.downloadDirectory().then(dir => {
      if (!cancelled) directory = dir;
    }).catch(e => { if (!cancelled) error = String(e); });
    return () => { cancelled = true; };
  });

  async function changeDirectory() {
    error = "";
    try {
      const dir = await Workspace.chooseDownloadDirectory();
      if (dir) directory = dir;
    } catch (e) {
      error = String(e);
    }
  }

  async function save<K extends keyof FeatureSettings>(key: K, value: FeatureSettings[K]) {
    if (!features || saving || features[key] === value) return;
    saving = true;
    error = "";
    const next = { ...features, [key]: value };
    try {
      await Workspace.setFeatures(next);
      features = next;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      saving = false;
    }
  }
</script>

{#snippet toggle(key: Exclude<keyof FeatureSettings, "proxy" | "showShortcut">, title: string, detail: string)}
  <div class="setting-item">
    <div class="setting-item-info">
      <span class="setting-item-label">{title}</span>
      <p class="setting-item-desc">{detail}</p>
    </div>
    <Switch.Root class="bits-switch" aria-label={title} checked={features?.[key] ?? false} disabled={!features || saving} onCheckedChange={checked => void save(key, checked)}>
      <Switch.Thumb class="bits-switch-thumb" />
    </Switch.Root>
  </div>
{/snippet}

<Tabs.Content value="downloads" class="settings-sections">
  <section class="settings-section">
    <h3 class="settings-section-title">Folder profil aktif</h3>
    <div class="setting-list">
      <div class="setting-item">
        <span class="setting-item-desc path">{activeId ? directory || "Folder belum tersedia" : "Belum ada profil aktif"}</span>
        <button class="btn btn-secondary btn-xs" type="button" disabled={!activeId} onclick={changeDirectory}>Pilih folder</button>
      </div>
    </div>
  </section>
  <section class="settings-section">
    <div>
      <h3 class="settings-section-title">Pengelompokan otomatis</h3>
      <p class="settings-section-desc">Berlaku untuk unduhan baru di semua profil.</p>
    </div>
    <div class="setting-list">
      {@render toggle("sortChatDownloads", "Folder per chat", "Gunakan nama chat yang terbuka. Pilihan ini didahulukan jika keduanya aktif.")}
      {@render toggle("sortDownloads", "Folder per jenis berkas", "Pisahkan dokumen, gambar, video, audio, arsip, dan berkas lainnya.")}
    </div>
  </section>
</Tabs.Content>

<Tabs.Content value="performance" class="settings-sections">
  <section class="settings-section">
    <h3 class="settings-section-title">Memori dan penyimpanan</h3>
    <div class="setting-list">
      {@render toggle("unloadIdle", "Hentikan profil tidak aktif", "Setelah 15 menit, profil di latar ditutup untuk menghemat RAM. Notifikasi berhenti sampai tab dibuka lagi.")}
      {@render toggle("autoCleanupCache", "Bersihkan cache lama otomatis", "Saat aplikasi dibuka, hapus cache yang berusia lebih dari 30 hari tanpa menghapus sesi login.")}
    </div>
  </section>
  <section class="settings-section">
    <div>
      <h3 class="settings-section-title">WebView2</h3>
      <p class="settings-section-desc">Mulai ulang aplikasi untuk menerapkan perubahan ke semua profil.</p>
    </div>
    <div class="setting-list">
      {@render toggle("disableGpu", "Matikan akselerasi GPU", "Gunakan jika tampilan kosong atau bermasalah saat memakai akselerasi grafis.")}
      {@render toggle("processPerSite", "Satu proses per situs", "Satukan halaman dari situs yang sama dalam satu proses per profil.")}
    </div>
  </section>
</Tabs.Content>

<Tabs.Content value="system" class="settings-sections">
  <section class="settings-section">
    <h3 class="settings-section-title">Saat aplikasi dibuka</h3>
    <div class="setting-list">
      {@render toggle("startInTray", "Mulai di tray", "Jalankan WhatsGUI tanpa membuka jendela. Klik ikon WhatsGUI di tray untuk menampilkannya.")}
    </div>
  </section>
  <section class="settings-section">
    <label class="settings-section-title" for="show-shortcut">Pintasan global</label>
    <p class="setting-item-desc">Tampilkan jendela dari aplikasi lain. Kosongkan untuk mematikan pintasan.</p>
    <input id="show-shortcut" class="modal-input" disabled={!features || saving} value={features?.showShortcut ?? ""} placeholder="CmdOrCtrl+Shift+W" onchange={e => save("showShortcut", e.currentTarget.value.trim())} />
  </section>
  <section class="settings-section">
    <label class="settings-section-title" for="proxy">Proxy WebView2</label>
    <p class="setting-item-desc">Gunakan host:port, HTTP, HTTPS, atau SOCKS5. Kosongkan untuk mengikuti Windows. Mulai ulang aplikasi setelah mengubah proxy.</p>
    <input id="proxy" class="modal-input" disabled={!features || saving} value={features?.proxy ?? ""} placeholder="socks5://127.0.0.1:1080" onchange={e => save("proxy", e.currentTarget.value.trim())} />
  </section>
</Tabs.Content>

{#if error && ["downloads", "performance", "system"].includes(tab)}
  <p class="status-badge error" role="alert">{error}</p>
{/if}

<style>
  .path { overflow-wrap: anywhere; user-select: text; }
</style>
