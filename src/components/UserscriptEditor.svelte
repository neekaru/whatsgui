<script lang="ts">
  import { onMount } from "svelte";
  import {
    errors,
    init,
    Workspace,
    type FileSystem,
    type TextmateGrammar,
    type TextmateTheme,
  } from "modern-monaco";
  import githubDark from "tm-themes/themes/github-dark.json";
  import githubLight from "tm-themes/themes/github-light.json";
  import jsGrammar from "tm-grammars/grammars/javascript.json";
  import htmlGrammar from "tm-grammars/grammars/html.json";
  import cssGrammar from "tm-grammars/grammars/css.json";
  import jsonGrammar from "tm-grammars/grammars/json.json";

  type Monaco = Awaited<ReturnType<typeof init>>;
  type StandaloneEditor = ReturnType<Monaco["editor"]["create"]>;
  type TextModel = ReturnType<Monaco["editor"]["createModel"]>;

  const USERSCRIPT_TYPES = `
declare const unsafeWindow: Window & typeof globalThis;

declare const GM_info: {
  readonly script: {
    readonly name: string;
    readonly namespace?: string;
    readonly version?: string;
    readonly description?: string;
    readonly matches: string[];
  };
  readonly scriptHandler: string;
  readonly version: string;
};

declare function GM_addStyle(css: string): HTMLStyleElement;
declare function GM_getValue<T = unknown>(name: string, defaultValue?: T): T;
declare function GM_setValue(name: string, value: unknown): void;
declare function GM_deleteValue(name: string): void;
declare function GM_listValues(): string[];
declare function GM_registerMenuCommand(name: string, callback: () => void, accessKey?: string): number | string;
declare function GM_unregisterMenuCommand(menuCmdId: number | string): void;
declare function GM_openInTab(url: string, options?: boolean | { active?: boolean; insert?: boolean }): void;
declare function GM_notification(details: string | { text: string; title?: string; image?: string; timeout?: number; onclick?: () => void }): void;
declare function GM_setClipboard(data: string, info?: string | { type?: string; mimetype?: string }): void;
declare function GM_xmlhttpRequest(details: {
  method?: "GET" | "POST" | "PUT" | "DELETE" | "HEAD" | "PATCH";
  url: string;
  headers?: Record<string, string>;
  data?: string | FormData | Blob | ArrayBuffer;
  responseType?: "text" | "json" | "blob" | "arraybuffer" | "document";
  timeout?: number;
  onload?: (response: { status: number; statusText: string; responseText: string; response: unknown; responseHeaders: string }) => void;
  onerror?: (error: unknown) => void;
  ontimeout?: () => void;
}): { abort(): void };

declare const GM: {
  readonly info: typeof GM_info;
  addStyle(css: string): Promise<HTMLStyleElement>;
  getValue<T = unknown>(name: string, defaultValue?: T): Promise<T>;
  setValue(name: string, value: unknown): Promise<void>;
  deleteValue(name: string): Promise<void>;
  listValues(): Promise<string[]>;
  xmlHttpRequest: typeof GM_xmlhttpRequest;
};
`.trim();

  const USERSCRIPT_TSCONFIG = JSON.stringify({
    compilerOptions: {
      allowJs: true,
      checkJs: false,
      target: "ESNext",
      module: "ESNext",
      lib: ["ESNext", "DOM", "DOM.Iterable"],
      types: ["./userscript.d.ts"],
    },
  });

  function createMemoryFS(initialFiles: Record<string, string>): FileSystem {
    const encoder = new TextEncoder();
    const decoder = new TextDecoder();
    const files = new Map<string, Uint8Array>();

    const normalize = (raw: string) => {
      const stripped = raw.replace(/^file:\/\//i, "").replace(/\\/g, "/");
      const withSlash = stripped.startsWith("/") ? stripped : `/${stripped}`;
      return withSlash.replace(/\/+/g, "/");
    };

    for (const [k, v] of Object.entries(initialFiles)) {
      files.set(normalize(k), encoder.encode(v));
    }

    const notFound = (name: string) => {
      const NotFoundCtor = errors.NotFound as unknown as new (msg: string) => Error;
      return new NotFoundCtor(name);
    };

    return {
      async copy(source, target) {
        const data = files.get(normalize(source));
        if (!data) throw notFound(source);
        files.set(normalize(target), new Uint8Array(data));
      },
      async createDirectory() {},
      async delete(filename) {
        files.delete(normalize(filename));
      },
      async readDirectory(filename) {
        const dir = normalize(filename);
        const prefix = dir === "/" ? "/" : `${dir.replace(/\/$/, "")}/`;
        const entries: [string, 1][] = [];
        for (const path of files.keys()) {
          if (!path.startsWith(prefix)) continue;
          const rest = path.slice(prefix.length);
          if (!rest.includes("/") && rest.length > 0) {
            entries.push([rest, 1]);
          }
        }
        return entries;
      },
      async readFile(filename) {
        const data = files.get(normalize(filename));
        if (!data) throw notFound(filename);
        return data;
      },
      async readTextFile(filename) {
        const data = files.get(normalize(filename));
        if (!data) throw notFound(filename);
        return decoder.decode(data);
      },
      async rename(oldName, newName) {
        const key = normalize(oldName);
        const data = files.get(key);
        if (!data) throw notFound(oldName);
        files.delete(key);
        files.set(normalize(newName), data);
      },
      async stat(filename) {
        const path = normalize(filename);
        if (path === "/") {
          return { type: 2, ctime: 0, mtime: 0, version: 1, size: 0 };
        }
        const data = files.get(path);
        if (!data) throw notFound(filename);
        return { type: 1, ctime: 0, mtime: 0, version: 1, size: data.byteLength };
      },
      async writeFile(filename, content) {
        files.set(normalize(filename), typeof content === "string" ? encoder.encode(content) : content);
      },
      watch() {
        return () => {};
      },
    };
  }

  interface Props {
    value: string;
    disabled?: boolean;
    ariaLabel?: string;
    onSave?: () => void;
  }

  let {
    value = $bindable(""),
    disabled = false,
    ariaLabel = "Kode userscript JavaScript",
    onSave,
  }: Props = $props();

  let hostEl = $state<HTMLDivElement>();
  let ready = $state(false);
  let loadError = $state("");

  let monacoInstance: Monaco | null = null;
  let editor: StandaloneEditor | null = null;
  let model: TextModel | null = null;
  let widgetHost: HTMLDivElement | null = null;
  let syncingFromModel = false;

  const isDarkTheme = () => {
    const mode = document.documentElement.dataset.theme;
    if (mode === "dark") return true;
    if (mode === "light") return false;
    return window.matchMedia("(prefers-color-scheme: dark)").matches;
  };

  let cachedMonaco: Promise<Monaco> | null = null;
  function getMonaco(): Promise<Monaco> {
    if (!cachedMonaco) {
      const workspace = new Workspace({
        name: "whatsgui-userscript",
        customFS: createMemoryFS({
          "tsconfig.json": USERSCRIPT_TSCONFIG,
          "userscript.d.ts": USERSCRIPT_TYPES,
        }),
      });
      cachedMonaco = init({
        defaultTheme: isDarkTheme() ? "github-dark" : "github-light",
        themes: [githubDark as TextmateTheme, githubLight as TextmateTheme],
        langs: [
          jsGrammar as TextmateGrammar,
          htmlGrammar as TextmateGrammar,
          cssGrammar as TextmateGrammar,
          jsonGrammar as TextmateGrammar,
        ],
        workspace,
        lsp: {
          formatting: {
            tabSize: 2,
            insertSpaces: true,
          },
          typescript: {
            diagnosticsOptions: {
              validate: true,
              codesToIgnore: [2307],
            },
          },
        },
      }).catch((err) => {
        cachedMonaco = null;
        throw err;
      });
    }
    return cachedMonaco;
  }

  function applyTheme() {
    if (!monacoInstance) return;
    monacoInstance.editor.setTheme(isDarkTheme() ? "github-dark" : "github-light");
  }

  onMount(() => {
    let disposed = false;

    const themeObserver = new MutationObserver(applyTheme);
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    media.addEventListener("change", applyTheme);

    void (async () => {
      try {
        const monaco = await getMonaco();
        if (disposed || !hostEl) return;
        monacoInstance = monaco;
        applyTheme();

        const modelUri = monaco.Uri.parse("file:///userscript.user.js");
        monaco.editor.getModel(modelUri)?.dispose();
        model = monaco.editor.createModel(value, "javascript", modelUri);
        // The settings modal clips its content, and its transform would turn
        // Monaco's fixed widgets into modal-relative ones. Render the suggest
        // and hover widgets in a body-level host so they can overflow the
        // editor and still land on the caret.
        if (!widgetHost) {
          widgetHost = document.createElement("div");
          widgetHost.className = "monaco-overflow-host";
          document.body.appendChild(widgetHost);
        }
        editor = monaco.editor.create(hostEl, {
          model,
          theme: isDarkTheme() ? "github-dark" : "github-light",
          ariaLabel,
          automaticLayout: true,
          minimap: { enabled: false },
          fontFamily: "var(--font-mono)",
          fontSize: 12.5,
          lineHeight: 20,
          tabSize: 2,
          insertSpaces: true,
          scrollBeyondLastLine: false,
          wordWrap: "off",
          padding: { top: 8, bottom: 8 },
          readOnly: disabled,
          fixedOverflowWidgets: false,
          overflowWidgetsDomNode: widgetHost,
          quickSuggestions: { other: true, comments: false, strings: true },
          suggestOnTriggerCharacters: true,
          acceptSuggestionOnEnter: "on",
          tabCompletion: "on",
          wordBasedSuggestions: "currentDocument",
          parameterHints: { enabled: true },
          hover: { enabled: true },
          snippetSuggestions: "inline",
          autoClosingBrackets: "always",
          autoClosingQuotes: "always",
          suggest: {
            showKeywords: true,
            showSnippets: true,
            showMethods: true,
            showFunctions: true,
            showConstructors: true,
            showFields: true,
            showVariables: true,
            showClasses: true,
            showInterfaces: true,
            showModules: true,
            showProperties: true,
            showConstants: true,
          },
        });

        model.onDidChangeContent(() => {
          if (!model) return;
          const next = model.getValue();
          if (next !== value) {
            syncingFromModel = true;
            value = next;
            syncingFromModel = false;
          }
        });

        editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
          onSave?.();
        });

        ready = true;
      } catch (err) {
        if (!disposed) {
          loadError = err instanceof Error ? err.message : String(err);
        }
      }
    })();

    return () => {
      disposed = true;
      themeObserver.disconnect();
      media.removeEventListener("change", applyTheme);
      editor?.dispose();
      model?.dispose();
      widgetHost?.remove();
      editor = null;
      model = null;
      widgetHost = null;
    };
  });

  $effect(() => {
    if (!model || syncingFromModel) return;
    if (value !== model.getValue()) {
      model.setValue(value);
    }
  });

  $effect(() => {
    editor?.updateOptions({ readOnly: disabled });
  });
</script>

<div class="monaco-shell">
  {#if loadError}
    <div class="status-badge error" role="alert">
      <span>Gagal memuat editor: {loadError}</span>
    </div>
  {:else}
    {#if !ready}
      <div class="monaco-loading">
        <span class="loading-spinner"></span>
        <span>Memuat editor Monaco…</span>
      </div>
    {/if}
    <div class="monaco-host" class:ready bind:this={hostEl}></div>
  {/if}
</div>
