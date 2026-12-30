// Agent Skills: markdown playbooks the AI (in-app chat and MCP clients) can read, create,
// update and delete. Stored as `<name>.md` under <userData>/skills in the Claude Skill
// layout (YAML frontmatter `name` + `description`, then instructions). Default skills are
// seeded on first read so a fresh install can edit video and record immediately.

import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import {
	EDITORIAL_5_SYSTEM_SHEET,
	EDITORIAL_LONGFORM_PROMPT,
	EDITORIAL_MASTER_PROMPT,
	EDITORIAL_PROMPT_WRAPPER,
} from "./workspace";

export interface SkillFile {
	name: string;
	description: string;
	content: string;
	updatedAt: string;
}

export interface SkillExecution {
	ok: boolean;
	resultJson: string;
	summary?: string;
}

const NAME_RE = /^[a-z0-9][a-z0-9-_]{1,48}$/i;

// Per-skill upstream GitHub references: each skill that adapts an open-source workflow
// ends with the repo(s) it came from, so a model can read the full detail when the short
// playbook leaves something out. Original workflows carry no external link.
const SKILL_REFERENCES: Record<string, string[]> = {
	"captions-and-transcript": ["https://github.com/ggml-org/whisper.cpp"],
	"voiceover-and-audio": ["https://github.com/elevenlabs/skills"],
	"export-and-share": ["https://github.com/FFmpeg/FFmpeg"],
	"talking-head-edit": [
		"https://github.com/tenfoldmarc/video-edit-skill",
		"https://github.com/appariciojunior/video-editor-skills",
		"https://github.com/browser-use/video-use",
	],
	"product-launch-video": [
		"https://github.com/EveryInc/product-launch-video",
		"https://github.com/Vincentwei1021/video-shotcraft",
		"https://github.com/vibegameengine/video-motion-craft",
	],
	"reference-video-rip": [
		"https://github.com/bradautomates/claude-video",
		"https://github.com/browser-use/video-use",
		"https://github.com/Panniantong/agent-reach",
	],
	"motion-graphics-craft": [
		"https://github.com/remotion-dev/skills",
		"https://github.com/haidrrrry/claude-remotion-skill",
		"https://github.com/lemomo-ai/lemo-opuscar",
	],
	"narration-and-scoring": [
		"https://github.com/digitalsamba/agent-video-toolkit",
		"https://github.com/elevenlabs/skills",
		"https://github.com/fal-ai-community/skills",
	],
	"skill-authoring": ["https://github.com/anthropics/skills"],
	"add-plugin-on-demand": ["https://github.com/anthropics/skills"],
	"capcut-style-edit": [
		"https://github.com/TechWithEmmaYT/AI-Video-Editor-App",
		"https://github.com/jub0t/Concat",
	],
	"elite-edit-blueprint": [
		"https://github.com/heygen-com/hyperframes",
		"https://github.com/jub0t/Concat",
		"https://github.com/TechWithEmmaYT/AI-Video-Editor-App",
		"https://www.veed.io/tools/openedit",
	],
	"hyperframes-motion-direction": ["https://github.com/heygen-com/hyperframes"],
	"transcript-first-edit": ["https://github.com/jub0t/Concat"],
	"long-to-shorts": ["https://github.com/jub0t/Concat"],
	"editorial-reels-director": [
		"https://github.com/heygen-com/hyperframes",
		"https://github.com/ggml-org/whisper.cpp",
		"https://github.com/rany2/edge-tts",
		"https://github.com/FFmpeg/FFmpeg",
	],
};

function skillReference(name: string): string {
	const refs = SKILL_REFERENCES[name];
	if (!refs?.length) return "";
	return ["", "", "## Reference", ...refs.map((url) => `- Upstream skill / source: ${url}`)].join(
		"\n",
	);
}

function userDataDir(): string {
	try {
		// Lazy so unit tests that import the tool executor never need Electron.
		const electron = require("electron") as { app?: { getPath?: (k: string) => string } };
		const dir = electron?.app?.getPath?.("userData");
		if (dir) return dir;
	} catch {
		// Fall through to the env path.
	}
	return path.join(process.env.APPDATA || path.join(os.homedir(), ".config"), "windowrec");
}

export function skillsDir(): string {
	return path.join(userDataDir(), "skills");
}

// ── Default skills (seeded once per file; existing files are never overwritten) ─────────

export const AI_EDIT_FLOW_SKILL = "ai-edit-flow";
export const AI_EDIT_FLOW_URI = `windowrec://skills/${AI_EDIT_FLOW_SKILL}`;

const AI_EDIT_FLOW_DESCRIPTION =
	"Start here for every AI edit. Required order: connect via MCP (or the in-app chat) → read the skills and plugins → read the actual video and project → compare with the target → edit with the document tools → verify and export.";

const AI_EDIT_FLOW_BODY = `# AI edit flow (WindowRec)

Follow this order for EVERY edit request. Do not edit anything before steps 1–3.

## 1. Connect
- In-app: the AI chat is already connected to WindowRec's document tools.
- External model / agent: connect to the WindowRec MCP server at \`http://127.0.0.1:47821/mcp\` with the bearer token from Settings → AI → MCP, or run \`windowrec mcp\` over stdio. MCP clients call \`listProjects\` when the target is not the project open in the editor.

## 2. Read the skills and plugins first
1. \`listSkills\` — list the installed playbooks.
2. \`readSkill { name: "ai-edit-flow" }\` — this flow. MCP clients can also read the resource \`windowrec://skills/ai-edit-flow\`.
3. \`readSkill\` the playbooks that match the task: \`video-editing-basics\` always, plus \`screen-tutorial-edit\`, \`talking-head-edit\`, \`product-launch-video\`, \`short-form-social\`, \`editorial-reels-director\`, \`motion-graphics-craft\`, \`captions-and-transcript\`, \`voiceover-and-audio\`, \`reference-video-rip\`, \`pro-editing-craft\`, etc.
4. \`listPlugins\` → \`readPlugin\` for the connector plugins: \`yt-dlp\` (reference video/audio download), \`hyperframes\` (HTML/CSS/JS motion graphics rendered to MP4), \`whisper\` (built-in local transcription and captions), \`local-tts\` (offline Windows TTS), \`edge-tts\` (free neural Microsoft Edge TTS) and \`elevenlabs\` (AI voiceover from the user's own key). Read the connector's usage guide and check its enabled/configured status. If it is disabled or not configured, tell the user exactly what to set in Settings → AI → Plugins instead of inventing a helper. Only use tools that actually exist.

## 3. Read the actual video, project and target
1. \`getCurrentDocument\` — project, assets, clips (source + virtual time), trims, zooms, speed, annotations, layout, audio, captions, settings and cursor telemetry flags.
2. Speech: if \`assets[].hasTranscript\` is false, \`transcribe\` the asset first; then \`getTranscript\` (segments) and \`getTranscriptWords\` (word ids and timings).
3. Picture: actually look at the footage with \`getContactSheet\` and \`getFrames\` at key moments; use \`getBeforeAfter\` to compare an edit with the original.
4. Sound and pointer: \`getAudioReport\` for loudness and peaks; \`getCursorTrack\` for recorded clicks, pointer position and shape.
5. Compare what the footage really contains with the user's target: duration, aspect ratio/format, platform, style, captions and language, audio, what must stay or be blurred. Write the plan in virtual timeline seconds before editing.
6. \`createCheckpoint\` before a batch of edits when the current project may need reverting (required on MCP for projects not open in the editor).

## 4. Edit accordingly
- Cuts and structure: \`addTrims\`, \`removeWords\`, \`setClipRange\`, \`moveClip\`, \`insertClip\`, \`replaceTimeline\` (only when asked to rebuild).
- Pacing: \`addSpeed\`, \`setSpeed\`. Zooms: \`addZoom\`, \`addZooms\`, \`addAutoZooms\`, \`setZoom\`.
- Titles, callouts, arrows, privacy: \`addAnnotation\`, \`setAnnotation\` (type \`blur\` for private details).
- Captions: \`setCaptionSettings\` (needs a transcript); translate with \`getCaptionTranslationUnits\` → \`putCaptionTranslation\`.
- Audio: \`importMedia\` (when a file must be added) → \`addAudio\` → \`setAudio\`.
- Look: \`setEditorSettings\`, \`listStylePresets\` → \`applyStylePreset\`, \`addEffect\` / \`setEffect\`.
- Plugin actions (connector plugins, when enabled and configured): \`ytDlpDownload { url, audioOnly? }\` saves a reference video/audio file for \`importMedia\`; \`edgeTtsVoiceover { text, voice?, rate? }\` (free neural, \`pip install edge-tts\`), \`localVoiceover { text, voice?, rate? }\` (offline Windows TTS) and \`elevenlabsVoiceover { text, voiceId? }\` save narration audio for \`importMedia { kind: "audio" }\` → \`addAudio { kind: "voiceover" }\`.
- Time bases: zooms, speed, annotations, audio and effects use VIRTUAL timeline seconds; \`addTrim\` and \`setClipRange\` use SOURCE seconds.

## 5. Verify and deliver
- Re-read \`getCurrentDocument\`, \`getCaptions\`, \`getAudioReport\` and inspect \`getContactSheet\` / \`getFrames\` / \`getBeforeAfter\`.
- Reconcile against the target and fix gaps before reporting.
- When export is available and asked for: \`exportVideo\` (MP4/GIF), \`exportCaptions\` (SRT/VTT), \`exportAudio\` (WAV/M4A). Otherwise direct the user to the editor's Export.
- Report every change by tool, id and span, plus anything skipped or not verified. Never claim an edit or export without a tool result confirming it.`;

export const AI_EDIT_FLOW_MARKDOWN = frontmatter(
	AI_EDIT_FLOW_SKILL,
	AI_EDIT_FLOW_DESCRIPTION,
	`${AI_EDIT_FLOW_BODY}${skillReference(AI_EDIT_FLOW_SKILL)}`,
);

const DEFAULTS: Record<string, { description: string; body: string }> = {
	[AI_EDIT_FLOW_SKILL]: {
		description: AI_EDIT_FLOW_DESCRIPTION,
		body: AI_EDIT_FLOW_BODY,
	},
	"video-editing-basics": {
		description:
			"How to edit a WindowRec project end to end with the tools: inspect, trim, zoom, speed, annotations, layout, background, effects, undo/checkpoints.",
		body: `# Video editing basics (WindowRec)

Use this skill whenever the user asks for any edit to a video or project.

## Workflow
1. Call \`getCurrentDocument\` first: it lists project, assets, clips, trimRanges, zoomRanges, speedRegions, annotations, layoutSegments, audioTracks, caption settings and vocabulary. Note the virtual timeline span (\`clips[].timelineStartSec/EndSec\`).
2. If the task has several steps, call \`createCheckpoint\` once, then apply the edits. \`restoreCheckpoint\` reverts the whole batch. On the open project every edit is also one editor undo step.
3. Plan on **virtual timeline seconds** (what the viewer sees), not source seconds — except \`addTrim\`, which takes source seconds inside a clip.
4. Prefer the smallest edits: \`addTrim\` for pauses/silences, \`addZoom\` (depth 1–6 ordinal: 1=1.25× … 3=1.8× default … 6=5×) around the playhead, \`addSpeed\` (0.25×–16×, default 1×), \`addAnnotation\` for titles/callouts/arrows/privacy \`blur\`, \`addLayoutChange\`/\`setLayoutPreset\` for camera/screen layouts, \`setEditorSettings\` for wallpaper/background/frame/shadow/border/radius/aspect, \`addEffect\`/\`setEffect\` for shader effects.
5. Text **animation** on annotations: \`animation\` = none | fade | rise | pop | slide-left | typewriter | pulse. A title reads well at 48–80 px, top-centre (x 50, y 14–18).
6. Verify with \`getCurrentDocument\` and report the ids/spans you changed.

## Useful defaults
- Title card: 0.5–4.5 s, y 18, fontSize 48, animation "typewriter".
- Click zoom: 2–4 s around the click, depth 2–3, focus the click position (cx, cy in 0–1).
- Talking-head cleanup: remove silence with trim ranges, then zoom on the camera and add captions.
- Background: \`setEditorSettings { wallpaper, padding, frame, borderRadius, backgroundBlur }\` (padding 0 = edge-to-edge, no border).`,
	},
	"captions-and-transcript": {
		description:
			"Transcribe speech locally with Whisper, fix words, style captions, translate captions and export SRT/VTT.",
		body: `# Captions & transcript (WindowRec)

## Steps
1. \`transcribe { assetId, language? }\` runs local Whisper on an asset (default: primary asset). Speechless media is reported as "no audio" — do not retry it.
2. Read with \`getTranscript\` (segments) and \`getTranscriptWords\` (word ids + timings). Fix misheard words with \`setWordText\`; cut filler words with \`removeWords\`.
3. Turn captions on and style them: \`setCaptionSettings\` — \`enabled\` (default off), \`style\` = classic | bold | minimal | light | karaoke | highlight | pop | neon, then \`fontFamily\` (Inter, Lora, Oswald, Caveat, IBM Plex Mono, Vazirmatn), \`fontWeight\`, \`fontSize\` (16–140 at 1080p), \`color\`, \`plate\` (none | dark | light), \`plateOpacity\`, \`anchorV\`/\`anchorH\` + \`insetY\`/\`insetX\`, \`minWordsPerLine\`/\`maxWordsPerLine\`, \`animation\` (none | fade | rise | pop | slide-left | typewriter | pulse), \`lane\` = recording | voiceover.
4. Read captions back with \`getCaptions\`. Translations: \`getCaptionTranslationUnits\` → translate each unit → \`putCaptionTranslation { language, units }\` → \`setCaptionSettings { language }\`; \`removeCaptionTranslation\` deletes a layer.
5. Export subtitles with \`exportCaptions { path (.srt|.vtt), language: null for the transcript's own words }\`.
6. For **animated** subtitles/callouts beyond the caption layer, add transcript-based text annotations via \`addAnnotation\` with \`animation\` (typewriter, pop, rise…) — captions themselves are styled text, not animated.`,
	},
	"voiceover-and-audio": {
		description:
			"Add voiceover or music tracks, set gain/fades/offsets, transcribe the voiceover into captions, check the mix loudness.",
		body: `# Voiceover, music & audio mixing (WindowRec)

0. Generate narration if asked: \`edgeTtsVoiceover { text, voice?, rate? }\` (free neural Edge-TTS when installed), \`localVoiceover { text, voice?, rate? }\` (offline Windows TTS, no key) or \`elevenlabsVoiceover { text }\` (with the user's key) — all return a saved audio path; skip if the audio already exists.
1. Import audio into the project first: \`importMedia { path, kind: "audio" }\` (wav/mp3/m4a/ogg/flac/aac/opus/webm). \`importMedia\` does not place it.
2. Lay it on the timeline: \`addAudio { assetId, startSec, endSec?, kind: "voiceover" | "music", offsetSec?, gainDb? (-60…12), fadeInMs?, fadeOutMs? (0–5000) }\`. Returns \`audioId\`.
3. Adjust with \`setAudio\`: move/resize span, \`gainDb\`, \`muted\`, \`loop\`, \`fadeInMs\`/\`fadeOutMs\`, \`offsetSec\`, or change \`kind\`.
4. Voiceover captions: set caption \`lane\` to "voiceover" then \`transcribe\` the audio asset → captions read the voiceover transcript. (\`getCurrentDocument\` lists audioTracks; \`getCaptions\` reports resolvedLane.)
5. Check the result with \`getAudioReport\` (integratedLufs ≈ −14 LUFS for platforms, truePeakDbtp, durationSec) and optionally \`exportAudio { path }\` to write WAV/M4A.
6. Removing audio: \`removeModifier { id: audioId }\`.`,
	},
	"recording-workflow": {
		description:
			"Record a window or display with the WindowRec recording bar: list sources, start, drive the app, stop, then edit the take.",
		body: `# Recording a take (WindowRec)

1. \`listSources\` — displays, windows (title match like "Chrome"), microphones, cameras. Prefer recording a specific window; the desktop bar is excluded where the OS allows.
2. \`startRecording { window?, display?, audio?, microphone?, camera? }\` — opens the recording bar and starts capture. The editor is closed to show the bar; the take lands in a new project.
3. Drive the app/scene the user wants recorded, then \`stopRecording\`. Use \`waitForRecording\` to wait for a take started from the UI.
4. The finished take opens as a project: call \`listProjects\` → the open/newest project, then continue with the "video-editing-basics" and "captions-and-transcript" skills (transcribe, trims, zooms, captions, export).
5. The user can also open the bar manually: Ctrl+Shift+R (open bar), Ctrl+Shift+H (show/hide bar), or \`windowrec bar show|hide|toggle\`; the editor's Rec tab has Show/Hide bar buttons.`,
	},
	"export-and-share": {
		description:
			"Export the finished edit: MP4 (quality/fps), GIF, audio WAV/M4A, SRT/VTT captions, and the pre-flight checks to run before exporting.",
		body: `# Export & share (WindowRec)

1. Pre-flight: \`getCurrentDocument\` for clip spans, speed/zoom ranges and captions; \`getCaptions\` to confirm captions are on and the right lane/language; \`getAudioReport\` for loudness (≈ −14 LUFS, no clipping).
2. Export the video: \`exportVideo { path, quality?: "medium" | "good" | "source", fps?: 24 | 30 | 60, gif? }\` — .mp4 (H.264) or .gif chosen by the path/options; GIF uses gifFrameRate/gifSize/gifLoop.
3. Captions file: \`exportCaptions { path (.srt|.vtt), language: null (transcript's own) or a translation code }\`.
4. Audio only: \`exportAudio { path (.wav|.m4a), audioId? }\`.
5. Frames/preview proof: \`getFrames\`, \`getContactSheet\`, \`getBeforeAfter\` — look at the result before reporting done.
6. Common quick presets: "good" quality 30 fps for web demos; "source" + 60 fps for crisp UI; GIF small 15 fps for chat previews.`,
	},
	"ai-demo-recipe": {
		description:
			"End-to-end prompt recipe: record a 30–60 s demo, transcribe, cut pauses, add zoom/title animation, captions, voiceover/music, export MP4 + GIF + SRT.",
		body: `# AI demo recipe (record → edit → captions → export)

For a request like "make a quick demo video of this feature":
1. \`createCheckpoint\` (if editing an existing project).
2. \`listSources\` → \`startRecording\` (window or display) → drive the app → \`stopRecording\`.
3. On the take's project: \`getCurrentDocument\`; \`transcribe\` the primary asset.
4. Cut filler words with \`removeWords\` (or \`addTrim\` over source-time pauses); keep total ≤ 45 s when "quick" is asked.
5. \`addZoom\` depth 2–3 (1.5–1.8×) around 2–4 key moments; \`addAnnotation\` title (typewriter/pop, 0.5–4 s) and a closing line.
6. \`setCaptionSettings { enabled: true, style: "bold", maxWordsPerLine: 5, lane: "recording" }\` (or "voiceover" with a narration track + \`transcribe\` it).
7. Optional voiceover: import TTS WAV (\`importMedia\` kind audio) → \`addAudio\` kind voiceover 0.5 s → \`transcribe\` that asset → captions lane voiceover.
8. \`exportVideo\` MP4 (quality "good", fps 30) + \`exportVideo\` .gif (15 fps, small) + \`exportCaptions\` .srt. Verify with \`getContactSheet\`.`,
	},
	"talking-head-edit": {
		description:
			"Talking-head / vlog cleanup: pick the best take, cut dead air and retakes, punch-ins, hook first, pacing, captions and a clean export.",
		body: `# Talking-head edit (adapted from open video-edit skill workflows)

1. \`getCurrentDocument\` + \`getTranscriptWords\`: read the whole take as a word timeline before cutting.
2. **Best take per line**: when a line repeats (retake), keep the last clean delivery; trim the earlier ones with \`addTrim\` (source seconds inside the clip).
3. **Cut dead air**: remove silences > 0.6 s before the first word, between sentences and after the last word. Prefer \`removeWords\` on filler ("um", "uh", false starts); confirm the kept span stays continuous.
4. **Hook first**: if the best line for grabbing attention lands later, cut it to the front when the user asks; otherwise tighten the opening to the promise inside the first 3 s.
5. **Punch-ins**: \`addZoom\` depth 2–3 (1.5–1.8×) on emphasis moments and at sentence changes, 2–4 s long, centred on the face (cx 0.5, cy 0.4).
6. **Pacing**: target 140–170 words/min. Add 0.3–0.6 s cover despikes with trims rather than speed changes; keep speed edits to 1.2–1.5× only for filler runs.
7. **Captions**: \`setCaptionSettings { enabled: true, style: "bold", maxWordsPerLine: 5, lane: "recording" }\` then verify with \`getCaptions\`.
8. **End card**: \`addAnnotation\` text with animation "pop" for the CTA (last 2–3 s), then \`exportVideo\` quality "good" and \`getContactSheet\` to check.`,
	},
	"product-launch-video": {
		description:
			"15–30 s product launch / promo edit: beats, shot selection, kinetic titles, transitions, CTA end card and multi-format export.",
		body: `# Product launch video (15–30 s)

Structure (adapt to length):
1. **Hook (0–2 s)**: bold title via \`addAnnotation\` (fontSize 56–72, top or centre, animation "pop" or "typewriter").
2. **Problem / promise (2–7 s)**: screen demo clip. Cut to the single strongest 4–6 s moment with \`addTrim\`; \`addZoom\` depth 3–4 on the decisive UI area.
3. **Proof (7–14 s)**: 2–3 quick beats. Use \`addSpeed\` 1.5–2× to compress, layout changes (\`addLayoutChange\` or \`setLayoutPreset\`) or annotation "slide-left" callouts with 2–4 word labels.
4. **Feature montage (14–22 s)**: one label per beat, alternate title position (top/bottom) so it never collides with captions; transitions = short 0.25–0.4 s trims or zoom-in/out on cut points.
5. **End card (last 3–4 s)**: logo/name + one-line CTA, animation "pop"; background via \`setEditorSettings { wallpaper, padding, frame, borderRadius }\`.
6. Music bed: \`addAudio\` kind "music" at −18…−14 dB with 200–400 ms fade-in/out across the whole span.
7. Export: 16:9 MP4 quality "good" 30 fps, 9:16 variant via \`setEditorSettings { aspectRatio: "9:16" }\` for reels, plus a .gif (15 fps, small) for chat; verify each with \`getBeforeAfter\` / \`getContactSheet\`.`,
	},
	"reference-video-rip": {
		description:
			"Turn a reference video (URL or local file) into timestamped frames + transcript evidence, then imitate its structure in the current project.",
		body: `# Reference video study (video evidence → edit plan)

Use when the user says "make it like this video".
1. If the reference is a **URL**, it must be downloaded locally first (the desktop app has no downloader built in; ask the user to save the file, or use an external yt-dlp/ffmpeg tool outside WindowRec). Then \`importMedia { path, kind: "video" }\` into a scratch project or a new asset in the current one — remove it again with \`removeModifier\` when done.
2. \`transcribe\` the reference asset, then \`getTranscript\` + \`getTranscriptWords\` for the spoken structure and timings.
3. \`getContactSheet\` (every ~5 s) + \`getFrames\` at key moments: note title styles, zoom cadence, cut rhythm, colour/look.
4. Write the plan in **virtual timeline seconds**: e.g. "0–2 hook title → 2–7 demo zoom → cut at 7 → caption style bold".
5. Apply the plan to the user's own project with the editing tools (trims, zooms, annotations with animation, captions, layout, effects).
6. Never reuse the reference's footage/audio in the user's export unless the user owns it.`,
	},
	"motion-graphics-craft": {
		description:
			"Kinetic motion-graphics recipes with WindowRec's native tools: animated titles, callout choreography, shader effects, film-look style presets (99-style picker).",
		body: `# Motion graphics inside WindowRec

## Animation vocabulary (native text animations)
none · fade · rise · pop · slide-left · typewriter · pulse — set on \`addAnnotation\` (a replacement title = add a new one after the old span ends).

## Recipes
- **Kinetic title stack**: 3 lines, each 0.5–1.2 s apart, anim "rise" then "pop" for the key word; y 14–22, fontSize 44–64; exit by cut, not fade.
- **Feature callout**: small label (16–20 px, anim "slide-left") + arrow (annotations type arrow) pointing at the target; 2–3 per beat max.
- **Beat-synced captions**: derive word spans from \`getTranscriptWords\`; add 2–3 word emoji/label annotations on downbeats with anim "pop".
- **Looping intro**: zoom depth 1–2 on the clip + title "pulse"; 1.5–3 s total.
- **Film look** (99-style picker): map vibes to settings — *clean tech*: Inter bold, plate dark 0.65, padding 24, radius 14, wallpaper #0b1220; *warm editorial*: Lora, plate light, radius 4, padding 12; *brutalist*: IBM Plex Mono, plate none, padding 0, frame none; *cyber*: Oswald uppercase-ish text, plate dark 0.8, effect glow/shimmer if the editor's Effects list offers one.
- **Transitions**: cross-cut with a 0.25–0.35 s trim; match-cut by repeating the same zoom depth on both sides; slide animation on the annotation that carries the cut.
- Keep effects subtle (\`addEffect\`/\`setEffect\`); re-check with \`getFrames\` at the exact effect window.`,
	},
	"narration-and-scoring": {
		description:
			"Narrate → score → b-roll → render workflow: script from transcript, voiceover track, music bed, sound balance and loudness checks (agent-video-toolkit style).",
		body: `# Narrate · score · compose · render

1. **Script**: if there is speech, \`getTranscript\`; otherwise ask for / draft a 25–80 word script (about 7–22 s at natural pace). Keep one idea per sentence.
2. **Voiceover**: generate narration with a connector — \`edgeTtsVoiceover { text }\` for free neural Edge-TTS when installed, \`elevenlabsVoiceover { text }\` for ElevenLabs, or \`localVoiceover { text }\` for free offline Windows TTS — and use the returned path. (Or reuse a recorded/imported audio asset already in the project.) Then \`importMedia { path, kind: "audio" }\` → \`addAudio { assetId, startSec: 0.5, kind: "voiceover", gainDb: 0, fadeInMs: 150, fadeOutMs: 300 }\`.
3. **Voiceover captions**: \`transcribe\` that audio asset, then \`setCaptionSettings { enabled: true, lane: "voiceover", style: "bold" }\`.
4. **Score**: \`addAudio { kind: "music", startSec: 0, endSec: <project end>, gainDb: -18, fadeOutMs: 800 }\`; keep music ≥ 14 dB under voice.
5. **Cover visuals**: trim to the script beats — picture changes on sentence boundaries; add b-roll assets with \`importMedia\` then place via timeline edits or split clips.
6. **Check the mix**: \`getAudioReport\`; aim integratedLufs ≈ −14 LUFS (web) and truePeakDbtp below −1. Export \`exportAudio\` WAV to verify, then \`exportVideo\` MP4.`,
	},
	"timecode-and-session-log": {
		description:
			"Record with timestamps and edit by timecode: keep a session log (notes with clock times), map notes to source/virtual time, apply cuts and chapters reliably.",
		body: `# Recording + editing time (timecode workflow)

## While recording
- Start from the bar or tools: \`listSources\` → \`startRecording\` → \`stopRecording\`. The take's file start is t=0 **source time**; \`getCurrentDocument\` reports clip spans in virtual (edited) time.
- Keep a plain notes list with wall-clock times: "14:02:11 bug appears", "14:02:40 fix shown". Repeat the list in your final reply so the timing mapping stays with the session.

## After the take
1. \`transcribe\` the take; \`getTranscriptWords\` gives speech timestamps; notes give clock times. Estimate take start = wall clock of first recorded frame (the file's createdAt / session start) and convert: sourceSec = noteClock − takeStartClock.
2. Convert source → virtual time when speed/trim regions exist (trims remove spans; \`addSpeed\` scales: virtual = source ÷ speed). \`getCurrentDocument\` lists both; zoom/annotation/speed regions are always virtual.
3. Apply: cuts at note spans (\`addTrim\` source seconds or \`removeWords\`), zooms on "here" moments, \`addAnnotation\` chapter titles with animation "rise"/"pop".
4. **Chapters**: title at each section boundary, 2–3 s, top-left (x 14, y 12), same style for every chapter.
5. Log what you changed: ids, spans and why, in the final reply; state the mapping you used when a note fell inside a cut.`,
	},
	"pro-editing-craft": {
		description:
			"Professional editing craft with WindowRec's tools: rhythm and pacing, continuity, look and colour (wallpaper/frame/shadow), polish checklist, and how to report an edit like an editor.",
		body: `# Professional editing craft (WindowRec)

## Rhythm
- Cut on action, not mid-gesture; keep 12–18 frames of handle before a cut.
- Alternating shot lengths (e.g. 2.5 s → 1.2 s → 3 s) keeps energy; long static spans need a zoom, layout change or trim.
- Leave 0.2–0.4 s of air after a punchline; trim the dead air that follows it.
- Match cuts: same zoom depth on both sides of a cut; same title position/font for repeated cards.

## Continuity & look
- One title font + one caption style per video. Pick from \`TEXT_FONT_FAMILIES\`: Inter, Lora, Oswald, Caveat, IBM Plex Mono, Vazirmatn.
- Frame/background via \`setEditorSettings\`: wallpaper, padding (24–48 for demos, 0 for full-bleed), frame (none/light/dark), borderRadius (10–18), shadow, aspectRatio.
- Keep at most 4–6 zooms/minute and 2–3 effects total; re-check each effect window with \`getFrames\`.
- Audio: voice −14…−12 dB, music ≥ 14 dB under it, 150–400 ms fades; check \`getAudioReport\` (≈ −14 LUFS, peak < −1 dBTP).

## Polish checklist before export
1. First 2 s: a clear promise (title/caption/voice).
2. No dead frames: every span has movement, speech or a visual change.
3. Captions on: verify wrap (2–5 words/line), no overlap with titles, safe margins.
4. Audio: no clipping, no abrupt start/stop, voiceover lane captions if narration exists.
5. Last 2–3 s: CTA/end card with animation "pop".
6. Export MP4 quality "good" 30 fps; preview one frame per beat with \`getContactSheet\`.

## Reporting
- In the reply: what changed (tool + id + span), anything you deliberately skipped, and the expected duration/format of the export.`,
	},
	"short-form-social": {
		description:
			"Short-form (TikTok / Reels / Shorts): 9:16 reframe, first-3-second hook, momentum cuts, bold animated captions, safe zones, loop ending and export presets.",
		body: `# Short-form social edit (9:16)

1. \`setEditorSettings { aspectRatio: "9:16" }\` first — positions you set afterwards are already in the final frame.
2. **Hook (0–1.5 s)**: 3–5 word title (fontSize 44–56, y 14, animation "pop" or "typewriter") + start on the strongest sentence/frame (trim the lead-in).
3. **Cut rhythm**: every 2–4 s either cut, zoom (depth 2–3) or caption change. Use \`addSpeed\` 1.3–2× to compress setup, 1× on the payoff.
4. **Captions**: \`setCaptionSettings { enabled: true, style: "bold", fontSize: 40–48, maxWordsPerLine: 4, anchorV: "bottom", insetY: 18, animation: "pop" }\` — keep text out of the top 12 % and bottom 18 % (platform UI safe zones).
5. **Punch-ins**: \`addZoom\` depth 2–3 at sentence starts, then \`restore\` by ending the zoom (span 2–3 s) — never leave the camera in zoom across a cut to another clip.
6. **Loop ending**: make the last line echo the first (or end with a CTA title, anim "pop", last 2 s) so replays feel seamless.
7. **Budget**: 20–60 s total. Export \`exportVideo\` MP4 quality "good" fps 30, then the 16:9 version after switching \`aspectRatio\` back for the long-form cut.`,
	},
	"screen-tutorial-edit": {
		description:
			"Edit screen recordings into tutorials: click zooms, callout arrows, chapter cards, privacy blur, speed-ups, captions and a clear structure.",
		body: `# Screen-recording tutorial edit

1. \`getCurrentDocument\` + \`getTranscript\` → outline the tutorial into 4–7 steps; each step gets a chapter title (annotation, top-left x 12 y 10, fontSize 34–40, animation "rise", 2–3 s).
2. **Click zooms**: \`addZoom\` depth 2–4 on the area being clicked; 1.5–3 s at 1×, plus optional cursor tracking if click telemetry exists (\`getCurrentDocument\` reports zooms' focus mode).
3. **Callouts**: \`addAnnotation\` type arrow or label pointing at the target on the first mention of a control (2–4 words, animation "slide-left"); never more than 2 on screen at once.
4. **Speed**: \`addSpeed\` 2–4× over typing/waiting runs; back to 1× at every click or spoken step. Always put a caption or zoom on what changed so 1× → 4× doesn't confuse.
5. **Privacy**: annotation type \`blur\` over emails/keys/faces for the whole time they appear (or trim the span).
6. **Tighten**: trim loading screens and "umm" via \`removeWords\` / \`addTrim\`; start at the real content (cut the welcome).
7. **Captions**: bold style, 4–5 words/line, anchor bottom; if narration is a voiceover track, set \`lane: "voiceover"\` and \`transcribe\` that asset instead.
8. Export MP4 quality "good" 30 fps; \`getContactSheet\` to verify each step reads at a glance.`,
	},
	"recording-checklist": {
		description:
			"Pre-flight and in-flight checklist for cleaner recording with the WindowRec bar: sources, audio, mic/camera, cursor, desktop icons, folder, markers and retakes.",
		body: `# Recording checklist (WindowRec)

## Before the take
- \`listSources\`: pick a **window** source for single-app demos (clean, no desktop), a **display** for full-screen tutorials. Prefer recording a single window when clips will be blurred/framed.
- Audio: system audio on for app demos; microphone on when narrating (use \`audio\`/\`mic\` flags on \`startRecording\`). Check \`getAudioReport\` after a 5 s test take if silence is critical.
- Camera: enable only when a face inset adds value; \`camera\` source flag. Cursor capture: on for tutorials showing clicks, off for launch videos.
- Desktop: hide desktop icons for screen captures (setting in the Rec panel); close notifications; pick the recordings folder once.
- Open the bar deliberately: Ctrl+Shift+R (or editor → Rec → Show), check source/settings, then record. The desktop app opens the editor first; the bar is not shown by default.

## While recording
- Pause (bar Pause) instead of stopping when you need to think; Stop saves and opens the take.
- Cancel discards the take (bar ✕) when a mistake ruins it — better one clean retake than editing a broken run.
- Mark moments with wall-clock notes ("14:02:11 bug appears") and repeat them in the reply for timecode mapping (see \`timecode-and-session-log\`).
- Prefers a countdown take: leave 1 s of silence before speaking; it makes trimming automatic.

## After the take
- First pass: \`transcribe\` (opt-in), trim dead air, then follow \`screen-tutorial-edit\` or \`talking-head-edit\` (or \`ai-demo-recipe\` for a full demo).`,
	},
	"skill-authoring": {
		description:
			"How to write or improve a WindowRec AI skill so the model learns it fast: frontmatter rules, tool-accurate steps, defaults, examples, and where skills live / how they are managed.",
		body: `# Authoring WindowRec AI skills

A skill is a markdown file <name>.md in the user's skills folder (\`%APPDATA%/windowrec/skills\`), read by the AI through \`listSkills\` / \`readSkill\` and edited with \`saveSkill\` / \`deleteSkill\` or Settings → AI → AI Skills.

## Format
\`\`\`md
---
name: my-skill
description: One sentence: what task this handles and when to use it.
---

# My skill
1. Step using a tool that EXISTS (getCurrentDocument, addTrim, addZoom, addSpeed, addAnnotation, setCaptionSettings, transcribe, getTranscriptWords, addAudio, setEditorSettings, exportVideo, exportCaptions, getAudioReport, listSources, startRecording, stopRecording, ...).
2. Concrete timing/defaults (spans in virtual seconds unless the tool says source seconds — addTrim is source time inside a clip).
3. Verify step: getCurrentDocument / getFrames / getContactSheet and what to report.
\`\`\`

## Rules that make a skill work well
- **Name**: 2–49 chars, lowercase letters/digits/-/_ (no spaces).
- **Description**: starts with the trigger ("Use when the user asks for ...") — the AI selects skills from it.
- **One workflow per skill**; 15–35 lines is the sweet spot. If longer, split it.
- **Only name real tools.** When unsure, say "use the editor's panel" instead of inventing a tool.
- **Give defaults**: px sizes, seconds, dB, animation names (none/fade/rise/pop/slide-left/typewriter/pulse), caption styles (classic/bold/minimal/light).
- **State time semantics**: \`addTrim\` = source seconds in the clip; zooms/annotations/speed = virtual timeline seconds.
- **Safety**: never instruct shell/network commands; never ask the user to install anything to complete an edit.
- To teach a new workflow: call \`saveSkill { name, description, content }\`; to revise, \`readSkill\` → edit → \`saveSkill\` again; delete with confirmation via \`deleteSkill\`.
- Importing community skills: paste the SKILL.md content into the AI Skills editor, or save it as <name>.md in the skills folder; reload the list (Settings → AI → AI Skills).`,
	},
	"add-plugin-on-demand": {
		description:
			"When the user asks to 'add a plugin' or a task needs a workflow no bundled skill covers: use the connector plugins (yt-dlp, hyperframes, whisper, elevenlabs) or create a new AI skill with listSkills → saveSkill, and name the one external helper needed.",
		body: `# Add a plugin or skill on demand

WindowRec has two extension points:
- **AI Skills** (markdown playbooks): <name>.md in the user's skills folder, read with \`listSkills\` / \`readSkill\` and managed with \`saveSkill\` / \`deleteSkill\` (Settings → AI → AI Skills). Use skills for new editing workflows.
- **Plugins** (connector integrations): \`yt-dlp\`, \`hyperframes\`, \`whisper\`, \`local-tts\`, \`edge-tts\` and \`elevenlabs\`, configured by the user in Settings → AI → Plugins (executable path, CLI command, Python/voice/rate, API key, voice id), each with an enable switch and a connection test. Read them with \`listPlugins\` / \`readPlugin\`; the AI cannot create, edit or delete connectors.

## When the user says "add a plugin for X" or a task has no matching skill
1. \`listSkills\` — check whether an existing skill already covers it; if yes, \`readSkill\` and follow it.
2. \`listPlugins\` → \`readPlugin\` — check the connector plugins (yt-dlp for URL downloads, hyperframes for HTML → MP4 motion graphics, whisper for local transcription/captions, local-tts for offline Windows TTS, edge-tts for free neural voiceover, elevenlabs for AI voiceover). If the matching connector is disabled or not configured, tell the user exactly which field to set in Settings → AI → Plugins (e.g. yt-dlp path, Python + \`pip install edge-tts\`, ElevenLabs API key) — never ask for an API key in chat.
3. If no skill covers the workflow, write a new AI skill and install it with \`saveSkill { name, description, content }\`:
   - name: lowercase, 2–49 chars, a-z 0-9 - _ (e.g. \`podcast-clip\`, \`saas-demo-edit\`).
   - description: starts with the trigger — "Use when the user asks for ...".
   - content: markdown, 15–35 lines: numbered steps naming **only real WindowRec tools** (getCurrentDocument, transcribe, getTranscriptWords, addTrim, removeWords, addZoom, addSpeed, addAnnotation, setCaptionSettings, addAudio, setAudio, addLayoutChange, setEditorSettings, addEffect, exportVideo, exportCaptions, exportAudio, getAudioReport, listSources, startRecording, stopRecording, getFrames, getContactSheet, getBeforeAfter), real defaults (seconds, px, dB, animation names none/fade/rise/pop/slide-left/typewriter/pulse, caption styles classic/bold/minimal/light), time semantics (addTrim = source seconds; other regions = virtual seconds), and a verify step.
   - Attribution: original wording only — never paste third-party skill text.
4. Tell the user the skill is installed (name + one-line what it does) and offer to run it now. Re-run it later with \`readSkill { name }\`.

## If a task needs something the app cannot do locally
Say so plainly and name the **single optional helper** needed (e.g. ffmpeg for WebM→MP4 batch, yt-dlp for a reference URL, HyperFrames for code-rendered motion graphics, ElevenLabs for voiceover). Never invent a tool; never instruct shell commands as if they were available in the in-app chat. Offer the manual step (user saves the file, then \`importMedia { path }\`).

## Updating / removing skills
- Improve: \`readSkill\` → rewrite → \`saveSkill\` with the same name (overwrites).
- Remove: \`deleteSkill\` — ask for confirmation first; bundled defaults can be re-seeded on restart if needed.`,
	},
	"capcut-style-edit": {
		description:
			"CapCut-style modern edit: animated hook titles, karaoke/bold subtitles, tight cut rhythm, click zooms, speed ramps, text presets, b-roll placeholders, colour look and 9:16 / 1:1 / 16:9 export presets.",
		body: `# CapCut-style edit (modern short-form / promo)

Use when the user asks for a CapCut-like look, a trendy Reel/TikTok/Shorts or a polished
product promo. Workflow ideas adapted from TechWithEmmaYT/AI-Video-Editor-App (workflow
only, no code copied).

## Steps
1. Read \`ai-edit-flow\`, \`short-form-social\` and \`motion-graphics-craft\` first. Inspect the actual footage: \`getCurrentDocument\`, \`getContactSheet\`/\`getFrames\`, and \`transcribe\` → \`getTranscriptWords\` when there is speech.
2. **Shape**: \`setEditorSettings { aspectRatio }\` (9:16 Reel, 1:1 feed, 16:9 YouTube). Set a bright modern look: \`applyStylePreset\` from \`listStylePresets\` or \`setEditorSettings { wallpaper, padding: 6, borderRadius: 20, shadowIntensity: 0.5 }\`.
3. **Cut rhythm**: remove dead air with \`addTrims\` / \`removeWords\`; hard-cut every 2–4 s. Use \`addSpeed\` 1.5–3× on typing/waiting; back to 1× on the payoff. Split clips with \`setClipRange\`/\`duplicateClip\`/\`moveClip\` when reordering beats.
4. **Hook (first 1.5–2 s)**: 3–5 word bold title, \`addAnnotation\` fontSize 56–72, y 14, animation "pop" or "typewriter", dark or accent plate; zoom depth 2 for the opening beat.
5. **Karaoke / bold subtitles**: \`setCaptionSettings { enabled: true, style: "bold", fontSize: 42–50, maxWordsPerLine: 3–5, anchorV: "bottom", insetY: 14, plate: "dark" }\` (captions come from the transcript — transcribe first). Emphasise keywords with 2–3 word pop annotations timed from \`getTranscriptWords\`.
6. **Motion & callouts**: \`addZoom\` depth 2–4 on clicks/emphasis (2–3 s), \`addAutoZooms\` for click-driven zooms; arrows/labels with \`addAnnotation { type: "figure" }\` and "slide-left" text labels. Keep ≤ 2 elements on screen.
7. **B-roll and elements**: use \`importMedia\` + \`insertClip\` for b-roll/stickers/images, \`addAudio\` for a music bed (−18…−14 dB, 200–400 ms fades) and voiceover lane captions if narrated. For code-rendered motion graphics use the \`hyperframes\` connector.
8. **Colour/effects**: one \`addEffect\` accent (glow, ripple on clicks, subtle grain) or \`setEditorSettings\` look — not both. Privacy: \`addAnnotation { type: "blur" }\` over keys/faces.
9. **Verify & export**: \`getContactSheet\` / \`getFrames\` on each beat, \`getAudioReport\` (≈ −14 LUFS), then \`exportVideo\` MP4 quality "good" 30 fps; switch \`aspectRatio\` for the alternate format and export again. Report every change by id/span.`,
	},
	"elite-edit-blueprint": {
		description:
			"The master Claude-grade edit workflow every AI tool follows for a polished result: inspect the real footage, plan the story, cut like a document, direct one continuous camera, layer captions/sound/look, verify and export.",
		body: `# Elite edit blueprint (Claude-grade result, any model)

Use for any "make this look professional / like CapCut / like Claude edited it" request.
Follow every phase in order — this is the checklist that makes different AI tools land
on the same high-grade result.

## 1. Inspect before you touch
- \`listSkills\` / \`readSkill\` (this + matching skill), \`listPlugins\` / \`readPlugin\`.
- \`getCurrentDocument\`, \`getContactSheet { count: 12 }\`, \`getFrames\` on the key beats.
- Speech: \`transcribe\` → \`getTranscript\` + \`getTranscriptWords\`. Sound: \`getAudioReport\`.
- Write the target in one sentence: format (16:9 / 9:16 / 1:1), length, audience, hook, style, captions, audio. Compare with what the footage actually contains; if something the user asked for is impossible, say what you will do instead.

## 2. Cut like a document (structure first)
- Transcript-first: \`removeWords\` for fillers, retakes and false starts; \`addTrims\` for dead air/loading screens (source seconds); keep the speech flowing.
- Tighten pacing with \`addSpeed\` 1.25–2× on setup/waiting, 1× on the payoff. Cut on action; keep 0.2–0.4 s of air after a punchline.
- Hook in the first 1–2 s: strongest sentence/frame first (trim the lead-in). End on a clear payoff or CTA.

## 3. Direct one camera (motion doctrine)
- Velocity-matched seams: a zoom animates in before its span and out after; chain nearby zooms, never leave a zoom parked across a cut. No idle wobble — every motion must PERFORM (reveal, point, punctuate).
- \`addZoom\` depth 2–4 on clicks/emphasis for 2–4 s; \`addAutoZooms\` for click-driven takes; \`addZoom\` around a punchline as the climax after a still beat.
- Typography: one font family + one caption style per film. Stagger stacked titles by 0.5–1.2 s (block title, then subline); animations: pop for short labels, rise for stacks, slide-left for callouts, typewriter for quotes/specs, pulse for alerts. Never fade everything.
- Big readable cursor: \`setEditorSettings { cursor: { size: 4–5, clickBounce: 1.2–1.6, clickImpact: true, clickSound: true } }\` on pointer-led UI demos.

## 4. Captions as an overlay
- Captions are an overlay on the picture, not a reserved band: keep the composition centred and let the plate sit over it (\`setCaptionSettings\`).
- Word model: drop filler phrases, rail the verbatim speech, embed only the 2–3 hero phrases as pop annotations (\`addAnnotation\` from \`getTranscriptWords\` times).
- Styles: \`style\` bold / karaoke / highlight for short-form, classic / minimal for tutorials; 3–5 words per line, bottom anchor, readable plate. Fix misheard words with \`setWordText\`.

## 5. Sound
- Voiceover: \`edgeTtsVoiceover\` when edge-tts is installed (free neural), \`elevenlabsVoiceover\` connector when a key is configured, or \`localVoiceover\` for free offline Windows TTS (all return a saved path) → \`importMedia\` kind audio → \`addAudio\` kind voiceover; captions \`lane: "voiceover"\` + \`transcribe\` the audio.
- Music bed −18…−14 dB, 150–400 ms fades; duck under narration (\`setAudio { gainDb }\`). \`getAudioReport\`: integrated ≈ −14 LUFS, true peak < −1 dBTP, no clipping.

## 6. Look (restraint)
- \`applyStylePreset\` or \`setEditorSettings\`: padding 4–8 %, radius 12–24, subtle shadow, one background language. One accent \`addEffect\` max; keep effects to the beat they support.
- Privacy: \`addAnnotation { type: "blur" }\` over keys/faces for the whole span they appear.
- Prefer existing style presets and the Compose panel's Edit styles; do not stack conflicting looks.

## 7. Verify and deliver
- Proof every beat: \`getContactSheet\` + \`getFrames\` on title/zoom/caption moments, \`getBeforeAfter\` vs the raw take, \`getCaptions\` and \`getAudioReport\` again.
- Reconcile with the target; fix gaps before reporting.
- Export: \`exportVideo\` MP4 quality "good" fps 30 (or 60 for crisp UI), plus \`.gif\` 15 fps small for chat, 9:16 variant when asked; \`exportCaptions\` .srt/.vtt. Report every change by tool + id + span and anything skipped. Never claim an edit you did not verify.`,
	},
	"hyperframes-motion-direction": {
		description:
			"HyperFrames-inspired motion direction for WindowRec: velocity-matched zoom seams, no idle wobble, stillness-before-climax, staggered waterfall text entries, oversized cursor and caption overlay.",
		body: `# HyperFrames-style motion direction (WindowRec tools)

Use when the user wants a launch-video / motion-graphics feel: kinetic titles, seamless
transitions, big cursor energy, or "make the motion feel designed".

Workflow ideas adapted from heygen-com/hyperframes (motion-doctrine, cut-the-curve,
seam-craft, oversized-cursor, captions-overlay) — original wording, no code copied.

## 1. One continuous camera (not independent slides)
- Vector law: how an element exits decides how it enters. Mirror the motion across a cut/beat: a zoom that exits right, next emphasis enters from the right; a rise title is followed by a slide from below.
- No idle wobble: every motion must PERFORM — reveal a feature, point at the target, or punctuate a beat. Never animate just to fill time.
- Stillness before climax: hold the frame still 0.5–1 s before the big zoom/effect, then hit it.
- Keep 1–2 moving elements on screen at once; stagger stacked lines by 0.5–1.2 s (block title → subline → detail).

## 2. Seams with WindowRec
- Zooms hold then animate in/out (\`addZoom\` 2–4 s; \`zoomInFromSec\`/\`zoomOutUntilSec\` from \`getCurrentDocument\`). Leave those windows untrimmed or the export jumps at the cut.
- Velocity-matched zoom pair: two zooms ≤ 1.5 s apart on the same clip chain into a pan automatically — use that for a push-through across a cut.
- Cut-the-curve feel: put a 0.25–0.35 s trim and a zoom pair across the cut so speed carries through. Avoid paused zooms over a junction.
- Kinetic title: 3-line stack, animation "rise" then "pop" on the key word, exit by cut not fade; one motion per element.

## 3. Oversized cursor (pointer-led scenes)
- \`setEditorSettings { cursor: { size: 4.5, smoothing: 0.3, clickBounce: 1.5, clickImpact: true, clickSound: true } }\` — big cursor carries the eye; click is the cause of the next beat.
- Use \`getCursorTrack\` for real pointer positions and \`addAutoZooms\` on recorded clicks; on scripted takes \`setPointerTrack\` then \`addAutoZooms\`.

## 4. Captions as overlay
- Never leave a dead band for captions; keep the composition centred and let the plate overlay it (\`setCaptionSettings\`).
- Drop filler, rail the real speech, embed only the 2–3 hero phrases as pop annotations timed from \`getTranscriptWords\` (style bold, 3–5 words/line).
- For code-rendered motion graphics, use the \`hyperframes\` connector: render HTML/CSS/JS to MP4 then \`importMedia\` + \`insertClip\`.

## 5. Verify
\`getContactSheet\` across the film, \`getFrames\` on each seam (just before, at, after the cut), \`getBeforeAfter\` vs the raw take, then \`exportVideo\` quality "good" 30 fps.`,
	},
	"transcript-first-edit": {
		description:
			"Concat-style transcript-first editing: transcribe the take, cut words/pauses from the transcript safely, fix names, split into chapters and export captions.",
		body: `# Transcript-first edit (edit the video like a document)

Use for talking-head, interview, tutorial and podcast footage. Workflow ideas adapted
from jub0t/Concat.

## Steps
1. \`getCurrentDocument\` → \`transcribe { assetId }\` (local Whisper, no upload) → \`getTranscript\` and \`getTranscriptWords\` (word ids and timings).
2. Read the words in context before cutting. Set subject terms first with \`setVocabulary\` and re-transcribe when names are wrong; fix individual words with \`setWordText\`.
3. **Remove filler and retakes** with \`removeWords { wordIds, assetId }\`: "um", "uh", repeated words, false starts, duplicate takes. Consecutive words become one cut; the transcript keeps them as red strikethrough (restorable).
4. **Remove pauses** with \`addTrims\` over source-time silence gaps > 0.6 s (not \`replaceTimeline\`). Leave 0.2–0.3 s of breath around sentences. NEVER blank a word when the audio should go — use \`removeWords\`; blanking only hides the caption label.
5. **Chapters / beats**: split the transcript into 4–7 logical sections; add chapter titles with \`addAnnotation\` (top-left, 34–40 px, animation "rise", 2–3 s).
6. **Captions**: \`setCaptionSettings { enabled: true, style: "bold", maxWordsPerLine: 5, lane: "recording" }\`; for narration on a voiceover track set \`lane: "voiceover"\` and transcribe that asset. Verify with \`getCaptions\`.
7. **Subtitles out**: \`exportCaptions { path: "....srt" }\` or \`.vtt\`; translate with \`getCaptionTranslationUnits\` → \`putCaptionTranslation\` → \`setCaptionSettings { language }\`.
8. Verify with \`getCurrentDocument\` (trim/word changes) and \`getContactSheet\`; report every cut by word/span.`,
	},
	"long-to-shorts": {
		description:
			"Concat-style long-to-shorts: find the 2–4 strongest standalone 20–45 s moments in a long recording, reframe 9:16, add bold/karaoke captions, hook title, safe zones and export.",
		body: `# Long video → Shorts (9:16)

Use when the user has a long take and wants Reels / TikTok / Shorts clips from it.
Workflow ideas adapted from jub0t/Concat.

## Steps
1. Inspect: \`getCurrentDocument\`, \`transcribe\`, \`getTranscript\` + \`getTranscriptWords\`, \`getContactSheet { count: 18 }\`; note the full duration and speakers.
2. Pick moments: 2–4 self-contained 20–45 s spans with a hook, a useful point and a payoff. Prefer moments that make sense without the rest of the video; list their source-time spans before editing.
3. For each clip (work one at a time or checkpoint first):
   - \`setEditorSettings { aspectRatio: "9:16" }\`.
   - Keep only the chosen span: trim the head/tail with \`setClipRange\` (source seconds) or \`removeTrim\` any earlier cuts, and remove filler words inside with \`removeWords\`.
   - Hook 0–1.5 s: 3–5 word \`addAnnotation\` title, font 48–56, y 14, animation "pop" or "typewriter"; start on the strongest line/frame.
   - Captions: \`setCaptionSettings { enabled: true, style: "karaoke" or "bold", fontSize: 42–50, maxWordsPerLine: 3–4, anchorV: "bottom", insetY: 16 }\`; keep text clear of top 12 % / bottom 18 % platform UI.
   - Punch-ins: \`addZoom\` depth 2–3 at sentence starts/emphasis, 2–3 s; \`addAutoZooms\` on recorded clicks; do not leave a zoom across a clip cut.
   - Emphasise 2–4 key words as \`addAnnotation\` pop/pulse from \`getTranscriptWords\`; one accent colour/plate.
   - Music bed \`addAudio\` at −18…−14 dB with 200–400 ms fades if an audio asset exists; check \`getAudioReport\` (≈ −14 LUFS, peak < −1 dBTP).
   - Loop/CTA ending: last 2–3 s echo the hook or a CTA title (animation "pop").
4. Verify with \`getContactSheet\` on the short span and \`getFrames\` on the hook/caption; \`exportVideo { path: "short-1.mp4", quality: "good", fps: 30 }\` for each clip (and a 16:9 version if asked). \`createCheckpoint\` before each clip so the next one starts from a clean state.`,
	},
	"editorial-reels-director": {
		description:
			"Editorial Reels & long-form director — 4-step AI video workflow (setup → FFmpeg/HyperFrames/Whisper/Edge-TTS → analyze references + 5-System Master Prompt → verify & export) for 9:16 Reels/Shorts and 16:9 YouTube/tutorial long-form: Cream/Orange/Dark editorial surfaces, Inter + italic serif + mono, pill captions, -15 LUFS, SFX.",
		body: `# Editorial Reels director — 4-step AI video workflow

Use when the user wants agency-grade editorial motion-graphics Reels/Shorts from a
talking-head video + screen recordings/B-roll, matching 2–3 reference Reels (the
"Free AI Video Editing Workflow Guide" pipeline: Antigravity / HyperFrames + FFmpeg +
Whisper + Edge-TTS). Works the same from any AI tool connected to WindowRec.

## 0. Required order
Read \`ai-edit-flow\` first. Then \`listPlugins\` → \`readPlugin\` for \`hyperframes\`, \`whisper\`,
\`edge-tts\` / \`local-tts\` / \`elevenlabs\`, \`yt-dlp\`. Then inspect the actual project:
\`getCurrentDocument\`, \`transcribe\`, \`getTranscript\` / \`getTranscriptWords\`,
\`getContactSheet\`, \`getFrames\`, \`getAudioReport\`. Never edit before this.

## 1. Folder setup (project organization)
WindowRec creates a default master folder on startup. Call \`getEditorialWorkspace\` first: it
returns the absolute paths and lists every media file already placed in them.
- \`Raw Footage/\` — talking-head clip (9:16 vertical for Reels).
- \`Raw Footage/assets/\` — screen recordings, website demos, screenshots (B-roll).
- \`style references/\` — 2–3 cohesive reference Reels (one for split-screen pacing, one for
  UI motion cards, one for caption styling). Do not mix conflicting aesthetics.
- \`export/\` — final rendered MP4.
- \`MASTER-PROMPT.md\` — the full 4-step prompt + 5-System sheet for any AI tool reading the folder.
In WindowRec, import files from the returned paths with \`importMedia\`; read existing assets
from \`getCurrentDocument\`. For online references the user has rights to, \`ytDlpDownload\` first.
If the workspace is empty, tell the user which folder to drop the clip/references into.

## 2. Tool stack (free, open-source)
- **HyperFrames** (\`hyperframes\` connector, https://github.com/heygen-com/hyperframes) — HTML/CSS/GSAP
  → deterministic 30 fps MP4 (motion graphics, macOS UI cards, checklists, crisp typography).
- **FFmpeg / FFprobe** (bundled) — probe, crops, audio mastering (-15 LUFS), H.264 encode.
- **Whisper** (built-in connector) — local word-level timestamps; \`transcribe\`,
  \`getTranscriptWords\`, \`setWordText\` (fix Hinglish/misheard words), \`removeWords\`.
- **Edge-TTS** (\`edge-tts\` connector, https://github.com/rany2/edge-tts) — free neural voiceover
  via \`edgeTtsVoiceover\` (needs \`pip install edge-tts\`); fall back to \`localVoiceover\`
  (offline Windows TTS) or \`elevenlabsVoiceover\`.

## 3. Pipeline (Master Editing Prompt phases)
**Phase A — Audio & script**
- Probe specs with \`getCurrentDocument\`; \`transcribe { assetId }\` runs local Whisper word-level
  timestamps. Read \`getTranscriptWords\`, verify English / Hinglish phrasing and fix names with
  \`setVocabulary\` + re-transcribe or \`setWordText\` (zero garbled captions). If there is no
  speech and the user wants narration, write the script and generate it with
  \`edgeTtsVoiceover\` → \`importMedia { kind: "audio" }\` → \`addAudio { kind: "voiceover" }\`.

**Phase B — Visual reverse-engineering (reference study)**
- Import each reference clip as a video asset (or a scratch project) and call
  \`getContactSheet { count: 12–18 }\` + \`getFrames\` at hook/body/CTA moments.
- Decode the visual system: canvas colors, typography pairing, split-screen ratios, UI frames,
  cursor moves, hook/CTA pacing, caption pill style, motion cadence. Write the token list
  before editing. Never reuse the reference's footage/audio in the user's export.

**Phase C — Media & sound design**
- **Clean crops**: raw 16:9 captures show browser tabs / docks / menu bars. Use
  \`setClipRange { clipId, cropRegion: { x, y, width, height } }\` (0–1 fractions) to crop
  chrome off so embedded demos look native and razor-sharp.
- **Audio mix**: voice at \`gainDb\` 0 with \`getAudioReport\` targeting ≈ −15 LUFS (WindowRec
  target −15…−14 LUFS, true peak below −1 dBTP); ducked copyright-free music bed at −22 dB
  (\`addAudio { kind: "music", gainDb: -18…-22, fadeOutMs: 800 }\`), and short UI clicks /
  ticks / whooshes at scene beats (import SFX assets or use the click/bounce cursor sound).

**Phase D — Build the choreography**
- WindowRec native route: 9:16, editorial look + presets, annotations and captions below.
- HyperFrames route (external agent shell / MCP client): author one editable HTML/CSS/GSAP
  timeline, then \`npx hyperframes lint\`, \`npx hyperframes snapshot --at 1,8,15,22,32,39\`,
  \`npx hyperframes render -f 30 --gpu -q looks\`, then \`importMedia\` + \`insertClip\` the render
  into WindowRec. In-app chat has no shell: use the native tools.

## 4. Master Editing Prompt (same-to-same from the guide)

${EDITORIAL_MASTER_PROMPT}

## 5. The 5-System Master Prompt Sheet (same-to-same from the guide)

${EDITORIAL_5_SYSTEM_SHEET}

WindowRec native equivalents for the sheet: JetBrains Mono → \`IBM Plex Mono\`, EB Garamond /
Georgia Italic → \`Lora\` italic, GSAP curves → \`pop\` / \`rise\` / \`slide-left\` / \`typewriter\` /
\`pulse\` text animations, pill captions → \`setCaptionSettings { style: "editorial" }\`,
surfaces → look presets Warm Cream Grid / Burnt Orange Flutes / Dark Studio Slate, split-screen
→ \`addLayoutChange\` / \`setLayoutPreset\` (vertical-stack / dual-frame), and graphics → editorial
text presets, arrows, blur boxes and cursor style.

## 6. Apply in WindowRec (tool map)
1. \`setEditorSettings { aspectRatio: "9:16" }\`; apply the editorial look (Warm Cream Grid /
   Burnt Orange Flutes / Dark Studio Slate) with padding 6–8, borderRadius 14–18,
   shadowIntensity 0.3–0.5; or open Compose → Templates → **Editorial Reel**.
2. Cut and crop: \`addTrim\` / \`setClipRange\` (crop chrome via \`cropRegion\`), \`removeWords\`.
3. Annotations: \`addAnnotation\` with the editorial presets; one accent colour (orange/blue)
   per scene; sync starts to \`getTranscriptWords\`.
4. Captions: \`setCaptionSettings { enabled: true, style: "editorial", maxWordsPerLine: 4 }\`
   (use "bold"/"highlight" on orange/dark scenes; dark pill text stays readable).
5. Audio: \`addAudio\` bed at -18…-22 dB, \`setAudio\`, \`getAudioReport\` ≈ -15 LUFS / peak < -1 dBTP.
6. Verify & export: \`getContactSheet\`, \`getFrames\` on every act, \`getCaptions\`, \`getAudioReport\`,
   then \`exportVideo { path: "export/reel.mp4", quality: "good", fps: 30 }\`.

## 7. Verify loop & pro tips (never render blind)
1. Static contract check: \`npx hyperframes lint\` (unique video ids, no nested data-start
   conflicts, GPU-smooth tweens, 0 errors).
2. Visual snapshot QA: \`npx hyperframes snapshot --at 1,8,15,22,32,39\` → inspect the PNG
   contact sheet and fix framing/crops/spacing before encoding. In WindowRec use
   \`getContactSheet\` + \`getFrames\`.
3. Hardware MP4 export: \`npx hyperframes render -f 30 --gpu -q looks\` (1080×1920 CRF-16 with
   mastered audio), or WindowRec \`exportVideo\`.
4. Verify Hinglish & CTA captions manually — Whisper can mangle Hinglish keywords; fix with
   \`setWordText\` / clean Romanized pills and confirm the CTA keyword.
5. Crop screen recordings tight (remove menu bars, browser tabs, docks).
6. Master audio to -15 LUFS + light compression, subtle ducked groove, crisp UI clicks/ticks.
7. Revisions are one request: captions up 30 px, punchier hook, swap clip at 0:15; re-render.

## 8. Quick prompt wrapper (same-to-same from the guide)

${EDITORIAL_PROMPT_WRAPPER}

## 9. Long-form videos same editorial type (YouTube / tutorials / explainers — 16:9)

Use this same workflow, 5-System sheet, surfaces, typography, motion language, audio target
and verification for long-form videos — not only Reels. In WindowRec:
- \`setEditorSettings { aspectRatio: "16:9" }\`; Compose → Templates → **Editorial Long-form**
  (Warm Cream Grid + editorial captions) or **Dark Studio**; rotate Warm Cream Grid /
  Burnt Orange Flutes / Dark Studio Slate every chapter or 30–90 s.
- Structure: Hook 0–15 s (full-screen talking head + bold hook title + floating preview
  cards) → "01 // CHAPTER" mono eyebrow title cards every 60–180 s (3–7 chapters) →
  alternating full-screen talking head (slow 1.00 → 1.06 zoom), full-screen cropped screen
  recordings, and split-screen (talking head + editorial motion stage) → synced checklists,
  lower-thirds, step counters, Before→After comparisons → key-takeaways recap card → CTA end
  card clear of the YouTube end-screen safe zone.
- Keep a new visual state every 3–6 s (less frantic than Reels), callouts within ±50 ms of
  keywords (\`getTranscriptWords\`), subtle ducked music at −22 dB and light SFX under speech,
  voice at ≈ −15 LUFS via \`getAudioReport\`.
- Captions: \`setCaptionSettings { enabled: true, style: "editorial", maxWordsPerLine: 6 }\`
  for clean pill captions; also \`exportCaptions { path: "export/chapters.srt" }\`.
- Verify every chapter with \`getContactSheet\` / \`getFrames\` + \`getCaptions\` + \`getAudioReport\`;
  export \`exportVideo { path: "export/long-form.mp4", quality: "good", fps: 30 }\` (1920×1080)
  and optionally cut 1–3 vertical 9:16 Shorts from the strongest chapters.

### Long-form Master Editing Prompt (same editorial 5-System style)

${EDITORIAL_LONGFORM_PROMPT}`,
	},
	"trend-aware-edit": {
		description:
			"Apply current short-form/launch/edit trends (hook styles, caption animation, pacing, title motion) to a project — what to look for and how to translate trend taste into WindowRec edits.",
		body: `# Trend-aware editing (what performs now)

Use when the user wants a video that "looks like what's trending" or asks you to make edits feel current. You cannot browse the web, so work from these patterns and say they are the current style baseline.

## Hooks (first 1–2 s decides)
1. **Visual surprise**: start mid-action (cut the lead-in), zoom depth 2–3 for the first 1.5 s, then ease back.
2. **Text hook**: 3–5 words, 52–72 px, top or centre, animation "pop" (punchy) or "typewriter" (reveal); contrasting word in a second line, anim "rise".
3. **Question / bold claim**: leave it on screen 1.2–2 s, no longer.
4. **Pattern interrupt**: 0.15–0.3 s speed bump (addSpeed 0.6–0.8× on one beat) or a hard cut with layout change.
5. Never open with a logo, slow fade or "hey guys".

## Animation taste
- Text: pop for short labels, rise for stacked titles, slide-left for callouts, typewriter for quotes/specs, pulse for alerts/loops. Fade is now the "flat" option — use it only for end cards.
- Keep animation in 0.2–0.5 s bursts; one motion per element; stagger stacked lines by 0.5–1.2 s.
- Motion graphics beat: kinetic titles over a 2–4 s span, alternating position so captions stay clear.

## Pacing by format
- Reel / Short (20–45 s): cut or visual change every 2–4 s; captions 2–4 words/line, bold, anim "pop".
- Demo / launch (30–60 s): one proof point per 5–8 s; zoom on decisive UI; title per feature; music bed.
- Tutorial (2–6 min): chapter cards, click zooms, 2–4× speed on waiting, caption style bold static.

## Look
- Clean tech: Inter, dark plate 0.65, padding 24–32, radius 14, wallpaper #0b1220; warm editorial: Lora, light plate; brutalist: IBM Plex Mono, no plate, padding 0. One look per video.
- Accent colour from the product's brand; danger/alert only from the palette (no rainbow stickers unless asked).

## Apply
1. Identify the format/length → pick a hook style + pacing profile.
2. Make the cut first (\`addTrim\`, \`removeWords\`), then zooms, then titles/captions (with animation), then audio, then export + \`getContactSheet\`.
3. Report which trend choices you applied; offer a "calmer/plain" variant if the user dislikes aggressive motion.`,
	},
};

function frontmatter(name: string, description: string, body: string): string {
	return `---\nname: ${name}\ndescription: ${description.replace(/\r?\n/g, " ")}\n---\n\n${body.trim()}\n`;
}

/** Write any default skill file that does not exist yet. Safe to call on every read. */
export function ensureDefaultSkills(): void {
	const dir = skillsDir();
	fs.mkdirSync(dir, { recursive: true });
	for (const [name, def] of Object.entries(DEFAULTS)) {
		const file = path.join(dir, `${name}.md`);
		if (!fs.existsSync(file)) {
			fs.writeFileSync(
				file,
				frontmatter(name, def.description, `${def.body}${skillReference(name)}`),
				"utf8",
			);
		}
	}
}

function parseFrontmatter(raw: string): { name?: string; description?: string; body: string } {
	const m = raw.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?/);
	if (!m) return { body: raw };
	const attrs: Record<string, string> = {};
	for (const line of m[1].split(/\r?\n/)) {
		const eq = line.indexOf(":");
		if (eq > 0) attrs[line.slice(0, eq).trim()] = line.slice(eq + 1).trim();
	}
	return { name: attrs.name, description: attrs.description, body: raw.slice(m[0].length).trim() };
}

export function listSkills(): SkillFile[] {
	ensureDefaultSkills();
	const dir = skillsDir();
	const out: SkillFile[] = [];
	for (const file of fs.readdirSync(dir)) {
		if (!file.toLowerCase().endsWith(".md")) continue;
		const full = path.join(dir, file);
		try {
			const text = fs.readFileSync(full, "utf8");
			const parsed = parseFrontmatter(text);
			out.push({
				name: file.replace(/\.md$/i, ""),
				description: parsed.description ?? "",
				content: text,
				updatedAt: fs.statSync(full).mtime.toISOString(),
			});
		} catch {
			// Skip unreadable files.
		}
	}
	return out.sort((a, b) => a.name.localeCompare(b.name));
}

export function readSkill(name: string): SkillFile | null {
	if (!NAME_RE.test(name)) return null;
	ensureDefaultSkills();
	const file = path.join(skillsDir(), `${name}.md`);
	if (!fs.existsSync(file)) return null;
	const raw = fs.readFileSync(file, "utf8");
	// Files seeded before the reference footer existed still tell the model where the
	// upstream skill lives — appended on read, never written back to the user's file.
	const reference = skillReference(name);
	const content =
		reference && DEFAULTS[name] && !raw.includes("## Reference")
			? `${raw.trimEnd()}${reference}\n`
			: raw;
	const parsed = parseFrontmatter(content);
	return {
		name,
		description: parsed.description ?? "",
		content,
		updatedAt: fs.statSync(file).mtime.toISOString(),
	};
}

export function saveSkill(input: {
	name: string;
	description?: string;
	content: string;
}): SkillFile {
	const name = input.name.trim().toLowerCase();
	if (!NAME_RE.test(name)) {
		throw new Error("Skill name must be 2–49 characters: letters, digits, '-' or '_'.");
	}
	ensureDefaultSkills();
	const existing = readSkill(name);
	const contentHasFrontmatter = /^---\r?\n/.test(input.content);
	const description =
		input.description?.trim() ||
		parseFrontmatter(input.content).description ||
		existing?.description ||
		`WindowRec AI skill: ${name}`;
	const file = path.join(skillsDir(), `${name}.md`);
	const text = contentHasFrontmatter
		? input.content
		: frontmatter(name, description, input.content);
	fs.writeFileSync(file, text, "utf8");
	return {
		name,
		description,
		content: fs.readFileSync(file, "utf8"),
		updatedAt: fs.statSync(file).mtime.toISOString(),
	};
}

export function deleteSkill(name: string): boolean {
	if (!NAME_RE.test(name)) return false;
	const file = path.join(skillsDir(), `${name}.md`);
	if (!fs.existsSync(file)) return false;
	fs.unlinkSync(file);
	return true;
}

/** Executor for the four skills tools (shared by the in-app agent and MCP). */
export function executeSkillTool(tool: string, args: unknown): SkillExecution {
	const a = (args ?? {}) as Record<string, unknown>;
	const name = typeof a.name === "string" ? a.name.trim().toLowerCase() : "";
	try {
		switch (tool) {
			case "listSkills": {
				const skills = listSkills().map((s) => ({
					name: s.name,
					description: s.description,
					chars: s.content.length,
					updatedAt: s.updatedAt,
				}));
				return {
					ok: true,
					resultJson: JSON.stringify({ skills }),
					summary: `listed ${skills.length} skill(s)`,
				};
			}
			case "readSkill": {
				if (!name) return { ok: false, resultJson: "readSkill needs a skill name." };
				const skill = readSkill(name);
				if (!skill) {
					return {
						ok: false,
						resultJson: `No skill named "${name}". Call listSkills for the available names.`,
					};
				}
				return {
					ok: true,
					resultJson: JSON.stringify({ name: skill.name, content: skill.content }),
					summary: `read skill ${skill.name}`,
				};
			}
			case "saveSkill": {
				const content = typeof a.content === "string" ? a.content : "";
				if (!name || !content.trim()) {
					return { ok: false, resultJson: "saveSkill needs a name and non-empty content." };
				}
				const skill = saveSkill({
					name,
					content,
					...(typeof a.description === "string" ? { description: a.description } : {}),
				});
				return {
					ok: true,
					resultJson: JSON.stringify({ ok: true, name: skill.name, updatedAt: skill.updatedAt }),
					summary: `saved skill ${skill.name}`,
				};
			}
			case "deleteSkill": {
				if (!name) return { ok: false, resultJson: "deleteSkill needs a skill name." };
				const deleted = deleteSkill(name);
				return deleted
					? {
							ok: true,
							resultJson: JSON.stringify({ ok: true, deleted: name }),
							summary: `deleted skill ${name}`,
						}
					: { ok: false, resultJson: `No skill named "${name}" to delete.` };
			}
			default:
				return { ok: false, resultJson: `Unknown skill tool: ${tool}` };
		}
	} catch (error) {
		return { ok: false, resultJson: error instanceof Error ? error.message : String(error) };
	}
}

export const SKILL_TOOL_NAMES = ["listSkills", "readSkill", "saveSkill", "deleteSkill"] as const;

export const SKILL_TOOL_DESCRIPTIONS: Record<string, string> = {
	listSkills:
		"List the AI skills on this machine: markdown playbooks (ai-edit-flow, video-editing-basics, captions-and-transcript, screen-tutorial-edit, short-form-social, ...). Call this FIRST at the start of ANY editing, recording or export task, before getCurrentDocument or any edit: read the skills, then the plugins (listPlugins), then inspect the actual video. Each item has name, description and size.",
	readSkill:
		'Read one AI skill by name from listSkills and follow it. On a fresh install read "ai-edit-flow" first: it is the required order — connect MCP/chat → read skills/plugins → read the actual video and project → compare with the target → edit → verify. Then read the task-matching skills (video-editing-basics, screen-tutorial-edit, ...). Returns the full markdown playbook with exact tools, defaults and time semantics. Skills that adapt an open-source workflow end with a Reference section linking that skill\'s own upstream GitHub repo — read it if the playbook lacks detail, along with the matching tool description; never guess a tool.',
	saveSkill:
		"Create or update an AI skill: name (letters, digits, '-' or '_'), optional description, and markdown content (the playbook: steps, tool names, defaults). Stored as <name>.md in the user's skills folder. Use when the user asks to remember a workflow or when a better approach was learned.",
	deleteSkill:
		"Delete one AI skill by name from the user's skills folder. Prefer confirming with the user; the default skills can be recreated by restarting if needed.",
};
