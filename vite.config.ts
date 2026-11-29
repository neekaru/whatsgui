import fs from "node:fs";
import path from "node:path";
import { defineConfig, type Plugin } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

function modernMonacoLocalPlugin(): Plugin {
  const monacoDistDir = path.resolve("node_modules/modern-monaco/dist");
  const typescriptPath = path.resolve("node_modules/typescript/lib/typescript.js");
  const rewriteRelativeMjs = (text: string) =>
    text.replace(/(["'])(\.\.?\/[^"']+)\.mjs\1/g, "$1$2.js$1");

  const fileMap: Record<string, { src: string; transform?: (text: string) => string }> = {
    "editor-core.js": {
      src: path.join(monacoDistDir, "editor-core.mjs"),
      transform: rewriteRelativeMjs,
    },
    "editor-worker-main.js": {
      src: path.join(monacoDistDir, "editor-worker-main.mjs"),
      transform: rewriteRelativeMjs,
    },
    "editor-worker.js": {
      src: path.join(monacoDistDir, "editor-worker.mjs"),
    },
    "cache.js": {
      src: path.join(monacoDistDir, "cache.mjs"),
      transform: rewriteRelativeMjs,
    },
    "util.js": {
      src: path.join(monacoDistDir, "util.mjs"),
    },
    "typescript.js": {
      src: typescriptPath,
      transform: (text) =>
        text.replace(/\/\/# sourceMappingURL=.*$/m, "") + "\nexport default ts;\n",
    },
    "lsp/index.js": {
      src: path.join(monacoDistDir, "lsp/index.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/client.js": {
      src: path.join(monacoDistDir, "lsp/client.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/html/setup.js": {
      src: path.join(monacoDistDir, "lsp/html/setup.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/html/worker.js": {
      src: path.join(monacoDistDir, "lsp/html/worker.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/css/setup.js": {
      src: path.join(monacoDistDir, "lsp/css/setup.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/css/worker.js": {
      src: path.join(monacoDistDir, "lsp/css/worker.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/json/setup.js": {
      src: path.join(monacoDistDir, "lsp/json/setup.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/json/worker.js": {
      src: path.join(monacoDistDir, "lsp/json/worker.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/typescript/setup.js": {
      src: path.join(monacoDistDir, "lsp/typescript/setup.mjs"),
      transform: rewriteRelativeMjs,
    },
    "lsp/typescript/libs.js": {
      src: path.join(monacoDistDir, "lsp/typescript/libs.mjs"),
    },
    "lsp/typescript/worker.js": {
      src: path.join(monacoDistDir, "lsp/typescript/worker.mjs"),
      // Web Workers cannot use HTML import maps, so resolve typescript relatively.
      transform: (text) =>
        rewriteRelativeMjs(text).replace('from "typescript";', 'from "../../typescript.js";'),
    },
  };

  const cache = new Map<string, string>();
  const readAsset = (name: string) => {
    const cached = cache.get(name);
    if (cached !== undefined) return cached;
    const entry = fileMap[name];
    if (!entry) return null;
    const raw = fs.readFileSync(entry.src, "utf8");
    const out = entry.transform ? entry.transform(raw) : raw;
    cache.set(name, out);
    return out;
  };

  return {
    name: "modern-monaco-local",
    configureServer(server) {
      server.middlewares.use("/monaco", (req, res, next) => {
        const name = (req.url ?? "").replace(/^\/+/, "").split("?")[0] ?? "";
        const content = readAsset(name);
        if (content === null) return next();
        res.setHeader("Content-Type", "text/javascript; charset=utf-8");
        res.end(content);
      });
    },
    generateBundle() {
      for (const name of Object.keys(fileMap)) {
        const content = readAsset(name);
        if (content !== null) {
          this.emitFile({
            type: "asset",
            fileName: `monaco/${name}`,
            source: content,
          });
        }
      }
    },
  };
}

export default defineConfig({
  plugins: [svelte(), modernMonacoLocalPlugin()],
  server: {
    host: "127.0.0.1",
    // The app loads this address during `mygo dev` (devUrl in mygo.json).
    port: 5173,
    strictPort: true,
    // The development app and the packaged builds are not the page's.
    watch: { ignored: ["**/.mygo/**", "**/build/**"] },
  },
});
