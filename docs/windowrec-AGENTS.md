# Repository Guidelines (WindowRec)

WindowRec is an Electron (React renderer + TypeScript main process) screen recorder for
Windows with a timeline/AI editor, an MCP server, and a Manifest V3 browser recorder
extension. This guide is for coding agents working in this repository.

## Repo map

| Path | What lives there |
| --- | --- |
| `electron/` | Main process: HUD/editor/notes windows, global shortcut (`globalShortcut.ts`), recording pipeline, IPC handlers (`ipc/handlers.ts`), MCP server (`mcp/`), AI agent (`ai-edition/`), native bridge |
| `src/` | Renderer: launch/recording bar (`components/launch/`), editor (`components/ai-edition/`), landing page (`src/landing/`), document schema/store (`lib/ai-edition/`), i18n (`i18n/`) |
| `chrome-extension/` | Browser recorder extension (MV3) — static files, load unpacked from this folder (see its `README.md`) |
| `scripts/` | Build, packaging, CI and maintenance scripts (`build-windows-wgc-helper.mjs`, `build-windows-compositor-addon.mjs`, `fetch-ffmpeg.mjs`, `fetch-onnxruntime.mjs`, `before-pack.cjs`, `i18n-check.mjs`) |
| `native/`, `go/`, `electron/native/` | Go compositor + C++ capture helpers (Windows WGC) and the compositor-view addon |
| `public/`, `build/`, `icons/` | Runtime assets, installer resources, app icons |
| `docs/` | Documentation: `windowrec-README.md`, `browser-extension.md`, `recording-reliability.md`, design references |

## Before writing code

- **Formatting/lint:** TypeScript/JS/JSON are **tab-indented, double quotes, LF,
  100-column** lines, enforced by `biome.json` (`npm run lint` / `npx biome check .`).
  CSS is excluded from Biome; match the surrounding file (tabs in `src/`, the landing page
  uses 2 spaces). `.editorconfig` mirrors the same rules.
- **Comments:** prefer clear naming/types; only add a comment for non-obvious context
  (root causes, platform workarounds, non-obvious invariants).
- **i18n:** every new or changed English string key in `src/i18n/locales/en/*.json` must be
  added to all 20 locales with the same key structure (`node scripts/i18n-check.mjs`).
- **No new dependencies** unless necessary; check the existing store, IPC and MCP tools
  first.

## Build & validate

```bash
npx tsc --noEmit                 # typecheck (src + electron)
npx biome check .                # lint + format check (must be 0 errors)
npm run test                     # vitest (run the narrowest files when you can)
npm run dev                      # Vite + Electron dev app (port 5173 or next free)
```

Windows packaging (electron-builder, NSIS installer in `release/<version>/`):

```bash
npm run fetch:onnxruntime        # onnxruntime.dll into electron/native/bin/win32-x64
npm run build:native:compositor  # rebuild compositor_view.node when native/go sources changed
npm run licenses:generate        # build-licenses/THIRD-PARTY-LICENSES.txt
npm run build:win                # full native + renderer + installer build
```

`scripts/before-pack.cjs` refuses packaging when the native payload is missing, when
`compositor_view.node` is older than its sources, or when the licence texts are absent.

## Runtime behaviour notes

- **Recording bar (HUD) & `Ctrl+Shift+R`:** the HUD is a transparent, always-on-top,
  click-through-until-hover window. Its geometry and hit-testing assume CSS pixels = DIP, so
  the page zoom is pinned to 100% (`electron/windows.ts` → `pinHudZoom`) and the cursor is
  converted to CSS coordinates in `LaunchWindow.tsx`. Keep the HUD free of zoom / `vh`/`vw`.
- **Default project look:** `DEFAULT_PROJECT_APPEARANCE` (`src/lib/projectDefaults.ts`) has
  `padding: 0` — the recording fills the frame with no background border. New projects copy
  the most recently edited project's look, or the "for new projects" style preset.
- **Media tab delete:** `MediaStage.tsx` has a per-card delete with inline confirm calling
  `useProjectStore.removeAsset` (removes the asset and its clips/trims/tracks from the
  project; the file on disk is left alone). Whole recordings are deleted via WindowRec menu →
  **Manage recordings** (Recycle Bin).
- **MCP server:** in-app HTTP server on `127.0.0.1:47821/mcp` (bearer token; Settings → AI →
  MCP), stateless JSON responses. Tools: `electron/mcp/windowrec-mcp-server.ts`,
  `project-tools.ts`, `media-tools.ts` (`listSources`, `startRecording`, `stopRecording`,
  `waitForRecording`, `importMedia`, `removeMedia`, `exportVideo`, `exportAudio`,
  `exportCaptions`, `getAudioReport`, `getFrames`, `getContactSheet`, `getBeforeAfter`,
  `createCheckpoint`/`restoreCheckpoint`, `setPointerTrack`). Recording tools drive the
  app's own recording bar; `startRecording` closes the editor, so editing tools operate on
  the saved project after `stopRecording`.
- **MCP auth:** every request needs `Authorization: Bearer <token>`; Host/Origin are checked.
- **In-app AI chat:** `electron/ai-edition/deep-agent/service.ts` (`buildTools`,
  `buildSystemPrompt`) — document tools plus `listSources`/`startRecording` when
  `handlers.ts` passes the recording runtime. Adding tools requires updating the tool
  schemas/descriptions and prompt guidance together.
- **Browser extension:** `chrome-extension/` — MV3 (Chromium 116+); service worker +
  offscreen MediaRecorder + floating bar popup window + result page (IndexedDB `windowrec` →
  `recordings`). It records only and points to the desktop app for editing.

## Testing

- Vitest (`vitest.config.ts`), jsdom for renderer tests. Await real signals instead of fixed
  sleeps where practical. Name tests `*.test.ts(x)` next to their source.
- `npm run lint` (`biome check .`) must stay at **0 errors** (the existing
  `noEmptyBlockStatements` entries are warnings by configuration).

## Commits & PRs

- Conventional style: `feat:`, `fix:`, `chore:`, `improve:`, `refactor:`, `docs:`.
- Keep scope tight; update docs (`docs/`) and tests along with behaviour changes.
