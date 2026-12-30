# WindowRec — Competitive Positioning & How to Reach the Top 10–20%

A practical market study for this product: **who else is in the room, what WindowRec already
does better, where it is behind, and exactly what to build next** to stand in the top 10–20%
of screen-recording / demo-video products. Written from what the code in this repo actually
does today (evidence first, marketing second).

---

## 1. The market map (what you are competing with)

| Category | Best-known / most developed products | What they win on |
| --- | --- | --- |
| **Async video & demo sharing (cloud)** | Loom, Tella, Arcade, Supademo, Guidde, Vidyard, Zight, Berrycast | Instant share links, viewer analytics, comments, team libraries, browser extensions, templates, SSO. |
| **Polished recorder + editor (desktop, commercial)** | Screen Studio, Camtasia, ScreenFlow, Snagit, CleanShot X (macOS), Descript | Beautiful auto-zooms/cursor smoothing, easy editing, backgrounds, camera overlay, one-click polish, brand assets, polish-first UX. |
| **Free / open-source recorders** | OBS Studio, ShareX, Xbox Game Bar, Snipping Tool, Kooha/Peek (Linux), Screenity (extension), Cap / OpenScreen | Free, local, familiar, huge communities (OBS), good capture quality, plugins. |
| **AI video editing / production** | Descript, OpusClip, CapCut, DaVinci Resolve, Riverside, Vizard | Transcript-first editing, AI clips/captions, dubbing, multi-cam, powerful timelines. |
| **AI agents + MCP (new front)** | Almost nobody in recording. Agent tools exist for code/notes/browsers; desktop video editors have no open MCP surface yet. | **This is the open lane.** |

Nobody currently combines **local-first recording + a real compositor/export pipeline + an
AI-editable project document + an open MCP server + a CLI + a browser extension** in one free
product. That is WindowRec's wedge.

---

## 2. What WindowRec already offers that competitors do not (its current moat)

Evidence from this repo (file → capability):

| Differentiator | Where it lives | Why it matters vs the big players |
| --- | --- | --- |
| **Open MCP server for editing AND recording** (`http://127.0.0.1:47821/mcp`, bearer token) — any AI client (Command Code, Claude, Cursor…) can `listSources`, `startRecording`, `stopRecording`, read the document, add zooms/annotations/speed/audio, `transcribe`, `exportVideo`, use checkpoints/restore. | `electron/mcp/*` | Loom / Screen Studio / Camtasia expose nothing like this. WindowRec is the first *agent-native screen studio*. |
| **In-app AI agent over the live project** with the same tools + undo/checkpoints. | `electron/ai-edition/agent-tools.ts`, `deep-agent/service.ts` | Competitors' AI is cloud, closed and often "make me a clip" only. Here the agent edits the real timeline, and every change is one undo step. |
| **One document model (`AxcutDocument`) behind UI, AI, MCP, CLI and exporter** | `src/lib/ai-edition/schema/index.ts` | Automation- and script-friendly by construction; the same edit works from a click, a prompt or a terminal. |
| **Local-first by default** — no account, no upload; projects/recordings/models live in `%APPDATA%/windowrec`, AI keys in OS secure storage. | `electron/main.ts`, `src/lib/userPreferences.ts` | Loom/Tella/Arcade are cloud-first. Privacy-sensitive teams (health, finance, legal, enterprise) can't use those. |
| **Long-take compression** — screen-tuned H.264 budget (0.12 bpp, capped at 45/28/18 Mb/s, scaled by fps); a 5-hour 1080p take ≈ 34 GB instead of ~69 GB; streamed to disk while recording. | `src/lib/recordingBitrate.ts`, capture pipeline | Competitors cap recording length, upload, or bloat storage. Nobody advertises "5-hour take stays usable". |
| **Native D3D11 compositor + FFmpeg + Whisper + ONNX runtime bundled** — real-time preview and export with speed regions, zooms, annotations, cursor sprites, camera layer, backgrounds, shader effects. | `native/`, `go/`, `electron/native/whisper-stt/`, `scripts/before-pack.cjs` | OBS has power but an intimidating UI; Screen Studio is macOS-only and closed; free tools rarely combine compositor + AI + export. |
| **Speed control for edit pacing** — speed regions with 1× / 1.5× / 2× / 3× / 4× presets and custom values; new regions default to 1×; preview and export share the same speed math. | `FloatingInspector.tsx`, `useTimeline.ts`, `timeline/speed.ts` | "Speed up the boring part" is a paid feature elsewhere; here it's one click. |
| **Local Whisper transcripts + captions, opt-in** — no auto-transcription surprise, a clear Transcribe button, 20 locales, word-level corrections. | `electron/stt/*`, `MediaStage.tsx` | Descript's core is cloud transcription; Loom's captions are cloud. WindowRec does it on-device, free. |
| **Browser extension as a clean record-only tool with deep-link hand-off** (`windowrec://import?path=…`, `windowrec://mcp`) | `chrome-extension/`, `build/installer.nsh` | Loom's extension is the whole cloud product; WindowRec's extension is a tiny on-ramp into a real desktop studio. |
| **Headless CLI** (`windowrec export|record|sources|captions|pack|info|mcp|bar`) + global shortcuts (Ctrl+Shift+R open app, Ctrl+Shift+H show/hide bar). | `electron/cli/*`, `globalShortcut.ts` | Almost no competing recorder has a scriptable CLI + automation surface. |
| **20 UI languages, light/dark, landing page with direct downloads** | `src/i18n/locales/*`, `src/landing/*` | Most indie competitors ship English only. |

---

## 3. Where WindowRec is still behind (honest gaps)

| Gap | Who does it better | Impact | Fix / next move |
| --- | --- | --- | --- |
| **Installer is unsigned** (SmartScreen "unknown publisher") | Loom, Screen Studio, Snagit | Trust drop at download time — the single biggest conversion leak. | Buy an EV/OV code-signing certificate (or Azure Trusted Signing); sign `WindowRec.exe`, installer and uninstaller in electron-builder. |
| **No share links / cloud viewer / comments / analytics** | Loom, Tella, Arcade, Supademo | Teams that *want* instant links go elsewhere. | Don't clone Loom's cloud. Ship (a) "Export for sharing" presets (MP4 1080p, GIF, lightweight web copy), (b) optional upload-to-your-own S3 / R2 with a signed link, (c) a `.windowrec` pack (`windowrec pack`) for teammates. If later: a minimal share page. |
| **No Windows screenshots quick flow** (full/product framing) | ShareX, Snagit, CleanShot | Users expect one-key screenshot + annotate + copy. | Screenshot mode reusing the compositor + annotation tools; copy to clipboard / save / "open in editor". |
| **Auto-zoom & cursor polish is less "magic" than Screen Studio** | Screen Studio | Screen Studio's brand is "automatic studio-grade zooms in one click." | Tune auto-zoom heuristics + expose "auto polish" presets (click highlight, cursor smoothing, zoom the click, remove pauses, voice cleanup). `--auto-zoom` CLI exists — make it a first-class button with previews. |
| **Export speed / hardware encoders not guaranteed** | OBS, Camtasia | Slow exports kill retention. | Benchmark export on mid hardware (x realtime), prefer NVENC/QSV/AMF when available, show "hardware encoder" state, measure & publish numbers. |
| **No templates / branded presets library** | Loom, Screen Studio, Supademo | Businesses need consistent look. | Expand Style presets (device frames, backgrounds, intro/outro cards) + import/export preset files; add landing page preset gallery. |
| **AI story-to-video (prompt → full edit) is manual** | Descript, OpusClip | "Make a 30-second demo from this take" is table stakes in AI editors. | An **agent recipe**: capture → transcribe → pick highlights → auto cut/zoom/captions → export, as one MCP prompt/tool sequence + a one-click "Auto edit" button. The tools already exist; wire a recipe. |
| **Distribution & discoverability** | Loom, OBS | Nobody finds the product. | Landing on Render + GitHub Releases; publish extension to Chrome Web Store & Edge Add-ons; README with GIFs; comparison pages ("WindowRec vs Loom / Screen Studio / OBS"); Product Hunt/Reddit launch; demo video made with WindowRec itself. |
| **macOS / Linux** | Screen Studio (mac), Kooha (Linux), OBS | Half the market excluded. | The repo is Windows-first right now. Either keep the Windows-only focus (simpler, honest) or revive the old macOS/Linux capture paths later. |
| **Testing / reliability proof** | OBS, ShareX | Trust requires "it just works". | CI matrix for recording/export smoke tests on Windows; crash-free session metric; auto-update channel (electron-updater is wired) so fixes reach users. |
| **Onboarding** | Loom, Screen Studio | Time-to-first-video drives retention. | First-run flow: 3 steps (pick source → record → open editor), sample project, tooltip tour of the bar (Ctrl+Shift+H), "Enable MCP" one-click card. |
| **Accessibility / keyboard** | Snagit, Camtasia | Compliance/business sales. | Audit keyboard-only editing, focus order, captions on preview; contrast in both themes (already solid in tokens). |

---

## 4. What to learn from each leader (short list)

- **Screen Studio** — *polish as a product*: automatic zoom on clicks, cursor smoothing, backgrounds/camera framing, beautiful defaults, one-click export presets. **Copy the experience, not the cloud.**
- **Loom** — *frictionless first video*: one shortcut, instant share, friendly onboarding, library. **Learn the activation loop; replace the cloud dependency with local + optional self-hosted share.**
- **Descript** — *transcript as the editing model*: click words to cut, AI edits in plain language. WindowRec already stores word-level transcripts — surface "edit by transcript" more directly.
- **Supademo / Arcade / Tella** — *templates & interactivity*: reusable demo flows, step cards, branded embeds. WindowRec can borrow the "template/preset + step captions" mental model.
- **OBS Studio** — *power + community + plugins*: extensibility, scenes/sources, plugin ecosystem, open source credibility. WindowRec's equivalent is MCP tools + shader effects + CLI.
- **ShareX / Snagit** — *the small utilities*: screenshot hotkeys, annotation polish, upload targets, "do the tiny tasks in 2 seconds".
- **OpusClip / Vizard** — *AI clip automation*: one prompt → compiled short videos from a long take. WindowRec can do this **locally** with its own agent + transcript.

---

## 5. Roadmap to top 10–20% (ordered by impact)

### Phase 0 — Trust & reach (this turns "a project" into "a product")
1. **Code-sign the Windows installer/app** (kills the SmartScreen warning).
2. **Ship auto-updates** through electron-updater with GitHub Releases (publish `latest.yml` from `build:win`).
3. **Publish the landing page + downloads** (see `docs/deploy-to-render.md`) and add the extension zip to the Chrome Web Store & Edge Add-ons (record-only listing, links to the app).
4. **README/landing proof**: 30–60 s demo video recorded with WindowRec itself, 3 GIFs (bar, editor, AI/MCP), comparison table, "5-hour take" numbers, privacy statement.

### Phase 1 — Table stakes (match the top products' basics)
5. **One-click "Auto polish"** in the editor: auto-zoom on clicks, smooth cursor, click highlight, pause removal, loudness normalise — built on the existing zoom/cursor/transcript data.
6. **Export speed pass**: hardware encoder detection & fallback (NVENC/QSV/AMF), benchmark "x realtime" on a mid-range machine, publish the number.
7. **Templates & style presets gallery** (device frames, backgrounds, caption styles, intro/outro) with import/export.
8. **Screenshot mode** (hotkey → capture region → annotate → copy/save/open-in-editor).
9. **First-run onboarding**: guided 3-step tour + sample project + "Enable AI/MCP" card; show Ctrl+Shift+R / Ctrl+Shift+H chips.
10. **Transcript-first trimming UI**: click a word/sentence to cut or zoom (transcript data already exists).

### Phase 2 — Double down on the moat (what makes WindowRec top-tier)
11. **Agent recipes** (the flagship): expose a small library of recipes both as in-app chat prompts and MCP prompts:
    - "Record my browser tab demo, cut the pauses, zoom on clicks, add captions, export MP4"
    - "Turn this 40-minute take into a 90-second update with chapters"
    - "Translate captions to French and burn them in"
    Each recipe chains existing tools (`listSources` → `startRecording` → `waitForRecording` → `transcribe` → cuts/zooms → `exportVideo`) — only orchestration and prompt work.
12. **Publish an MCP cookbook**: one page listing every tool, example prompts, minimal client snippets (Command Code, Claude Desktop, Cursor…), plus a copy-able `cmd mcp add` line (URL + token shown in the app).
13. **Automation/CI story**: `windowrec record` + `windowrec export` scripts, GitHub Action snippet for producing demo videos from a repo directory.
14. **`.windowrec` pack sharing**: `windowrec pack` already copies a project + media — add "Import packed project" in the editor and a landing page note.
15. **Shader effects & preset packs** as a community extensibility story (apps can import effect packs).

### Phase 3 — Retention & word of mouth
16. **Local library**: searchable recordings/projects, tags, favorites (Manage Recordings modal is the seed).
17. **Gentle feedback loop**: after 3rd export, one-click "Share on GitHub / Star / Review" — already partly wired (`star-prompt`).
18. **Localization polish** (20 locales exist; RTL check for ar/fa/he), website localized.
19. **Change-log page** generated from releases; "made with WindowRec" watermark-free exports (already watermark-free).
20. **Community**: GitHub issues template, examples folder, showcase.

---

## 6. Scoring rubric (where to aim)

Score 1–5 (5 = best-in-class). "Top 10–20%" means **no dimension below 3, and 2+ dimensions at 5.**

| Dimension | Weight | Now (honest) | Top 10–20% looks like | First action |
| --- | --- | --- | --- | --- |
| Recording reliability (Windows) | 20% | 3 | Never loses a long take; clear fallback; hardware encoders | CI smoke tests + crash-free metric + encoder detection |
| Editing & polish speed | 15% | 3 | "Auto polish" one click does what Screen Studio does | Auto-zoom/cursor/pause-removal presets |
| AI / agent capability (MCP, in-app) | 15% | **5** | Recipes, published tool docs, agent-driven record→export | MCP cookbook + recipes |
| Local-first privacy & ownership | 10% | **5** | No account, local models, optional self-share | Keep; add "Export for sharing" presets |
| Long-take economics | 10% | **4–5** | 5-hour take stays usable + published numbers | Benchmark page |
| Distribution & trust | 10% | 2 | Signed app, auto-update, store listings, live site | Sign installer, Render site, store listings |
| Onboarding & UX | 10% | 3 | Time-to-first-video < 60 s | Guided first-run |
| Extensibility (CLI, scripts, presets) | 5% | **5** | Documented CLI + automation examples | CLI docs & GitHub Action snippet |
| Community & support | 5% | 2 → 3 | Active repo, showcase, fast release cadence | README/launch/GitHub metadata |

Two dimensions are already top-tier (AI/agent + local-first/extensibility); the ranking
levers are **trust/distribution** and **one-click polish**.

---

## 7. Metrics to watch (learning loop)

- Activation: install → first recording → first export within 24 h.
- Reliability: crash-free sessions, successful recordings / started, export success rate.
- Speed: median export speed (× realtime) per resolution; median time-to-editor after Stop.
- Adoption: downloads (installer vs portable), extension installs, MCP enabled count, AI chat
  usage (opt-in telemetry only — respect the user toggle).
- Community: GitHub stars/issues resolved, landing conversion, store ratings.

---

## 8. The one-line strategy

**Be the open, local-first, agent-native screen studio**: the recorder an AI can drive and
the human owns — polished enough to feel like Screen Studio, private enough for Loom's
enterprise refusers, scriptable enough that no competitor comes close. Signed, updatable,
and discoverable — that is the combination that lands in the top 10–20%.

**Read next:** [system-design-guide.md](./system-design-guide.md) for how each capability
works, [learnings.md](./learnings.md) for the engineering lessons, and
[deploy-to-render.md](./deploy-to-render.md) to get the site live.
