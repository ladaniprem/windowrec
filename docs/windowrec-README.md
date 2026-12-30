# WindowRec

Record any window or your whole display on **Windows**, with system audio, microphone and
webcam — then edit with a timeline and AI and export a polished video. Free, open source
(MIT).

- **Recording bar (HUD):** a small always-on-top control bar with record / pause / stop,
  source, system audio, microphone, camera, cursor mode and language controls.
  `Ctrl+Shift+R` brings the app (the bar) back to the front from anywhere.
- **Editor:** timeline with clips, trims, zooms, speed regions (1×, 1.5×, 2×, 3×, 4× presets or
  any custom speed in the floating inspector), annotations (text, arrow, blur), captions,
  voiceover / music tracks, backgrounds, device frames, cursor styles and visual effects.
- **Transcript on demand:** nothing is auto-transcribed by default. In the transcript panel
  pick a language and press **Transcribe** (or enable *Automatic transcription* in Settings).
  The on-device Whisper helper (`whisper-stt-server`, built with `scripts/build-whisper-stt.sh`,
  also compiled for Windows with CMake + Ninja + MSYS g++ in `electron/native/whisper-stt`)
  downloads its model on first use.
- **AI editing:** an in-app AI chat plus an **MCP server** so any MCP client (Command Code,
  Claude, Cursor, …) can record a take, import media, edit the open project live and export.
- **Browser extension:** records a browser tab, screen or window with its own floating bar,
  saves the `.webm` and hands you off to the desktop app for editing — see
  [`chrome-extension/README.md`](../chrome-extension/README.md).
- **Export:** MP4 (H.264) or GIF, with captions (`.srt` / `.vtt`), audio-only (WAV/M4A), and
  smart compression for long takes (up to 5 hours).

## Documentation

| Doc | What it covers |
| --- | --- |
| [end-to-end-guide.md](end-to-end-guide.md) | The complete project tour: every top-level folder, key files, and every flow traced end to end (launch → editor, bar → recording, editing, preview/export, AI chat, MCP, transcription, extension hand-off, deep links, CLI, build/release, landing). |
| [system-design-guide.md](system-design-guide.md) | How the whole product works, in plain technical language: Electron processes, the recording bar (HUD), capture, the editor document/store, native compositor, export, AI chat, MCP server, Whisper transcripts, the browser extension, deep links, installer, landing page, build pipeline, data locations, learning path + glossary. |
| [learnings.md](learnings.md) | What we actually learned building it: the real bugs and their root causes (HUD zoom/click-through, 1× speed region, missing Whisper helper, auto-transcription failing on open, installer & file-lock fights, white border), product/UX lessons, architecture lessons, MV3 lessons, and self-test study questions. |
| [deploy-to-render.md](deploy-to-render.md) | Step-by-step: publish the landing page + downloads on Render as a Static Site (repo layout, Render settings, Blueprint, custom domain, hosting the big installer/zip files, extension zip). |
| [competitive-positioning.md](competitive-positioning.md) | Market map vs Loom / Screen Studio / OBS / ShareX / Descript etc., the differentiators WindowRec already has (MCP/agent-native, local-first, long-take compression…), honest gap list, phased roadmap to top 10–20%, scoring rubric and metrics. |
| [browser-extension.md](browser-extension.md) | The Brave / Edge / Chrome recorder extension: what it does, developer-mode install, publish, files, notes. |
| [recording-reliability.md](recording-reliability.md) | Recording pipeline reliability notes. |
| [windowrec-AGENTS.md](windowrec-AGENTS.md) | Repository guidelines for coding agents working in this repo. |

## Run / install (Windows)

Build from source (see [Development](#development)) or use a prebuilt artifact:

| Artifact | Where |
| --- | --- |
| Windows installer (NSIS, x64) | `public/downloads/WindowRec.Setup.1.0.0-x64.exe` (also served by the landing page at `/downloads/…`) |
| Portable zip (no install) | `public/downloads/WindowRec-1.0.0-win-x64-portable.zip` |
| Browser extension zip | `public/downloads/windowrec-extension.zip` |
| Publishable web release | `release/web-1.0.0/site/` (landing + app + downloads; see `release/web-1.0.0/RELEASE.txt`) |

`npm run build:win` writes the installer to `release/<version>/` by default (override with
`--config.directories.output=<dir>` when that folder is locked by an editor). The landing
page's Download buttons come from `src/landing/site.ts` (`DOWNLOADS.installer`,
`DOWNLOADS.portable`, `DOWNLOADS.extension`) and resolve to `/downloads/<file>` next to the
published `landing.html` — so upload `dist/` (or `release/web-1.0.0/site/`) to any static
host.

The installer is unsigned; Windows SmartScreen shows the standard "unknown publisher"
prompt. No account or upload is needed: projects, recordings and settings are stored locally
in `%APPDATA%/windowrec`.

## Keyboard shortcuts

Open the shortcuts dialog from the WindowRec menu (top-left brand menu) → **Keyboard
shortcuts**.

| Action | Default |
| --- | --- |
| Open App / bring the recording bar back | `Ctrl + Shift + R` |
| Add Zoom | `Z` |
| Add Trim | `T` |
| Add Speed | `S` |
| Change layout here | `C` |
| Add Annotation | `A` |
| Add Audio | `M` |
| Record Voiceover | `V` |
| Delete Selected | `Ctrl + D` |
| Play / Pause | `Space` |
| Undo / Redo | `Ctrl + Z` / `Ctrl + Shift + Z` (or `Ctrl + Y`) |

## Edit with AI (MCP server)

1. In the editor open **Settings → AI → MCP** (or the MCP settings panel) and turn the local
   server on. It listens on `http://127.0.0.1:47821/mcp` and shows a bearer token.
2. Register it in Command Code (user scope, available in every project):

   ```bash
   cmd mcp add --transport http --scope user windowrec http://127.0.0.1:47821/mcp \
     --header "Authorization: Bearer <token>"
   ```

3. Ask the AI to record and edit, for example:

   - *Record the Chrome window for a demo* → `listSources` → `startRecording` →
     `stopRecording` (the take opens as a new project).
   - *Import `C:\videos\demo.mp4`* → `importMedia`.
   - *Add a title at 2 s, trim the pause, add zoom and captions, export MP4* →
     `addAnnotation`, `addTrim`, `addZoom`, `setCaptionSettings` / `transcribe`,
     `exportVideo`.

The server exposes the document tools (timeline, captions, effects, settings, style presets,
transcribe), project tools (`setProjectInfo`, `importMedia`, `removeMedia`) and media tools
(`listSources`, `startRecording`, `stopRecording`, `waitForRecording`, `exportVideo`,
`exportAudio`, `exportCaptions`, `getAudioReport`, `getFrames`, `getContactSheet`,
`getBeforeAfter`, `createCheckpoint` / `restoreCheckpoint`, `setPointerTrack`). Every edit
on another project needs a checkpoint first; the open project edits live and is one undo
step in the editor.

The built-in AI chat in the editor has the document tools plus `listSources` /
`startRecording`, so it can start a take the same way.

## Browser extension (Brave / Microsoft Edge)

The extension in [`chrome-extension/`](../chrome-extension/README.md) records a tab, screen
or window with a floating recording bar, saves the recording in the browser, previews it and
lets you save the `.webm`. Editing requires the WindowRec desktop app for Windows — the
extension only records and links to the app.

### Load it in developer mode

**Brave:** `brave://extensions` → enable **Developer mode** → **Load unpacked** → select the
`chrome-extension` folder → pin the extension.

**Microsoft Edge:** `edge://extensions` → enable **Developer mode** → **Load unpacked** →
select the `chrome-extension` folder → pin the extension.

To publish, zip the `chrome-extension` folder (or upload it to the Chrome Web Store /
Microsoft Edge Add-ons partner center). See
[`browser-extension.md`](browser-extension.md) for the full flow.

## Development

Requirements: Node.js 22+ (see `package.json` → `engines`), Windows for the Windows build.

```bash
npm install
npm run dev        # Vite dev server + Electron with hot reload
npm run test       # Vitest tests
npm run lint       # Biome check (tabs, double quotes, 100 cols — see biome.json)
npm run build:native:win       # Windows capture/cursor helpers
npm run build:native:compositor # Go + C++ compositor addon (preview/export)
npm run fetch:ffmpeg           # Shared FFmpeg DLLs for the compositor
npm run fetch:onnxruntime      # ONNX Runtime for camera background cutout
npm run licenses:generate      # build-licenses/THIRD-PARTY-LICENSES.txt (needed to package)
npm run build:win              # Full Windows installer build (NSIS, release/<version>/)
npm run assets:icons           # Regenerate app icons from the WindowRec mark
```

`npm run dev` starts Vite (port 5173, or the next free port) and launches Electron through
`vite-plugin-electron`. Recording on Windows prefers the native WGC helper; when it is not
available the app falls back to the browser capture path (`.webm`).

### Project map

| Path | What lives there |
| --- | --- |
| `electron/` | Main process: windows/HUD, global shortcut, recording pipeline, IPC, MCP server (`electron/mcp/`), AI agent (`electron/ai-edition/`), native bridge |
| `src/` | Renderer: recorder HUD & controls (`src/components/launch/`), editor (`src/components/ai-edition/`), landing page (`src/landing/`), store & schema (`src/lib/ai-edition/`) |
| `chrome-extension/` | Browser recorder extension (MV3) — see its README |
| `scripts/` | Build, packaging, CI and maintenance scripts |
| `native/`, `go/`, `electron/native/` | Native capture/packaging helpers: Go compositor (`go/`), C++ WGC helper (`electron/native/wgc-capture/`), compositor view addon |
| `public/` | App assets: icons, wallpapers, cursors, fonts, models |
| `docs/` | Documentation (this README, extension, agent guide, design references) |
| `index.html`, `landing.html` | Vite entries: editor app and marketing landing page |

### Conventions

- Formatting/lint: `biome.json` — tabs, double quotes, LF, 100 columns (`npm run lint`).
- Editor config: `.editorconfig`.
- Translations: `src/i18n/locales/<locale>/*.json` must keep the same key structure in every
  locale (`node scripts/i18n-check.mjs`).
- Recordings live in `%APPDATA%/windowrec/recordings`; projects in
  `%APPDATA%/windowrec/projects`. **Manage recordings** (WindowRec menu) moves recordings to
  the Recycle Bin; media removed in the editor's Media tab is detached from the project (the
  file on disk is left alone).

## License

MIT — see `package.json` and `THIRD-PARTY-NOTICES.md`.
