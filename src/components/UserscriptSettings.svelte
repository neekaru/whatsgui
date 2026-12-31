<script lang="ts">
  import { onMount } from "svelte";
  import { Switch } from "bits-ui";
  import { Check, CodeXml, FolderOpen, Pencil, Plus, RefreshCw, RotateCw, Trash, Upload } from "@lucide/svelte";
  import { Workspace, events, type Userscript } from "../lib/mygo";

  interface Props {
    hasActiveProfile: boolean;
    onReloadActive: () => Promise<void> | void;
  }

  let { hasActiveProfile, onReloadActive }: Props = $props();

  const TEMPLATE = `// ==UserScript==
// @name         Skrip Baru
// @version      1.0.0
// @description  Skrip kustom untuk WhatsApp Web
// @match        https://web.whatsapp.com/*
// ==/UserScript==

(() => {
  // Tulis kode JavaScript Anda di sini
  console.log("Userscript WhatsApp GUI aktif!");
  })();
`;

  const CATALOGUE = [
    {
      id: "undo-send.user.js",
      label: "Batalkan Kirim",
      description: "Menahan pesan yang dikirim dengan Enter selama 5 detik agar masih bisa dibatalkan.",
    },
    {
      id: "privacy-blur.user.js",
      label: "Blur Privasi Otomatis",
      description: "Memburamkan daftar chat dan header secara otomatis, tanpa tombol atau pintasan.",
    },
    {
      id: "focus-mode.user.js",
      label: "Mode Fokus",
      description: "Memburamkan nama dan pratinjau di daftar chat; baris yang disorot dan percakapan aktif tetap terbaca.",
    },
    {
      id: "hide-muted-status.user.js",
      label: "Sembunyikan Status Bisu",
      description: "Menyembunyikan bagian Pembaruan Dibisukan di tab Status WhatsApp.",
    },
    {
      id: "compact-chat-list.user.js",
      label: "Daftar Chat Ringkas",
      description: "Mempersempit panel daftar chat menjadi 280 piksel agar area percakapan lebih lega.",
    },
    {
      id: "webrtc-shield.user.js",
      label: "Perisai WebRTC",
      description: "Menyamarkan alamat IP lokal dan publik pada kandidat ICE WebRTC.",
    },
    {
      id: "privacy-blur-toggle.user.js",
      label: "Tombol Blur Privasi",
      description: "Menambah tombol dan pintasan Alt+B untuk memburamkan daftar chat serta header.",
    },
    {
      id: "wa-audio-stickers.user.js",
      label: "Stiker Audio",
      description: "Menambah pilihan stiker audio saat membuat stiker di WhatsApp Web.",
    },
  ] as const;

  let scripts = $state<Userscript[]>([]);
  let dir = $state("");
  let loading = $state(true);
  let busy = $state(false);
  let error = $state("");
  let status = $state("");
  let needsReload = $state(false);
  let editingId = $state<string | null>(null);
  let editingFilename = $state("");
  let editorCode = $state("");

  const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

  function showStatus(msg: string) {
    status = msg;
    setTimeout(() => {
      if (status === msg) status = "";
    }, 4000);
  }

  async function refresh() {
    error = "";
    try {
      const [list, folder] = await Promise.all([
        Workspace.userscripts(),
        Workspace.userscriptsDirectory(),
      ]);
      scripts = list;
      if (folder) dir = folder;
    } catch (e) {
      error = reason(e);
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    const off = events.userscriptsChanged.on((list) => {
      scripts = list;
    });
    void refresh();
    return off;
  });

  async function runAction(fn: () => Promise<void>) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await fn();
    } catch (e) {
      error = reason(e);
    } finally {
      busy = false;
    }
  }

  function startCreate() {
    error = "";
    status = "";
    editingId = "";
    editingFilename = "skrip-baru.user.js";
    editorCode = TEMPLATE;
  }

  function startEdit(script: Userscript) {
    error = "";
    status = "";
    editingId = script.id;
    editingFilename = script.id;
    editorCode = script.code;
  }

  function cancelEdit() {
    editingId = null;
    editingFilename = "";
    editorCode = "";
    error = "";
  }

  async function saveEditor(e?: SubmitEvent) {
    e?.preventDefault();
    if (editingId === null) return;
    const isUpdate = editingId !== "";
    const targetId = editingId;
    const filename = editingFilename.trim();
    if (!isUpdate && !filename) {
      error = "Nama berkas userscript tidak boleh kosong.";
      return;
    }
    await runAction(async () => {
      scripts = isUpdate
        ? await Workspace.saveUserscript(targetId, editorCode)
        : await Workspace.createUserscript(filename, editorCode);
      editingId = null;
      editingFilename = "";
      editorCode = "";
      if (isUpdate) needsReload = true;
      showStatus("Userscript berhasil disimpan & diterapkan.");
    });
  }

  async function importFiles() {
    await runAction(async () => {
      const prevCount = scripts.length;
      scripts = await Workspace.importUserscripts();
      if (scripts.length > prevCount) {
        showStatus("Userscript berhasil diimpor & diaktifkan.");
      }
    });
  }

  async function toggleScript(script: Userscript, nextEnabled: boolean) {
    await runAction(async () => {
      scripts = await Workspace.setUserscriptEnabled(script.id, nextEnabled);
      if (!nextEnabled) needsReload = true;
      showStatus(
        nextEnabled
          ? `${script.name} diaktifkan.`
          : `${script.name} dinonaktifkan.`,
      );
    });
  }

  async function removeScript(script: Userscript) {
    await runAction(async () => {
      scripts = await Workspace.deleteUserscript(script.id);
      needsReload = true;
      showStatus(`${script.name} dihapus.`);
    });
  }

  async function installExample(id: string, label: string) {
    if (scripts.some((script) => script.id === id)) return;
    await runAction(async () => {
      scripts = await Workspace.installExampleUserscript(id);
      showStatus(`${label} berhasil dipasang & diaktifkan.`);
    });
  }

  async function openFolder() {
    await runAction(async () => {
      await Workspace.openUserscriptsDirectory();
    });
  }

  async function reloadActiveTab() {
    await runAction(async () => {
      await onReloadActive();
      needsReload = false;
      showStatus("Tab aktif dimuat ulang.");
    });
  }
</script>

<div class="settings-sections" aria-label="Pengaturan Userscript">
  <div class="userscripts-toolbar">
    <div class="userscripts-actions-left">
      <button class="btn btn-primary btn-xs" type="button" onclick={importFiles} disabled={busy}>
        <Upload size={13} />
        <span>Impor (.user.js)</span>
      </button>
      <button class="btn btn-secondary btn-xs" type="button" onclick={startCreate} disabled={busy}>
        <Plus size={13} />
        <span>Buat Skrip</span>
      </button>
    </div>

    <div class="userscripts-actions-right">
      <button class="btn btn-secondary btn-icon-only" type="button" onclick={openFolder} disabled={busy} title="Buka folder userscript di Explorer" aria-label="Buka folder userscript">
        <FolderOpen size={15} strokeWidth={1.9} />
      </button>
      <button class="btn btn-secondary btn-icon-only" type="button" onclick={() => void refresh()} disabled={busy} aria-label="Muat ulang daftar userscript" title="Muat ulang daftar">
        <RefreshCw size={15} strokeWidth={1.9} />
      </button>
    </div>
  </div>

  {#if dir}
    <p class="userscripts-dir-hint" title={dir}>
      Folder: <code>{dir}</code>
    </p>
  {/if}

  {#if editingId !== null}
    <form class="settings-section userscript-editor-card" onsubmit={saveEditor}>
      <div class="userscript-editor-header">
        <div class="userscript-editor-title-group">
          <CodeXml size={15} strokeWidth={2} />
          <h3 class="settings-section-title">{editingId === "" ? "Buat Userscript Baru" : "Edit Userscript"}</h3>
        </div>
        <span class="userscript-editor-shortcut">Ctrl+S untuk simpan</span>
      </div>

      <div class="userscript-filename-row">
        <label for="userscript-filename-input" class="form-label">Nama Berkas</label>
        {#if editingId === ""}
          <div class="userscript-filename-field">
            <input
              id="userscript-filename-input"
              class="modal-input userscript-filename-input"
              bind:value={editingFilename}
              placeholder="nama-skrip.user.js"
              maxlength="80"
              spellcheck="false"
              autocomplete="off"
              disabled={busy}
              required
            />
            <span class="prop-hint">Otomatis dinormalisasi ke <code>.user.js</code> / <code>.js</code></span>
          </div>
        {:else}
          <div class="userscript-filename-readonly">
            <code>{editingId}</code>
          </div>
        {/if}
      </div>

      {#await import("./UserscriptEditor.svelte")}
        <div class="monaco-shell">
          <div class="monaco-loading">
            <span class="loading-spinner"></span>
            <span>Memuat editor Monaco…</span>
          </div>
        </div>
      {:then { default: UserscriptEditor }}
        <UserscriptEditor
          bind:value={editorCode}
          disabled={busy}
          onSave={() => void saveEditor()}
        />
      {:catch e}
        <div class="status-badge error" role="alert">Gagal memuat editor: {reason(e)}</div>
      {/await}

      <div class="settings-editor-footer">
        <span class="prop-hint">Mendukung header <code>// ==UserScript==</code> (<code>@name</code>, <code>@version</code>, <code>@match</code>).</span>
        <div class="prop-actions-right">
          <button class="btn btn-secondary btn-sm" type="button" onclick={cancelEdit} disabled={busy}>
            Batal
          </button>
          <button class="btn btn-primary btn-sm" type="submit" disabled={busy}>
            {busy ? "Menyimpan…" : "Simpan & Terapkan"}
          </button>
        </div>
      </div>
    </form>
  {:else if loading}
    <div class="loading-state">
      <p>Memuat daftar userscript…</p>
    </div>
  {:else}
    {#if scripts.length === 0}
      <section class="settings-section">
        <div class="settings-section-head">
          <div>
            <h3 class="settings-section-title">Belum Ada Userscript</h3>
            <p class="settings-section-desc">
              Tambahkan skrip kustom untuk <code>https://web.whatsapp.com/*</code> lewat impor berkas atau editor, atau pilih dari katalog di bawah.
            </p>
          </div>
        </div>
      </section>
    {:else}
      <div class="userscripts-list">
        {#each scripts as script (script.id)}
          <div class="userscript-row">
            <Switch.Root
              class="bits-switch"
              checked={script.enabled}
              disabled={busy}
              aria-label={`Aktifkan ${script.name}`}
              onCheckedChange={(checked) => void toggleScript(script, checked)}
            >
              <Switch.Thumb class="bits-switch-thumb" />
            </Switch.Root>

            <div class="userscript-info">
              <div class="userscript-title-row">
                <span class="userscript-name">{script.name}</span>
                {#if script.version}
                  <span class="userscript-badge">v{script.version}</span>
                {/if}
                {#if !script.matchesApp}
                  <span class="userscript-badge userscript-badge-warn" title="Pola @match tidak mencakup web.whatsapp.com">Tidak cocok</span>
                {/if}
              </div>
              {#if script.description}
                <p class="userscript-desc">{script.description}</p>
              {/if}
              <div class="userscript-meta">
                <code>{script.id}</code>
                {#if script.author}
                  <span>· oleh {script.author}</span>
                {/if}
              </div>
            </div>

            <div class="userscript-controls">
              <button class="btn btn-secondary btn-icon-only" type="button" onclick={() => startEdit(script)} disabled={busy} title="Edit skrip" aria-label={`Edit ${script.name}`}>
                <Pencil size={14} strokeWidth={1.9} />
              </button>
              <button class="btn btn-secondary btn-icon-only userscript-delete-btn" type="button" onclick={() => void removeScript(script)} disabled={busy} title="Hapus skrip" aria-label={`Hapus ${script.name}`}>
                <Trash size={14} strokeWidth={1.9} />
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}

    <section class="settings-section" aria-labelledby="userscript-catalogue-title">
      <div class="settings-section-head">
        <div>
          <h3 id="userscript-catalogue-title" class="settings-section-title">Katalog Userscript</h3>
          <p class="settings-section-desc">
            Skrip siap pakai untuk WhatsApp Web. Skrip yang sudah terpasang tidak ditimpa; edit atau hapus lewat daftar di atas.
          </p>
        </div>
      </div>
      <div class="userscript-catalogue">
        {#each CATALOGUE as item (item.id)}
          {@const installed = scripts.some((script) => script.id === item.id)}
          <div class="userscript-catalogue-card" class:installed>
            <div class="userscript-catalogue-body">
              <div class="userscript-catalogue-title">
                <span>{item.label}</span>
                {#if installed}
                  <span class="userscript-catalogue-badge">Terpasang</span>
                {/if}
              </div>
              <p class="userscript-catalogue-desc">{item.description}</p>
              <code class="userscript-catalogue-file" title={item.id}>{item.id}</code>
            </div>
            <button
              class="btn btn-secondary btn-xs"
              type="button"
              onclick={() => void installExample(item.id, item.label)}
              disabled={busy || installed}
              aria-label={installed ? `${item.label} sudah terpasang` : `Pasang ${item.label}`}
            >
              {#if installed}
                <Check size={12} strokeWidth={2.3} />
                <span>Terpasang</span>
              {:else}
                <Plus size={12} strokeWidth={2.3} />
                <span>Pasang</span>
              {/if}
            </button>
          </div>
        {/each}
      </div>
    </section>
  {/if}

  {#if needsReload && hasActiveProfile}
    <div class="info-alert userscripts-reload-alert">
      <p>Muat ulang tab aktif agar perubahan skrip bersih sepenuhnya.</p>
      <button class="btn btn-secondary btn-xs" type="button" onclick={reloadActiveTab} disabled={busy}>
        <RotateCw size={12} />
        <span>Muat Ulang</span>
      </button>
    </div>
  {/if}

  {#if status}
    <div class="status-badge success" role="status">
      <Check size={12} strokeWidth={2.3} />
      <span>{status}</span>
    </div>
  {/if}

  {#if error}
    <div class="status-badge error" role="alert">
      <span>{error}</span>
    </div>
  {/if}
</div>

<style>
  .userscript-catalogue {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    gap: 8px;
  }

  .userscript-catalogue-card {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 10px;
    min-width: 0;
    padding: 10px;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--panel-2);
  }

  .userscript-catalogue-card.installed {
    opacity: 0.78;
  }

  .userscript-catalogue-body {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }

  .userscript-catalogue-title {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    color: var(--fg);
    font-size: 12.5px;
    font-weight: 600;
  }

  .userscript-catalogue-badge {
    padding: 1px 6px;
    border: 1px solid var(--accent);
    border-radius: 999px;
    background: var(--accent-light);
    color: var(--accent);
    font-size: 10px;
    font-weight: 600;
  }

  .userscript-catalogue-desc {
    margin: 0;
    color: var(--fg-muted);
    font-size: 11.5px;
    line-height: 1.4;
  }

  .userscript-catalogue-file {
    overflow: hidden;
    color: var(--fg-subtle);
    font-size: 10.5px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .userscript-catalogue-card button {
    align-self: flex-start;
  }
</style>
