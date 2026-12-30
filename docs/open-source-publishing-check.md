# Open-source publishing check (GitHub)

Question answered: **is it safe to publish WindowRec as open source on GitHub, and what must be checked first?**
Short answer: **yes — low legal/security risk** once the items below are handled. Nothing in the product requires a closed licence; no third-party code was copied into WindowRec (the bundled AI skills are original playbooks adapted from ideas, not copied text). The real risks are mechanical: bundled binary licences, repository size, and accidental leaks of local keys/paths.

## 1. Licences & notices

| Component | Licence | What to do |
| --- | --- | --- |
| WindowRec code (Electron + React app, MCP, scripts, extension) | yours → pick **MIT** (or Apache-2.0) | Add `LICENSE` at repo root; "MIT © <you>" |
| Electron / Chromium / Node | MIT / BSD-style | Include the standard Electron notices (electron-builder already emits `LICENSES.chromium.html` in the app) |
| **FFmpeg** (bundled/exposure — recording/export pipeline) | LGPL-2.1+ (GPL parts if enabled) | Check the exact ffmpeg build you ship; include its licence text + source link in `THIRD-PARTY-NOTICES.md`; if the build is GPL, the whole distribution obligation becomes GPL — verify which build the installer contains |
| **whisper.cpp** helper | MIT | Mention in notices |
| **Whisper model** (`ggml-small-q8_0.bin` — converted OpenAI Whisper weights) | MIT (OpenAI Whisper) | Note source/derivation + MIT licence of OpenAI Whisper weights |
| **Silero VAD** model (`ggml-silero-v6.2.0.bin`) | MIT | Mention in notices |
| Fonts shipped in the compositor (Inter, Lora, Oswald, Caveat, IBM Plex Mono, Vazirmatn) | SIL Open Font License 1.1 | Include OFL text / notices |
| Browser extension code | yours (MIT) | Same LICENSE |
| Third-party "skills/plugins" repos reviewed (docs/ecosystem-skills-review.md) | varied | **No files copied** — only workflow ideas were rewritten as original skills. Before importing any community SKILL.md, check its licence. |

Add `THIRD-PARTY-NOTICES.md` with the rows above and links to each project.

## 2. Repository hygiene (size & secrets)

- **Never commit build artifacts**: add to `.gitignore` (verify they are ignored):
  `node_modules/`, `dist/`, `dist-electron/`, `release/`, `public/downloads/`, `chrome-extension/dist/`, `*.zip`, `*.exe`, `*.blockmap`, `.commandcode/` (if it holds taste/state), `scratchpad`/temp, user data folders.
- GitHub rejects files > 100 MB: the installer (~483 MB) and portable zip (~564 MB) **must live in GitHub Releases**, not in git. The landing page already links to `public/downloads/…`; for GitHub-hosted publishing, point the download URLs to Release assets instead.
- **Secrets to keep out**: API keys (Claude/OpenAI/Gemini/OpenRouter), the MCP bearer token (`Authorization: Bearer …` in `~/.commandcode/mcp.json`), `%APPDATA%/windowrec` user data, `.env*` files, personal absolute paths in docs/logs (`C:\Users\<name>`). Run a scan (`sk-…`, `Bearer …`, `nK3…` token) before the first push.
- Sanity scan run on this workspace (2026-12-27): no key-like strings in source/docs/scripts; artifacts live in `public/downloads`, `dist`, `release` — keep them ignored.

## 3. Product claims & privacy

- Local-first claims are true: workspace data stays in `%APPDATA%/windowrec`; transcription runs through the local Whisper helper; AI chat only sends data to the provider the user configured. State that clearly in README.
- No telemetry/analytics shipped → say so.
- MCP server binds `127.0.0.1` with a bearer token — keep that default; document that exposing it to a network requires the token.
- Open-source = users can read the code; don't ship anything you wouldn't publish (no embedded commercial keys, no obfuscated network calls).

## 4. Brand & name

- "WindowRec" is a generic descriptive name; do a quick search before pushing to make sure no active trademark/product with the same name in screen-recording software blocks you (if so, rename). The logo/icon is original — keep its source in the repo.
- Add a short trademark line: "The WindowRec name and logo are not covered by the code licence" (optional).

## 5. Distribution model (no risk to "free forever")

- Free/open-source repo + GitHub Releases + optional donation link. No licence keys, no paywall, no closed backend.
- No revenue-related obligations: MIT/Apache are permissive; users/companies may use it freely.

## 6. Pre-push checklist

1. `LICENSE` + `THIRD-PARTY-NOTICES.md` present (FFmpeg + whisper + fonts + models listed).
2. `.gitignore` covers artifacts, user data, secrets; `git status` shows no `.exe/.zip/.dmg`.
3. Secret scan clean; docs contain no personal tokens/paths.
4. README states local-first privacy, free/open-source, donation-only.
5. Download buttons point to GitHub Releases assets (or external hosting), not repo blobs.
6. Community skills import instructions include "review before importing" (licence + tool names only).
7. Screenshots use a neutral profile (no real emails/keys/names).
