<script lang="ts">
  import { Search } from "@lucide/svelte";
  import { Workspace, type ExportHit } from "../lib/mygo";

  let { hasActiveProfile }: { hasActiveProfile: boolean } = $props();
  let query = $state("");
  let hits = $state<ExportHit[]>([]);
  let message = $state("");
  let busy = $state(false);

  async function exportChats(all: boolean) {
    busy = true;
    message = "";
    try {
      if (all) await Workspace.exportAllChats();
      else await Workspace.exportCurrentChat();
      message = all ? "Ekspor massal diminta. Biarkan profil terbuka selama proses berjalan." : "Permintaan ekspor dikirim ke profil aktif.";
    } catch (e) {
      message = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  async function search(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !query.trim()) return;
    busy = true;
    message = "";
    hits = [];
    try {
      hits = await Workspace.searchExports(query.trim());
      if (!hits.length) message = "Tidak ada hasil.";
    } catch (e) {
      message = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<section class="settings-section">
  <div>
    <h3 class="settings-section-title">Ekspor chat</h3>
    <p class="settings-section-desc">Simpan pesan yang dimuat di profil aktif sebagai teks lokal. Ekspor massal membuka hingga 100 chat di daftar dan dapat menandainya sebagai dibaca.</p>
  </div>
  <div class="settings-inline-actions">
    <button type="button" class="btn btn-primary" disabled={busy || !hasActiveProfile} onclick={() => exportChats(false)}>Ekspor chat aktif</button>
    <button type="button" class="btn btn-secondary" disabled={busy || !hasActiveProfile} onclick={() => exportChats(true)}>Ekspor massal</button>
  </div>
</section>

<section class="settings-section">
  <div>
    <h3 class="settings-section-title">Cari di arsip</h3>
    <p class="settings-section-desc">Tampilkan hingga 100 baris dari semua profil.</p>
  </div>
  <form onsubmit={search} role="search">
    <input type="search" class="modal-input" aria-label="Cari di arsip chat" placeholder="Kata kunci" bind:value={query} disabled={busy} />
    <button class="btn btn-secondary" type="submit" disabled={busy || !query.trim()}><Search size={14} /> Cari</button>
  </form>
  {#if message}<p role="status" class="settings-section-desc">{message}</p>{/if}
  {#if hits.length}
    <ul class="setting-list">
      {#each hits as hit}
        <li class="setting-item"><div class="setting-item-info">
          <strong class="setting-item-label" title={hit.file}>{hit.chat}</strong>
          <span class="setting-item-desc">{hit.line}</span>
        </div></li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  form { display: flex; align-items: center; gap: 8px; }
  input { min-width: 0; }
  ul { margin: 0; padding: 0; overflow-wrap: anywhere; user-select: text; }
</style>
