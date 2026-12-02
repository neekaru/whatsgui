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
    await runAction(async () => {
      const existed = scripts.some((s) => s.id === id);
      scripts = await Workspace.installExampleUserscript(id);
      if (existed) needsReload = true;
      showStatus(
        existed
          ? `Contoh userscript (${label}) diperbarui. Muat ulang tab untuk menerapkan.`
          : `Contoh userscript (${label}) berhasil dipasang & diaktifkan.`,
      );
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
  {:else if scripts.length === 0}
    <section class="settings-section">
      <div class="settings-section-head">
        <div>
          <h3 class="settings-section-title">Belum Ada Userscript</h3>
          <p class="settings-section-desc">
            Tambahkan skrip kustom untuk <code>https://web.whatsapp.com/*</code> lewat impor berkas, editor, atau pasang contoh bawaan.
          </p>
        </div>
      </div>
      <div class="settings-inline-actions">
        <button class="btn btn-primary btn-xs" type="button" onclick={() => void installExample("wa-audio-stickers.user.js", "Stiker Audio")} disabled={busy}>
          Pasang Contoh: Stiker Audio
        </button>
        <button class="btn btn-secondary btn-xs" type="button" onclick={() => void installExample("privacy-blur-toggle.user.js", "Privacy Blur")} disabled={busy}>
          Pasang Contoh: Privacy Blur
        </button>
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

    <div class="userscripts-example-bar">
      <span>Contoh bawaan:</span>
      <div class="userscripts-actions-right">
        <button class="btn btn-secondary btn-xs" type="button" onclick={() => void installExample("wa-audio-stickers.user.js", "Stiker Audio")} disabled={busy}>
          {scripts.some((s) => s.id === "wa-audio-stickers.user.js") ? "Perbarui Stiker Audio" : "Stiker Audio"}
        </button>
        <button class="btn btn-secondary btn-xs" type="button" onclick={() => void installExample("privacy-blur-toggle.user.js", "Privacy Blur")} disabled={busy}>
          {scripts.some((s) => s.id === "privacy-blur-toggle.user.js") ? "Perbarui Privacy Blur" : "Privacy Blur"}
        </button>
      </div>
    </div>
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
