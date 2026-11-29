<script lang="ts">
  import { Dialog } from "bits-ui";
  import { Copy, CopyCheck, FolderOpen, X } from "@lucide/svelte";
  import { fileKind, formatBytes } from "../lib/downloads";
  import type { DownloadItem } from "../lib/mygo";

  interface Props {
    open: boolean;
    downloads: DownloadItem[];
    downloadDir: string;
    previews: Record<string, string>;
    copiedId: string;
    hasActiveProfile: boolean;
    onClose: () => void;
    onCopyPath: (id: string, path: string) => void;
    onShowFolder: (id: string) => void;
    onOpenFile: (id: string) => void;
    onChangeDefaultDir: () => void;
  }

  let {
    open = $bindable(),
    downloads,
    downloadDir,
    previews,
    copiedId,
    hasActiveProfile,
    onClose,
    onCopyPath,
    onShowFolder,
    onOpenFile,
    onChangeDefaultDir,
  }: Props = $props();
</script>

<Dialog.Root
  bind:open
  onOpenChange={(nextOpen) => {
    if (!nextOpen) onClose();
  }}
>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-backdrop" />
    <Dialog.Content class="modal modal-lg" aria-labelledby="downloads-title">
      <div class="modal-header">
        <div class="modal-header-info">
          <div class="downloads-header-meta">
            <Dialog.Title id="downloads-title" class="modal-title">Daftar Unduhan</Dialog.Title>
            <p class="modal-subtitle" title={downloadDir}>
              Folder default: <code>{downloadDir || "Belum ditentukan"}</code>
            </p>
          </div>
        </div>
        <Dialog.Close
          class="modal-close-btn"
          type="button"
          aria-label="Tutup daftar unduhan"
          title="Tutup (Esc)"
        >
          <X size={14} strokeWidth={2} />
        </Dialog.Close>
      </div>

      <div class="modal-body">
        {#if downloads.length === 0}
          <div class="info-alert">
            <p>Belum ada berkas yang diunduh pada sesi ini.</p>
          </div>
        {:else}
          <div class="downloads-list">
            {#each downloads as item (item.id)}
              {@const kind = fileKind(item.name)}
              {@const thumb = previews[item.id]}
              <div class="download-row">
                <div class="download-thumb">
                  {#if thumb}
                    <img src={thumb} alt={item.name} class="download-thumb-img" />
                  {:else}
                    <div class="file-type-tile tone-{kind.tone}">{kind.badge}</div>
                  {/if}
                </div>
                <div class="download-row-info">
                  <div class="download-row-top">
                    <span class="download-row-name" title={item.name}>{item.name}</span>
                    <span class="download-state-pill state-{item.state}">
                      {#if item.state === "active"}
                        Mengunduh… · {formatBytes(item.received)}
                      {:else if item.state === "done"}
                        Selesai · {formatBytes(item.received)}
                      {:else}
                        Gagal
                      {/if}
                    </span>
                    <span class="download-profile-tag">{item.profileName}</span>
                  </div>
                  {#if item.path}
                    <div class="download-row-path" title={item.path}>
                      <code>{item.path}</code>
                    </div>
                  {/if}
                  {#if item.error}
                    <div class="download-row-error">{item.error}</div>
                  {/if}
                </div>
                <div class="download-row-actions">
                  {#if item.path}
                    <button
                      class="btn btn-secondary btn-xs btn-icon-only"
                      type="button"
                      onclick={() => onCopyPath(item.id, item.path)}
                      title={copiedId === item.id ? "Tersalin" : "Salin path"}
                      aria-label="Salin path"
                    >
                      {#if copiedId === item.id}
                        <CopyCheck size={12} />
                      {:else}
                        <Copy size={12} />
                      {/if}
                    </button>
                    <button
                      class="btn btn-secondary btn-xs btn-icon-only"
                      type="button"
                      onclick={() => onShowFolder(item.id)}
                      title="Tampilkan di folder"
                      aria-label="Tampilkan di folder"
                    >
                      <FolderOpen size={12} />
                    </button>
                  {/if}
                  {#if item.state === "done"}
                    <button class="btn btn-primary btn-xs" type="button" onclick={() => onOpenFile(item.id)}>
                      Buka
                    </button>
                  {/if}
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="modal-footer">
        {#if hasActiveProfile}
          <button class="btn btn-secondary" type="button" onclick={onChangeDefaultDir}>
            <FolderOpen size={13} />
            <span>Ubah Folder Default…</span>
          </button>
        {/if}
        <div class="modal-footer-btns">
          <Dialog.Close class="btn btn-primary" type="button">
            Tutup
          </Dialog.Close>
        </div>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
