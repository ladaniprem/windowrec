# WindowRec

<p align="center">
  <img src="public/windowrec.png" alt="WindowRec logo" width="96" />
</p>

Record any window or your whole display on **Windows**, with system audio, microphone and
webcam — then edit with a timeline, AI and an editorial composition panel, and export a
polished video. Free, local-first and open source (MIT).

- **Live landing page:** <https://windowrec-landing-jlgz.onrender.com/>
- **Source:** <https://github.com/ladaniprem/windowrec>

## Screenshots

| Media library | Editor — AI chat + Composition |
| --- | --- |
| ![WindowRec media library](public/screenshot-media.png) | ![WindowRec editor with AI chat and right-side composition panel](public/screenshot-editor.png) |
| **Record** | **AI settings + MCP server** |
| ![WindowRec recording setup screen](public/screenshot-record.png) | ![WindowRec AI settings and MCP server controls](public/screenshot-ai-settings.png) |

*Media shows clips and workspace files; Edit shows the editor with the AI assistant and the
Composition panel; Record shows source/audio/camera controls; Settings shows the four AI
providers and the local MCP server.*

## Features

- **Recording bar (HUD):** small always-on-top control bar with record / pause / stop, source,
  system audio, microphone, camera, cursor mode and language controls. `Ctrl+Shift+R` brings
  the bar back to the front.
- **Editor:** timeline with clips, trims, zooms, speed regions (1×, 1.5×, 2×, 3×, 4× presets or
  any custom speed), annotations (text, arrows, blur/mosaic), captions, voiceover/music tracks,
  backgrounds, device frames, cursor themes and WGSL visual effects.
- **Compose (right rail):** live-preview text presets, elements, motion presets, colours + custom
  pickers, fonts, edit styles, caption styles, format presets and one-click templates — including
  the editorial Reels and long-form looks (Warm Cream Grid, Burnt Orange Flutes, Dark Studio
  Slate; Editorial headline / 01 // STEP / Caption pill presets; Editorial captions).
- **AI editing + MCP:** in-app AI chat and an **MCP server** (`http://127.0.0.1:47821/mcp` or
  `windowrec mcp` over stdio) so any MCP client (Claude Code, Codex, Cursor, Command Code, …)
  can record a take, import media, inspect the real footage, edit the open project and export.
  Bundled AI skills enforce the order: read skills/plugins → inspect the actual video →
  edit → verify/export. `editorial-reels-director` carries the 4-step editorial Reels/long-form
  workflow + 5-System Master Prompt Sheet; `ai-edit-flow` is the required starting point.
- **Default connectors:** bundled `yt-dlp` (URL download), `hyperframes` (HTML/CSS/JS → MP4
  motion graphics), built-in local `whisper` (offline transcription/captions; Whisper small +
  Silero VAD are bundled in the Windows installer), `local-tts` (offline Windows voiceover),
  `edge-tts` (free neural voiceover MP3) and `elevenlabs` (user's own API key). Connectors are
  configured in **Settings → AI → Plugins**.
- **Editorial workspace folder:** on launch WindowRec creates
  `Documents/WindowRec AI Video Editor/` with `Raw Footage/`, `Raw Footage/assets/`,
  `style references/`, `export/` and `MASTER-PROMPT.md`; the Media tab auto-imports media
  dropped there once per project, and the AI reads it through `getEditorialWorkspace`.
- **Browser extension:** records a browser tab, screen or window with a floating recording bar,
  saves the `.webm` and hands off to the desktop app for editing — see
  [`chrome-extension/README.md`](chrome-extension/README.md).
- **Export:** MP4 (H.264) or GIF, captions (`.srt` / `.vtt`), audio-only (WAV/M4A), and smart
  compression for long takes (up to 5 hours).

## Documentation

| Doc | What it covers |
| --- | --- |
| [end-to-end-guide.md](docs/end-to-end-guide.md) | Project tour: every top-level folder, key files, and every flow traced end to end. |
| [system-design-guide.md](docs/system-design-guide.md) | How the product works in plain technical language: Electron processes, capture, editor store, native compositor, export, AI chat, MCP, Whisper, extension, landing, build pipeline. |
| [editorial-reels-workflow.md](docs/editorial-reels-workflow.md) | The 4-step Reels + long-form editorial workflow from the Free AI Video Editing Workflow Guide, default folders, Compose presets and prompt sheet. |
| [plugins-and-skills.md](docs/plugins-and-skills.md) | Connector plugins, AI skills and how the AI reads them. |
| [ecosystem-skills-review.md](docs/ecosystem-skills-review.md) | Review of open-source video-editing skill/tool projects and what was adapted (ideas only, no copied code). |
| [deploy-to-render.md](docs/deploy-to-render.md) | How the landing page and downloads are hosted on Render (GitHub deploy repo, release assets, redirects). |
| [browser-extension.md](docs/browser-extension.md) | Browser recorder extension: install, publish and notes. |
| [learnings.md](docs/learnings.md) | Real bugs and their root causes, plus product/architecture lessons. |
| [competitive-positioning.md](docs/competitive-positioning.md) | Market map, differentiators and roadmap. |
| [recording-reliability.md](docs/recording-reliability.md) | Recording pipeline reliability notes. |
| [windowrec-AGENTS.md](docs/windowrec-AGENTS.md) | Repository guidelines for coding agents. |

## Run / install (Windows)

Build from source (see [Development](#development)) or download a prebuilt Windows x64 build:

- **Landing page:** <https://windowrec-landing-jlgz.onrender.com/> — installer, portable zip and
  browser extension.
- **GitHub Releases:** <https://github.com/ladaniprem/windowrec/releases/latest> — download the
  installer (`WindowRec.Setup.1.0.0-x64.exe`), portable build
  (`WindowRec-1.0.0-win-x64-portable.zip`) and browser extension
  (`windowrec-extension.zip`).
- **Local artifacts:** `public/downloads/WindowRec.Setup.1.0.0-x64.exe` (installer),
  `public/downloads/WindowRec-1.0.0-win-x64-portable.zip` (no install),
  `public/downloads/windowrec-extension.zip`, and `release/web-1.0.0/site/` for self-hosting.

`npm run build:win` writes the installer to `release/<version>/` by default. The installer is
unsigned, so Windows SmartScreen shows the standard "unknown publisher" prompt. No account or
upload is needed: projects, recordings and settings are stored locally in `%APPDATA%/windowrec`.

## Keyboard shortcuts

Open the shortcuts dialog from the WindowRec menu (top-left brand menu) → **Keyboard shortcuts**.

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

1. In the editor open **Settings → AI → MCP** and turn the local server on. It listens on
   `http://127.0.0.1:47821/mcp` and shows a bearer token.
2. Register it in your MCP client. Example for Command Code:

   ```bash
   cmd mcp add --transport http --scope user windowrec http://127.0.0.1:47821/mcp \
     --header "Authorization: Bearer <token>"
   ```

3. Ask the AI to record, inspect and edit, for example:

   - *Record the Chrome window for a demo* → `listSources` → `startRecording` →
     `stopRecording` (the take opens as a new project).
   - *Use my editorial workspace and make a Reel matching the reference styles* →
     `getEditorialWorkspace` → `listSkills` / `readSkill` → `readPlugin` →
     `getCurrentDocument` / `transcribe` / `getContactSheet` → edit → verify → export.
   - *Import `C:\videos\demo.mp4`* → `importMedia`.
   - *Add a title at 2 s, trim the pause, add zoom and captions, export MP4* →
     `addAnnotation`, `addTrim`, `addZoom`, `setCaptionSettings` / `transcribe`, `exportVideo`.

The server exposes document tools (timeline, captions, effects, settings, style presets,
transcribe), project tools (`setProjectInfo`, `importMedia`, `removeMedia`), media tools
(`listSources`, `startRecording`, `stopRecording`, `waitForRecording`, `exportVideo`,
`exportAudio`, `exportCaptions`, `getAudioReport`, `getFrames`, `getContactSheet`,
`getBeforeAfter`, `createCheckpoint` / `restoreCheckpoint`, `setPointerTrack`), skill/plugin
tools and connector actions (`ytDlpDownload`, `edgeTtsVoiceover`, `localVoiceover`,
`elevenlabsVoiceover`, `getEditorialWorkspace`). Every edit on another project needs a
checkpoint first; the open project edits live as undoable editor steps.

## Browser extension (Brave / Microsoft Edge / Chrome)

The extension in [`chrome-extension/`](chrome-extension/README.md) records a tab, screen or
window with a floating recording bar, saves the recording in the browser, previews it and lets
you save the `.webm`. Editing requires the WindowRec desktop app for Windows — the extension
only records and links to the app.

**Developer mode:** open `brave://extensions` or `edge://extensions` → enable **Developer mode**
→ **Load unpacked** → select the `chrome-extension` folder → pin the extension. To publish, zip
the folder (or use `public/downloads/windowrec-extension.zip`); see
[`docs/browser-extension.md`](docs/browser-extension.md).

## Development

Requirements: Node.js 22+ (`package.json` → `engines`), Windows for the Windows build, Go 1.22+
and a C++ toolchain (MSYS2/MinGW or MSVC) for the native compositor addon.

```bash
npm install
npm run dev                    # Vite dev server + Electron
npm run test                   # Vitest tests
npm run lint                   # Biome check (tabs, double quotes, 100 cols)
npm run build:native:win       # Windows capture/cursor helpers
npm run build:native:compositor # Go + C++ compositor addon (preview/export)
npm run fetch:ffmpeg           # Shared LGPL FFmpeg DLLs for the compositor/yt-dlp
npm run fetch:onnxruntime      # ONNX Runtime for camera background cutout
npm run licenses:generate      # build-licenses/THIRD-PARTY-LICENSES.txt (needed to package)
npm run build:win              # Full Windows installer build (NSIS, release/<version>/)
npm run web:release            # Landing + downloads assembly in release/web-<version>/site
npm run assets:icons           # Regenerate app icons from the WindowRec mark
```

`npm run dev` starts Vite and launches Electron. Recording on Windows prefers the native WGC
helper and falls back to the browser capture path (`.webm`) when unavailable.

### Project map

| Path | What lives there |
| --- | --- |
| `electron/` | Main process: windows/HUD, shortcuts, recording pipeline, IPC, MCP server (`electron/mcp/`), AI agent/skills/connectors (`electron/ai-edition/`), native bridge |
| `src/` | Renderer: recorder HUD & controls (`src/components/launch/`), editor + Compose panel (`src/components/ai-edition/`), landing page (`src/landing/`), store & schema (`src/lib/ai-edition/`) |
| `native/`, `go/` | C/C++ D3D11 compositor addon and Go compositor bridge |
| `electron/native/` | Native capture/packaging helpers: WGC helper, whisper-stt server sources, vendored models/binaries (git-ignored; provisioned at build) |
| `chrome-extension/` | Browser recorder extension (MV3) |
| `public/` | App assets: icons, wallpapers, cursors, fonts, models, landing downloads (git-ignored) |
| `scripts/` | Build, fetch, packaging, i18n and release scripts |
| `docs/` | Documentation (workflow guides, design references, deployment, reviews) |
| `index.html`, `landing.html` | Vite entries: editor app and marketing landing page |

### Conventions

- Formatting/lint: `biome.json` — tabs, double quotes, LF, 100 columns (`npm run lint`).
- Translations: `src/i18n/locales/<locale>/*.json` must keep the same key structure in every
  locale (`npm run i18n:check`).
- Recordings live in `%APPDATA%/windowrec/recordings`; projects in `%APPDATA%/windowrec/projects`.

## Privacy

WindowRec is local-first and ships **no telemetry or analytics**. Projects, recordings, settings
and AI credentials stay on your machine (`%APPDATA%/windowrec`; secrets are encrypted with
Electron `safeStorage`). Transcription runs through the bundled local Whisper helper. The in-app
AI chat only sends data to the provider you configure; the MCP server binds to `127.0.0.1` and
requires a bearer token.

## License and notices

MIT — see [LICENSE](LICENSE). WindowRec includes code derived from the OpenScreen project
(MIT) and bundles or links third-party components (FFmpeg LGPL v3, whisper.cpp/ggml, ONNX
Runtime, MediaPipe models, fonts, yt-dlp, Kenney UI Audio, …) — see
[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). npm licence texts are generated by
`npm run licenses:generate` and shipped as `THIRD-PARTY-LICENSES.txt`.
