<script lang="ts">
  import { Check } from "@lucide/svelte";
  import "vanilla-colorful/hex-color-picker.js";
  import type { Tab } from "../lib/mygo";
  import { setWidgetColor, useDarkInk, widgetColors } from "../lib/widgetColors.svelte";

  let { profile }: { profile: Tab } = $props();
  const palette = [
    ["Batu", "#334155"], ["Laut", "#155e75"], ["Giok", "#116353"], ["Biru", "#2552a0"],
    ["Anggur", "#753451"], ["Terakota", "#a4432a"], ["Madu", "#ffd38c"], ["Mint", "#a7ead8"],
  ] as const;
  const color = $derived(widgetColors[profile.id] ?? "");
  let draft = $state<string | null>(null);
  const hex = $derived(draft ?? color.toUpperCase());
  const invalid = $derived(hex !== "" && !/^#?[\da-f]{6}$/i.test(hex));

  function choose(value: string) {
    setWidgetColor(profile.id, value.toLowerCase());
    draft = null;
  }
</script>

<section class="settings-section">
  <header class="settings-section-head">
    <div>
      <h3 class="settings-section-title">Warna Widget Profil Aktif</h3>
      <p class="settings-section-desc">Tab dan bilah alat untuk <strong>{profile.name}</strong>. Tema WhatsApp tidak berubah.</p>
    </div>
    <button type="button" class="btn btn-sm" disabled={!color && !hex} onclick={() => choose("")}>Reset</button>
  </header>
  <div class="widget-colors">
    <hex-color-picker
      color={color || "#116353"}
      aria-label="Pilih warna kustom"
      oncolor-changed={(e: CustomEvent<{ value: string }>) => choose(e.detail.value)}
    ></hex-color-picker>
    <div class="widget-palette" role="group" aria-label="Palet warna widget">
      {#each palette as [label, swatch] (swatch)}
        <button
          type="button"
          class="widget-swatch"
          style:background-color={swatch}
          class:dark-ink={useDarkInk(swatch)}
          aria-label={label}
          title={`${label} ${swatch.toUpperCase()}`}
          aria-pressed={color === swatch}
          onclick={() => choose(swatch)}
        >
          {#if color === swatch}<Check size={14} strokeWidth={2.5} />{/if}
        </button>
      {/each}
    </div>
    <label class="widget-custom">
      <span class="widget-sample" style:background-color={color || "var(--panel)"}></span>
      HEX
      <input
        class="modal-input"
        aria-label="Warna widget HEX"
        aria-invalid={invalid}
        aria-describedby={invalid ? "hex-help" : undefined}
        placeholder="#RRGGBB"
        spellcheck="false"
        value={hex}
        oninput={(e) => {
          draft = e.currentTarget.value;
          if (draft && !invalid) setWidgetColor(profile.id, `#${draft.replace(/^#/, "").toLowerCase()}`);
        }}
        onblur={() => { if (!invalid) draft = null; }}
      />
    </label>
  </div>
  {#if invalid}
    <p id="hex-help" class="settings-section-desc" role="status">Gunakan 6 digit HEX, misalnya #116353.</p>
  {/if}
</section>
