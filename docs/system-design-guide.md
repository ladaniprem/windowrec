# WindowRec — System Design Guide (plain-language walkthrough)

This document explains **how WindowRec actually works** — every big part, what it does, why it
is built that way, and where the code lives. It is written for someone learning system
design from the project: plain technical language, small diagrams, and "open this file" hints
so you can read the real code right after each section.

---

## 1. The big picture

WindowRec is one product made of **four separate surfaces** that talk to each other through
well-defined seams:

```
┌──────────────────────────────┐        ┌──────────────────────────────┐
│  Browser extension (MV3)     │        │  Landing page (static web)   │
│  chrome-extension/           │        │  src/landing/ → landing.html │
│                              │        │  windowrec.app               │
│  • records tab / screen      │        │  • download buttons          │
│  • floating recording bar    │        │  • docs / marketing copy     │
│  • preview + save .webm      │        │  • links to /downloads/…     │
│  • hands off via deep link   │        └──────────────┬───────────────┘
└──────────────┬───────────────┘                       │ user downloads
               │ windowrec://import?path=…            ▼ installer / zip
               │ windowrec://mcp              ┌──────────────────────────────┐
               └─────────────────────────────▶│  Desktop app (Electron)      │
                                              │  electron/ + src/             │
┌──────────────────────────────┐              │                              │
│  AI client (Command Code,    │  MCP (HTTP)  │  • recording bar (HUD)       │
│  Claude, Cursor …)           │◀────────────▶│  • capture + encode          │
│  connects to 127.0.0.1:47821 │  127.0.0.1   │  • editor (timeline/AI)      │
└──────────────────────────────┘              │  • AI agent chat             │
                                              │  • local STT (Whisper)       │
                                              │  • export (compositor)       │
                                              └──────────────────────────────┘
                                                             │ all data stays local
                                                             ▼
                                                  %APPDATA%/windowrec/…
```

Mental model: the **desktop app is the engine and the studio**; the **extension is a small
remote microphone/camera pointed at a browser tab**; the **landing page is the shop window**;
**MCP is a power socket** any AI client can plug into.

---

## 2. Electron app: processes and the bridge

An Electron app is two kinds of processes:

| Process | What runs there | In this repo |
| --- | --- | --- |
| **Main process** | Node.js + Chromium's native side. Owns windows, menus, tray, global shortcuts, file system, child processes, native addons, MCP server. | `electron/` (entry `electron/main.ts`) |
| **Renderer process** | A Chromium page running React + TypeScript. Draws the UI. Cannot touch files or OS directly. | `src/` (entry `src/main.tsx`) |

They are connected by **IPC** (inter-process communication). The renderer never talks to
Node APIs directly; it calls methods exposed by a **preload script**, which is a narrow,
explicit, typed surface:

```
renderer (React)  ── window.electronAPI.*  ──▶  preload.ts (ipcRenderer.invoke/send)
                        (the only bridge)             │
                                                      ▼
                                         ipcMain.handle / ipcMain.on  ──▶ main.ts / ipc/handlers.ts
```

- `electron/preload.ts` — the allow-list of every call the UI can make.
- `electron/electron-env.d.ts` — the TypeScript type of `window.electronAPI` (keeps both sides honest).
- `electron/main.ts` — app lifecycle, windows, tray, menus, shortcuts, deep links, CLI.
- `electron/ipc/handlers.ts` — the big handler registry (recording, projects, export, settings…).

Why `contextIsolation: true` matters: even if a web page had malicious JS, it could only call
the functions preload exposes — not `fs`, `child_process`, or anything else. Security by
**narrow doors**, not by trust.

### The two "main" windows

The app has one main-window slot (`mainWindow` in `main.ts`) that switches between:

1. **The recording bar / HUD** (`createHudOverlayWindow()` in `electron/windows.ts`) — first
   screen in the original flow.
2. **The editor / studio** (`createEditorWindow()` — React app with Media / Edit / Rec tabs).

Current startup behaviour: **the editor opens first; the bar is not shown by default.**
The bar is opened when the user asks for it:
- global shortcut **Ctrl+Shift+R** (default, user-rebindable) → `showRecordingBar()`,
- tray menu item **Show / Hide recording bar**,
- editor wordmark menu → **Show recording bar**,
- the editor's **Rec** tab → **Start recording** (opens bar + auto-starts a take),
- command line **`windowrec bar show`**.

Window identity is just the URL query: `?windowType=editor`, `?windowType=hud-overlay`,
`?windowType=source-selector`, `?windowType=countdown-overlay`, … `src/App.tsx` mounts the
right screen from that query. One Vite build, many "windows".

---

## 3. The recording bar (HUD) — the tricky one

The bar looks like a small floating pill of controls, but its window is a **transparent,
frameless, always-on-top, click-through** rectangle (about 820×560 px) — large enough for
open popovers (camera/mic settings, language list). The interesting engineering:

- **Click-through until hover**: the window starts with `setIgnoreMouseEvents(true, {
  forward: ... })`. The renderer hit-tests the cursor against real UI rectangles and toggles
  click-through only when the pointer is over a control (`LaunchWindow.tsx`,
  `set-hud-overlay-ignore-mouse-events`). This is why you can click desktop/apps *through*
  the empty area of the window.
- **Cursor tracking**: while click-through, Chromium delivers no mouse events. The main
  process samples the global pointer (`screen.getCursorScreenPoint()` every 32 ms,
  `pollHudCursor()` in `windows.ts`) and pushes coordinates to the renderer as
  `hud-overlay-cursor`. So the hit-test works even when Chromium hears nothing.
- **Zoom pinned to 100%**: the hit-test assumes 1 CSS pixel = 1 DIP. Chromium remembers page
  zoom per host (`localhost -1.0` once caused a bug where the bar was drawn at 83% and
  every click missed). The fix: `pinHudZoom()` on `dom-ready`/`did-finish-load`/`zoom-changed`
  plus disabling visual zoom, and converting DIP cursor coords to CSS pixels in the renderer.
  **Rule: never use `vh/vw` or zoom-sensitive sizing in HUD CSS.**
- **Content protection**: `applyContentProtection(win, "HUD", …)` keeps the bar out of the
  recording where Windows allows it (WDA_EXCLUDEFROMCAPTURE). The notes window does the
  same.
- **Size & position**: the renderer measures the real content and tells main
  (`hud-overlay-set-size`, `hud-overlay-content`), main clamps it into the work area
  (`electron/hudWindowBounds.ts` — pure functions, unit-testable).

**Lesson to learn:** when browser abstractions (events, zoom, focus) are removed from a
transparent overlay, you rebuild the missing pieces yourself with OS-level polling and
explicit invariants. The bug (`elementFromPoint` missing because of persisted zoom) is in
`docs/` history — coordinate systems are where bugs love to live.

Bar controls (`src/components/launch/LaunchWindow.tsx`, `HudControls.tsx`): record/stop,
pause/resume, source picker, microphone, camera, system audio, cursor mode, language menu,
open Studio (editor), Notes (teleprompter), **Hide bar** (minimize on Windows/macOS, hide on
Linux — `hideHudOverlay()`), Quit (`hud-overlay-close`).

---

## 4. Recording: from pixels to a file

The recording path is one of the most platform-heavy pieces. A take can contain:

- **screen or window video** (your chosen display, or one window),
- **system audio** (what the computer plays) + **microphone**,
- optionally a **webcam** (drawn as a separate layer later),
- **cursor data** (position samples + clicks; used to draw a clean cursor and to auto-plan zooms),
- **voiceover / click sounds / music** added in the editor.

How it fits together:

1. **Recorder UI** (`src/hooks/useScreenRecorder.ts` — the big one) drives the session:
   source selection → countdown → start → elapsed timer → pause/resume → stop → hand-off to
   editor. It talks to main through preload calls.
2. **Capture (Windows)** has two lanes:
   - *Native helper*: `electron/native/wgc-capture/` (C++ Windows Graphics Capture) built by
     `scripts/build-windows-wgc-helper.mjs`; an assistive bridge
     (`electron/native-bridge/cursor/recording/windowsNativeRecordingSession.ts`) starts it
     and collects the encoded H.264 + audio into the take.
   - *Fallback*: browser capture (`MediaRecorder` → `.webm`) when the native helper is not
     present on a machine (`src/lib/nativeWindowsRecording.ts` describes the request
     contract). A take is still recorded — the format differs.
3. **Streamed to disk**: recordings are written continuously while recording
   (`src/hooks/recorderHandle.ts` → `closeRecordingStream`), so an hour-long take does not
   sit in RAM. Files land in `%APPDATA%/windowrec/recordings` (configurable — Recordings
   folder setting; `electron/recording/recordingsDirManager.ts`).
4. **Session metadata** (`src/lib/recordingSession.ts`): a sidecar describing the take
   (paths, source, camera track, cursor data, preferences). When recording stops, the app
   switches to the editor with the take preloaded (`recordingImport.ts`,
   `importPendingRecording()`).
5. **Pause** keeps the output honest: the encoder stops adding frames; timestamps remain
   contiguous.
6. **Display sleep is blocked while recording** (`setDisplaySleepBlocked`) so the screen
   does not lock on you mid-demo.

---

## 5. The editor: a document, a store, and pure functions

The editor is built around a **single JSON-like document** — that is the design decision
everything else follows from.

### 5.1 The document (schema)

`src/lib/ai-edition/schema/index.ts` defines `AxcutDocument` with Zod. Main pieces:

| Field | Meaning |
| --- | --- |
| `project` | id, title, settings (`vocabulary` = names/terms Whisper is primed with) |
| `assets[]` | imported media: id, path, kind (video/audio/image), dimensions, duration, camera flag, `transcriptionFailure` |
| `timeline` | `clips` (which source range plays where — `sourceStartSec`/`timelineStartSec` etc.), trims, speed/zoom ranges |
| `annotations[]` | on-screen text, arrows, privacy blur boxes — time spans, positions in % of frame |
| `transcripts[]` | per-asset transcript: language + words (with start/end times) + segments |
| `legacyEditor` | migrated-through fields incl. **`speedRegions`** (`{id,startMs,endMs,speed}`) and camera-fullscreen spans |
| `audio` | voiceover / music tracks and their gains |
| `zoom` / `layout` / `cursor` / `caption` / appearance settings | style + behaviour knobs |

Everything the editor does is a **transformation of this document**: trim a clip, add an
annotation, change speed, toggle captions, apply a style preset… Because the document is
serialisable, the same model feeds: the UI, undo/redo, saving to `.windowrec`, the AI agent
tools, the MCP server, the CLI, and the exporter. **One source of truth, many consumers.**

`speedRegions` is a good example: a speed change is a range with a multiplier (`1×`, `1.5×`,
`2×`, `3×`…), and every downstream calculation — playback time, timeline pill label, export
frame count — goes through the same helper (`speedOutputSec` in
`src/lib/ai-edition/timeline/speed.ts`) so preview and export always agree.

### 5.2 The store and persistence

- `src/lib/ai-edition/store/projectStore.ts` — Zustand store: current document, project id,
  dirty flag, asset/timeline actions, save/load.
- **Saving** goes through `saveDocument(document, { history })` which calls preload → main
  → `electron/ai-edition/document-service.ts` → writes the `.windowrec` project file
  (and the native bridge service). `history: true` records an undo step;
  background bookkeeping passes `history: false`.
- **Undo/redo** is document snapshots (`src/lib/ai-edition/store/undo.ts`,
  `undoStack.ts`), so every edit is undoable for free as long as it goes through
  `saveDocument`.
- Other small stores: `transcriptionStore.ts` (transcription jobs), `useTimeline.ts`
  (timeline-specific operations like adding speed/zoom regions, `addSpeed`), `useChatPromptBus`.

**Lesson:** state that is a plain data document + pure helper functions is testable and
agent-friendly. Almost every `*.test.ts` in `src/lib/ai-edition/` tests a pure function of
the document, no UI needed.

### 5.3 UI layout (v4 shell)

`src/components/ai-edition/NewEditorShell.tsx` is the composition root: top bar
(`EditorTopBar.tsx` — wordmark menu, modes **Media / Edit / Rec**, export), stage
(`MediaStage.tsx` for media cards, `V4Timeline.tsx` for the timeline, `Preview.tsx` /
`VirtualPreview.tsx` for the canvas), side panels (`LeftPanel.tsx` AI chat, `FloatingInspector.tsx`
for the selected region: zoom, speed, annotation, layout…), dialogs (`ExportDialog.tsx`,
settings, shortcuts, manage recordings).

The timeline is drawn from the document (`timelineMap.ts`, `regionTracks.ts`): pixels ↔
seconds, drag interactions are computed in pure helpers and committed as document edits.

### 5.4 Preview & the native compositor

Drawing the composed frame (background + footage + webcam + cursor + annotations + zoom +
speed) in real time is heavy. WindowRec does it with a **native D3D11 compositor**:

- `src/native/sceneDescription.ts` — pure function `buildSceneDescription(document)` turns
  the document into one flat "scene" JSON (resolved clip, crop, zoom, speed regions,
  annotations with pixel boxes, cursor sprites…). It is the **contract** between TS and native.
- `native/` + `go/` → compiled by `scripts/build-windows-compositor-addon.mjs` into
  `compositor_view.node` (C++ N-API addon + Go bridge, D3D11, links FFmpeg DLLs).
- `src/native/compositorViewClient.ts` + `NativeCompositorOverlay.tsx` feed the scene and
  display frames; `src/native/browserShim.ts` fakes the bridge for tests/browser mode.
- When the native addon is missing, the editor falls back to DOM/`<video>` rendering.

### 5.5 Export

`ExportDialog.tsx` collects format (MP4/GIF/audio), quality, fps. Export runs the **same**
scene description through the compositor at each output frame (speed-aware frame count via
`outputFrameCount`), encodes H.264/AAC (or GIF), muxes into MP4 with FFmpeg
(`native/mp4_export.cpp`, `video_encoder.cpp`, `aac_encoder.cpp`; `src/lib/exporter/` has the
shared helpers: timeline segments, audio mix, output frame count…). Progress arrives as
frame counts, turned into a **percentage** (`onNativeExportProgress` → `ProgressBlock`
shows the % and a bar only). CLI export (`windowrec export`) runs the same pipeline in a
hidden window — one implementation, two front doors.

---

## 6. AI in the editor: the in-app agent

Two AI surfaces exist, sharing the same **tool layer** (`electron/ai-edition/agent-tools.ts`):

1. **The chat panel** in the editor (`deep-agent/service.ts`, `chat-service.ts`). You type
   "make a 30-second demo, zoom on each click and caption it"; the model calls tools like
   `getCurrentDocument`, `addZoom`, `addAnnotation`, `addSpeed`, `addAudio`, `transcribe`,
   `exportVideo`… each tool edits the document through the same store/service the UI uses.
2. **The MCP server** (next section) exposes the same tools to *external* agents.

Design pattern to notice: **the AI never gets special powers**. Every AI action is a
normal, validated tool call that goes through the same document operations and the same
save/undo/checkpoint machinery. That is why undo works after an AI edit, and why the AI
cannot make invalid documents (Zod schema validates).

Tool descriptions and the system prompt live next to the tools (`TOOL_DESCRIPTIONS`,
`buildSystemPrompt`). When we added `listSources` / `startRecording` (AI can record a take
by driving the app's own bar), the prompt and schema were updated together — an agent is
only as good as its tool documentation.

---

## 7. MCP server — the "power socket" for any AI client

- Code: `electron/mcp/windowrec-mcp-server.ts` (server, HTTP transport, auth, dispatch),
  `project-tools.ts` (createProject, importMedia, removeMedia, openProject…),
  `media-tools.ts` (listSources, startRecording, stopRecording, waitForRecording,
  exportVideo, exportAudio, exportCaptions, getFrames, getContactSheet, getBeforeAfter…).
- Protocol: **Model Context Protocol** over **HTTP** on `http://127.0.0.1:47821/mcp`.
  Requests are JSON-RPC-ish tool calls; every request carries
  `Authorization: Bearer <token>` (token shown in the app under **Settings → AI → MCP**;
  stored encrypted in `mcp-token.enc`).
- The server is **stateless**: a call = tools/list, tools/call, etc. Multiple AI clients can
  connect; a mutex/queue serialises document edits so two tools cannot race.
- Two modes share one codebase:
  - **in-app HTTP server** — edits the *open* project live; every other project needs a
    checkpoint (`createCheckpoint` / `restoreCheckpoint`) before edits.
  - **`windowrec mcp` (stdio)** — for clients that spawn a child process; it forwards
    document calls to the running app over the app channel (`mcp/app-channel.ts`), or
    works on files when the app is closed.
- Registration example (from the README):
  ```bash
  cmd mcp add --transport http --scope user windowrec http://127.0.0.1:47821/mcp \
    --header "Authorization: Bearer <token>"
  ```

---

## 8. Transcripts: local Whisper, opt-in

- **Default: nothing is transcribed automatically** (`autoTranscribe: false` in
  `src/lib/userPreferences.ts`). Opening a project makes no network call and shows no
  error. The user clicks **Transcribe** in the Transcript panel (or turns on *Automatic
  transcription* in Settings).
- The engine is a **separate helper process**: `whisper-stt-server.exe` in
  `electron/native/bin/win32-x64/`, built from `electron/native/whisper-stt/` (CMake +
  whisper.cpp v1.9.1 + ggml CPU backend + httplib + nlohmann/json; the build script is
  `scripts/build-whisper-stt.sh`, and the helper is an HTTP server on a loopback port).
- **Models** download once on first use to `%APPDATA%/windowrec/stt-models/whisper-ggml/`
  (`ggml-small-q8_0.bin` ≈ 264 MB + a Silero VAD model). `electron/stt/modelManager.ts`
  handles the download; `whisperServer.ts` spawns the helper, waits for `GET /` → 200, then
  posts WAV chunks to `POST /inference`; UI shows phases (extracting audio → downloading
  model → transcribing) and progress.
- Audio comes from the recording via FFmpeg (`electron/stt/extractAudio.ts`) — chunked,
  voice-activity detected, transcribed, results written into `document.transcripts[]`.
- Safety valves: silence is classified as *"no audio"* (not an error), a missing binary is a
  clear message, and cancellation aborts the job.

**Lesson:** a heavy native dependency is best isolated in its own process behind a tiny
HTTP contract. The app can crash, restart or cancel the helper without losing UI state.

---

## 9. Browser extension (MV3): recording only, then hand-off

Folder: `chrome-extension/` (load unpacked in Brave / Edge / Chrome developer mode). It is
deliberately a **small tool**: record → save → preview → hand off to the desktop app.

```
popup.html ──user picks source──▶ background.js (service worker)
                                    │  tabCapture.getMediaStreamId / desktopCapture id
                                    ▼
                                  offscreen.html (hidden document!)
                                    │  getUserMedia(chromeMediaSource) → MediaRecorder
                                    │  chunks → Blob → IndexedDB "windowrec" / "recordings"
                                    ▼
                                  bar.html (always-on-top popup window)
                                    timer · Pause/Resume · Stop
                                    │ stop ⇒ saved
                                    ▼
                                  result.html?id=… (preview tab)
                                    video player · rename · Save .webm
                                    Open in WindowRec (downloads → path → windowrec://import?path=…)
                                    Open MCP settings (windowrec://mcp) · Download link
```

Design facts worth learning:

- **Service worker** is the conductor but can be killed when idle → state is kept in
  `chrome.storage.session`, the recorder lives in the **offscreen document** (which stays
  alive), and the bar window is a separate small popup (`chrome.windows.create`) so it is
  never inside a tab recording.
- **Permissions are minimal and explained**: `tabCapture` (tab video+audio),
  `desktopCapture` (screen/window picker), `offscreen` (hidden MediaRecorder), `storage`,
  `downloads`, `system.display` (place the bar), `activeTab`.
- **No editing in the browser.** The UI says so; every "edit / AI / MCP" path points to the
  desktop app or the landing page. The extension is one job done well.
- **Hand-off via deep link**: `windowrec://import?path=<file>` lets the desktop app open
  the editor with the saved file already imported. The extension saves the blob with
  `chrome.downloads.download({url: blobUrl, …})`, waits for `downloads.onChanged` (`complete`),
  reads the real file path from `downloads.search({id})`, then opens the protocol URL. If
  the protocol goes nowhere (app not installed), the pages show a fallback: **download
  WindowRec** on the landing page.
- **MCP in the extension UI**: the popup and result pages show the local MCP endpoint
  `http://127.0.0.1:47821/mcp` (copy button), an **Open MCP settings** button
  (`windowrec://mcp` → desktop app opens Settings → AI → MCP) and a link to the landing
  page's MCP guide.
- Rich UI without a framework: `popup.css` / `result.css` / `bar.css` use design tokens that
  mirror the app's dark theme (`#0d121a` bg, `#3b82f6` brand, `#34d399` success).

**Lesson:** the browser sandbox gives you three different lifetimes (service worker =
short, offscreen page = long, popup window = user session). Pick the right container per
job and persist state in the storage that survives worker restarts.

---

## 10. Deep links, installer and the `windowrec` command

The NSIS installer (`electron-builder.json5` + `build/installer.nsh`) does three extra
things on top of copying the app:

1. **`windowrec.cmd` shim** in `%LOCALAPPDATA%\Microsoft\WindowsApps\` (already on PATH) —
   so `windowrec bar hide`, `windowrec bar show`, `windowrec export …`, `windowrec mcp`
   work from cmd/PowerShell right after install. Uninstall removes it.
2. **Registers the `windowrec://` protocol** in `HKCU\Software\Classes\windowrec`
   (`URL Protocol` + `shell\open\command`). The config-level `protocols` also feeds the
   Store manifest. Uninstall removes the key.
3. **Runs the app after install** (default NSIS `runAfterFinish`).

Deep links handled in `electron/main.ts` (`requestFromDeepLink`, `handleDeepLink`):
`windowrec://import?path=…`, `windowrec://mcp`, `windowrec://open`. On Windows/Linux they
arrive on the command line (`second-instance` forwards to the running app); on macOS via
`app.on("open-url")`. The editor renderer drains a pending link with
`takePendingDeepLink()` on mount and `onDeepLinkPending` while open
(`NewEditorShell.tsx`): `import` creates/uses a project and `addAsset(path)`, `mcp` opens
the AI/MCP settings dialog.

CLI (`electron/cli/args.ts` → `electron/cli/cliMain.ts`):
`export`, `record`, `sources`, `pack`, `captions`, `info`, `mcp`, **`bar`**, `help`.
`bar hide|show|toggle` is special: it is a *GUI* command forwarded to the running instance
(single-instance lock), not a headless run.

**Lesson:** OS integrations (protocol handlers, PATH shims) are part of the product's API
surface. Keep the parsing pure (`args.ts`) so it is easy to test, and keep the side effects
(native calls) thin.

---

## 11. Landing page & release

- Two Vite entries: `index.html` → editor app (`src/main.tsx`), `landing.html` → landing
  page (`src/landing/main.tsx` → `LandingPage.tsx` → `sections.tsx`, `components.tsx`,
  `site.ts`, `landing.css`). `npx vite build` writes `dist/` with both.
- All copy/links live in `src/landing/site.ts`: `DOWNLOADS` (installer / portable /
  extension URLs) and `LINKS` (`LINKS.download = DOWNLOADS.installer`). The hero, header,
  footer and download cards all read from it — change one file, every button follows.
- `public/downloads/` holds the actual binaries (installer, portable zip, extension zip);
  Vite copies `public/` to `dist/`. They are git-ignored and **excluded from the Electron
  asar** (`!dist/downloads/**`).
- `npm run web:release` (`scripts/prepare-web-release.mjs`) assembles
  `release/web-1.0.0/site/` with `index.html = landing.html` — that folder is the
  deployable site (see [deploy-to-render.md](./deploy-to-render.md)).
- Rendering style: the landing is statically rendered React with CSS animations
  (CSS `timeline`, `@keyframes`), no runtime chart libraries; fonts are local woff2 files.

---

## 12. Build pipeline (how a release is made)

```
npm run build:win
 ├─ build:native:win         → WGC capture helper (if toolchain present)
 ├─ fetch:ffmpeg             → ffmpeg.exe + shared DLLs + SDK headers into electron/native/
 ├─ fetch:onnxruntime        → onnxruntime.dll (webcam background segmentation)
 ├─ stage:vcomp              → MSVC runtime DLLs beside prebuilt binaries (if available)
 ├─ build:native:compositor  → compositor_view.node (Go bridge + C++ N-API)
 ├─ tsc                      → type-check + emit
 ├─ vite build               → dist/ (renderer + landing) + dist-electron/ (main + preload)
 ├─ licenses:generate        → build-licenses/THIRD-PARTY-LICENSES.txt
 └─ electron-builder --win   → NSIS installer in release/<version>/
```

Guards in `scripts/before-pack.cjs` refuse to package when: a required native file is
missing (`compositor_view.node`, `onnxruntime.dll`, ffmpeg DLLs), a shipped binary imports
a Visual C++ runtime DLL that is not shipped beside it, or the addon is older than its
sources. `scripts/after-pack.cjs` / `stage-vcomp-runtime.mjs` handle platform extras.

Helper artifacts for the Windows build (not committed; fetched or built on demand):
- **Whisper STT**: `electron/native/whisper-stt/` built with CMake + Ninja + g++ (MSYS2
  ucrt64) → `whisper-stt-server.exe` in `electron/native/bin/win32-x64/` (see §8).
- **Extension**: `npm run windowrec:extension:build` validates + zips
  `chrome-extension/dist/windowrec-extension.zip`.

---

## 13. Where the data lives (local-first)

| Data | Location |
| --- | --- |
| Projects (`.windowrec`) | `%APPDATA%/windowrec/projects` |
| Recordings | `%APPDATA%/windowrec/recordings` (setting to change) |
| Whisper models | `%APPDATA%/windowrec/stt-models/whisper-ggml` |
| MCP token / config | `%APPDATA%/windowrec/mcp-token.enc`, `mcp-server.json` |
| Editor settings | `editor-window.json`, `recording-settings.json`, renderer `localStorage` prefs |
| Extension recordings | IndexedDB `windowrec` → `recordings` (inside the browser profile) |

There is no account and no upload by default. Optional usage ping is a toggle in the tray
menu; MCP is loopback-only.

---

## 14. Patterns to take away

1. **Single source of truth document** → UI, AI, MCP, CLI and exporter are all views over
   one schema-validated JSON document with pure functions.
2. **Narrow doors** → preload allow-list, Zod schemas for tool arguments, loopback-only
   HTTP with a bearer token, permissions explained in the extension.
3. **Isolate heavy native code** → helper processes behind tiny contracts (Whisper HTTP
   server, capture helper, compositor addon) so failures degrade instead of crashing.
4. **Coordinate systems are bug factories** → pin zoom, document DIP vs CSS, test geometry
   as pure functions (`hudWindowBounds.ts`, `sceneDescription.test.ts`).
5. **Opt-in expensive features** → transcription, AI, MCP: off until asked, explicit states
   (queued / running / failed / done) instead of hidden failures.
6. **Deep links as glue** → the extension, landing page and app meet through one protocol
   (`windowrec://`) with pure URL parsing and thin handlers.
7. **Percent, not noise** → export progress shows only the percentage; details stay in logs.

---

## 15. Learning path (read in this order)

1. `electron/main.ts` (first 400 lines) + `electron/preload.ts` → process model & IPC.
2. `electron/windows.ts` `createHudOverlayWindow()` → transparent overlay, cursor polling, zoom pin.
3. `src/lib/ai-edition/schema/index.ts` → the document model.
4. `src/lib/ai-edition/store/projectStore.ts` + `undo.ts` → store, save, undo.
5. `src/native/sceneDescription.ts` (skim `buildSceneDescription`) → document → render scene.
6. `src/hooks/useScreenRecorder.ts` (skim the state machine) → recording flow.
7. `electron/mcp/windowrec-mcp-server.ts` + `electron/ai-edition/agent-tools.ts` (a few tool cases) → AI/MCP.
8. `electron/stt/whisperServer.ts` → helper process lifecycle.
9. `chrome-extension/background.js`, `offscreen.js`, `result.js` → MV3 lifetimes & deep-link hand-off.
10. `src/landing/site.ts` + `sections.tsx` + `landing.css` → landing page structure.
11. `scripts/before-pack.cjs` (headers only) + `electron-builder.json5` → packaging guardrails.

**Glossary**

| Term | Plain meaning |
| --- | --- |
| DIP | Device-independent pixel — Windows' logical pixel unit (scaled by display scale). |
| HUD / bar | The floating recording control window. |
| Scene description | Flat JSON the compositor draws: resolved clips, zooms, speed, annotations… |
| Speed region | A time span on the timeline with a playback multiplier (1×, 2×, 3×…). |
| Checkpoint & restore | Snapshot of a project the MCP server can roll back to. |
| Deep link | A custom URL (`windowrec://…`) that opens the installed app with a task. |
| MV3 | Chrome's Manifest V3 extension format: service worker + offscreen documents. |
| MCP | Model Context Protocol — standard way for an AI client to call tools over HTTP/stdio. |
| NSIS | The Windows installer format electron-builder produces for us. |
