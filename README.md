# WhatsGUI

Desktop WhatsApp Web client for Windows with multiple isolated profiles in one
window. Go + [MyGo](https://github.com/egoist/mygo) host the app in WebView2;
Svelte 5 + Bits UI render the shell.

## Features

- **Profiles** — each profile runs the page in its own WebView2 profile, shown
  as a tab with an unread badge.
- **Profile colors** — use the palette, color picker or HEX field in
  *Pengaturan → Tampilan* to color each tab. The toolbar follows the active
  profile. WhatsApp keeps its own light or dark theme.
- **Tray** — closing the window hides it to the tray; profiles keep counting
  messages. Left-click the tray icon to reopen the window. Right-click for
  *Buka WhatsApp*, unread total, *Jangan Ganggu* (Do Not Disturb, with an
  optional daily local-time window), and *Keluar*.
- **Notifications** — photo notifications and separate message and call sounds
  for each profile. Message sounds play one at a time without delaying pop-ups
  or calls. Do Not Disturb still applies to all profiles.
- **Volume** — select a profile, then open *Pengaturan → Volume* to adjust its
  message tone, ringtone and audio stickers. Existing profiles start with the
  previous shared settings; changing one no longer changes the others.
  Press *Terapkan* in *Notifikasi* or *Volume* to save that panel's changes.
- **Downloads** — choose a profile's folder and set sorting by chat or file
  type in *Pengaturan → Unduhan*. The download prompt and previews are still
  available from the toolbar.
- **Settings** — device tests are under *Audio & Video*, exports and search
  under *Arsip Chat*, memory and rendering options under *Performa*, and
  proxy, the global shortcut and *Mulai di tray* under *Sistem*. Measure cache size on demand
  under *Pemeliharaan*.
- **Userscripts** — `.user.js` manager with an offline-intellisense Monaco
  editor (see below).

## Development

Requires Windows, [Bun](https://bun.sh), Go 1.27+, and the WebView2 runtime.
`mygo-cli` comes from `devDependencies`; NSIS is downloaded on first Windows
build.

```sh
bun install
bun run generate   # regenerate src/lib/mygo.ts bindings after changing Go exports
bun run dev        # Vite on :5173 + app window
bun run build      # typecheck, vite build, then MyGo bundle into build/
```

`bun run build` writes to `build/<os>-<arch>/`. Releases are built by
[`.github/workflows/release.yml`](.github/workflows/release.yml) on a `v*` or
version tag, or via `workflow_dispatch`.

### Checks

Same set CI runs ([`.github/actions/setup-and-verify/action.yml`](.github/actions/setup-and-verify/action.yml)):

```sh
bun run generate && git diff --exit-code src/lib/mygo.ts
bun run build:web                                  # typecheck + vite build
node --test internal/profile/scripts/*.test.cjs    # preload/profile JS
CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...
```

## Userscripts

Profiles support custom `.user.js` / `.js` scripts managed in **Settings → Userscript**, with:

- `@match` / `@include`, `@run-at` (`document-start`, `document-end`, `document-idle`), and local `@require` modules relative to the `userscripts/` folder.
- `GM_getValue`, `GM_setValue`, `GM_deleteValue`, `GM_listValues`, `GM_addStyle`, `GM_xmlhttpRequest`, `GM_notification`, `GM_setClipboard`, `GM_openInTab`, `GM_info`, `GM.*`, and `unsafeWindow`.

Open *Pengaturan → Userscript* or the code button in the toolbar to manage
bundled scripts. Undo Send, Privacy Blur, Focus Mode, muted status hiding,
the compact chat list and WebRTC Shield are now optional userscripts.
Previously enabled options migrate automatically without replacing your
own files. Reload the profile after changing scripts.

Bundled examples live in [`examples/userscripts/`](examples/userscripts/):

- `privacy-blur-toggle.user.js` — toggles chat list and header blur with `Alt+B`.
- `wa-audio-stickers.user.js` — adds a **Stiker Biasa** / **Stiker Audio** chooser when clicking the WhatsApp Web sticker **Buat** (`ic-add`) button.

## Credits & Third-Party Licenses

- App logo: [JadlionHD](https://github.com/JadlionHD).
- [shakaran/whatly](https://github.com/shakaran/whatly) — reference and inspiration for multi-account layout, connection watchdog, notification rules, theming and profile maintenance.
- [rafatosta/zapzap](https://github.com/rafatosta/zapzap) — reference and inspiration for screen sharing, cache cleaning and profile management ideas.
- [mejia-dev/WhatsApp-Notification-Sound-Changer](https://github.com/mejia-dev/WhatsApp-Notification-Sound-Changer) — reference for custom notification and call sounds.
- [vinikjkkj/wa-diff](https://github.com/vinikjkkj/wa-diff) — reference for WhatsApp Web internals used in the sticker volume research.
- [Shirtep/WA-audio-stickers](https://github.com/Shirtep/WA-audio-stickers) — the `wa-audio-stickers` example ([`examples/userscripts/wa-audio-stickers/`](examples/userscripts/wa-audio-stickers/)) is adapted from it under the **PolyForm Noncommercial License 1.0.0** (<https://polyformproject.org/licenses/noncommercial/1.0.0>), noncommercial use only. See [`examples/userscripts/wa-audio-stickers/LICENSE.md`](examples/userscripts/wa-audio-stickers/LICENSE.md).

> Required Notice: Copyright Shirtep (https://github.com/Shirtep/WA-audio-stickers)
