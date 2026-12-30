# Plugins & helpers for recording and editing

This is the practical map of what WindowRec needs/uses for recording and editing, what is already built in, and which optional plugins/helpers are worth adding.

## Built in (no install, ships with the app)

| Capability | Component | Notes |
| --- | --- | --- |
| Screen / window / display capture | Native recording helper (`electron/native` + bar) | Window/display list, cursor telemetry, click-follow auto-zoom |
| System audio + microphone + camera | Capture pipeline + camera preview window | Per-take toggles; mic/camera permissions asked in-app |
| Browser-tab recording | Chromium extension (MV3) → `windowrec://import` | Tab / screen / tab-picker fallback, mic mixing, MP4-or-WebM output |
| Offline transcription | Bundled `whisper-stt-server.exe` + Whisper small model + Silero VAD | No download on first run; opt-in per project |
| Editing engine | Editor document (`AxcutDocument`) + native compositor | Trims, zooms, speed, annotations, captions, layout, background, effects, audio tracks |
| Captions | Caption layer (styles, placement, animation) + SRT/VTT export | Animations: none/fade/rise/pop/slide-left/typewriter/pulse |
| Export | Video (MP4), GIF, audio (WAV/M4A), subtitles, frames/contact sheets | Progress shown as percentage |
| AI editing agent | In-app chat + 4 providers (Claude/OpenAI/Gemini/OpenRouter) + local models | Tools over the document; Skills reference playbooks |
| External agent access | MCP server (`127.0.0.1:47821/mcp`) with bearer token | Any MCP client can read/edit/export the open project |
| AI Skills (plugin files) | `%APPDATA%/windowrec/skills/*.md` + listSkills/readSkill/saveSkill/deleteSkill | Claude `SKILL.md` format; managed in Settings → AI → AI Skills |

## Bundled skills = the "editing plugin pack" (seeded on first run)

`ai-edit-flow` (start here — required order: connect MCP/chat → read skills/plugins → inspect the actual video and target → edit → verify), `elite-edit-blueprint` (Claude-grade checklist any model follows), `hyperframes-motion-direction` (velocity-matched zoom seams, oversized cursor, caption overlay), `transcript-first-edit` (cut video like a document), `long-to-shorts` (9:16 clips from a long take), `capcut-style-edit`, `video-editing-basics`, `captions-and-transcript`, `voiceover-and-audio`, `recording-workflow`, `export-and-share`, `ai-demo-recipe`, `talking-head-edit`, `product-launch-video`, `reference-video-rip`, `motion-graphics-craft`, `narration-and-scoring`, `timecode-and-session-log`, `pro-editing-craft`, `short-form-social`, `screen-tutorial-edit`, `recording-checklist`, `skill-authoring`, `trend-aware-edit`.

The same flow is also served as the MCP resource `windowrec://skills/ai-edit-flow`, named first in the MCP server instructions and in the in-app agent/system prompt, so any connected model reads it before touching a project.

Skills adapted from an open-source workflow end with a **Reference** section linking that skill's own upstream GitHub repo (see the table in `docs/ecosystem-skills-review.md`), so a model can read the full detail whenever the short playbook leaves something out. Skills seeded before that footer existed get it appended on read.

## Plugins = connector integrations (Settings → AI → Plugins)

Plugins are connectors, not markdown files. Each one has a settings form, an enable switch, a connection test and a docs link; configuration lives in `%APPDATA%/windowrec/plugin-connectors.json` and secrets are encrypted with Electron `safeStorage` in `plugin-connectors.enc`. The AI reads them with `listPlugins` / `readPlugin` (enabled + configured state and usage guide) and calls working connector actions: `ytDlpDownload` (saves a reference video/audio file), `edgeTtsVoiceover` (free neural MP3), `localVoiceover` (offline Windows WAV) and `elevenlabsVoiceover` (user-key MP3). Implemented in `electron/ai-edition/plugins.ts`.

| Connector | Fields | What it does | Helper / repo |
| --- | --- | --- | --- |
| `yt-dlp` | executable path (default: bundled `yt-dlp.exe`; custom path overrides) | Download a reference video/audio URL the user has rights to with `ytDlpDownload`, then `importMedia` and study or edit it | https://github.com/yt-dlp/yt-dlp (bundled Windows build) |
| `hyperframes` | CLI command (default `npx hyperframes`) | Author an HTML/CSS/JS composition, render MP4 with HyperFrames CLI, then `importMedia` as a motion-graphics clip | https://github.com/heygen-com/hyperframes (`npx hyperframes`, `npx skills add heygen-com/hyperframes`) |
| `whisper` | built in — no setup | Built-in offline transcription: `transcribe`, `getTranscriptWords`, `setWordText`, `removeWords`, captions + SRT/VTT export | Bundled `whisper-stt-server` + GGML model + Silero VAD (no upload) |
| `local-tts` | optional Windows voice name, optional speaking rate | Offline voiceover for free: renders narration with the installed Windows voices to a WAV (`localVoiceover` tool), import as a voiceover track + captions | Windows `System.Speech` via PowerShell (no API key, works offline) |
| `edge-tts` | optional Python command, voice, rate | Free neural voiceover MP3 via Microsoft Edge voices (`edgeTtsVoiceover` tool); import as a voiceover track + captions | https://github.com/rany2/edge-tts (`pip install edge-tts`) |
| `elevenlabs` | API key (encrypted, or `ELEVENLABS_API_KEY`), optional voice id | Generate a voiceover WAV with the user's own ElevenLabs key, import it as a voiceover track, caption the voiceover lane and mix it | https://github.com/elevenlabs/elevenlabs-js · https://elevenlabs.io/docs (user's API key) |

## Optional plugins / helpers worth adding (not bundled today)

| Helper | Why | How it plugs in | Risk/notes |
| --- | --- | --- | --- |
| **FFmpeg CLI (user-supplied or shipped)** | Batch convert/remux (WebM→MP4/MOV), audio loudness (`loudnorm`), frame extraction for reference videos, thumbnail sheets | "External tool" plugin: pick a path in Settings; skills call it via a new `runHelper` tool | Licence (LGPL/GPL) of whatever build the user supplies; keep optional |
| **Remotion / programmatic motion** | Render HTML/React-based motion graphics for intros/outros, then import the rendered clip | Optional plugin: render to MP4 externally, `importMedia` into project | Node + Chromium footprint; keep as "bring your own render" |
| **Background/stock media provider** | B-roll inserts by keyword | Optional API key, downloads file then import | Same model as above |
| **MCP clients** | External AI edits the open project (Claude Desktop, Cursor, etc.) | Already supported — add the MCP URL + token in the client | Token is in Settings → AI → MCP |
| **Community skill packs** | Import third-party SKILL.md files | Paste in Settings → AI → AI Skills or drop `.md` in `%APPDATA%/windowrec/skills` | Review before importing (no shell instructions, tool names real, licence) |

## AI adds skills on demand; connectors are user-configured

- **Skills** are the AI-authored layer: the in-app chat and MCP clients have `listSkills`, `readSkill`, `saveSkill` and `deleteSkill` pointed at `%APPDATA%/windowrec/skills`. When the user asks for a workflow no bundled skill covers, the agent writes a new `<name>.md` skill and saves it, then follows it (see the bundled `add-plugin-on-demand` skill).
- **Plugins** are connectors configured by the user in Settings → AI → Plugins (yt-dlp path, HyperFrames command, Whisper built in, Local TTS voice, Edge-TTS Python/voice/rate, ElevenLabs API key + voice id). The AI reads them with `listPlugins` / `readPlugin` and is told to point the user to the exact field when a connector is disabled or unconfigured — it cannot create or alter connectors itself.

## Suggested next steps

1. **`runHelper { helper, args }` tool** for the AI with a consent prompt, so connected yt-dlp/ffmpeg/HyperFrames helpers can run from MCP clients directly.
2. **ElevenLabs generate tool**: one-click voiceover generation from the configured key → WAV → `addAudio` voiceover lane + captions.
3. **Skill pack import**: button in AI Skills to import a `.md` / folder / zip into the skills folder (instead of manual paste).

The core recorder/editor/AI/MCP experience remains fully usable with zero extra installs; connectors are optional.
