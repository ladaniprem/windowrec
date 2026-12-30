# Editorial workflow (from `AI-Video-Editing-Workflow-Guide.pdf`)

Reviewed: December 2026. Source: `docs/AI-Video-Editing-Workflow-Guide.pdf` — "The Free AI Video Editing Workflow Guide" (Google Antigravity + HyperFrames + FFmpeg + Whisper + Edge-TTS).

The PDF describes a 4-step free pipeline for turning a talking-head video and screen recordings into agency-grade editorial motion-graphics Reels, plus a 5-System Master Prompt Sheet. WindowRec ships the same workflow as a **default AI skill** (`editorial-reels-director`) for **both 9:16 Reels/Shorts and 16:9 long-form YouTube/tutorial videos**, matching **Compose presets**, a real **Edge-TTS connector**, and **default workspace folders** — so every connected AI tool (in-app chat, Claude Code, Codex, Cursor, MCP) follows the same process.

## Default folders created on startup

On launch WindowRec creates the master workspace in **Documents/WindowRec AI Video Editor/** (override with `WINDOWREC_WORKSPACE_DIR`):

```
WindowRec AI Video Editor/
├── MASTER-PROMPT.md          (verbatim PDF master prompt + 5-System sheet + long-form prompt)
├── Raw Footage/              (raw talking-head / long-form clip + README.txt)
│   └── assets/               (screen recordings / B-roll / screenshots + README.txt)
├── style references/         (2–3 reference Reels or long-form videos + README.txt)
└── export/                   (final MP4s + README.txt)
```

AI clients call the tool **`getEditorialWorkspace`** (in-app chat and MCP, no project needed) to get the absolute paths, MASTER-PROMPT path, and the media files already placed in each folder; they then `importMedia` those paths and export into `export/`. The `editorial-reels-director` skill instructs every AI to call it first.

## What the PDF specifies → what WindowRec provides

| Guide step | PDF content | WindowRec implementation |
| --- | --- | --- |
| Step 1 — Folder setup | `Raw Footage/`, `Raw Footage/assets/`, `style references/` (2–3 refs), `export/` | Workspace created on startup + `getEditorialWorkspace` tool; skill `editorial-reels-director`; `importMedia`; online refs via `ytDlpDownload` |
| Step 2 — Tool stack | HyperFrames, FFmpeg/FFprobe, Whisper, Edge-TTS | Connectors: `hyperframes`, bundled FFmpeg, built-in `whisper`, new `edge-tts` (`edgeTtsVoiceover`) with `local-tts` and `elevenlabs` fallbacks; bundled `yt-dlp` |
| Step 3 Phase A — Audio & script | FFprobe, Whisper word-level timestamps, verify English/Hinglish phrasing | `getCurrentDocument`, `transcribe`, `getTranscript`, `getTranscriptWords`, `setVocabulary`, `setWordText`, `removeWords` |
| Step 3 Phase B — Visual reverse-engineering | Contact sheets of refs; decode palette, typography, split ratios, UI frames, motion, captions | `getContactSheet` + `getFrames` on imported reference clips; skill writes the token list before editing and forbids reusing reference footage/audio |
| Step 3 Phase C — Media & sound | Crop browser chrome/docks; voice to -15 LUFS; ducked music (-22 dB); SFX | `setClipRange` with `cropRegion`; `addAudio`/`setAudio`; `getAudioReport` target -15…-14 LUFS, peak < -1 dBTP; cursor click sound/SFX assets |
| Step 3 Phase D — HyperFrames build | Deterministic 30 fps HTML/GSAP timeline, lint, snapshots, 1080×1920 render | Compose templates/looks/text presets/captions + native annotations; HyperFrames connector documents `npx hyperframes lint`, `snapshot --at 1,8,15,22,32,39`, `render -f 30 --gpu -q looks`, then `importMedia` + `insertClip` |
| Step 4 — Verify & export | `hyperframes lint` → snapshot PNG QA → CRF-16 MP4 | Skill verify loop: `getContactSheet`, `getFrames`, `getCaptions`, `getAudioReport`, then `exportVideo { fps: 30, quality: "good" }`; external HyperFrames commands included for MCP/shell agents |
| Creator pro tips | Verify Hinglish/CTA words; tight crops; -15 LUFS + soft SFX; direct revisions | Skill section 7 + `ai-edit-flow` report/verify rule |

## 5-System Master Prompt Sheet → built-in presets

| System | Tokens from the PDF (verbatim in the skill + MASTER-PROMPT.md) | WindowRec presets |
| --- | --- | --- |
| 01 Layout | 1080×1920 vertical 9:16 @ 30 fps; hook/CTA full-screen talking head 1.00→1.06 zoom; body top 53% (0–1020px) motion stage / bottom 47% (1020–1920px) talking head; CTAs & captions above bottom 200px, clear of right-edge icons | `aspectRatio: "9:16"`, `addLayoutChange` / `setLayoutPreset`, Template **Editorial Reel** |
| 02 Colors | Warm Cream Grid `#F6F3EE` + 44px lines; Fluted Burnt Orange `#E05216 → #F26B24`; Dark Studio Slate `#111318` + `#181C24`; accents `#3B82F6`, `#FBBF24`, `#22C55E`; rotate every 4–7s | Looks: **Warm Cream Grid**, **Burnt Orange Flutes**, **Dark Studio Slate**; templates: **Editorial Reel**, **Burnt Orange Reveal**, **Dark Studio** |
| 03 Typography | Inter 800/900 tight -0.03em + classic italic serif (EB Garamond / Georgia Italic) + JetBrains Mono eyebrows ("01 // STEP"); 2–4 word white pill `#14161A` text or dark pill | Presets: **Editorial headline**, **Italic emphasis** (Lora italic), **01 // STEP** (IBM Plex Mono), **Caption pill**, **Orange keyword**; caption style **Editorial** |
| 04 Animations | GPU-transform-only (x, y, scale, rotation, opacity, clipPath); back.out(1.4) pops, power3.inOut splits, back.out(2.0) checks; new state every 2–4s, ±50ms of spoken keywords | `pop`, `rise`, `slide-left`, `typewriter`, `pulse` text animations in Compose / `addAnnotation` / `setAnnotation`; sync starts from `getTranscriptWords` |
| 05 Graphics | macOS windows (● ● ●), Figma selection frames with handles + dimension tag, pointer cursors, cropped screen embeds, checklist cards, Before→After panel | Elements (arrows, blur/mosaic, badges), cursor style (`size 4.5`, click impact/sound), native annotations, image/B-roll clips, HyperFrames connector for full HTML graphics |

## Long-form videos (YouTube / tutorials / explainers — 16:9)

The same editorial workflow is not Reels-only. For long-form:

- **Format**: `1920×1080 16:9 @ 30fps`; hook 0–15 s, chapters every 60–180 s (3–7), body alternating full-screen talking head / full-screen cropped screen recordings / split-screen (talking head + editorial motion stage), synced checklists/lower-thirds/before-after, key-takeaways recap, CTA end card clear of the YouTube end-screen zone.
- **Same surfaces & typography**: Warm Cream Grid / Burnt Orange Flutes / Dark Studio Slate rotated per chapter; Inter + italic serif + mono eyebrows ("01 // CHAPTER"); editorial pill captions 2–6 words.
- **Same pacing & sound**: new visual state every 3–6 s; callouts ±50 ms to speech; voice ≈ -15 LUFS, ducked music -22 dB, subtle SFX.
- **Windows & presets**: Compose → Templates → **Editorial Long-form** (16:9, Warm Cream Grid, editorial captions) or **Dark Studio**; look presets and text presets are shared.
- **Skill + prompt**: section 9 of `editorial-reels-director` and the `Long-form Master Editing Prompt` in `MASTER-PROMPT.md` (also embedded in the skill). Verify every chapter with `getContactSheet`/`getFrames`, export `export/long-form.mp4` 30 fps, optional SRT via `exportCaptions` and 1–3 vertical 9:16 Shorts cut-downs.

## Using it in any AI tool

1. Connect the AI to WindowRec (in-app chat, or MCP `http://127.0.0.1:47821/mcp` / `windowrec mcp`).
2. Drop the raw talking-head/long-form clip into `Raw Footage/`, screen recordings into `Raw Footage/assets/`, and 2–3 reference Reels/long videos into `style references/` (or let the AI read existing project assets).
3. Ask for an editorial Reel or long-form video and reference the guide style, e.g.:

   > Use `editorial-reels-director` and the 5-System Master Prompt Sheet (Editorial Cream/Orange/Dark surfaces, Inter + italic serif + mono eyebrows, pill captions, -15 LUFS voice + subtle UI SFX). Edit my talking-head + screen recordings to match the style references. Inspect the real footage first, verify every act/chapter, then export to `export/`.

4. The agent follows the enforced order: read `ai-edit-flow` + `editorial-reels-director` → `getEditorialWorkspace` → `listPlugins`/`readPlugin` → inspect footage/transcript/audio → edit → verify (`getContactSheet`, `getFrames`, `getAudioReport`, `getCaptions`) → export.

## Manual / Compose path

- Open **Compose** in the right rail → **Templates** → **Editorial Reel** (9:16) or **Editorial Long-form** / **Dark Studio** (16:9).
- Add titles with **Text presets** (Editorial headline, Italic emphasis, 01 // STEP, Caption pill, Orange keyword).
- Switch surfaces with **Edit styles** (Warm Cream Grid / Burnt Orange Flutes / Dark Studio Slate) to rotate every 4–7 s (Reels) or every chapter/section (long-form).
- Set captions with **Caption styles → Editorial**; add audio in the Audio pane; export 30 fps MP4 (vertical or 16:9).

## Prompts from the PDF (kept verbatim)

The full verbatim `Master Editing Prompt`, `5-System Master Prompt Sheet`, and `Quick prompt wrapper` live in the skill and in `MASTER-PROMPT.md`. The wrapper:

> "Use the 5-System Master Prompt Sheet (Editorial Cream/Orange/Dark surfaces, Inter + Italic Serif + JetBrains Mono, 53/47 split-screen, Figma selection frames, GPU-only GSAP spring curves, pill captions, and -15 LUFS voice + subtle UI SFX). Build a 30fps vertical HyperFrames motion-graphic video about: [INSERT YOUR SIMPLE TOPIC / SCRIPT HERE]."

Upstream references: https://github.com/heygen-com/hyperframes · https://github.com/ggml-org/whisper.cpp · https://github.com/rany2/edge-tts · https://github.com/FFmpeg/FFmpeg
