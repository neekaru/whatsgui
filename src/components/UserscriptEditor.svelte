<script lang="ts">
  interface Props {
    value: string;
    disabled?: boolean;
    ariaLabel?: string;
    onSave?: () => void;
  }

  type TokenKind = "plain" | "comment" | "meta" | "meta-tag" | "string" | "keyword" | "number" | "fn";

  interface Token {
    kind: TokenKind;
    text: string;
  }

  let {
    value = $bindable(""),
    disabled = false,
    ariaLabel = "Kode userscript JavaScript",
    onSave,
  }: Props = $props();

  let textareaEl = $state<HTMLTextAreaElement>();
  let preEl = $state<HTMLPreElement>();
  let gutterEl = $state<HTMLDivElement>();

  const KEYWORDS = new Set([
    "async", "await", "break", "case", "catch", "class", "const", "continue",
    "debugger", "default", "delete", "do", "else", "export", "extends", "false",
    "finally", "for", "function", "if", "import", "in", "instanceof", "let",
    "new", "null", "of", "return", "static", "super", "switch", "this", "throw",
    "true", "try", "typeof", "undefined", "var", "void", "while", "with", "yield",
  ]);

  function tokenizeLineComment(line: string): Token[] {
    const metaBoundary = /^(\s*\/\/\s*==\/?UserScript==.*)$/;
    if (metaBoundary.test(line)) {
      return [{ kind: "meta", text: line }];
    }
    const metaEntry = /^(\s*\/\/\s*)(@[a-zA-Z0-9_-]+)(.*)$/;
    const match = metaEntry.exec(line);
    if (match) {
      return [
        { kind: "comment", text: match[1] ?? "" },
        { kind: "meta-tag", text: match[2] ?? "" },
        { kind: "meta", text: match[3] ?? "" },
      ];
    }
    return [{ kind: "comment", text: line }];
  }

  function tokenizeCode(source: string): Token[] {
    const tokens: Token[] = [];
    const n = source.length;
    let i = 0;

    const push = (kind: TokenKind, text: string) => {
      if (!text) return;
      const last = tokens[tokens.length - 1];
      if (last && last.kind === kind) {
        last.text += text;
      } else {
        tokens.push({ kind, text });
      }
    };

    while (i < n) {
      const ch = source[i]!;
      const next = source[i + 1] ?? "";

      // Single-line comment or UserScript metadata line
      if (ch === "/" && next === "/") {
        const nl = source.indexOf("\n", i);
        const end = nl === -1 ? n : nl;
        const line = source.slice(i, end);
        for (const t of tokenizeLineComment(line)) push(t.kind, t.text);
        i = end;
        continue;
      }

      // Block comment
      if (ch === "/" && next === "*") {
        const close = source.indexOf("*/", i + 2);
        const end = close === -1 ? n : close + 2;
        push("comment", source.slice(i, end));
        i = end;
        continue;
      }

      // Strings (", ', `)
      if (ch === '"' || ch === "'" || ch === "`") {
        let j = i + 1;
        while (j < n) {
          if (source[j] === "\\") {
            j += 2;
            continue;
          }
          if (source[j] === ch) {
            j++;
            break;
          }
          if (ch !== "`" && source[j] === "\n") break;
          j++;
        }
        push("string", source.slice(i, j));
        i = j;
        continue;
      }

      // Numbers
      if (/[0-9]/.test(ch) || (ch === "." && /[0-9]/.test(next))) {
        let j = i + 1;
        while (j < n && /[0-9a-fA-FxXoObBn._]/.test(source[j]!)) j++;
        push("number", source.slice(i, j));
        i = j;
        continue;
      }

      // Identifiers & Keywords
      if (/[a-zA-Z_$]/.test(ch)) {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_$]/.test(source[j]!)) j++;
        const word = source.slice(i, j);
        if (KEYWORDS.has(word)) {
          push("keyword", word);
        } else {
          let k = j;
          while (k < n && (source[k] === " " || source[k] === "\t")) k++;
          push(source[k] === "(" ? "fn" : "plain", word);
        }
        i = j;
        continue;
      }

      push("plain", ch);
      i++;
    }

    // Trailing newline keeps highlight height identical to textarea
    if (source.endsWith("\n")) {
      push("plain", " ");
    }
    return tokens;
  }

  const tokens = $derived(tokenizeCode(value));
  const lineCount = $derived(Math.max(1, value.split("\n").length));
  const lines = $derived(Array.from({ length: lineCount }, (_, idx) => idx + 1));

  function syncScroll() {
    if (!textareaEl) return;
    if (preEl) {
      preEl.scrollTop = textareaEl.scrollTop;
      preEl.scrollLeft = textareaEl.scrollLeft;
    }
    if (gutterEl) {
      gutterEl.scrollTop = textareaEl.scrollTop;
    }
  }

  function handleKeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
      e.preventDefault();
      onSave?.();
      return;
    }

    if (e.key === "Tab" && textareaEl) {
      e.preventDefault();
      const start = textareaEl.selectionStart;
      const end = textareaEl.selectionEnd;

      if (!e.shiftKey && start === end) {
        const nextVal = value.slice(0, start) + "  " + value.slice(end);
        value = nextVal;
        requestAnimationFrame(() => {
          textareaEl?.setSelectionRange(start + 2, start + 2);
          syncScroll();
        });
        return;
      }

      // Indent or unindent selected lines
      const lineStart = value.lastIndexOf("\n", start - 1) + 1;
      const block = value.slice(lineStart, end);
      const blockLines = block.split("\n");
      let deltaFirst = 0;
      let deltaTotal = 0;
      const updated = blockLines.map((ln, idx) => {
        if (e.shiftKey) {
          const remove = ln.startsWith("  ") ? 2 : ln.startsWith("\t") || ln.startsWith(" ") ? 1 : 0;
          if (idx === 0) deltaFirst = -remove;
          deltaTotal -= remove;
          return ln.slice(remove);
        }
        if (idx === 0) deltaFirst = 2;
        deltaTotal += 2;
        return "  " + ln;
      });
      value = value.slice(0, lineStart) + updated.join("\n") + value.slice(end);
      requestAnimationFrame(() => {
        const nextStart = Math.max(lineStart, start + deltaFirst);
        const nextEnd = Math.max(nextStart, end + deltaTotal);
        textareaEl?.setSelectionRange(nextStart, nextEnd);
        syncScroll();
      });
    }
  }
</script>

<div class="code-editor-shell" class:disabled>
  <div class="code-editor-gutter" bind:this={gutterEl} aria-hidden="true">
    {#each lines as num (num)}
      <div class="code-editor-line-num">{num}</div>
    {/each}
  </div>

  <div class="code-editor-stage">
    <pre class="code-editor-highlight" bind:this={preEl} aria-hidden="true"><code>{#each tokens as tok, i (i)}<span class="tok-{tok.kind}">{tok.text}</span>{/each}</code></pre>
    <textarea
      class="code-editor-input"
      bind:this={textareaEl}
      bind:value
      onscroll={syncScroll}
      onkeydown={handleKeydown}
      spellcheck="false"
      autocomplete="off"
      autocapitalize="off"
      {disabled}
      aria-label={ariaLabel}
      required
    ></textarea>
  </div>
</div>
