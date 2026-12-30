// Default editorial workspace: the "AI Video Editor" folder tree from the Free AI Video
// Editing Workflow Guide (Raw Footage, Raw Footage/assets, style references, export), created
// automatically so the AI skills/plugins and any MCP client can find and use real folders.
// Everything is idempotent: existing folders and user-edited README/MASTER-PROMPT files are
// never overwritten.

import fs from "node:fs";
import os from "node:os";
import path from "node:path";

export interface WorkspaceFile {
	name: string;
	path: string;
	kind: "video" | "audio" | "image" | "other";
	bytes: number;
}

export interface EditorialWorkspaceSnapshot {
	root: string;
	folders: {
		root: string;
		rawFootage: string;
		assets: string;
		styleReferences: string;
		export: string;
	};
	files: {
		rawFootage: WorkspaceFile[];
		assets: WorkspaceFile[];
		styleReferences: WorkspaceFile[];
		export: WorkspaceFile[];
	};
}

const VIDEO_EXTENSIONS = new Set([".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v", ".mts", ".ts"]);
const AUDIO_EXTENSIONS = new Set([".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac", ".opus"]);
const IMAGE_EXTENSIONS = new Set([".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp"]);

function documentsDir(): string {
	try {
		const electron = require("electron") as { app?: { getPath?: (k: string) => string } };
		const dir = electron?.app?.getPath?.("documents");
		if (dir) return dir;
	} catch {
		// Fall through (tests / non-Electron hosts).
	}
	const home = process.env.USERPROFILE || process.env.HOME || os.homedir();
	return path.join(home, "Documents");
}

/** Master folder root; `WINDOWREC_WORKSPACE_DIR` overrides it (tests / custom setups). */
export function editorialWorkspaceRoot(): string {
	const override = process.env.WINDOWREC_WORKSPACE_DIR?.trim();
	if (override) return path.resolve(override);
	return path.join(documentsDir(), "WindowRec AI Video Editor");
}

function folderPaths(root: string) {
	return {
		root,
		rawFootage: path.join(root, "Raw Footage"),
		assets: path.join(root, "Raw Footage", "assets"),
		styleReferences: path.join(root, "style references"),
		export: path.join(root, "export"),
	};
}

function fileKind(ext: string): WorkspaceFile["kind"] {
	const lower = ext.toLowerCase();
	if (VIDEO_EXTENSIONS.has(lower)) return "video";
	if (AUDIO_EXTENSIONS.has(lower)) return "audio";
	if (IMAGE_EXTENSIONS.has(lower)) return "image";
	return "other";
}

function listFolderFiles(dir: string): WorkspaceFile[] {
	let entries: fs.Dirent[] = [];
	try {
		entries = fs.readdirSync(dir, { withFileTypes: true });
	} catch {
		return [];
	}
	const files: WorkspaceFile[] = [];
	for (const entry of entries) {
		if (!entry.isFile()) continue;
		if (/^readme\.txt$/i.test(entry.name)) continue;
		const fullPath = path.join(dir, entry.name);
		let bytes = 0;
		try {
			bytes = fs.statSync(fullPath).size;
		} catch {
			bytes = 0;
		}
		files.push({
			name: entry.name,
			path: fullPath,
			kind: fileKind(path.extname(entry.name)),
			bytes,
		});
	}
	files.sort((a, b) => a.name.localeCompare(b.name));
	return files.slice(0, 200);
}

function writeIfMissing(file: string, content: string): void {
	try {
		if (!fs.existsSync(file)) fs.writeFileSync(file, content, "utf8");
	} catch {
		// A read-only folder must not stop the editor or the tool.
	}
}

/** Update our default MASTER-PROMPT.md when it predates new sections; leave custom files alone. */
function writeMasterPrompt(file: string): void {
	try {
		const current = fs.existsSync(file) ? fs.readFileSync(file, "utf8") : "";
		const isOurs =
			!current ||
			current.startsWith("# WindowRec AI Video Editor — Master Editing Prompt & 5-System Sheet");
		if (!isOurs) return;
		const upToDate =
			current.includes("## Master Editing Prompt (Reels / Shorts — 9:16)") &&
			current.includes(
				"## Long-form Master Editing Prompt (YouTube / tutorials / explainers — 16:9)",
			);
		if (!upToDate) fs.writeFileSync(file, MASTER_PROMPT, "utf8");
	} catch {
		// A read-only folder must not stop the editor or the tool.
	}
}

// Exact text from docs/AI-Video-Editing-Workflow-Guide.pdf (pages 3–4). Do not paraphrase:
// the skill and MASTER-PROMPT.md both embed these verbatim.
export const EDITORIAL_MASTER_PROMPT = `@[AI Video Editor]
I have added my raw talking-head video in Raw Footage/, my screen recordings/B-roll inside Raw Footage/assets/, and 2–3 reference Reels in style references/. Analyze everything and edit my raw footage to match the reference style using HyperFrames:

1. Audio & Transcript: Probe all videos with FFprobe, transcribe my raw footage with millisecond word-level timestamps using Whisper, and verify the exact spoken words (use clean Romanized Hinglish if I speak Hindi/Hinglish).
2. Visual Reference Study: Generate contact sheets of my raw clip, assets, and every style reference. Match their visual design system (canvas colors, typography, split-screen proportions, UI frames, motion curves, and caption pill style).
3. Storyboard & Motion Choreography:
   • Hook (0–5s): Full-screen talking head with floating angled preview cards + bold hook badge.
   • Body Scenes: Smooth split-screen (top 53% motion graphics / cleanly cropped asset recordings inside macOS or Figma frames; bottom 47% well-framed talking head with micro punch-ins).
   • Synced Callouts: Trigger checklists, stamps, typing bars, and Before→After comparisons on the exact millisecond I speak each keyword.
   • Outro / CTA: Return to full-screen punch-in with a high-contrast DM/comment callout card.
4. Audio Mastering: Normalize my voice to -15 LUFS with light compression, and mix a subtle ducked background groove (-22 dB) plus crisp UI click/tick/whoosh SFX at scene beats.
5. Verify & Render: Run hyperframes lint (0 errors), capture PNG snapshots across every act to visually fix any crop/framing/overlap issues, then render the final 1080×1920 30fps MP4 directly into export/.`;

export const EDITORIAL_5_SYSTEM_SHEET = `SYSTEM 01 — LAYOUT
Format: 1080×1920 vertical (9:16) @ 30fps. Hook & CTA: Full-screen talking head with generous headroom and subtle 1.00 → 1.06 zoom. Body Split-Screen: Top 53% (0–1020px) dedicated editorial motion stage; Bottom 47% (1020–1920px) centered talking head showing face + gesturing hands. Safe Zones: Keep all CTAs and captions above bottom 200px and clear of right-edge Reels icons.

SYSTEM 02 — COLORS
Editorial Surface Rotation (prevents visual fatigue every 4–7s):
• Warm Cream Grid: #F6F3EE with subtle 44px architectural lines for tutorial steps.
• Fluted Burnt Orange: #E05216 → #F26B24 vertical glass flutes for big reveals.
• Dark Studio Slate: #111318 + #181C24 cards for checklists & Before/After.
• Accents: Selection Blue #3B82F6 · Step Amber #FBBF24 · Check Green #22C55E.

SYSTEM 03 — TYPOGRAPHY
Editorial Font Pairing: Bold geometric sans (Inter 800/900, tight -0.03em tracking) paired with classic italic serif (EB Garamond / Georgia Italic) on hero emphasis words, plus monospace eyebrows (JetBrains Mono, 01 // STEP). Captions: Clean 2–4 word rounded pill straddling the split seam (#FFFFFF pill with #14161A text, or dark pill on orange/dark scenes) with power keywords accented in orange or blue.

SYSTEM 04 — ANIMATIONS
GPU-Transform-Only GSAP Physics: Animate only x, y, scale, rotation, opacity, and clipPath (never layout top/left/width to avoid frame jitter). Signature Curves: back.out(1.4) snappy card pops, power3.inOut split transitions, back.out(2.0) checkmark bounces. Rhythm: New visual state every 2–4s, synced within ±50ms of spoken keywords.

SYSTEM 05 — GRAPHICS
Tactile UI Components: Rounded macOS windows (● ● ● chrome), electric-blue Figma selection frames with 4 white corner handles + pixel dimension tag, animated pointer cursors clicking real buttons, cropped live screen-recording embeds, interactive checklist cards, and a Before→After comparison panel with a moving multi-track timeline playhead.`;

export const EDITORIAL_PROMPT_WRAPPER =
	'"Use the 5-System Master Prompt Sheet (Editorial Cream/Orange/Dark surfaces, Inter + Italic Serif + JetBrains Mono, 53/47 split-screen, Figma selection frames, GPU-only GSAP spring curves, pill captions, and -15 LUFS voice + subtle UI SFX). Build a 30fps vertical HyperFrames motion-graphic video about: [INSERT YOUR SIMPLE TOPIC / SCRIPT HERE]."';

export const EDITORIAL_LONGFORM_PROMPT = `@[AI Video Editor]
I have added my raw long-form footage (talking-head / screen recording) in Raw Footage/, my screen recordings/B-roll inside Raw Footage/assets/, and 2–3 reference videos in style references/. Analyze everything and edit my long-form video (16:9 YouTube / tutorial / explainer) in the same editorial style using HyperFrames:

1. Audio & Transcript: Probe all videos with FFprobe, transcribe my raw footage with millisecond word-level timestamps using Whisper, and verify the exact spoken words (use clean Romanized Hinglish if I speak Hindi/Hinglish). Remove filler words and long dead air; keep the pacing tight.
2. Visual Reference Study: Generate contact sheets of my raw clip, assets, and every style reference. Match their visual design system (canvas colors, typography, layout proportions, UI frames, motion curves, and caption style).
3. Long-form Storyboard & Motion Choreography:
   • Hook (0–15s): Full-screen talking head with a bold hook title and floating preview cards; promise the outcome immediately.
   • Intro & Chapters: An "01 // CHAPTER" mono eyebrow title card every 60–180s (3–7 chapters) with a progress cue.
   • Body Scenes: Alternate full-screen talking head (1.00 → 1.06 slow zoom), full-screen cleanly cropped screen recordings/demos, and split-screen (talking head + editorial motion stage with macOS/Figma-style UI cards). Use micro punch-ins on emphasis.
   • Synced Callouts: Trigger checklists, step counters, stamps, typing bars, lower-thirds, and Before→After comparisons on the exact millisecond I speak each keyword.
   • Recap & Outro: A key-takeaways checklist card, then a high-contrast subscribe/comment CTA end card kept clear of the YouTube end-screen safe zone.
4. Audio Mastering: Normalize my voice to -15 LUFS with light compression, and mix a subtle ducked background groove (-22 dB) plus crisp UI click/tick/whoosh SFX at scene beats. Keep SFX subtle under speech.
5. Captions & Subtitles: If captions help, use clean 2–6 word rounded pill captions in the editorial style; export an SRT/VTT file alongside the video.
6. Verify & Render: Run hyperframes lint (0 errors), capture PNG snapshots across every chapter/act to visually fix any crop/framing/overlap issues, then render the final 1920×1080 30fps MP4 directly into export/. Also export 1–3 vertical 9:16 Shorts cut-downs from the strongest chapters when requested.`;

const MASTER_PROMPT = `# WindowRec AI Video Editor — Master Editing Prompt & 5-System Sheet

## Folder layout
- Raw Footage/            raw talking-head or long-form clip (9:16 for Reels, 16:9 for YouTube)
- Raw Footage/assets/     screen recordings, website demos, B-roll, screenshots
- style references/       2–3 cohesive reference Reels / long-form videos
- export/                 final rendered MP4s

In WindowRec: call \`getEditorialWorkspace\`, then read \`editorial-reels-director\` and \`ai-edit-flow\`.

## Master Editing Prompt (Reels / Shorts — 9:16)

${EDITORIAL_MASTER_PROMPT}

## The 5-System Master Prompt Sheet

${EDITORIAL_5_SYSTEM_SHEET}

## Quick prompt wrapper

${EDITORIAL_PROMPT_WRAPPER}

## Long-form Master Editing Prompt (YouTube / tutorials / explainers — 16:9)

Same 5-System editorial system, adapted for long-form:
- Format: 1920×1080 16:9 @ 30fps. Hook & CTA: full-screen talking head with generous headroom and subtle 1.00 → 1.06 zoom.
- Body layouts: alternate full-screen talking head, full-screen cropped screen recordings, and split-screen (e.g., head 38% / motion stage 62%, or the 53/47 stage) — keep captions and CTAs inside title-safe margins and clear of the YouTube end-screen zone.
- Surfaces: rotate Warm Cream Grid (#F6F3EE), Fluted Burnt Orange (#E05216 → #F26B24), and Dark Studio Slate (#111318 + #181C24) every chapter/section.
- Typography: Inter 800/900 + italic serif emphasis (Lora / EB Garamond) + monospace eyebrows (IBM Plex Mono / JetBrains Mono, "01 // CHAPTER").
- Rhythm: new visual state every 3–6s; sync callouts within ±50ms of spoken keywords; chapter title cards every 60–180s.

${EDITORIAL_LONGFORM_PROMPT}
`;

const READMES: Array<[string, string]> = [
	[
		"Raw Footage/README.txt",
		"Drop your raw talking-head or long-form clip here (9:16 vertical for Reels, 16:9 for YouTube/tutorials/long-form).\nThe WindowRec AI lists and imports files from this folder with getEditorialWorkspace + importMedia.\n",
	],
	[
		"Raw Footage/assets/README.txt",
		"Drop screen recordings, website demos, B-roll and screenshots here.\nWindowRec AI crops browser chrome with setClipRange (cropRegion), then places them as clips/annotations with importMedia.\n",
	],
	[
		"style references/README.txt",
		"Drop 2–3 cohesive reference Reels here (one for split-screen pacing, one for UI motion cards, one for caption styling).\nWindowRec AI studies contact sheets (getContactSheet + getFrames) and never reuses reference footage/audio in your export.\n",
	],
	[
		"export/README.txt",
		"Final rendered MP4s are saved here by WindowRec exportVideo (30 fps, quality good) or external HyperFrames render.\n",
	],
];

/**
 * Creates the default folder tree, master prompt and folder READMEs if missing, then returns
 * the folder paths and any media files already dropped into them.
 */
export function ensureEditorialWorkspace(): EditorialWorkspaceSnapshot {
	const folders = folderPaths(editorialWorkspaceRoot());
	for (const dir of [
		folders.root,
		folders.rawFootage,
		folders.assets,
		folders.styleReferences,
		folders.export,
	]) {
		fs.mkdirSync(dir, { recursive: true });
	}
	writeMasterPrompt(path.join(folders.root, "MASTER-PROMPT.md"));
	for (const [relative, text] of READMES) {
		writeIfMissing(path.join(folders.root, relative), text);
	}
	return {
		root: folders.root,
		folders,
		files: {
			rawFootage: listFolderFiles(folders.rawFootage),
			assets: listFolderFiles(folders.assets),
			styleReferences: listFolderFiles(folders.styleReferences),
			export: listFolderFiles(folders.export),
		},
	};
}

export interface WorkspaceToolExecution {
	ok: boolean;
	resultJson: string;
	summary?: string;
}

/** AI / MCP tool: `getEditorialWorkspace` — returns the folders, files and master prompt path. */
export function runEditorialWorkspaceTool(_args?: unknown): WorkspaceToolExecution {
	try {
		const snapshot = ensureEditorialWorkspace();
		return {
			ok: true,
			resultJson: JSON.stringify({
				ok: true,
				root: snapshot.root,
				folders: snapshot.folders,
				files: snapshot.files,
				masterPrompt: path.join(snapshot.root, "MASTER-PROMPT.md"),
				note: "Import raw/reference files with importMedia using their absolute paths. Raw Footage = talking-head or long-form clip; Raw Footage/assets = screen recordings/B-roll; style references = reference Reels/long videos to study; export = final MP4 folder. Read editorial-reels-director for the 4-step workflow, 5-System sheet, and both the 9:16 Reels and 16:9 long-form master prompts.",
			}),
			summary: `editorial workspace at ${snapshot.root}`,
		};
	} catch (error) {
		return {
			ok: false,
			resultJson: JSON.stringify({
				ok: false,
				error: error instanceof Error ? error.message : String(error),
			}),
		};
	}
}
