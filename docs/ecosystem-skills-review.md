# Ecosystem review — video-editing skills, agents & tools

Reviewed: December 2026. Purpose: decide what from the open-source "Claude video skill" ecosystem and related tooling belongs in WindowRec, and what was integrated.

Integration rule used for every entry: **no third-party code was copied**. External skills target ffmpeg / Remotion / the Claude Code shell. WindowRec's editing happens through its own document tools (`addTrim`, `addZoom`, `addAnnotation`, `setCaptionSettings`, `exportVideo`, …), so only *workflow ideas* were adapted into **original, bundled AI Skills** seeded into `<userData>/skills` on first run (`electron/ai-edition/skills.ts`). Licences, when adopting actual files in the future, must be checked per repository.

## Bundled skills added in this pass

| New default skill | Adapted from | What it encodes in WindowRec terms |
| --- | --- | --- |
| `talking-head-edit` | tenfoldmarc/video-edit-skill, appariciojunior/video-editor-skills, browser-use/video-use | best take per line, dead-air cuts, filler-word removal, punch-in zooms, hook-first, pacing, bold captions, end card |
| `product-launch-video` | EveryInc/product-launch-video, Vincentwei1021/video-shotcraft, vibegameengine/video-motion-craft | 15–30 s launch structure (hook → promise → proof → montage → CTA end card), music bed, 9:16 variant |
| `reference-video-rip` | bradautomates/claude-video, browser-use/video-use, Panniantong/agent-reach | study a reference video (frames + transcript), write a virtual-time plan, apply to the user's project |
| `motion-graphics-craft` | remotion-dev/skills, haidrrrry/claude-remotion-skill, lemomo-ai/lemo-opuscar (99 film styles) | native text-animation recipes, kinetic title stack, callout choreography, 99-style look picker mapped to `setEditorSettings` |
| `narration-and-scoring` | digitalsamba/agent-video-toolkit, elevenlabs/skills, fal-ai-community/skills | narrate → score → compose → render: script, voiceover import, music bed level, voiceover captions, loudness checks |
| `timecode-and-session-log` | user request (recording + editing time) | wall-clock notes during capture, source↔virtual time mapping with trims/speed, chapters, logged edits |

Existing defaults (`video-editing-basics`, `captions-and-transcript`, `voiceover-and-audio`, `recording-workflow`, `export-and-share`, `ai-demo-recipe`) remain and cross-cover the same ground for single-purpose tasks.

## Repository-by-repository verdict

| Repository | What it is | Verdict |
| --- | --- | --- |
| bradautomates/claude-video | `/watch` — turns a URL or local video into timestamped frames + transcript for agents | **Ideas integrated** (`reference-video-rip`). Frame/transcript workflow maps to `importMedia`, `transcribe`, `getFrames`, `getContactSheet`. |
| lemomo-ai/lemo-opuscar | 99 film-style catalogue for coding agents | **Ideas integrated** (style presets in `motion-graphics-craft`). A UI style picker in the editor could come later. |
| dietrichgebert/ponytail | Persona / coding-agent style skill ("lazy senior dev"), not video | **Not relevant** — skipped. |
| Panniantong/agent-reach | Agent tooling for reading YouTube/Bilibili/Reddit content | **Not bundled** (network scraping + third-party services; out of scope for a local-only editor). Reference-only idea in `reference-video-rip`. |
| NVIDIA/SkillSpector | Skill security scanner / checklist | **Not bundled** — useful as a review gate before importing any third-party SKILL.md; note it in contributor docs. |
| tenfoldmarc/video-edit-skill | Talking-head → reel skill (best takes, dead air, b-roll, captions) | **Ideas integrated** (`talking-head-edit`). |
| appariciojunior/video-editor-skills | DaVinci Resolve first-pass editor (retakes, dead air, B-roll, score) | **Ideas integrated** (`talking-head-edit`). Resolve-specific steps do not apply. |
| browser-use/video-use | Drop raw footage in a folder → chat → final.mp4 | **Ideas integrated** (`talking-head-edit`, `reference-video-rip`); the folder→chat→MP4 flow is already WindowRec's. |
| ElSalvatore-sys/video-editor-plugin | 19 slash commands over ffmpeg and other engines | **Not bundled** — shell/ffmpeg-specific. Tool list is a useful parity checklist for future desktop batch tools. |
| imtamiliniyan/claude-video-skills | Remotion-based automation (transcribe → beat-timed graphics → captions) | **Ideas integrated** (`product-launch-video`, `motion-graphics-craft`). |
| remotion-dev/skills | Official Remotion agent skills (programmatic video via React) | **Ideas integrated** (`motion-graphics-craft`). Real Remotion rendering is not part of the app; could become an optional export plugin. |
| haidrrrry/claude-remotion-skill | Claude motion-graphics skill built on Remotion | **Ideas integrated** (`motion-graphics-craft`). |
| EveryInc/product-launch-video | 15–30 s product launch video skill + Remotion scaffold | **Ideas integrated** (`product-launch-video`). |
| Vincentwei1021/video-shotcraft | Shot-list / shot-design skill | **Ideas integrated** (beat structure in `product-launch-video`). |
| vibegameengine/video-motion-craft | Cinematic motion: Remotion graphics + ffmpeg/Whisper footage editing | **Ideas integrated** (`motion-graphics-craft`). |
| digitalsamba/agent-video-toolkit | Narrate → score → generate → compose → render toolkit | **Ideas integrated** (`narration-and-scoring`). |
| fal-ai-community/skills | fal.ai genmedia CLI skills (image/video/audio generation endpoints) | **Reference only** — requires a fal account and network. Future "Generate media" plugin could call it; no bundled code. |
| elevenlabs/skills | ElevenLabs TTS / voice skills | **Reference only** — voice generation needs an API key. Current flow: generate the WAV with any tool, then `importMedia` + `addAudio` in WindowRec (`voiceover-and-audio`, `narration-and-scoring`). |

## Tools mentioned

| Tool | Assessment |
| --- | --- |
| **hyperFrames** (`heygen-com/hyperframes`) | **Integrated.** Default connector (`hyperframes`) plus the bundled `hyperframes-motion-direction` skill (velocity-matched zoom seams, chained zooms, staggered text entries, oversized cursor, caption overlay). |
| **yt-dlp** | **Bundled connector** (`yt-dlp`, v2026.12.12, `electron/native/bin/win32-x64/yt-dlp.exe`). `ytDlpDownload` fetches a URL's video/audio into the project for `importMedia`. Custom executable path overrides the bundled binary. |
| **klint-ai** | No verified public project/reference found during review — **not integrated**. Re-evaluate if you can share the exact repo/docs. |

## Concat review — `jub0t/Concat`

Reviewed December 2026. Concat is a Rust/GTK-style desktop editor (AGPL-3.0, FFmpeg 7+ native compositor). **No Concat code or assets were copied** — the licence and stack differ from WindowRec (Electron/TypeScript + Go/D3D11 native addon, MIT). Its feature list was reviewed and compatible ideas were implemented natively.

| Concat highlight | WindowRec status |
| --- | --- |
| Edit video like a document (word-level cuts, filler removal, pause trims, SRT) | **Already native**: `transcribe`, `removeWords`, `setWordText`, `exportCaptions`, `transcript-first-edit` skill. |
| Long → shorts (vertical with captions, keep speaker framed) | **Already native**: `long-to-shorts` skill, Reframe 9:16 + `formatFollowCursor`, Reel template. |
| Word-by-word animated captions (Karaoke, Highlight, Pop) | **Extended**: caption styles `karaoke`, `highlight`, plus new `pop` and `neon`, with `animation` pop/pulse/fade. |
| Text to speech / voiceover | **Native connectors**: ElevenLabs (`elevenlabsVoiceover`) and offline Windows TTS (`localVoiceover`). Voice cloning is not implemented. |
| 350+ text styles / 120+ fonts | **Partial**: 12 live-preview text presets (hook, subtitle, lower third, callout, keyword, body, quote, CTA, neon, handwritten, stat, tutorial step) and 6 bundled fonts with font/size/bold/italic controls in Compose. |
| 150+ effects, filters, transitions | **Not ported as a gallery.** WindowRec has agent-authored WGSL effects (`addEffect`) and 10 look presets in Compose; a bundled effect/transition library remains future work. |
| Keyframes, speed ramps, freeze/reverse | **Partial/native**: speed regions (`addSpeed`), zooms, annotations, cursor/zoom timing; no curve editor or freeze/reverse. |
| Beat-synced cuts | **Not ported** — would need audio beat detection. |
| Voice isolation, enhance/stabilize, background removal/green screen, masks | **Not ported** (needs ML models beyond the existing webcam segmentation). |
| Templates / reusable looks | **Added**: one-click Compose templates (Reel + captions, Tutorial, Launch promo, Changelog) and 10 look presets (Clean demo, Soft studio, Cinematic, Neon studio, Full bleed, Changelog, Aurora, Retro film, Mint studio, Midnight). |
| Cut fast/cut exact timeline, split/trim/ripple, multiple tracks | **Already native**: trims, splits, clips, speed, zooms, annotations, timeline document tools + MCP. |
| Export variants (4K/60, HEVC/AV1, transparent) | **Partial**: H.264 MP4 + GIF export at selectable fps/quality; HEVC/AV1/transparent export not implemented. |
| Import CapCut projects | **Not ported**. |
| 27 languages | WindowRec ships 20 locales (+ RTL) with `i18n:check`. |

**Also adopted from Concat's UI model:** the right-rail Compose panel uses live-typography preview cards (text rendered in its preset font/size/colour), visual element previews, look swatches, caption previews, active-state chips, and one-click templates — matching CapCut/Concat's composition-first panel instead of plain buttons.

## How to use the new skills

- They are **default skills**: seeded into `%APPDATA%/windowrec/skills/*.md` the first time skills are listed. Existing copies are never overwritten.
- In-app AI chat and MCP clients get them through the `listSkills` / `readSkill` tools; the AI is told to call `listSkills` first for multi-step tasks.
- Edit, create or delete them in **Settings → AI → AI Skills**. Any external `SKILL.md` you trust can be pasted or imported there — it just needs the same format (`--- name/description ---` + instructions referencing WindowRec's tools).

## Reviewing imported skills safely

Before pasting a third-party skill, check: (1) it only names tools that exist, (2) it contains no shell/network instructions, (3) its licence permits reuse if you copy text. Tools like NVIDIA/SkillSpector can automate part of that check.
