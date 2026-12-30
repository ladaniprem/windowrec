# WindowRec — End-to-End Project Guide (everything, in order)

This is the **complete tour of the repository**: every folder, the files that matter, and
every user-visible flow traced from the first click (or key press) to the last byte written
to disk. Read it top to bottom once, then use it as a map whenever you open a file.

Companion docs:
- [`system-design-guide.md`](./system-design-guide.md) — the "why" behind each subsystem.
- [`learnings.md`](./learnings.md) — real bugs, causes and lessons.
- [`competitive-positioning.md`](./competitive-positioning.md) — market comparison & roadmap.
- [`deploy-to-render.md`](./deploy-to-render.md) — publishing the landing page.
- [`browser-extension.md`](./browser-extension.md) — the extension reference.

---

## 1. What the product is in one screen

WindowRec has **four surfaces** that meet through files, IPC and one URL scheme:

```
Browser extension (chrome-extension/)       Landing page (src/landing → landing.html)
  records tab/screen → preview →               marketing + downloads
  windowrec://import|mcp ───────────────┐      (published as release/web-1.0.0/site)
                                        ▼                    │ installer/zip
  AI client (Command Code, Claude, Cursor…) ── MCP ──▶  Electron desktop app (electron/ + src/)
  http://127.0.0.1:47821/mcp (bearer)             │  • bar (HUD)  • recorder  • editor
                                                  │  • AI agent   • Whisper   • export
                                                  ▼
                                        Local data: %APPDATA%/windowrec
```

One rule under everything: **the editor is a JSON document** (`AxcutDocument`), and the UI,
the AI chat, the MCP server, the CLI and the exporter are all views over that document.

---

## 2. Repository anatomy (every top-level folder)

| Path | What it is | Start reading at |
| --- | --- | --- |
| **`electron/`** | Main process (Node + native side): lifecycle, windows, tray, menus, shortcuts, IPC, recording, MCP server, AI agent, STT, CLI, deep links. | `electron/main.ts` |
| **`src/`** | Renderer (React + TS): recording bar UI, editor, landing page, document schema/store, pure helpers. | `src/App.tsx`, `src/components/ai-edition/NewEditorShell.tsx` |
| **`chrome-extension/`** | Manifest V3 browser recorder (record-only + hand-off). | `chrome-extension/background.js` |
| **`native/`** | C++ D3D11 compositor sources + shared helpers compiled into `compositor_view.node`. | `native/addon_bridge.cpp`, `native/compositor_*` |
| **`go/`** | Go compositor/geometry/encoding packages compiled into the Go bridge DLL used by the addon. | `go/bridge`, `go/scene`, `go/exportcontrol` |
| **`electron/native/`** | Platform helpers & payloads: `whisper-stt/` (source), `wgc-capture/` (C++ capture helper source), `compositor-view/build` (build output), `bin/win32-x64/` (shipped DLLs/exes/ffmpeg/onnx/whisper), `ffmpeg-sdk/` (build-time FFmpeg headers/libs). | `electron/native/README.md` |
| **`scripts/`** | Build/packaging/fetch/check tooling: `before-pack.cjs`, `build-windows-compositor-addon.mjs`, `build-native-bridge.mjs`, `fetch-ffmpeg.mjs`, `fetch-onnxruntime.mjs`, `stage-vcomp-runtime.mjs`, `generate-third-party-licenses.mjs`, `prepare-web-release.mjs`, `i18n-check.mjs`, `build-whisper-stt.sh`, `test-windows-*.mjs`. | `scripts/before-pack.cjs` (read the guard list) |
| **`build/`** | Installer resources: `installer.nsh` (PATH shim + `windowrec://` protocol), `appx/` tiles & manifest bits, `windowrec.ico` etc. | `build/installer.nsh` |
| **`public/`** | Static assets copied by Vite into `dist/`: icons, cursors, fonts, wallpapers, sounds, wasm, previews, and **`public/downloads/`** (installer, portable zip, extension zip). | `src/landing/site.ts` |
| **`docs/`** | All documentation + design reference screenshots. | `docs/windowrec-README.md` |
| **`release/`** | Generated artifacts: Windows installer (`release/<version>/`) and the Render-ready web release (`release/web-1.0.0/site/`). Git-ignored. | `release/web-1.0.0/RELEASE.txt` |
| **`dist/`, `dist-electron/`** | Vite outputs: renderer + landing (`dist/`), main + preload (`dist-electron/`). | — |

### 2.1 Key files inside `electron/` (main process)

| File | Role |
| --- | --- |
| `main.ts` | Boot: CLI parse → single-instance lock → deep-link handling → appReady → tray/menu/shortcuts → **opens the editor first** → IPC handlers → MCP start. Owns `showMainWindow`, `showRecordingBar`/`hideRecordingBar`/`toggleRecordingBar`, bar hide/show commands, tray & app menus, `windowrec://` handlers. |
| `preload.ts` | The **only** bridge to the renderer: `window.electronAPI.*` (ipcRenderer.invoke/send wrappers). Every callable capability is listed here. |
| `electron-env.d.ts` | TypeScript type of `window.electronAPI` (keeps preload and renderer in sync). |
| `windows.ts` | Creates every window: HUD overlay (`createHudOverlayWindow`), editor (`createEditorWindow`), source selector, countdown overlay, notes, camera preview. HUD specifics: zoom pin, cursor polling, click-through, bounds clamp, content protection, `hideHudOverlay`/`showHudOverlay`/`isHudOverlayHidden`. |
| `hudWindowBounds.ts` | Pure geometry: clamp bar bounds/content into the work area (unit-tested). |
| `bringToFront.ts` | restore + show + focus helper. |
| `globalShortcut.ts` | Two global shortcuts: **openApp** (Ctrl+Shift+R → show recording bar) and **toggleBar** (Ctrl+Shift+H → show/hide bar). Persisted in `shortcuts.json`. |
| `ipc/handlers.ts` | The big IPC registry: sources, recording start/stop/state, recording prefs, project open/save dialogs, export save path/write, file pickers, cameras/mics, camera preview, notes, countdown overlay, shortcuts get/save, etc. |
| `recording/` | Display-sleep blocker, recordings-folder manager, native Windows capture stop. |
| `native-bridge/` | TS services around native helpers: compositor view service, cursor recording session (Windows), AI edition service (documents/assets). |
| `stt/` | Local speech-to-text: `modelManager.ts` (downloads ggml model + Silero VAD to userData), `whisperServer.ts` (spawns helper, `/inference` HTTP client, retries, GPU→CPU), `extractAudio.ts` (FFmpeg → WAV chunks), `index.ts` (SttManager: queue, phases, progress), `chunking.ts`. |
| `mcp/` | MCP server: `windowrec-mcp-server.ts` (HTTP transport, bearer auth, tool registry, checkpoints), `project-tools.ts` (`createProject`, `importMedia`, `removeMedia`, `openProject`, `listProjects`…), `media-tools.ts` (`listSources`, `startRecording`, `stopRecording`, `waitForRecording`, `exportVideo`, `exportAudio`, `exportCaptions`, `getFrames`, `getContactSheet`, `getBeforeAfter`…), `editor-document-host.ts` (bridge to the open editor), `app-channel.ts` (stdio `windowrec mcp` forwarding), `stdio-server.ts`, `openscreen-mcp-server.ts` (alias copy). |
| `ai-edition/` | In-app AI: `agent-tools.ts` (every document tool + executor + descriptions), `deep-agent/service.ts` (system prompt, tool list, provider loop), `chat-service.ts` (chat persistence, streaming, compaction), `chat-model.ts`, `caption-tools.ts`, `editor-settings-tool.ts`. |
| `cli/` | Headless CLI: `args.ts` (pure argv parser: `export`,`record`,`sources`,`pack`,`captions`,`info`,`mcp`,`bar`,`help`), `cliMain.ts` (boots Electron without windows, drives hidden runners, NDJSON progress), `projectCommands.ts`. |
| `hudWindowBounds.ts`, `edit-menu.ts`, `menuKeyboard`-ish helpers, `about.ts`, `i18n.ts` | Smaller pure helpers for the UI chrome. |
| `ipc/nativeBridge.ts` | Adapter protocol between renderer store and main-process services (documents, compositor, assets). |

### 2.2 Key files inside `src/` (renderer)

| Path | Role |
| --- | --- |
| `src/main.tsx`, `src/App.tsx` | Entry. `App.tsx` reads `?windowType=` and mounts LaunchWindow (HUD) / NewEditorShell (editor) / NotesWindow / countdown overlay / etc. |
| `src/components/launch/LaunchWindow.tsx` | The floating recording bar UI: hit-testing with cursor, click-through toggling, record/pause/stop, source picker, mic/cam/system-audio toggles, language menu, notes, Studio hand-off, **Hide bar**, Quit. |
| `src/components/launch/HudControls.tsx` | Presentational bar controls (including `HudWindowControls` with hide/close buttons). |
| `src/components/launch/NotesWindow.tsx` | Teleprompter notes (Tiptap editor, scrolling, mirror, font size, persistence). |
| `src/hooks/useScreenRecorder.ts` | The recording state machine: source → countdown → start → pause → stop → hand-off; talks to preload. |
| `src/components/ai-edition/NewEditorShell.tsx` | Editor composition root: modes **Media / Edit / Rec**, top bar, chat panel, stage, timeline, dialogs, export, deep-link import handling, autosave/undo integration. |
| `src/components/ai-edition/v4/EditorTopBar.tsx` | Top bar + wordmark app menu (new/open/save, settings, About, diagnostics, **Show recording bar**, theme, language). |
| `src/components/ai-edition/v4/MediaStage.tsx` | Media tab: asset cards, search, import, **delete with confirm**, Transcript panel (Names and terms, language + **Transcribe/Regenerate** button, status hints). |
| `src/components/ai-edition/v4/V4Timeline.tsx` | Timeline: clips, trims, zoom/speed/annotation/layout pills, playhead, transport, drag/trim/resize interactions. |
| `src/components/ai-edition/v4/RecStage.tsx` | Rec mode: source, audio/mic/camera/cursor prefs, **Recording bar row (Show / Hide)**, shortcut hint, Start recording. |
| `src/components/ai-edition/v4/FloatingInspector.tsx` | Inspector for the selected region: zoom presets, **speed control (0.5×, 1×, 1.5×, 2×, 3×, 4× + custom)**, annotation styling, layout, camera, effects. |
| `src/components/ai-edition/ExportDialog.tsx` | Export dialog: format/quality/fps, save path, progress card (**percentage only**), done state, star prompt, reveal in folder. |
| `src/components/ai-edition/Preview.tsx`, `VirtualPreview.tsx`, `NativeCompositorOverlay.tsx` | Preview: DOM video preview + native compositor overlay canvas synced to the playhead. |
| `src/components/ai-edition/LeftPanel.tsx` (ChatStripPanel) | The in-app AI chat panel. |
| `src/components/ai-edition/TranscriptionStatus.tsx`, `TranscriptionSettings.tsx`, `McpServerSettings.tsx`, `ProviderSettings.tsx` | Transcript status/pill, "Automatic transcription" toggle (default off), MCP server settings (URL + token + enable), AI provider settings. |
| `src/lib/ai-edition/schema/index.ts` | The **document schema** (Zod) — see §4. |
| `src/lib/ai-edition/store/projectStore.ts` | Zustand store of the open project (document, dirty, addAsset, removeAsset, saveDocument, loadProject). |
| `src/lib/ai-edition/store/useTimeline.ts` | Timeline operations (`addSpeed` default 1×, `addZoom`, `addTrim`, `updateSpeedSpan`, …). |
| `src/lib/ai-edition/store/undo.ts`, `undoStack.ts` | Undo/redo snapshots. |
| `src/lib/ai-edition/store/transcriptionStore.ts` | Transcription job queue (opt-in), pump, failure classification. |
| `src/lib/ai-edition/document/*` | Pure document operations (`timeline.ts` regions, `transcript.ts`, `audioOverhang.ts`, `timelineMap.ts`). |
| `src/lib/ai-edition/timeline/*` | Pure timeline math (`speed.ts`, `regionTracks.ts`, `clipDuration.ts`, `zoom-preview.ts`…). |
| `src/lib/exporter/*` | Shared export helpers (`outputFrameCount`, `timelineSegments`, `audioExport`, `mp4ExportSettings`, `voiceoverMix`…). |
| `src/lib/cursor/*` | Cursor telemetry, path smoothing, cursor themes. |
| `src/native/sceneDescription.ts` | **Document → flat scene JSON** for the compositor (`buildSceneDescription`). |
| `src/native/compositorViewClient.ts` | Calls the native addon (load scene, frame request, export). |
| `src/native/browserShim.ts` | Fake native bridge for browser/tests. |
| `src/lib/shortcuts.ts` | Shortcut actions (incl. **openApp Ctrl+Shift+R**, **toggleBar Ctrl+Shift+H**), defaults, labels, conflict detection, `formatBinding`. |
| `src/contexts/ShortcutsContext.tsx` | Loads/persists shortcuts, re-registers global shortcuts. |
| `src/lib/userPreferences.ts` | localStorage preferences (appearance defaults, **autoTranscribe false**, etc.). |
| `src/lib/projectDefaults.ts` | `DEFAULT_PROJECT_APPEARANCE` — `padding: 0` (edge-to-edge recording, no white border). |
| `src/landing/*` | The marketing landing page: `LandingPage.tsx`, `sections.tsx` (hero, record, capture, AI, **use cases**, FAQ, downloads, footer), `components.tsx` (DownloadCta, shots, DownloadCta meta), `site.ts` (`SITE`, `LINKS`, `DOWNLOADS`), `landing.css`. |
| `src/i18n/*` | 20 locales × 7 namespaces (common, editor, launch, settings, shortcuts, timeline, dialogs). `scripts/i18n-check.mjs` enforces key parity. |
| `src/components/video-editor/*` | Legacy/shared editor pieces still used (customPlaybackSpeed parser, shortcuts dialog, editorDefaults). |
| `src/utils/*`, `src/styles/*` | Platform helpers, formatting, design tokens (`design-tokens.css`, `fonts.css`). |

### 2.3 Browser extension files — see `chrome-extension/README.md`

`manifest.json` · `background.js` (service worker, state in `chrome.storage.session`) ·
`offscreen.html/.js` (MediaRecorder + IndexedDB) · `bar.html/.css/.js` (floating bar
window) · `popup.html/.css/.js` (record + app/MCP card) · `picker.html/.css/.js` (screen
picker page) · `result.html/.css/.js` (preview, **Open in WindowRec**, Save/Delete, MCP
card) · `links.js` (landing/MCP URLs + deep-link helper) · `icons/*` · `build.mjs`
(validate + zip → `dist/windowrec-extension.zip`).

---

## 3. End-to-end flows (step by step)

### Flow A — Launch → the editor opens first

1. `electron/main.ts` starts. `parseCliArgs(process.argv)` decides mode:
   - a CLI subcommand (`export`, `record`, `sources`, `pack`, `captions`, `info`, `mcp`) →
     headless `runCli`, no windows.
   - `bar hide|show|toggle` → GUI mode that opens **only the bar** and applies the action.
   - no subcommand → normal GUI.
2. `app.requestSingleInstanceLock()` — a second launch forwards its argv (`second-instance`)
   to the running instance: `windowrec://…` deep link → `handleDeepLink`; `bar …` →
   `applyBarCommand`; otherwise → `showMainWindow()`.
3. `startupDeepLink = deepLinkFromArgv(process.argv)` — a `windowrec://` URL that launched
   this cold instance.
4. `appReady` runs: registers `windowrec://` protocol client, permissions handlers,
   `registerIpcHandlers(...)` (all IPC), tray, app menu, **loads and registers the two global
   shortcuts**, STT IPC, MCP app-channel.
5. **`createEditorWindowWrapper()`** → `createEditorWindow()` → loads
   `index.html?windowType=editor` → `src/App.tsx` mounts `NewEditorShell`.
6. The recording bar is **not** shown by default. Ways to open it: **Ctrl+Shift+R** (Open
   App global shortcut → `showRecordingBar`), tray **Show recording bar**, the editor
   wordmark menu's **Show recording bar** row, the editor **Rec** tab's Show button,
   `windowrec bar show`, or starting a recording.
7. `startupDeepLink` (if any) is applied after the window is created.

**Key files:** `electron/main.ts` (boot), `electron/windows.ts` (`createEditorWindow`),
`src/App.tsx`, `src/components/ai-edition/NewEditorShell.tsx`.

### Flow B — Recording with the floating bar

1. `showRecordingBar()` in `main.ts`: if the editor is the main window, force-close it (the
   editor and the bar share the single main-window slot), otherwise bring the HUD forward /
   create it (`createHudOverlayWindow` in `windows.ts`).
2. HUD window facts: transparent, frameless, `alwaysOnTop`, `skipTaskbar`, `show: false`
   until ready; zoom pinned to 100% (`pinHudZoom`); content-protection so it stays out of
   recordings.
3. **Click-through**: the window ignores mouse events until the pointer is over a real
   control. `LaunchWindow.tsx` receives cursor DIP coordinates (`hud-overlay-cursor`, main
   polls `screen.getCursorScreenPoint()` every 32 ms), scales them into CSS viewport
   coordinates, and calls `setHudOverlayIgnoreMouseEvents(false/true)` (`hud-overlay-*` IPC).
4. **Pick a source**: `getSources` (`desktopCapturer`) or the source-selector window;
   selection persisted (`select-source`, `get-selected-source`, last-source memory).
5. **Record** (renderer `useScreenRecorder.ts`):
   - countdown overlay (if enabled) → `startRecording` IPC → main routes to the recorder.
   - Windows prefers the native **WGC capture helper** (`electron/native/wgc-capture/`,
     bridge `windowsNativeRecordingSession.ts`); without it the browser capture fallback
     records a `.webm` (`nativeWindowsRecording.ts` contract). System audio, microphone,
     camera, cursor mode are part of the request; cursor telemetry is captured separately.
   - frames/audio stream to disk in `%APPDATA%/windowrec/recordings` continuously
     (`recorderHandle.ts`, `closeRecordingStream`) with a bitrate budget from
     `recordingBitrateFor` (0.12 bpp, capped, fps-scaled → 5-hour take ≈ 34 GB).
   - display sleep is blocked during a take (`setDisplaySleepBlocked`).
6. **Pause / stop / restart / cancel** from the bar (`recording` IPC), tray menu changes to
   **Stop Recording** while recording (`updateTrayMenu(true)`).
7. On stop: the recording is written, metadata saved (`recordingSession.ts`), the app calls
   `switchToEditor` → editor opens → `importPendingRecording()` adds the take as an asset
   (and maybe auto-zoom suggestions from cursor data).

### Flow C — Editing: document in, document out

1. `projectStore` holds `document: AxcutDocument | null` + `dirty`. `loadProject` reads a
   `.windowrec` file through IPC (`nativeBridgeClient` → main `document-service.ts`).
2. Every UI action is a **pure document transformation** then `saveDocument(next, { history })`:
   - timeline edits (`useTimeline.ts`): addSpeed (default **1×**), addZoom, addTrim,
     updateSpeedSpan, updateSpeedValue (presets 0.5/1/1.5/2/3/4 or custom text), …
   - media: `addAsset` / `removeAsset` (removes asset + its clips/trims/tracks), import picker.
   - annotations, layout changes, audio layers, captions settings, speed, transcript word edits.
3. `saveDocument` writes the project via IPC (main `document-service.ts`) and, with
   `history: true`, pushes an undo snapshot. Undo/redo restore whole documents.
4. Preview follows the playhead: `sceneDescription.buildSceneDescription(document)` →
   `compositorViewClient` → native `compositor_view.node` draws the composed frame; fallback
   DOM preview when the native addon is absent.
5. `MediaStage` transcript panel: shows transcript if present; otherwise the Transcribe
   button (`transcriptionStore.request(assetId, lang)`).

### Flow D — Preview & export (the native pipeline)

1. `ExportDialog.tsx`: choose format (MP4 / GIF / audio WAV-M4A), quality, fps → pick output
   path → export request goes to main (`export` IPC / native bridge).
2. Main/native (`native-bridge`, `native/*.cpp`, `go/*`):
   - `buildSceneDescription(document)` (TS, before IPC) resolves clips, speed regions,
     zooms, annotations, cursor, camera, captions → scene.
   - `outputFrameCount(clips, speedRegions, fps)` counts speed-aware output frames.
   - for each frame: D3D11 compositor draws the scene (`compositor_*.cpp`), hardware/software
     H.264 encoder encodes (`video_encoder.cpp`), audio is mixed/encoded
     (`aac_encoder.cpp`, `voiceoverMix`), muxed to MP4 (`mp4_export.cpp`) or GIF
     (`go/gif`), or audio-only export.
   - progress reports frame counts → `ExportDialog` converts to **percentage only** (no frame
     counters/ETA) and draws the progress bar; CLI prints `Exporting 42%` only.
3. On completion: reveal-in-folder button, star prompt, done state. Export folder remembered
   in preferences.

### Flow E — AI editing inside the app

1. Settings → AI: connect a provider (OpenAI / Anthropic / Mistral / compatible endpoint /
   local), toggle **Agent edits**.
2. Chat panel sends the prompt → `electron/ai-edition/chat-service.ts` →
   `deep-agent/service.ts`: builds the system prompt + the tool list (document tools from
   `agent-tools.ts`, plus `listSources` & `startRecording`).
3. The model calls tools (e.g. `addZoom`, `addAnnotation`, `addSpeed`, `transcribe`,
   `exportVideo`); each tool validates its args with Zod, edits through the same document
   path as the UI (`applyTransforms` / `saveDocument`), so **Ctrl+Z undoes AI edits**.
4. Recording tools drive the app's own bar: `listSources` → `startRecording` (closes editor,
   opens bar, starts capture) → `stopRecording` (take opens as a project).
5. Chat history persists per project (`chat-service.ts`); safe tool permissions are gated by
   the "Agent edits" setting and per-tool confirmation.

### Flow F — MCP server (external AI clients)

1. Settings → AI → MCP: enable server (default `http://127.0.0.1:47821/mcp`) and copy the
   bearer token. Server started in `main.ts` via `mcpController.startIfEnabled()`.
2. Client (Command Code etc.) connects with `Authorization: Bearer <token>`; the server
   checks Host/Origin, parses JSON-RPC-ish tool calls, dispatches through
   `windowrec-mcp-server.ts`.
3. Tools are grouped:
   - documents: `getCurrentDocument`, `getTimeline`, `addZoom`, `addTrim`, `addSpeed`,
     `addAnnotation`, `addAudio`, `addLayoutChange`, `addShaderEffect`, `setVocabulary`,
     `getTranscript`, `getTranscriptWords`, `setAnnotation`, `addCameraFullscreen`, …
   - projects/media: `createProject`, `importMedia`, `removeMedia`, `listProjects`,
     `transcribe`, `listSources`, `startRecording`, `stopRecording`, `waitForRecording`,
     `exportVideo`, `exportAudio`, `exportCaptions`, `getAudioReport`, `getFrames`,
     `getContactSheet`, `getBeforeAfter`, `createCheckpoint`, `restoreCheckpoint`, …
4. The **open editor project** is edited live through `editor-document-host.ts` (host adapter
   in the renderer calls the same store actions); **other projects** are edited on the file
   service after `createCheckpoint` (restore = rollback). One queue serialises edits.
5. `windowrec mcp` (stdio) serves the same tools for clients that spawn a child process,
   forwarding document calls to the running app via `mcp/app-channel.ts`.

### Flow G — Local transcription (opt-in)

1. Default: `autoTranscribe` is **false** (`userPreferences.ts`) — opening a project makes no
   transcription job and shows no failure. `src/App.tsx`/`NewEditorShell` only runs
   `useAutoTranscription()` (which queues work only when the preference is on and assets lack
   transcripts).
2. User clicks **Transcribe** in Media → Transcript panel → `transcriptionStore.request(id,
   lang)` → `transcribeAsset()` → `extractAudio` (FFmpeg → 16 kHz mono WAV chunks) → Stt IPC
   (`stt:transcribe`) → `main.ts registerSttIpc` → `SttManager`.
3. `SttManager` ensures models: downloads `ggml-small-q8_0.bin` (~264 MB) + Silero VAD into
   `%APPDATA%/windowrec/stt-models/whisper-ggml/` (Chromium network stack → respects proxy).
4. Spawns `whisper-stt-server.exe` (`electron/native/bin/win32-x64/`, built from
   `electron/native/whisper-stt/` with CMake + whisper.cpp v1.9.1 + patched char-level DTW +
   CPU backend) with `--model`, `--vad-model`, `--port`, `--host`, `--threads`; waits for
   `GET /` → 200, then `POST /inference` per chunk.
5. Result written into `document.transcripts[]` (words with timings + segments), saved as a
   non-history document update (not an undo step). Failures: "no audio" is informational;
   a missing helper shows a clear message; the queue fails remaining jobs once for transient
   engine errors.
6. Captions are derived from transcripts (`src/lib/ai-edition/captions/*`), exportable as
   burned-in or `.srt`/`.vtt`.

### Flow H — Browser extension → desktop app

1. Click toolbar icon → `popup.html`: **Record this tab** (with tab audio) or **Record screen
   or window** (opens `picker.html` → browser picker).
2. `background.js` (service worker) gets stream id(s):
   `chrome.tabCapture.getMediaStreamId({targetTabId})` or receives desktopCapture stream id from
   the picker page; ensures the offscreen document (`offscreen.html`).
3. `offscreen.js`: `navigator.mediaDevices.getUserMedia` with `chromeMediaSource:
   "tab"`/`"desktop"` + streamId → `MediaRecorder` (best WebM codecs) → chunks collected; on
   stop → Blob → IndexedDB (`windowrec` → `recordings`).
4. Bar: `bar.html` is a separate always-on-top popup window (`chrome.windows.create`) showing
   the timer, Pause/Resume, Stop. State lives in `chrome.storage.session` so the worker can
   be killed anytime without losing the recording.
5. After stop: `background.js` opens `result.html?id=…`: video preview, rename, Save `.webm`,
   Delete, **Open in WindowRec**:
   - downloads the blob via `chrome.downloads.download` → waits for `downloads.onChanged`
     `complete` → `downloads.search({id})` → real local path;
   - opens `windowrec://import?path=<encoded path>`;
   - if the app is not installed (no protocol handler), shows the "download WindowRec" link to
     the landing page.
6. MCP from the extension: popup/result show `http://127.0.0.1:47821/mcp` (copy),
   **Open MCP settings** → `windowrec://mcp`, and a link to the landing page's MCP guide.

### Flow I — Deep links (`windowrec://`) inside the desktop app

- `windowrec://import?path=…` → `requestFromDeepLink` validates the file exists →
  `handleDeepLink`: if the editor is open, bring it forward; otherwise create the editor
  window → `deliverDeepLink(request)` stores it in `pendingDeepLink` and sends
  `deep-link-pending` to the editor renderer.
- Renderer: `NewEditorShell.tsx` calls `takePendingDeepLink()` on mount and `onDeepLinkPending`
  while open → `import` creates/uses a project and calls `addAsset(path)`;
  `mcp` opens Settings → AI → MCP (`openDialog("providers")`); `open` just opens the editor.
- Arrival paths: Windows/Linux command line (`startupDeepLink` or `second-instance`), macOS
  `app.on("open-url")`. Installer writes the registry keys (`build/installer.nsh`).

### Flow J — CLI and `windowrec` command

- `electron/cli/args.ts` (pure parser, testable) → `parseCliArgs` returns a `CliCommand`:
  `export`, `record`, `sources`, `pack`, `captions`, `info`, `mcp`, `bar hide|show|toggle`.
- `electron/cli/cliMain.ts` runs headless: boots Electron with isolated session data,
  creates hidden runner windows (`windowType=cli-export|cli-record`), drives the same
  renderer runners (`src/cli/CliExportRunner.tsx` etc.), reports NDJSON / human progress,
  exports files. `sources` lists displays/windows/mics/cameras; `pack` copies project+media
  into a portable folder; `captions` transcribes + turns captions on.
- `bar` is the exception: it needs the GUI — forwarded to the running instance
  (`second-instance`) or applied to the freshly created bar.
- Installer puts `windowrec.cmd` in `%LOCALAPPDATA%\Microsoft\WindowsApps` pointing to
  `$INSTDIR\WindowRec.exe`, so `windowrec …` works from cmd/PowerShell.

### Flow K — Build → installer → web release → Render

1. `npm run build:win` = native helper build → `fetch:ffmpeg` → `fetch:onnxruntime` →
   `stage:vcomp` → `build:native:compositor` → `tsc` → `vite build` →
   `licenses:generate` → `electron-builder --win`.
2. `vite build` builds: renderer + landing (`dist/`), main (`dist-electron/main.js`),
   preload (`dist-electron/preload.mjs`). See `vite.config.ts` (three builds, entry
   `index.html` + `landing.html`).
3. `electron-builder.json5`: files = `dist`, `dist-electron` (excluding `dist/downloads/**`
   and node_modules); `extraResources` = `electron/native/bin` (`win32-*/*`, no ffmpeg.exe);
   NSIS `include: build/installer.nsh` (cmd shim + protocol registry); `protocols:
   [{ name: WindowRec, schemes: ["windowrec"] }]`; `beforePack: scripts/before-pack.cjs`
   (refuses missing/stale/unsafe native payloads), `afterPack: scripts/after-pack.cjs`.
4. Output: `release/<version>/WindowRec.Setup.<version>-x64.exe`.
5. `npm run windowrec:extension:build` validates + zips the extension to
   `chrome-extension/dist/windowrec-extension.zip`.
6. `npm run web:release` = `tsc` + `vite build` + `scripts/prepare-web-release.mjs` →
   `release/web-1.0.0/site/` with **`index.html` = landing page** (+ `landing.html`,
   `editor.html`, `assets/`, `downloads/`). Deploy that folder to Render (see
   `deploy-to-render.md`).

### Flow L — Landing page

- `landing.html` loads `src/landing/main.tsx` → `LandingPage.tsx` → sections: header, hero
  (wordmark animation + DownloadCta), recording/compression showcase, capture, AI editing,
  **use cases** (Product demos / Bug reports / Tutorials / Team updates), FAQ, community,
  final CTA, footer, plus a bottom mini-player bar. CSS lives in `landing.css` (tokens,
  keyframes, light theme).
- Download links come from `src/landing/site.ts`: `DOWNLOADS.installer`, `.portable`,
  `.extension` (all `/downloads/…` relative; `LINKS.download = DOWNLOADS.installer`).
  The `#download-cta` desk block lists all three cards (installer, portable, browser
  extension). `public/downloads/` holds the binaries; Vite copies them into `dist/downloads/`.

---

## 4. The document model (what an edit really changes)

`AxcutDocument` (`src/lib/ai-edition/schema/index.ts`) in plain words:

- `project` — id, title, `settings` (incl. `vocabulary` = names/terms passed to Whisper).
- `assets[]` — media files: id, path, kind (`video|audio|image`), label, duration, video/audio
  probe info, `hasCameraTrack`, `transcriptionFailure` (persisted only for permanent failures).
- `timeline` — `clips[]` (`assetId`, `sourceStartSec`/`sourceEndSec`,
  `timelineStartSec`/`timelineEndSec`, …), plus region lists (trims, zoom ranges, speed
  ranges, layout spans).
- `legacyEditor` — migrated fields: **`speedRegions[]`** `{ id, startMs, endMs, speed }`,
  `cameraFullscreenRegions`.
- `annotations[]` — text / arrow / blur: time span, position (`x/y/width/height` in %), style.
- `transcripts[]` — per asset: `language`, `words[]` (`id, segmentId, text, startSec, endSec`),
  `segments[]`.
- audio (`audioTracks[]` with gains), cursor (`cursor` settings), `zoom`, `layout`, captions
  config, appearance (`padding`, `borderRadius`, `background`, `webcam`, …), shader effects.

Pure helpers over this document: `src/lib/ai-edition/document/*`, `timeline/*`,
`src/lib/exporter/*`, `src/native/sceneDescription.ts`. **If a feature changes what the video
looks like, it changes this document and nothing else.**

---

## 5. Where state & data live

| Data | Location | Written by |
| --- | --- | --- |
| Projects (`.windowrec`) | `%APPDATA%/windowrec/projects/` | `document-service.ts` |
| Recordings | `%APPDATA%/windowrec/recordings/` (changeable in settings) | recorder pipeline |
| Whisper models | `%APPDATA%/windowrec/stt-models/whisper-ggml/` | `stt/modelManager.ts` |
| MCP token/config | `%APPDATA%/windowrec/mcp-token.enc`, `mcp-server.json` | MCP controller |
| Shortcuts | `%APPDATA%/windowrec/shortcuts.json` | `save-shortcuts` / `update-global-shortcut` |
| Editor window state / recording prefs | `editor-window.json`, `recording-settings.json` | main |
| App preferences (padding, autoTranscribe, theme…) | renderer `localStorage` (`windowrec_user_preferences`) | `userPreferences.ts` |
| Extension recordings | browser **IndexedDB** `windowrec` → `recordings` | `offscreen.js` |
| Extension state | `chrome.storage.session` (`wrState`) | `background.js` |

### Representative IPC channels (preload → main)

| Channel | Direction | Purpose |
| --- | --- | --- |
| `hud-overlay-set-size` / `hud-overlay-content` | send/invoke | bar measures its content, main clamps & positions |
| `hud-overlay-ignore-mouse-events` | send | click-through toggle from renderer hit-test |
| `hud-overlay-cursor` | main → renderer | cursor position (DIP) while click-through |
| `hud-overlay-hide` / `hud-overlay-close` | send | hide bar / quit app |
| `show-recording-bar` / `hide-recording-bar` | invoke | activate/deactivate the bar from editor UI |
| `switch-to-hud` / `switch-to-editor` / `start-new-recording` | invoke | window hand-offs |
| `get-sources` / `open-source-selector` / `select-source` | invoke | capture source |
| `start-recording`… (recording IPCs) | invoke/send | recorder lifecycle |
| `open-video-file-picker` / `open-audio-file-picker` | invoke | media import |
| `pick-export-save-path` / `write-export-to-path` | invoke | export destination |
| `get-shortcuts` / `save-shortcuts` / `update-global-shortcut` | invoke | shortcuts |
| `take-pending-deep-link` / `deep-link-pending` | invoke / main→renderer | `windowrec://` hand-off |
| `stt:transcribe` / progress events | invoke / main→renderer | local Whisper |
| `show-about` / `save-diagnostics` / `check-for-updates` | invoke | app menu actions |
| `set-recording-prefs` / `get-recording-prefs` | invoke | Rec mode state shared with the bar |

---

## 6. Configuration cheat-sheet

- **Shortcuts** (`src/lib/shortcuts.ts` → `shortcuts.json`): `openApp` = Ctrl+Shift+R
  (opens/activates the bar), **`toggleBar` = Ctrl+Shift+H** (show/hide the bar from anywhere),
  `addZoom Z`, `addTrim T`, `addSpeed S`, `addCameraFullscreen C`, `addAnnotation A`,
  `addAudio M`, `addVoiceover V`, `deleteSelected Ctrl+D`, `playPause Space`, `copy Ctrl+C`,
  `paste Ctrl+V`; fixed: Undo/Redo, pan/zoom timeline, frame step, annotation cycling.
- **Bar visibility**: opened by Ctrl+Shift+R, Ctrl+Shift+H (toggle), tray menu, wordmark row,
  Rec tab (Show/Hide), `windowrec bar show|hide|toggle`. Hidden via bar's Hide button,
  tray/menu, Ctrl+Shift+H, `windowrec bar hide`.
- **Build & checks**: `npm run lint` (Biome: tabs, double quotes, LF, 100 cols),
  `npx tsc --noEmit`, `npm run test` (Vitest; set `NODE_ENV=test` on Windows shells),
  `node scripts/i18n-check.mjs`, `npx biome check .` must stay at 0 errors.
- **Environment languages**: 20 locales in `src/i18n/locales`; envelope names
  (`en/editor.json` etc.) mirrored by `electronLanguages` in electron-builder.

---

## 7. Failure modes & where to look

| Symptom | Likely cause | Check / fix |
| --- | --- | --- |
| Bar shown but clicks pass through | zoom ≠ 100% or cursor scaling mismatch | `windows.ts pinHudZoom`, `LaunchWindow.tsx` cursor scaling, `.vscode` irrelevant; clear persisted zoom. |
| `Cannot access 'X' before initialization` at boot | module-level `const` used before declaration (ESM TDZ) | move the constant above its first use (see `DEEP_LINK_SCHEME` in `main.ts`). |
| "Transcription is not available" | `whisper-stt-server.exe` missing in `electron/native/bin/win32-x64/` | build `electron/native/whisper-stt` (CMake + Ninja + g++ / `scripts/build-whisper-stt.sh`); models download on first run. |
| Export looks white-bordered | project appearance `padding` > 0 | `DEFAULT_PROJECT_APPEARANCE.padding = 0`; fix existing project's padding. |
| `before-pack` refuses to package | missing native file, CRT-importing DLL not shipped, or stale addon | read the exact message; run `fetch:ffmpeg` / `fetch:onnxruntime` / `stage:vcomp` / `build:native:compositor`. |
| Installer build fails renaming `win-unpacked` | file lock (VS Code watcher, editor) on `default_app.asar` | build to another output dir (`--config.directories.output=…`) or close the watcher. |
| Deep link does nothing | protocol not registered (dev) or file missing | installer registry `HKCU\Software\Classes\windowrec`; in dev `app.setAsDefaultProtocolClient` with electron path; `requestFromDeepLink` requires the file to exist. |
| Extension "Open in WindowRec" fails | blob URL download unsupported / app missing | falls back to plain save + shows **download WindowRec** link to the landing page. |
| Build hangs for minutes | another process hogging CPU (VS Code extension host, etc.) | check CPU; exclude large folders in `.vscode/settings.json` (`files.watcherExclude`, `search.exclude`). |

---

## 8. Reading order (the shortest path from zero to confident)

1. `docs/windowrec-README.md` — quick product + commands.
2. This file, sections 1–3 — the map and the flows.
3. `src/lib/ai-edition/schema/index.ts` — the document (the heart).
4. `electron/main.ts` (first ~400 lines: boot, windows, helpers), then `preload.ts`.
5. `electron/windows.ts` → `createHudOverlayWindow`, `hideHudOverlay`, `showHudOverlay`.
6. `src/components/ai-edition/NewEditorShell.tsx` + `v4/*` components.
7. `src/native/sceneDescription.ts` (read `buildSceneDescription`) + `ExportDialog.tsx`.
8. `electron/ai-edition/agent-tools.ts` (a few tools) + `mcp/windowrec-mcp-server.ts`.
9. `electron/stt/whisperServer.ts` + `modelManager.ts`.
10. `chrome-extension/background.js` → `offscreen.js` → `result.js`.
11. `electron/cli/args.ts`, `build/installer.nsh`, `electron-builder.json5`, `scripts/before-pack.cjs`.
12. `src/landing/site.ts` + `sections.tsx` + `landing.css`, then `scripts/prepare-web-release.mjs`.

**Glossary** is at the end of [`system-design-guide.md`](./system-design-guide.md).
