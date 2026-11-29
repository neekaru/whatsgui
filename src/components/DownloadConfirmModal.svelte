<script lang="ts">
  import { Dialog } from "bits-ui";
  import { FolderOpen, X } from "@lucide/svelte";
  import { fileKind } from "../lib/downloads";
  import type { DownloadPrompt } from "../lib/mygo";

  interface Props {
    prompt: DownloadPrompt;
    name: string;
    previewPath: string;
    busy: boolean;
    nameField?: HTMLInputElement;
    onPickFolder: () => void;
    onReply: (accept: boolean) => void;
  }

  let {
    prompt,
    name = $bindable(),
    previewPath,
    busy,
    nameField = $bindable(),
    onPickFolder,
    onReply,
  }: Props = $props();

  const kind = $derived(fileKind(name.trim() || prompt.name));
</script>

<Dialog.Root
  open={true}
  onOpenChange={(open) => {
    if (!open && !busy) onReply(false);
  }}
>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-backdrop" />
    <Dialog.Content class="modal modal-sm" aria-labelledby="download-confirm-title">
      <div class="modal-header">
        <div class="modal-header-info">
          <div>
            <Dialog.Title id="download-confirm-title" class="modal-title">Konfirmasi Unduhan</Dialog.Title>
            <p class="modal-subtitle">
              Dari profil <strong>{prompt.profileName || "WhatsApp"}</strong> · {prompt.source}
            </p>
          </div>
        </div>
        <button
          class="modal-close-btn"
          type="button"
          onclick={() => onReply(false)}
          disabled={busy}
          aria-label="Batalkan unduhan"
          title="Batal (Esc)"
        >
          <X size={14} strokeWidth={2} />
        </button>
      </div>

      <form onsubmit={(e) => { e.preventDefault(); onReply(true); }}>
        <div class="modal-body download-confirm-body">
          <div class="download-file-preview-card">
            <div class="file-type-tile tone-{kind.tone}">{kind.badge}</div>
            <div class="download-file-preview-meta">
              <div class="download-file-preview-name" title={name.trim() || prompt.name}>
                {name.trim() || prompt.name}
              </div>
              <div class="download-file-preview-sub">{kind.label} · Siap diunduh</div>
            </div>
          </div>

          <div class="form-group">
            <label for="download-file-name" class="form-label">Nama Berkas</label>
            <input
              id="download-file-name"
              class="modal-input"
              bind:this={nameField}
              bind:value={name}
              maxlength="200"
              autocomplete="off"
              disabled={busy}
              required
            />
          </div>

          <div class="form-group">
            <div class="download-path-label-row">
              <span class="form-label">Path Penyimpanan</span>
              <button
                class="btn btn-secondary btn-xs"
                type="button"
                onclick={onPickFolder}
                disabled={busy}
              >
                <FolderOpen size={12} />
                <span>Ubah Folder…</span>
              </button>
            </div>
            <div class="download-path-box" title={previewPath}>
              <code>{previewPath}</code>
            </div>
          </div>
        </div>

        <div class="modal-footer">
          <div class="modal-footer-btns">
            <button class="btn btn-secondary" type="button" onclick={() => onReply(false)} disabled={busy}>
              Batal
            </button>
            <button class="btn btn-primary" type="submit" disabled={busy}>
              {busy ? "Memproses…" : "Unduh"}
            </button>
          </div>
        </div>
      </form>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
