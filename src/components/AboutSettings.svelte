<script lang="ts">
  import { ArrowUpRight } from "@lucide/svelte";
  import { Workspace } from "../lib/mygo";

  interface Props {
    appVersion: string;
  }

  let { appVersion }: Props = $props();
  let linkError = $state("");

  const credits = [
    {
      name: "mejia-dev/WhatsApp-Notification-Sound-Changer",
      role: "Referensi & inspirasi implementasi kustomisasi suara notifikasi dan telepon WhatsApp Web.",
      url: "https://github.com/mejia-dev/WhatsApp-Notification-Sound-Changer",
    },
    {
      name: "Shirtep/WA-audio-stickers",
      role: "Adaptasi userscript pembuat Stiker Audio bawaan (PolyForm Noncommercial License 1.0.0 · Copyright Shirtep).",
      url: "https://github.com/Shirtep/WA-audio-stickers",
    },
    {
      name: "shakaran/whatly",
      role: "Referensi fitur multi-akun, watchdog koneksi, aturan notifikasi, tema, dan pemeliharaan profil (port Windows).",
      url: "https://github.com/shakaran/whatly",
    },
    {
      name: "rafatosta/zapzap",
      role: "Referensi ide fitur berbagi layar, pembersih cache, dan pengelolaan profil WhatsApp.",
      url: "https://github.com/rafatosta/zapzap",
    },
    {
      name: "JadlionHD",
      role: "Desain dan pembuatan logo aplikasi WhatsGUI.",
      url: "https://github.com/JadlionHD",
    },
    {
      name: "vinikjkkj/wa-diff",
      role: "Referensi modul internal WhatsApp Web yang membantu riset kontrol volume stiker audio.",
      url: "https://github.com/vinikjkkj/wa-diff",
    },
  ];

  const libraries = [
    {
      name: "MyGo",
      pkg: "github.com/egoist/mygo",
      desc: "Runtime aplikasi desktop Go & WebView2",
      url: "https://github.com/egoist/mygo",
    },
    {
      name: "Svelte 5",
      pkg: "svelte",
      desc: "Framework antarmuka reaktif",
      url: "https://svelte.dev",
    },
    {
      name: "Bits UI",
      pkg: "bits-ui",
      desc: "Primitif komponen UI headless & aksesibel",
      url: "https://www.bits-ui.com",
    },
    {
      name: "Lucide",
      pkg: "@lucide/svelte",
      desc: "Koleksi ikon vektor antarmuka",
      url: "https://lucide.dev",
    },
    {
      name: "Vanilla Colorful",
      pkg: "vanilla-colorful",
      desc: "Pemilih warna tab dan bilah alat",
      url: "https://github.com/web-padawan/vanilla-colorful",
    },
    {
      name: "Modern Monaco",
      pkg: "modern-monaco · tm-grammars · tm-themes",
      desc: "Editor kode Monaco & syntax highlighting Shiki untuk userscript (MIT)",
      url: "https://github.com/esm-dev/modern-monaco",
    },
    {
      name: "Vite",
      pkg: "vite",
      desc: "Build tool & bundler frontend",
      url: "https://vite.dev",
    },
  ];

  async function openLink(e: MouseEvent, url: string) {
    e.preventDefault();
    linkError = "";
    try {
      await Workspace.openExternalURL(url);
    } catch (err) {
      linkError = err instanceof Error ? err.message : String(err);
    }
  }
</script>

<div class="settings-sections" aria-label="Tentang dan Kredit">
  <section class="settings-section">
    <header class="settings-section-head">
      <div class="about-app-head">
        <div class="about-title-row">
          <h3 class="settings-section-title">WhatsGUI</h3>
          <span class="about-version-pill">v{appVersion || "0.1.1"}</span>
        </div>
        <p class="settings-section-desc">
          Klien desktop WhatsApp Web multi-profil untuk Windows dengan notifikasi foto, suara kustom, manajemen unduhan, dan userscript.
        </p>
      </div>
      <a
        class="btn btn-secondary btn-xs about-link-btn"
        href="https://github.com/neekaru/whatsgui"
        onclick={(e) => void openLink(e, "https://github.com/neekaru/whatsgui")}
      >
        <span>GitHub</span>
        <ArrowUpRight size={12} />
      </a>
    </header>
  </section>

  <section class="settings-section">
    <header class="settings-section-head">
      <div>
        <h3 class="settings-section-title">Kredit &amp; Inspirasi</h3>
        <p class="settings-section-desc">Terima kasih kepada proyek sumber terbuka yang menjadi acuan fitur aplikasi ini.</p>
      </div>
    </header>

    <div class="setting-list">
      {#each credits as item (item.url)}
        <div class="setting-item about-row">
          <div class="setting-item-info">
            <span class="setting-item-label">{item.name}</span>
            <p class="setting-item-desc">{item.role}</p>
          </div>
          <a
            class="btn btn-secondary btn-xs about-link-btn"
            href={item.url}
            onclick={(e) => void openLink(e, item.url)}
            title={item.url}
          >
            <span>Buka</span>
            <ArrowUpRight size={12} />
          </a>
        </div>
      {/each}
    </div>
  </section>

  <section class="settings-section">
    <header class="settings-section-head">
      <div>
        <h3 class="settings-section-title">Pustaka &amp; Teknologi</h3>
        <p class="settings-section-desc">Library open-source yang digunakan untuk membangun WhatsGUI.</p>
      </div>
    </header>

    <div class="setting-list">
      {#each libraries as lib (lib.name)}
        <div class="setting-item about-row">
          <div class="setting-item-info">
            <div class="about-lib-title">
              <span class="setting-item-label">{lib.name}</span>
              <code class="about-pkg-tag">{lib.pkg}</code>
            </div>
            <p class="setting-item-desc">{lib.desc}</p>
          </div>
          <a
            class="btn btn-secondary btn-xs about-link-btn"
            href={lib.url}
            onclick={(e) => void openLink(e, lib.url)}
            title={lib.url}
          >
            <span>Situs</span>
            <ArrowUpRight size={12} />
          </a>
        </div>
      {/each}
    </div>
  </section>

  {#if linkError}
    <div class="status-badge error" role="alert">
      <span>{linkError}</span>
    </div>
  {/if}
</div>
