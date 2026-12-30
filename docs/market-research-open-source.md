# Market research & open-source positioning (December 2026)

Goal: keep WindowRec at the top of what people expect from a modern AI video tool — while staying **free, local-first and open source** (the DeepSeek / OpenScreen model: give the whole value away, no paywall, no seat/credit trap; optional paid hosting or team add-ons only if ever needed, never the core).

## What is trending right now (AI editing, last ~6 months)

Ranked by how strongly users choose a tool for it and how well WindowRec can own it:

1. **Prompt-to-edit agent** — "make this a 30-second launch video" → the tool cuts, zooms, captions and exports by itself. This is the single biggest differentiator of 2026; most editors still make you click.
2. **Text-based editing** — edit the transcript, the video follows (delete a word = delete that moment). Users expect it in every serious tool.
3. **One-click cleanup** — remove silences / filler words ("um", retakes), auto-punch-in zooms, click-follow zooms on screen recordings.
4. **Auto captions + translation** — word-level, styled, animated reveal, multiple languages, burned-in or .srt/.vtt. Almost always the first feature requested.
5. **Local / private AI** — on-device Whisper, local LLM via Ollama/LM Studio, no upload. Privacy is now a purchase reason (and free tools win because nobody can meter local compute).
6. **Agent interoperability (MCP)** — the editor is driven by Claude/ChatGPT/Cursor/Gemini agents over MCP, plus reusable "skills" files. Very new, very little competition; WindowRec already ships MCP + Skills.
7. **Auto-reframe to 9:16 / 1:1 / 16:9** for reels, Shorts, TikTok from one edit.
8. **AI voiceover (TTS) + music bed + loudness normalisation** — script-to-voice, auto-ducked music, ≈ −14 LUFS.
9. **Motion graphics / kinetic titles** — animated captions and title cards, template packs, "film style" presets (99-style catalogs).
10. **Background / wallpaper / rounded frame looks** for screen demos — WindowRec already has `setEditorSettings` (wallpaper, padding, frame, radius, shadow) — market this.
11. **B-roll generation & stock/screen inserts** — AI generated clips dropped in on keywords.
12. **Auto chapters + chapters export**, GIF/short preview for chat, instant share link.
13. **Plugin / skill marketplace** — users install community workflows (Remotion, fal.ai, ElevenLabs, launch-video packs).
14. **Browser-extension capture** — record a tab, drop it straight into the editor (WindowRec has this; polish and market it).

## Where WindowRec already stands out

- **100% local workspace** (`%APPDATA%/windowrec`), Whisper bundled offline, no upload needed.
- **Recording bar + editor in one app**, browser extension hand-off by `windowrec://import`.
- **MCP server with full document toolset** — any agent can trim/zoom/caption/export the open project.
- **AI Skills** system (Claude `SKILL.md` format, read/write tools for the AI, Settings UI).
- **Both providers and local models** — Claude / OpenAI / Gemini / OpenRouter + Ollama/LM Studio.
- **Open-source & free**.

## Gaps to close next (ordered by user value / effort)

| Priority | Feature | Why it converts |
| --- | --- | --- |
| P0 | **In-chat tool parity: `transcribe`, `exportVideo`, `exportCaptions`, `getContactSheet` reachable from the in-app chat** (they currently exist only on MCP) | The in-app "prompt-to-edit" agent can't finish a request without them |
| P0 | **Reliable multi-format export**: MP4, GIF, WebM, MOV + "frames" + `.srt/.vtt`, shown as a format picker like pro tools | Users judge a video tool by its export dialog |
| P0 | **One-click "Clean up" / "Auto edit" buttons** (silence + filler removal, auto-zoom, captions, hook trim, end card) with a single prompt presets row | The viral demo: one click → finished short |
| P1 | **Text-based transcript editing** in the timeline (delete/reorder words = cut) | Table stakes in 2026 editors |
| P1 | **Auto-reframe 9:16 / 1:1** with subject tracking | Reels demand |
| P1 | **Local LLM auto-detection** (Ollama) and one-toggle "fully offline AI" | Privacy audience + DeepSeek effect |
| P2 | **TTS voiceover built in** (Windows SAPI offline; optional ElevenLabs/fal keys) | Removes the "generate WAV elsewhere" step |
| P2 | **Style preset marketplace / importable skill & preset packs** | Community flywheel; no server needed if skills are files |
| P2 | **Plugins**: ffmpeg/Remotion bridge, optional yt-dlp helper (user-supplied binary) | Power users + reference-video workflows |
| P3 | **AI b-roll / stock insert** (optional API keys), auto chapters, share page | Nice-to-have growth |

## Open-source strategy (DeepSeek-style value)

- **Free forever, no credits**: every feature, including AI agent + MCP + Skills + local transcription, stays unlocked. No paywalled exports, no watermark, no seat counts.
- **The moat is local-first + agent** — competitors pay per-minute cloud costs; WindowRec's AI runs on the user's machine or their own API key, so free is sustainable.
- Choose a permissive licence (MIT/Apache-2.0 for app code; keep bundled Whisper models' own licences noted in docs).
- Let the community add **skills, presets and plugins as files** (no server): users share `.md` skills and preset JSON; that is the "marketplace" with zero hosting cost.
- Publish installers + extension zip from GitHub Releases (the landing page links straight to them), and keep the landing page's "all features, always free" above the fold.
- **Donation-only model, never a paywall.** The software stays free and fully featured forever. Any future money is a **small, optional donation** (GitHub Sponsors / Ko-fi / Buy Me a Coffee link, a "Support WindowRec" line in the footer and About dialog) — not a licence, not a subscription, not a feature gate. No pro tier, no credits, no export watermark, no "upgrade to unlock".
  - Say so on the landing page: "Free and open source. Every feature included. Optional donation only."
  - If a supporter perk is ever wanted, keep it cosmetic (a thank-you name list or an optional "Supporter" badge in About) — nothing that changes what the editor can do.
  - Donation links must be removable/ignorable (no nag screens, no startup popup, no countdown).
- Optional later revenue that doesn't touch the value: managed cloud rendering or team sync — never core editing. Donations are the default; for-profit add-ons are a last resort and must leave the free app complete on their own.

## Suggested "wow" copy for the landing page

> **Record it. Say what you want. Ship it.**
> Local screen + webcam recorder, agentic AI editor over MCP, animated captions, offline Whisper transcription, 4 AI providers or fully local models. Free. Open source. No account, no watermark, no credits.

## Sources / further review

See `ecosystem-skills-review.md` for the 18 video-skill repositories reviewed and which workflows are bundled as skills.
