# WindowRec — Engineering Learnings (read this to learn from the project)

This is the "what did we actually learn" companion to
[`system-design-guide.md`](./system-design-guide.md). The guide explains **how the system
is built**; this file records **what went wrong, how it was found, what the fix taught
us**, and the transferable lessons you can reuse in any app. Everything here actually
happened on this repository — each entry names where to look so you can study the real
code and the fix.

---

## 1. Debugging stories from this build

### 1.1 The recording bar that appeared but could not be clicked

**Symptom:** `Ctrl+Shift+R` showed the bar, but no button responded; hover never made it
interactive. **What it was not:** the shortcut, the IPC, or the bar's markup.
**What it was:** Chromium had persisted a per-host page zoom for `localhost` (`-1.0` in
the profile's `Preferences → per_host_zoom_levels`). The bar's CSS pixel coordinates were
computed at ~83% zoom while the window, the cursor and the hit-test all spoke DIP — the
pointer never matched a button.
**Fix (two parts):** pin the HUD page zoom to 100% on every load/zoom-change and
disallow pinch zoom (`windows.ts → pinHudZoom`), and convert the cursor position from DIP
into the renderer's CSS viewport (`preload.ts` sends window size, `LaunchWindow.tsx`
scales) before `elementFromPoint`.

**Learn:** when "nothing is clickable", dump the **actual numbers** (window bounds in DIP,
`window.devicePixelRatio`, page zoom, viewport size) before touching logic. Transparent
overlays combine three coordinate spaces; write the invariant down ("HUD CSS px == DIP")
and enforce it in code.

### 1.2 "Video speed is not 1×"

**Symptom:** preview/export played faster than normal. **Cause:** not a player bug — the
project document contained a **speed region** (1.5× between 27.38 s and 30.50 s), created
earlier by "Add speed" whose default was 1.5×. Speed lives in the document
(`legacyEditor.speedRegions`), not in the player, so nothing in the preview code could
"fix" it.
**Fix:** cleared that region in the live project; changed the default for newly added
speed regions to **1×**; added **1× / 2× / 3× presets** to the speed inspector
(`SPEED_PRESETS` in `FloatingInspector.tsx`) so the expected values are one click away.

**Learn:** a "player problem" is often a **data problem**. Ask where the value truly comes
from (document → scene → playback). Defaults are product decisions: a default of 1.5× made
every new user think playback was broken.

### 1.3 Transcription failed: `whisper-stt-server binary not found`

**Symptom:** Transcript panel showed a red "Transcription failed" with a build hint.
**Cause:** the native helper process (`whisper-stt-server.exe`) was missing from
`electron/native/bin/win32-x64/`, because it is built separately with CMake + whisper.cpp
and the repo copy had no binary (and its build script had been dropped in an earlier
cleanup).
**Fix:** restored the sources (`electron/native/whisper-stt/` from git), downloaded
portable CMake + Ninja, built the helper with MSYS2 g++ (whisper.cpp v1.9.1, CPU backend,
static libs → a single 3.5 MB exe that only needs the DLLs already shipped beside FFmpeg),
smoke-tested it against the real 264 MB model (server `GET / → {"status":"ok","vad":true}`,
`POST /inference → 200`). Then made transcription **opt-in** (below).

Side lessons while building it:
- **g++ launched from Node exited 1 with no output.** Cause: MSYS2's `g++.exe` needs its
  own `bin` directory on `PATH` for its runtime DLLs. Adding `path.dirname(gxx)` to `PATH`
  in `build-native-bridge.mjs` fixed it. *Learn: "exit 1 with zero stderr" usually means
  the process never really started — suspect PATH/DLL/loader before code.*
- **`cmd /c` does not treat `;` as a command separator** (that is PowerShell). Chaining
  `node a; node b` in `cmd` passes the rest as arguments to the first script. Use `&&`.
- On Windows, Electron downloads in the build scripts can be slow; run long fetches in the
  foreground with generous timeouts instead of background shell tasks that may get
  interrupted.

**Learn:** heavy native engines belong in their own process behind a tiny HTTP contract
(§8 of the design guide). A missing binary should produce a clear message, not a mystery
timeout — and a feature that needs a 264 MB download must be **opt-in**.

### 1.4 The scary default: auto-transcription failed on open

**Symptom:** every project opened with a red "Transcription failed" toast/pill and a hint
saying "Generation failed — pick a language and regenerate", even though the user never
asked for a transcript.
**Cause:** `DEFAULT_PREFS.autoTranscribe` was `true`. On open, the transcription queue
started a background run, which failed (see 1.3) and painted the UI red.
**Fix:** default `autoTranscribe: false` — transcription only runs when the user clicks
**Transcribe** in the Transcript panel or turns on *Automatic transcription* in Settings.
The panel button reads **Transcribe** when no transcript exists and **Regenerate** after
(previously a bare refresh icon). Tests updated (`userPreferences.test.ts`,
`TranscriptionSettings.test.tsx`, `MediaStage.regenerate.test.tsx`,
`transcriptionStore.test.ts`).

**Learn:** **default-off for anything expensive, network-touching, or failure-prone.**
"Not generated yet" is a neutral state; "failed" is a state for a failure the user
actually triggered. Also: when changing a default, grep every test that asserts the old
default — they encode the product rule.

### 1.5 A mysterious blank / hard-to-read isolation of a runtime bug (`act()` in tests)

**Symptom:** component tests suddenly failed with `act(...) is not supported in production
builds of React`. **Cause:** the shell environment had `NODE_ENV=production`; Vitest
respects an existing `NODE_ENV`, so React loaded its production build.
**Fix:** run tests with `set NODE_ENV=test && npx vitest --run …` (cmd) — no code change
needed.

**Learn:** environments leak into tests. When a test error mentions "production build",
check `NODE_ENV` before debugging the test.

### 1.6 The installer build: three different blockers, three different lessons

1. **`scripts/appimage-updates.cjs` not found** → `electron-builder` reads hook paths from
   `electron-builder.json5`; the file was missing, so the build stopped before doing
   anything. Fix: remove the dead hook entries (dead config is a bug).
2. **"Refusing to package binaries that need the Visual C++ Redistributable"** →
   `before-pack.cjs` is a **guard**: it reads the PE import table of every shipped
   binary and refuses if a binary needs `msvcp140`/`vcruntime140`… that is not shipped
   beside it. `onnxruntime.dll` (Microsoft's prebuilt) does. Fix: ship those DLLs in the
   same folder (`scripts/stage-vcomp-runtime.mjs` does this from Visual Studio's
   redistributable; on a machine without VS they were copied from `System32`).
3. **`EPERM/EBUSY renaming win-unpacked` … `default_app.asar` locked by "Visual Studio
   Code"** → a file lock, not a bug in our code. Windows reports which process holds a file
   via the Restart Manager API (`who-locks.ps1`); it was the editor's file watcher/indexer
   holding the file inside `release/`. Fix: build into a directory **outside the watched
   workspace** (`--config.directories.output=…`), then copy the artifact in.

**Learn:** packaging pipelines have **guardrails that fail loudly on purpose** — read the
error message and fix the payload, don't disable the guard. And on Windows, "cannot delete
/ rename" almost always means *someone has the file open*; find the owner instead of
retrying blindly.

### 1.7 "White border around the video"

**Symptom:** recordings had a white/blank frame around the footage. **Cause:** the default
project appearance had `padding: 50` (background padding around the video), and existing
projects were created with it. **Fix:** default to `padding: 0` in
`DEFAULT_PROJECT_APPEARANCE` and set `padding: 0` on the live projects through MCP (with
checkpoints so edits were reversible), plus corner rounding drops to 0 when there is no
padding.

**Learn:** "a border in the exported video" is usually a *project setting* applied at
render time (background + padding), not a rendering bug. Change the default so **new**
projects are right, and migrate/fix **existing** projects explicitly.

### 1.8 Deleting "unused" files without breaking the app

A cleanup pass removed a lot of legacy code inherited from another product (scripts for
apps that no longer exist, temp editor files, dead modules). How we decided what was safe:

- Build an **import graph** (which files import which) rather than grepping names — naive
  basename greps miss side-effect imports (`import "./hooks/rendererConsoleForwarder"`) and
  `@/` aliases, producing false positives.
- Distinguish **referenced by a test but not by the app** (`recordingBitrate` is used in
  production; a module imported only by its own test is dead).
- Run **`tsc --noEmit`** after deletion: a typecheck pass with the files gone proves nothing
  imports them.
- Restore anything the docs or error messages still reference (`git checkout -- <path>`,
  e.g. `scripts/build-whisper-stt.sh`, `scripts/macos-floor.mjs`).

**Learn:** "unused" is a claim you verify, not a feeling. Deleting tracked code is
reversible with git — but only if you check the build afterwards.

---

## 2. Product & UX lessons

| Situation | What we learned |
| --- | --- |
| A feature fails because a dependency is missing | Show a clear, actionable message; better yet, make the feature opt-in so its failure never greets the user on open. |
| The user asks "why is playback faster?" | Defaults are UX. A 1.5× default on a new speed region made users believe playback was broken. Default to the boring value (1×). |
| The user wants "1×, 2×, 3×" | Put the common choices in one row of buttons; the free numeric field is for everything else. |
| Export progress | Show **only the percentage** (plus a bar). Frame counters and ETA guesses are noise; details belong in logs. |
| Extension vs desktop app | Keep each surface to **one job**. The extension records only; editing/AI/MCP redirect to the app and landing page. Clear boundaries make both UIs simpler. |
| "What happens if the app isn't installed?" | Every hand-off needs a fallback: the deep link fails silently, so show "Download WindowRec" pointing at the landing page. |
| Landing page publish | The landing is static files. Downloads bigger than the git host's file limit (GitHub: 100 MB) belong on GitHub Releases / a CDN; the page just links to them. |
| Startup experience | Open in the **editor** by default; the recording bar is opened on demand (shortcut, tray, wordmark menu, Rec tab, CLI). Not showing every window at once keeps the first frame calm. |
| Bar hide/show | The user needs both directions: hide button on the bar, tray toggle, menu item, global shortcut, and a CLI (`windowrec bar hide|show|toggle`). Make the "hide" discoverable and the "show" always reachable. |

---

## 3. Architecture lessons (transferable to any desktop/web project)

1. **Model state as one serialisable document + pure functions.** Undo, autosave, AI
   editing, MCP, CLI export and the exporter all become views of the same data. Bugs in
   one surface rarely require fixing the others.
2. **Schema-validate at every boundary (Zod).** AI tool arguments, file loads, IPC
   payloads. An invalid edit fails at the door, not halfway through rendering.
3. **Narrow doors for privilege.** Electron `contextIsolation` + a typed `preload` list;
   MCP loopback-only + bearer token; extension minimal permissions. Security comes from
   small surfaces, not trust.
4. **Put native/heavy code behind a process boundary** — Whisper helper (HTTP), WGC
   capture helper (process), compositor addon (N-API with a JSON scene contract). The
   JS side can stay simple and testable; the native side can fail and be restarted.
5. **Fail-safe degradation, not crash.** Recent Electron versions dropped `remote`, our
   app works with the native compositor or the DOM fallback; transcription off when no
   binary/model; recording falls back from native capture to browser capture.
6. **i18n parity is a test, not a hope.** 20 locale folders, `node scripts/i18n-check.mjs`
   checks keys match English and every literal key used in code exists. New keys are added
   to **all** locales in one scripted step.
7. **One command, one contract.** CLI `export` and the Export dialog call the same
   pipeline; the CLI `bar` command is forwarded via the single-instance mechanism instead
   of starting a second app.
8. **Deep links glue surfaces together.** `windowrec://import?path=…` lets a browser
   extension hand a file to a desktop app with zero server.
9. **Local-first data layout wins.** `%APPDATA%/windowrec` for projects/recordings/models;
   nothing leaves the machine unless the user opts in (usage ping, AI providers, MCP).
10. **Don't ship what you didn't check.** `before-pack.cjs` guards (missing binaries, CRT
    imports, stale addons) are a template for "fail the packaging step, not the user".

---

## 4. Engineering practices that paid off in this repo

- **Pure geometry/bounds modules with tests.** `hudWindowBounds.ts`, `sceneDescription.ts`
  (huge test file), `timelineMap.ts` — the "hard" parts are pure functions of numbers and
  documents, so they are unit-testable without a screen.
- **A comment explaining *why*.** The best comments in this codebase record the surprising
  constraint ("do not enable GGML_BACKEND_DL on Windows: dlopen search path returns the
  wrong directory"). Comments that narrate *what* code does are noise; comments that stop
  the next engineer from "fixing" a deliberate choice are gold.
- **Guard scripts that read the artifact.** `before-pack.cjs` parses PE headers to verify
  architecture, CRT imports and freshness. It is not a linter — it inspects the thing
  users will download.
- **A scratchpad but a real deliverable.** Debug arguments, temporary builds, probe
  scripts in the session scratchpad; the product artifacts in `release/` and
  `public/downloads/`. Don't pollute the repo with throwaway experiments.
- **Tests run with `NODE_ENV=test`** (see §1.5). Also: Vitest's `include` pattern matters —
  if `electron/` tests are excluded, adding a new `electron/*.test.ts` will not run until
  the pattern includes it.
- **Editor `.editorconfig` / Biome config as code style contracts.** Tabs, double quotes,
  LF, 100 columns; `npx biome check .` must stay at 0 errors. CSS is excluded from Biome
  and keeps the landing's 2-space style.
- **Atomic-style JSON edits for locale files.** A tiny script inserted keys after an anchor
  line in all locale files and re-parsed each JSON to catch syntax slips before running the
  parity check — safer and faster than editing 20 files by hand.

---

## 5. Browser extension design review (what the MV3 world taught us)

- **Service workers are ephemeral** — put recording state in `chrome.storage.session`,
  the recorder in an offscreen document (which stays alive), and the UI in popup/result
  pages. Never keep state only in a closure of the service worker.
- **The recording bar must not be inside the tab you record** — a separate always-on-top
  popup window (`bar.html`) keeps it out of tab capture.
- **Audio is opportunistic.** Tab audio via tabCapture works; system audio for a screen
  works on Windows when the source allows it; otherwise the helper retries video-only
  instead of failing the recording.
- **Getting the saved file's real path** needs `chrome.downloads.download` + listening to
  `downloads.onChanged` (`state: complete`) + `downloads.search({id})` (`filename`). A
  plain `<a download>` gives the browser a file but not its path — so the deep link would
  have nothing to point at.
- **A custom protocol link cannot report "not installed"** — plan a visible fallback
  ("download the app") and keep the landing page link everywhere.

---

## 6. Study questions (test yourself)

1. Why does the HUD need `getCursorScreenPoint()` polling when the window is click-through?
2. What breaks if the HUD's CSS uses `vh` instead of pixels?
3. Why does the exporter take `speedRegions` into account when counting frames, and where
   is that calculation shared with the preview?
4. Where does a tool call from the AI chat enter the app, and why does undo work after it?
5. How does the extension hand a recording to the desktop app without a server? What
   happens if the app is not installed?
6. Why is the Whisper helper a separate executable talking HTTP instead of a linked
   library?
7. What exactly does `scripts/before-pack.cjs` refuse to package, and why is each check
   there?
8. What is the difference between `dist/index.html` and `release/web-1.0.0/site/index.html`?
9. Where do "projects", "recordings", "models" and the extension's recordings live?
10. Why is `autoTranscribe` off by default, and what does the Transcript panel show before
    the user asks for a transcript?

**Where to read the answers:** they are all in
[`system-design-guide.md`](./system-design-guide.md) and in the files named in §1–§3.

---

## 7. One-paragraph summary (the "what did I learn" elevator pitch)

WindowRec taught us that **most bugs are coordinate or state mismatches** (zoom vs DIP,
speed stored in the document vs the player, `NODE_ENV` leaking into tests, a default
turned on that should be off), and that the cure is making one truth explicit — a schema,
a pure function, a guard script, a narrow interface. It showed how to keep an Electron app
safe and testable (preload allow-list, Zod contracts, native code behind small process
boundaries), how to let an AI edit things safely (every AI action is a validated tool over
the same document the UI uses), and how small, single-purpose surfaces (a record-only
extension, a static landing page, a loopback MCP server) combine into a complete product
without a backend. If you remember one sentence: **make the boundary small, make the data
a document, and make the failure visible and opt-in.**
