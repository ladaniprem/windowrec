// Plugins: connector-style integrations with external tools and services.
//
// Each plugin is a connector definition (name, category, fields, docs URL, usage guide)
// with a small settings form instead of a markdown file: yt-dlp (a local executable path),
// HyperFrames (CLI command), ElevenLabs (API key + voice id) and Whisper (built in).
// Non-secret settings live in <userData>/plugin-connectors.json; secrets are encrypted
// with Electron's safeStorage in <userData>/plugin-connectors.enc. The AI (in-app chat and
// MCP) reads the connectors through listPlugins / readPlugin; the user configures and
// tests them in Settings → AI → Plugins.

import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { runEditorialWorkspaceTool } from "./workspace";

export interface PluginFile {
	name: string;
	description: string;
	content: string;
	updatedAt: string;
}

export interface PluginExecution {
	ok: boolean;
	resultJson: string;
	summary?: string;
}

export type ConnectorFieldKind = "text" | "path" | "secret";

export interface ConnectorField {
	key: string;
	label: string;
	kind: ConnectorFieldKind;
	placeholder?: string;
	hint?: string;
	optional?: boolean;
	/** Fallback environment variable for a secret field. */
	envVar?: string;
}

export interface ConnectorDefinition {
	id: string;
	name: string;
	description: string;
	category: string;
	docsUrl: string;
	builtin?: boolean;
	fields: ConnectorField[];
	/** Usage guide returned to the AI by readPlugin. */
	guide: string;
}

export interface ConnectorView {
	id: string;
	name: string;
	description: string;
	category: string;
	docsUrl: string;
	builtin?: boolean;
	fields: ConnectorField[];
	enabled: boolean;
	values: Record<string, string>;
	hasSecret: Record<string, boolean>;
}

export type ConnectorTestStatus = "connected" | "not_configured" | "not_found" | "error";

export interface ConnectorTestResult {
	ok: boolean;
	status: ConnectorTestStatus;
	message: string;
}

const CONNECTORS: ConnectorDefinition[] = [
	{
		id: "yt-dlp",
		name: "yt-dlp",
		description:
			"Download reference videos or audio from a URL the user has rights to, then import them into WindowRec. Ships with the bundled yt-dlp, or use your own executable.",
		category: "Downloader",
		docsUrl: "https://github.com/yt-dlp/yt-dlp",
		fields: [
			{
				key: "executable",
				label: "yt-dlp executable",
				kind: "path",
				placeholder: "Bundled yt-dlp (default) or full path to yt-dlp.exe",
				hint: "Leave empty to use the bundled yt-dlp. Enter a full path to override it with your own yt-dlp.exe.",
				optional: true,
			},
		],
		guide: `# yt-dlp (connector)

Use when the user gives a video URL ("make it like this video", "download this clip",
"grab the audio") and wants it inside WindowRec. Confirm the user has the right to
download the content.

Repo: https://github.com/yt-dlp/yt-dlp

## Steps
1. Read the \`ai-edit-flow\` skill first, then \`reference-video-rip\` when studying a reference. Confirm the user has the right to download the content.
2. Call \`ytDlpDownload { url, audioOnly? }\` — WindowRec runs the configured yt-dlp executable and returns the saved file path (\`audioOnly: true\` saves a WAV, otherwise an MP4). If the tool says the plugin is disabled or yt-dlp was not found, tell the user to enable it / set the executable in Settings → AI → Plugins.
3. Import the saved file into WindowRec: \`importMedia { path, kind: "video" }\` (or \`kind: "audio"\` for audio-only). MCP clients may \`createProject { videoPath }\` for a reference-only project.
4. Study or edit it with the document tools: \`getCurrentDocument\`, \`transcribe\`, \`getTranscriptWords\`, \`getContactSheet\`, \`getFrames\`.
5. Never reuse third-party footage or music in the user's export unless they own it. Verify with \`getCurrentDocument\` and report the URL and saved path.

Manual fallback (external agent shell): \`yt-dlp -f "bv*+ba/b" --merge-output-format mp4 -o "<downloads>/%(title).80s.%(ext)s" "<url>"\` (audio: \`-x --audio-format wav\`), then \`importMedia\`.`,
	},
	{
		id: "hyperframes",
		name: "HyperFrames",
		description:
			"HTML/CSS/JS motion graphics rendered to MP4 with the HyperFrames CLI (HeyGen's open-source agent video framework), then imported as a clip.",
		category: "Motion graphics",
		docsUrl: "https://github.com/heygen-com/hyperframes",
		fields: [
			{
				key: "command",
				label: "HyperFrames command",
				kind: "text",
				placeholder: "npx hyperframes",
				hint: "Default runs the HyperFrames CLI through npx (Node.js 22+). Or enter the full path to a hyperframes executable.",
				optional: true,
			},
		],
		guide: `# HyperFrames (connector)

Use when the user wants code-rendered motion graphics (animated titles, data charts,
kinetic typography, intros/outros) beyond WindowRec's native annotations and effects, or
asks for "HyperFrames".

Repo: https://github.com/heygen-com/hyperframes · Docs: https://hyperframes.heygen.com
CLI: \`npx hyperframes\` · Agent skills: \`npx skills add heygen-com/hyperframes\`

## Steps
1. Read \`ai-edit-flow\` and \`motion-graphics-craft\` first. Plan beats in VIRTUAL timeline seconds (duration, aspect 16:9 / 9:16 / 1:1, start/end, copy, palette).
2. External agent shell / MCP client:
   - Optionally install its agent skill: \`npx skills add heygen-com/hyperframes\`.
   - Author a self-contained HTML/CSS/JS composition (deterministic seekable animation, fixed viewport e.g. 1920×1080 or 1080×1920).
   - Check the installed CLI flags with \`npx hyperframes --help\` / \`npx hyperframes render --help\`, then render to MP4 (30 or 60 fps, same aspect as the project).
3. Import the render into WindowRec: \`importMedia { path: "<render>.mp4", kind: "video" }\`. Place it on the timeline (\`insertClip\`, \`addTrim\`, \`moveClip\`) at the planned virtual span.
4. Blend with the edit: \`setEditorSettings { aspectRatio }\`, \`addAudio\` for the music bed, native \`setCaptionSettings\` for captions. Verify with \`getFrames\` / \`getBeforeAfter\`.
5. In-app chat has no shell: use native \`addAnnotation\` animations and \`addEffect\` WGSL shaders instead, or ask the user for a rendered MP4 from an external HyperFrames agent and then \`importMedia\` it.`,
	},
	{
		id: "whisper",
		name: "Whisper",
		description:
			"Built-in local speech-to-text: WindowRec ships Whisper + Silero VAD, so transcription and captions work offline with no API key.",
		category: "Transcription",
		docsUrl: "https://github.com/ggml-org/whisper.cpp",
		builtin: true,
		fields: [],
		guide: `# Whisper (built-in connector)

Use whenever the user asks for captions, a transcript, word-level cuts, filler removal or
translation. WindowRec ships Whisper (whisper-stt-server + GGML model + Silero VAD) and
runs it locally — there is no cloud transcription step and no API key.
Engine & source: https://github.com/ggml-org/whisper.cpp

## Steps
1. \`getCurrentDocument\` — check \`assets[].hasTranscript\` and \`hasSpeech\` flags. If false:
   - MCP clients call \`transcribe { assetId, language? }\` (omit assetId for the primary asset).
   - In-app: open the Transcript panel and press Transcribe, or enable Settings → Automatic transcription.
   - Set project vocabulary first if names/terms get misheard: \`setVocabulary { vocabulary: "WindowRec, Vulkan, whisper.cpp" }\`.
2. Read the result: \`getTranscript\` (segments) and \`getTranscriptWords\` (word ids + timings; pass startSec/endSec for a passage).
3. Fix words: \`setWordText { id, text }\`. Cut fillers/false starts with \`removeWords { wordIds, assetId }\`.
4. Captions: \`setCaptionSettings { enabled: true, style: "bold", maxWordsPerLine: 5, lane: "recording" }\` (voiceover lane for an imported narration track). Read back with \`getCaptions\`; translate with \`getCaptionTranslationUnits\` → \`putCaptionTranslation\`.
5. Export subtitles with \`exportCaptions { path: "....srt" }\` or \`....vtt\`. If transcription fails, report the failure text instead of silently retrying.`,
	},
	{
		id: "local-tts",
		name: "Local voiceover (Windows TTS)",
		description:
			"Offline text-to-speech with the Windows voices already installed: generate a narration WAV with no API key or upload.",
		category: "Voiceover",
		docsUrl: "https://learn.microsoft.com/dotnet/api/system.speech.synthesis.speechsynthesizer",
		fields: [
			{
				key: "voice",
				label: "Voice name",
				kind: "text",
				placeholder: "Leave empty for the default Windows voice",
				hint: "Optional. Any installed Windows SAPI voice name (e.g. Microsoft Zira Desktop).",
				optional: true,
			},
			{
				key: "rate",
				label: "Speaking rate",
				kind: "text",
				placeholder: "0 (normal) · +3 faster · -2 slower",
				hint: "Optional. −10 to 10; 0 is normal speed.",
				optional: true,
			},
		],
		guide: `# Local voiceover — Windows TTS (connector)

Use when the user wants narration but has no ElevenLabs key, or wants an offline
voiceover. Uses the Windows speech voices installed on this PC — no network, no API key.

## Steps
1. Read \`ai-edit-flow\` and \`narration-and-scoring\` first. Draft a 25–80 word script (7–22 s at natural pace), one idea per sentence; if there is speech, derive it from \`getTranscript\`.
2. Call \`localVoiceover { text, voice?, rate?, outputPath? }\` — WindowRec renders a WAV with the Windows voice and returns the saved path. Use \`voice\` and \`rate\` only when asked; rate −10…10 (0 normal).
3. Import and place: \`importMedia { path: "<returned path>", kind: "audio" }\` → \`getCurrentDocument\` for the assetId → \`addAudio { assetId, startSec: 0.5, kind: "voiceover", gainDb: 0, fadeInMs: 150, fadeOutMs: 300 }\`.
4. Caption the narration: MCP \`transcribe { assetId }\` on that audio asset, then \`setCaptionSettings { enabled: true, lane: "voiceover" }\`. Music bed: \`addAudio { kind: "music", gainDb: -18, fadeOutMs: 800 }\`.
5. Verify the mix with \`getAudioReport\` (target ≈ −14 LUFS, true peak below −1 dBTP), then \`exportVideo\` / \`exportAudio\`. Tell the user the WAV path and that the voice came from Windows TTS.`,
	},
	{
		id: "edge-tts",
		name: "Edge-TTS voiceover",
		description:
			"Free neural text-to-speech: generate clean MP3 voiceovers with Microsoft Edge voices through the edge-tts CLI (needs Python and \`pip install edge-tts\`).",
		category: "Voiceover",
		docsUrl: "https://github.com/rany2/edge-tts",
		fields: [
			{
				key: "python",
				label: "Python command",
				kind: "text",
				placeholder: "python",
				hint: "Python with edge-tts installed (\`pip install edge-tts\`). Leave empty for python on Windows / python3 elsewhere.",
				optional: true,
			},
			{
				key: "voice",
				label: "Voice",
				kind: "text",
				placeholder: "en-US-AriaNeural",
				hint: "Optional. Any edge-tts voice name: en-US-AriaNeural, en-US-GuyNeural, en-IN-NeerjaNeural, en-GB-SoniaNeural, hi-IN-SwaraNeural…",
				optional: true,
			},
			{
				key: "rate",
				label: "Rate",
				kind: "text",
				placeholder: "+0%",
				hint: "Optional. Speaking rate like +10% or -5%.",
				optional: true,
			},
		],
		guide: `# Edge-TTS voiceover (connector)

Use when the user wants a free AI/neural voiceover for faceless segments, B-roll explainers,
hooks or narration, using Microsoft Edge voices through the open-source edge-tts CLI.
Source: https://github.com/rany2/edge-tts · Install (once): \`pip install edge-tts\`

## Steps
1. Read \`ai-edit-flow\`, \`narration-and-scoring\` and \`editorial-reels-director\` first. Draft a 25–80 word script (7–22 s at natural pace), one idea per sentence; if there is speech, derive it from \`getTranscript\`. For Hinglish/English, verify the phrasing from the transcript and write it in clean Romanized spelling if the user speaks Hindi/Hinglish.
2. Call \`edgeTtsVoiceover { text, voice?, rate?, outputPath? }\` — WindowRec runs \`python -m edge_tts\` with the configured voice/rate and returns the saved MP3 path. If the tool says edge-tts is not installed, tell the user to run \`pip install edge-tts\` (or use the Windows Local voiceover connector / ElevenLabs).
3. Import and place: \`importMedia { path: "<returned path>", kind: "audio" }\` → \`getCurrentDocument\` for the assetId → \`addAudio { assetId, startSec: 0.5, kind: "voiceover", gainDb: 0, fadeInMs: 150, fadeOutMs: 300 }\`.
4. Caption the narration: MCP \`transcribe { assetId }\` on that audio asset, then \`setCaptionSettings { enabled: true, style: "editorial", lane: "voiceover" }\`. Music bed: \`addAudio { kind: "music", gainDb: -18, fadeOutMs: 800 }\`.
5. Verify the mix with \`getAudioReport\` (target ≈ −15…−14 LUFS, true peak below −1 dBTP), then \`exportVideo\` / \`exportAudio\`. Never claim audio was generated without the saved file path and tool results.`,
	},
	{
		id: "elevenlabs",
		name: "ElevenLabs",
		description:
			"AI voiceover: generate narration from a script with the user's own ElevenLabs API key, then import it as a voiceover track with captions.",
		category: "Voiceover",
		docsUrl: "https://github.com/elevenlabs/elevenlabs-js",
		fields: [
			{
				key: "apiKey",
				label: "ElevenLabs API key",
				kind: "secret",
				placeholder: "xi-…",
				hint: "Stored encrypted on this computer (or set the ELEVENLABS_API_KEY environment variable).",
				envVar: "ELEVENLABS_API_KEY",
			},
			{
				key: "voiceId",
				label: "Voice ID",
				kind: "text",
				placeholder: "Auto — first available voice",
				hint: "Optional. After saving your API key, pick a voice from the ElevenLabs list; leave empty for the first available voice.",
				optional: true,
			},
		],
		guide: `# ElevenLabs (connector)

Use when the user wants a generated narration/voiceover track. The API key is configured
in Settings → AI → Plugins → ElevenLabs (or the ELEVENLABS_API_KEY environment variable).
Docs: https://elevenlabs.io/docs · SDK: https://github.com/elevenlabs/elevenlabs-js

## Steps
1. Read \`ai-edit-flow\` and \`narration-and-scoring\` first. Draft a 25–80 word script (7–22 s at natural pace), one idea per sentence; if there is speech, derive it from \`getTranscript\`.
2. Call \`elevenlabsVoiceover { text, voiceId?, modelId?, outputPath? }\` — WindowRec uses the configured API key and voice id and returns the saved MP3 path. If it says the plugin is not configured, tell the user to add the API key in Settings → AI → Plugins → ElevenLabs.
3. Import and place: \`importMedia { path: "<returned path>", kind: "audio" }\` → \`getCurrentDocument\` for the assetId → \`addAudio { assetId, startSec: 0.5, kind: "voiceover", gainDb: 0, fadeInMs: 150, fadeOutMs: 300 }\`.
4. Caption the narration: MCP \`transcribe { assetId }\` on that audio asset, then \`setCaptionSettings { enabled: true, lane: "voiceover" }\`. Music bed: \`addAudio { kind: "music", gainDb: -18, fadeOutMs: 800 }\`.
5. Verify the mix with \`getAudioReport\` (target ≈ −14 LUFS, true peak below −1 dBTP), then \`exportVideo\` / \`exportAudio\`. Never claim audio was generated without the saved file path and tool results.`,
	},
];

const CONNECTOR_BY_ID = new Map(CONNECTORS.map((connector) => [connector.id, connector]));

// ── Paths & storage ────────────────────────────────────────────────────────────────────

function userDataDir(): string {
	try {
		const electron = require("electron") as { app?: { getPath?: (k: string) => string } };
		const dir = electron?.app?.getPath?.("userData");
		if (dir) return dir;
	} catch {
		// Fall through to the env path (tests / non-Electron hosts).
	}
	return path.join(process.env.APPDATA || path.join(os.homedir(), ".config"), "windowrec");
}

function configPath(): string {
	return path.join(userDataDir(), "plugin-connectors.json");
}

function secretsPath(): string {
	return path.join(userDataDir(), "plugin-connectors.enc");
}

interface StoredConnectorState {
	enabled?: boolean;
	values?: Record<string, string>;
}

type StoredConnectors = Record<string, StoredConnectorState>;

function readConfig(): StoredConnectors {
	try {
		const raw = fs.readFileSync(configPath(), "utf8");
		const parsed = JSON.parse(raw) as StoredConnectors;
		return parsed && typeof parsed === "object" ? parsed : {};
	} catch {
		return {};
	}
}

function writeConfig(state: StoredConnectors): void {
	fs.mkdirSync(userDataDir(), { recursive: true });
	fs.writeFileSync(configPath(), JSON.stringify(state, null, 2), "utf8");
}

type SafeStorageLike = {
	isEncryptionAvailable(): boolean;
	encryptString(text: string): Buffer;
	decryptString(buffer: Buffer): string;
};

function safeStorageApi(): SafeStorageLike | null {
	try {
		const electron = require("electron") as { safeStorage?: SafeStorageLike };
		return electron?.safeStorage ?? null;
	} catch {
		return null;
	}
}

type StoredSecrets = Record<string, Record<string, string>>;

function readSecrets(): StoredSecrets {
	try {
		const storage = safeStorageApi();
		if (!storage?.isEncryptionAvailable()) return {};
		const encrypted = fs.readFileSync(secretsPath());
		const parsed = JSON.parse(storage.decryptString(encrypted)) as StoredSecrets;
		return parsed && typeof parsed === "object" ? parsed : {};
	} catch {
		return {};
	}
}

function writeSecrets(secrets: StoredSecrets): void {
	const storage = safeStorageApi();
	if (!storage?.isEncryptionAvailable()) {
		throw new Error(
			"Secure storage is not available on this platform, so secrets cannot be saved.",
		);
	}
	fs.mkdirSync(userDataDir(), { recursive: true });
	fs.writeFileSync(secretsPath(), storage.encryptString(JSON.stringify(secrets)));
}

function secretFor(
	connectorId: string,
	field: ConnectorField,
	secrets = readSecrets(),
): string | null {
	const stored = secrets[connectorId]?.[field.key];
	if (typeof stored === "string" && stored) return stored;
	if (field.envVar) {
		const env = process.env[field.envVar];
		if (env) return env;
	}
	return null;
}

function viewFor(def: ConnectorDefinition): ConnectorView {
	const state = readConfig()[def.id] ?? {};
	const secrets = readSecrets();
	const values: Record<string, string> = {};
	const hasSecret: Record<string, boolean> = {};
	for (const field of def.fields) {
		if (field.kind === "secret") {
			hasSecret[field.key] = Boolean(secretFor(def.id, field, secrets));
		} else {
			const value = state.values?.[field.key];
			if (typeof value === "string" && value.trim()) values[field.key] = value;
		}
	}
	return {
		id: def.id,
		name: def.name,
		description: def.description,
		category: def.category,
		docsUrl: def.docsUrl,
		...(def.builtin ? { builtin: true } : {}),
		fields: def.fields,
		enabled: state.enabled !== false,
		values,
		hasSecret,
	};
}

function connectorConfigured(def: ConnectorDefinition, view: ConnectorView): boolean {
	if (def.builtin) return true;
	for (const field of def.fields) {
		if (field.optional) continue;
		const satisfied =
			field.kind === "secret"
				? Boolean(view.hasSecret[field.key])
				: Boolean(view.values[field.key]);
		if (!satisfied) return false;
	}
	return true;
}

// ── Connector settings API (used by Settings → AI → Plugins over IPC) ──────────────────

export function listConnectors(): ConnectorView[] {
	return CONNECTORS.map(viewFor);
}

export function saveConnector(input: {
	id: string;
	enabled?: boolean;
	values?: Record<string, string>;
	clearSecrets?: string[];
}): ConnectorView {
	const def = CONNECTOR_BY_ID.get(input.id);
	if (!def) throw new Error(`Unknown plugin "${input.id}".`);
	const config = readConfig();
	const current = config[def.id] ?? {};
	const values: Record<string, string> = { ...(current.values ?? {}) };
	const secrets = readSecrets();
	const connectorSecrets: Record<string, string> = { ...(secrets[def.id] ?? {}) };
	let secretsChanged = false;
	const cleared = new Set(input.clearSecrets ?? []);
	for (const field of def.fields) {
		const raw = input.values?.[field.key];
		if (field.kind === "secret") {
			if (cleared.has(field.key)) {
				if (connectorSecrets[field.key] !== undefined) {
					delete connectorSecrets[field.key];
					secretsChanged = true;
				}
			} else if (typeof raw === "string" && raw.trim()) {
				connectorSecrets[field.key] = raw.trim();
				secretsChanged = true;
			}
		} else if (typeof raw === "string") {
			const trimmed = raw.trim();
			if (trimmed) values[field.key] = trimmed;
			else delete values[field.key];
		}
	}
	const next: StoredConnectorState = { ...current, values };
	if (typeof input.enabled === "boolean") next.enabled = input.enabled;
	config[def.id] = next;
	if (secretsChanged) {
		if (Object.keys(connectorSecrets).length) secrets[def.id] = connectorSecrets;
		else delete secrets[def.id];
		writeSecrets(secrets);
	}
	writeConfig(config);
	return viewFor(def);
}

function nativeBinaryCandidates(name: string): string[] {
	const tag = `${process.platform}-${process.arch}`;
	const exe = process.platform === "win32" ? `${name}.exe` : name;
	const roots: string[] = [];
	try {
		const electron = require("electron") as { app?: { getAppPath?: () => string } };
		const appPath =
			typeof electron?.app?.getAppPath === "function" ? electron.app.getAppPath() : null;
		if (appPath) roots.push(appPath);
	} catch {
		// Non-Electron host (tests).
	}
	if (typeof process.resourcesPath === "string") roots.push(process.resourcesPath);
	roots.push(process.cwd());
	return roots.map((root) => path.join(root, "electron", "native", "bin", tag, exe));
}

/** Bundled yt-dlp executable (ships inside the installer / dev checkout), if present. */
function bundledYtDlpPath(): string | null {
	return nativeBinaryCandidates("yt-dlp").find((candidate) => fs.existsSync(candidate)) ?? null;
}

/** First bundled ffmpeg we can hand to yt-dlp (shared build in the installer, static in dev). */
function bundledFfmpegPath(): string | null {
	const candidates = [
		...(process.platform === "win32" ? nativeBinaryCandidates("ffmpeg-shared") : []),
		...nativeBinaryCandidates("ffmpeg"),
	];
	return candidates.find((candidate) => fs.existsSync(candidate)) ?? null;
}

function resolveYtDlpExecutable(view: ConnectorView): string {
	const configured = view.values.executable?.trim();
	if (configured) return configured;
	return bundledYtDlpPath() ?? "yt-dlp";
}

function isMissingExecutableError(error: string | undefined): boolean {
	if (!error) return true;
	return /ENOENT|not recognized as an internal or external command|is not recognized|cannot find the file|no such file/i.test(
		error,
	);
}

function whisperModelsPresent(): boolean {
	const candidates = [
		process.env.WINDOWREC_STT_MODELS_DIR,
		typeof process.resourcesPath === "string"
			? path.join(process.resourcesPath, "electron", "native", "models")
			: null,
		path.join(userDataDir(), "stt-models"),
	].filter((dir): dir is string => Boolean(dir));
	for (const dir of candidates) {
		const whisper = path.join(dir, "whisper-ggml", "ggml-small-q8_0.bin");
		const vad = path.join(dir, "whisper-ggml", "ggml-silero-v6.2.0.bin");
		try {
			if (fs.existsSync(whisper) && fs.statSync(whisper).size > 0 && fs.existsSync(vad)) {
				return true;
			}
		} catch {
			// Keep looking through the other candidates.
		}
	}
	return false;
}

interface CommandResult {
	ok: boolean;
	stdout: string;
	stderr: string;
	error?: string;
}

function spawnOnce(
	command: string,
	args: string[],
	timeoutMs: number,
	env?: NodeJS.ProcessEnv,
): Promise<CommandResult> {
	return new Promise((resolve) => {
		let stdout = "";
		let stderr = "";
		let settled = false;
		let child: ReturnType<typeof spawn> | null = null;
		let timer: ReturnType<typeof setTimeout> | null = null;
		const finish = (result: CommandResult) => {
			if (settled) return;
			settled = true;
			if (timer) clearTimeout(timer);
			resolve(result);
		};
		timer = setTimeout(() => {
			try {
				child?.kill();
			} catch {
				// Already gone.
			}
			finish({ ok: false, stdout, stderr, error: "timed out" });
		}, timeoutMs);
		// Windows rejects spawning .cmd/.bat directly (EINVAL since Node 18.20/20.12);
		// those wrappers (e.g. npx.cmd) need the command shell.
		const needsShell = process.platform === "win32" && /\.(cmd|bat)$/i.test(command);
		const spawnCommand = needsShell && /\s/.test(command) ? `"${command}"` : command;
		try {
			child = spawn(spawnCommand, args, {
				windowsHide: true,
				shell: needsShell,
				...(env ? { env } : {}),
			});
		} catch (error) {
			finish({
				ok: false,
				stdout,
				stderr,
				error: error instanceof Error ? error.message : String(error),
			});
			return;
		}
		child.stdout?.on("data", (chunk) => {
			stdout += String(chunk);
		});
		child.stderr?.on("data", (chunk) => {
			stderr += String(chunk);
		});
		child.on("error", (error) => finish({ ok: false, stdout, stderr, error: error.message }));
		child.on("close", (code) => {
			finish({
				ok: code === 0,
				stdout,
				stderr,
				...(code === 0 ? {} : { error: stderr.trim() || `exit code ${code}` }),
			});
		});
	});
}

async function runCommand(
	command: string,
	args: string[],
	timeoutMs = 7000,
	env?: NodeJS.ProcessEnv,
): Promise<CommandResult> {
	const trimmed = command.trim();
	if (!trimmed) return { ok: false, stdout: "", stderr: "", error: "no command configured" };
	// On Windows a bare name may be a .exe or .cmd on PATH; spawn() does not append PATHEXT.
	const candidates =
		process.platform === "win32" && !/[\\/]/.test(trimmed) && !/\.[a-z0-9]+$/i.test(trimmed)
			? [trimmed, `${trimmed}.exe`, `${trimmed}.cmd`]
			: [trimmed];
	let last: CommandResult = { ok: false, stdout: "", stderr: "", error: "not found" };
	for (const candidate of candidates) {
		last = await spawnOnce(candidate, args, timeoutMs, env);
		if (last.error && /ENOENT/i.test(last.error)) continue;
		return last;
	}
	return last;
}

const PS_LIST_VOICES =
	"Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; $s.GetInstalledVoices() | ForEach-Object { $_.VoiceInfo.Name }; $s.Dispose()";

const PS_SPEAK_TO_WAV = [
	"Add-Type -AssemblyName System.Speech;",
	"$s = New-Object System.Speech.Synthesis.SpeechSynthesizer;",
	"if ($env:WR_VOICE) { try { $s.SelectVoice($env:WR_VOICE) } catch {} }",
	"$r = 0; if ($env:WR_RATE) { $n = 0; if ([int]::TryParse($env:WR_RATE, [ref]$n)) { $r = $n } };",
	"if ($r -lt -10) { $r = -10 }; if ($r -gt 10) { $r = 10 }; $s.Rate = $r;",
	"$s.SetOutputToWaveFile($env:WR_OUT);",
	"$s.Speak($env:WR_TEXT);",
	"$s.Dispose();",
	"Write-Output 'OK'",
].join(" ");

export async function testConnector(id: string): Promise<ConnectorTestResult> {
	const def = CONNECTOR_BY_ID.get(id);
	if (!def) return { ok: false, status: "error", message: `Unknown plugin "${id}".` };
	const view = viewFor(def);
	const secrets = readSecrets();

	if (def.id === "whisper") {
		if (whisperModelsPresent()) {
			return {
				ok: true,
				status: "connected",
				message: "Whisper and Silero VAD are installed — offline transcription is ready.",
			};
		}
		return {
			ok: false,
			status: "not_found",
			message:
				"Whisper model files were not found. Reinstall WindowRec or let transcription download them.",
		};
	}

	if (def.id === "yt-dlp") {
		const executable = resolveYtDlpExecutable(view);
		const result = await runCommand(executable, ["--version"]);
		if (result.ok) {
			const version = result.stdout.trim().split(/\r?\n/)[0] || "installed";
			return { ok: true, status: "connected", message: `yt-dlp ${version} is ready.` };
		}
		const missing = isMissingExecutableError(result.error);
		return {
			ok: false,
			status: missing ? "not_found" : "error",
			message: missing
				? `yt-dlp was not found at "${executable}". Install it or set the full path to yt-dlp.exe.`
				: `Could not run "${executable}": ${result.error}`,
		};
	}

	if (def.id === "hyperframes") {
		const command = view.values.command?.trim() || "npx hyperframes";
		const first = command.split(/\s+/)[0] ?? "";
		if (/^npx(\.cmd)?$/i.test(first)) {
			const npx = process.platform === "win32" ? "npx.cmd" : "npx";
			const result = await runCommand(npx, ["--version"]);
			if (result.ok) {
				return {
					ok: true,
					status: "connected",
					message: `Node tooling is ready (npx ${result.stdout.trim().split(/\r?\n/)[0] || "ok"}). HyperFrames runs through "${command}".`,
				};
			}
			return {
				ok: false,
				status: "not_found",
				message:
					"npx / Node.js was not found. Install Node.js 22+, or set the full path to a hyperframes executable.",
			};
		}
		const result = await runCommand(command, ["--version"]);
		if (result.ok) {
			return {
				ok: true,
				status: "connected",
				message: `HyperFrames CLI is ready: ${result.stdout.trim().split(/\r?\n/)[0] || "ok"}.`,
			};
		}
		return {
			ok: false,
			status: "not_found",
			message: `HyperFrames CLI was not found at "${command}".`,
		};
	}

	if (def.id === "local-tts") {
		if (process.platform !== "win32") {
			return {
				ok: false,
				status: "not_found",
				message: "Local TTS uses the Windows system voices — use ElevenLabs on this platform.",
			};
		}
		const result = await runCommand(
			"powershell.exe",
			["-NoProfile", "-NonInteractive", "-Command", PS_LIST_VOICES],
			15000,
		);
		const voices = result.stdout
			.split(/\r?\n/)
			.map((line) => line.trim())
			.filter(Boolean);
		if (result.ok && voices.length > 0) {
			return {
				ok: true,
				status: "connected",
				message: `Windows TTS is ready (${voices.length} voice${voices.length === 1 ? "" : "s"}: ${voices.slice(0, 3).join(", ")}${voices.length > 3 ? "…" : ""}).`,
			};
		}
		return {
			ok: false,
			status: "not_found",
			message:
				"Windows speech voices were not found. Install a language voice pack in Windows Speech settings.",
		};
	}

	if (def.id === "edge-tts") {
		const python = resolveEdgeTtsPython(view);
		const probe = await runCommand(
			python,
			["-c", "import edge_tts; print(getattr(edge_tts, '__version__', 'installed'))"],
			15000,
		);
		if (probe.ok) {
			return {
				ok: true,
				status: "connected",
				message: `Edge-TTS is ready via ${python} (${probe.stdout.trim().split(/\r?\n/)[0] || "installed"}).`,
			};
		}
		if (isMissingExecutableError(probe.error)) {
			return {
				ok: false,
				status: "not_found",
				message: `Python was not found at "${python}". Install Python or set the Python command in Settings → AI → Plugins → Edge-TTS.`,
			};
		}
		return {
			ok: false,
			status: "not_found",
			message: `edge-tts is not installed for "${python}". Run: "${python}" -m pip install edge-tts`,
		};
	}

	if (def.id === "elevenlabs") {
		const apiKeyField = def.fields.find((field) => field.key === "apiKey");
		const apiKey = apiKeyField ? secretFor(def.id, apiKeyField, secrets) : null;
		if (!apiKey) {
			return {
				ok: false,
				status: "not_configured",
				message: "Add your ElevenLabs API key to connect.",
			};
		}
		try {
			const response = await fetch("https://api.elevenlabs.io/v1/voices", {
				headers: { "xi-api-key": apiKey },
				signal: AbortSignal.timeout(8000),
			});
			if (!response.ok) {
				return {
					ok: false,
					status: "error",
					message:
						response.status === 401 || response.status === 403
							? "ElevenLabs rejected the API key."
							: `ElevenLabs returned HTTP ${response.status}.`,
				};
			}
			const data = (await response.json().catch(() => null)) as { voices?: unknown[] } | null;
			const count = Array.isArray(data?.voices) ? data.voices.length : 0;
			return {
				ok: true,
				status: "connected",
				message: count > 0 ? `ElevenLabs connected (${count} voices).` : "ElevenLabs connected.",
			};
		} catch (error) {
			return {
				ok: false,
				status: "error",
				message: `Could not reach ElevenLabs: ${error instanceof Error ? error.message : String(error)}`,
			};
		}
	}

	return { ok: false, status: "error", message: `No connection test for "${id}".` };
}

// ── Connector actions (async tools the AI can call) ────────────────────────────────────

export interface ElevenLabsVoiceOption {
	id: string;
	name: string;
	label?: string;
}

export interface ElevenLabsVoicesResult {
	ok: boolean;
	voices: ElevenLabsVoiceOption[];
	error?: string;
}

/** Voices available to the configured ElevenLabs API key (for the Plugins settings picker). */
export async function listElevenLabsVoices(): Promise<ElevenLabsVoicesResult> {
	const def = CONNECTOR_BY_ID.get("elevenlabs");
	if (!def) return { ok: false, voices: [], error: "The ElevenLabs connector is missing." };
	const apiKeyField = def.fields.find((field) => field.key === "apiKey");
	const apiKey = apiKeyField ? secretFor("elevenlabs", apiKeyField) : null;
	if (!apiKey) return { ok: false, voices: [], error: "Add your ElevenLabs API key first." };
	try {
		const response = await fetch("https://api.elevenlabs.io/v1/voices", {
			headers: { "xi-api-key": apiKey },
			signal: AbortSignal.timeout(8000),
		});
		if (!response.ok) {
			return {
				ok: false,
				voices: [],
				error:
					response.status === 401 || response.status === 403
						? "ElevenLabs rejected the API key."
						: `ElevenLabs returned HTTP ${response.status}.`,
			};
		}
		const data = (await response.json().catch(() => null)) as {
			voices?: Array<{
				voice_id?: string;
				name?: string;
				category?: string;
				labels?: Record<string, string>;
			}>;
		} | null;
		const voices = (data?.voices ?? [])
			.filter((voice) => typeof voice.voice_id === "string")
			.map((voice) => {
				const id = voice.voice_id as string;
				const label = voice.category || voice.labels?.accent || voice.labels?.description;
				return { id, name: voice.name?.trim() || id, ...(label ? { label } : {}) };
			});
		return { ok: true, voices };
	} catch (error) {
		return {
			ok: false,
			voices: [],
			error: `Could not reach ElevenLabs: ${error instanceof Error ? error.message : String(error)}`,
		};
	}
}

/** Installed Windows speech voices (for the Plugins local-TTS voice picker). */
export async function listLocalTtsVoices(): Promise<ElevenLabsVoicesResult> {
	if (process.platform !== "win32") {
		return { ok: false, voices: [], error: "Windows TTS is available on Windows only." };
	}
	const result = await runCommand(
		"powershell.exe",
		["-NoProfile", "-NonInteractive", "-Command", PS_LIST_VOICES],
		15000,
	);
	const voices = result.stdout
		.split(/\r?\n/)
		.map((line) => line.trim())
		.filter(Boolean)
		.map((name) => ({ id: name, name }));
	if (!result.ok || voices.length === 0) {
		return {
			ok: false,
			voices: [],
			error: result.error ?? "No Windows speech voices were found.",
		};
	}
	return { ok: true, voices };
}

export const ASYNC_PLUGIN_TOOL_NAMES = [
	"ytDlpDownload",
	"elevenlabsVoiceover",
	"localVoiceover",
	"edgeTtsVoiceover",
	"getEditorialWorkspace",
] as const;

export function isAsyncPluginTool(name: string): boolean {
	return (ASYNC_PLUGIN_TOOL_NAMES as readonly string[]).includes(name);
}

function pluginFailure(message: string): PluginExecution {
	return { ok: false, resultJson: JSON.stringify({ ok: false, error: message }), summary: message };
}

export async function downloadWithYtDlp(args: unknown): Promise<PluginExecution> {
	const a = (args ?? {}) as Record<string, unknown>;
	const url = typeof a.url === "string" ? a.url.trim() : "";
	if (!/^https?:\/\//i.test(url)) return pluginFailure("ytDlpDownload needs an http(s) url.");
	const def = CONNECTOR_BY_ID.get("yt-dlp");
	if (!def) return pluginFailure("The yt-dlp connector is missing.");
	const view = viewFor(def);
	if (!view.enabled)
		return pluginFailure("The yt-dlp plugin is disabled in Settings → AI → Plugins.");
	const executable = resolveYtDlpExecutable(view);
	const audioOnly = a.audioOnly === true;
	const directory =
		typeof a.directory === "string" && a.directory.trim()
			? path.resolve(a.directory.trim())
			: path.join(userDataDir(), "downloads");
	fs.mkdirSync(directory, { recursive: true });
	const ffmpeg = bundledFfmpegPath();
	const commandArgs = [
		"--no-playlist",
		"--no-warnings",
		"--print",
		"after_move:filepath",
		"-o",
		path.join(directory, "%(title).80s.%(ext)s"),
		...(ffmpeg ? ["--ffmpeg-location", ffmpeg] : []),
		...(audioOnly
			? ["-x", "--audio-format", "wav"]
			: ["-f", "bv*+ba/b", "--merge-output-format", "mp4"]),
		"--",
		url,
	];
	const result = await runCommand(executable, commandArgs, 10 * 60 * 1000);
	if (!result.ok) {
		return pluginFailure(
			isMissingExecutableError(result.error)
				? `yt-dlp was not found at "${executable}". Enable it and set the executable path in Settings → AI → Plugins.`
				: `yt-dlp failed: ${result.error}`,
		);
	}
	const savedPath = result.stdout.trim().split(/\r?\n/).filter(Boolean).pop() ?? "";
	if (!savedPath || !fs.existsSync(savedPath)) {
		return pluginFailure(
			`yt-dlp finished but no saved file was reported. Output: ${result.stdout.trim().slice(0, 300)}`,
		);
	}
	return {
		ok: true,
		resultJson: JSON.stringify({
			ok: true,
			path: savedPath,
			audioOnly,
			directory,
			next: `Call importMedia { path: "${savedPath}", kind: "${audioOnly ? "audio" : "video"}" } to add it to the project.`,
		}),
		summary: `downloaded ${path.basename(savedPath)}`,
	};
}

export async function generateElevenLabsVoiceover(args: unknown): Promise<PluginExecution> {
	const a = (args ?? {}) as Record<string, unknown>;
	const text = typeof a.text === "string" ? a.text.trim() : "";
	if (!text) return pluginFailure("elevenlabsVoiceover needs non-empty text.");
	if (text.length > 5000) {
		return pluginFailure(
			"ElevenLabs accepts at most 5000 characters per request; split the script.",
		);
	}
	const def = CONNECTOR_BY_ID.get("elevenlabs");
	if (!def) return pluginFailure("The ElevenLabs connector is missing.");
	const view = viewFor(def);
	if (!view.enabled) {
		return pluginFailure("The ElevenLabs plugin is disabled in Settings → AI → Plugins.");
	}
	const apiKeyField = def.fields.find((field) => field.key === "apiKey");
	const apiKey = apiKeyField ? secretFor("elevenlabs", apiKeyField) : null;
	if (!apiKey) {
		return pluginFailure(
			"ElevenLabs is not configured: add your API key in Settings → AI → Plugins → ElevenLabs (or set ELEVENLABS_API_KEY).",
		);
	}
	let voiceId =
		(typeof a.voiceId === "string" && a.voiceId.trim()) || view.values.voiceId?.trim() || "";
	if (!voiceId) {
		voiceId = "21m00Tcm4TlvDq8ikWAM";
		try {
			const response = await fetch("https://api.elevenlabs.io/v1/voices", {
				headers: { "xi-api-key": apiKey },
				signal: AbortSignal.timeout(15000),
			});
			if (response.ok) {
				const data = (await response.json().catch(() => null)) as {
					voices?: Array<{ voice_id?: string }>;
				} | null;
				const first = data?.voices?.find((voice) => typeof voice.voice_id === "string")?.voice_id;
				if (first) voiceId = first;
			}
		} catch {
			// Keep the default voice id.
		}
	}
	const modelId =
		typeof a.modelId === "string" && a.modelId.trim() ? a.modelId.trim() : "eleven_multilingual_v2";
	let outputPath =
		typeof a.outputPath === "string" && a.outputPath.trim()
			? path.resolve(a.outputPath.trim())
			: "";
	if (!outputPath) {
		const dir = path.join(userDataDir(), "generated");
		fs.mkdirSync(dir, { recursive: true });
		outputPath = path.join(dir, `voiceover-${Date.now()}.mp3`);
	} else if (!/\.mp3$/i.test(outputPath)) {
		outputPath = /\.(wav|m4a|ogg|webm|flac)$/i.test(outputPath)
			? outputPath.replace(/\.(wav|m4a|ogg|webm|flac)$/i, ".mp3")
			: `${outputPath}.mp3`;
	}
	try {
		const response = await fetch(
			`https://api.elevenlabs.io/v1/text-to-speech/${encodeURIComponent(voiceId)}?output_format=mp3_44100_128`,
			{
				method: "POST",
				headers: {
					"xi-api-key": apiKey,
					"Content-Type": "application/json",
					Accept: "audio/mpeg",
				},
				body: JSON.stringify({ text, model_id: modelId }),
				signal: AbortSignal.timeout(120000),
			},
		);
		if (!response.ok) {
			const detail = await response.text().catch(() => "");
			return pluginFailure(
				`ElevenLabs returned HTTP ${response.status}${detail ? `: ${detail.slice(0, 300)}` : ""}`,
			);
		}
		const bytes = Buffer.from(await response.arrayBuffer());
		if (!bytes.length) return pluginFailure("ElevenLabs returned empty audio.");
		fs.mkdirSync(path.dirname(outputPath), { recursive: true });
		fs.writeFileSync(outputPath, bytes);
		return {
			ok: true,
			resultJson: JSON.stringify({
				ok: true,
				path: outputPath,
				voiceId,
				modelId,
				bytes: bytes.length,
				next: `Call importMedia { path: "${outputPath}", kind: "audio" }, then addAudio { assetId, kind: "voiceover" } and transcribe the audio for voiceover captions.`,
			}),
			summary: `generated voiceover ${path.basename(outputPath)}`,
		};
	} catch (error) {
		return pluginFailure(
			`Could not reach ElevenLabs: ${error instanceof Error ? error.message : String(error)}`,
		);
	}
}

export async function generateLocalVoiceover(args: unknown): Promise<PluginExecution> {
	const a = (args ?? {}) as Record<string, unknown>;
	const text = typeof a.text === "string" ? a.text.trim() : "";
	if (!text) return pluginFailure("localVoiceover needs non-empty text.");
	if (text.length > 4000) {
		return pluginFailure(
			"Local voiceover accepts at most 4000 characters per call; split the script.",
		);
	}
	if (process.platform !== "win32") {
		return pluginFailure(
			"localVoiceover uses the Windows system voices; on this platform use the ElevenLabs connector.",
		);
	}
	const def = CONNECTOR_BY_ID.get("local-tts");
	const view = def ? viewFor(def) : null;
	if (view && !view.enabled) {
		return pluginFailure("The local voiceover plugin is disabled in Settings → AI → Plugins.");
	}
	const voice = (typeof a.voice === "string" && a.voice.trim()) || view?.values.voice?.trim() || "";
	const rawRate = typeof a.rate === "number" ? a.rate : Number(view?.values.rate ?? "0");
	const rate = Number.isFinite(rawRate) ? Math.max(-10, Math.min(10, Math.round(rawRate))) : 0;
	let outputPath =
		typeof a.outputPath === "string" && a.outputPath.trim()
			? path.resolve(a.outputPath.trim())
			: "";
	if (!outputPath) {
		const dir = path.join(userDataDir(), "generated");
		fs.mkdirSync(dir, { recursive: true });
		outputPath = path.join(dir, `voiceover-${Date.now()}.wav`);
	} else if (!/\.wav$/i.test(outputPath)) {
		outputPath = /\.(mp3|m4a|ogg|webm|flac)$/i.test(outputPath)
			? outputPath.replace(/\.(mp3|m4a|ogg|webm|flac)$/i, ".wav")
			: `${outputPath}.wav`;
	}
	fs.mkdirSync(path.dirname(outputPath), { recursive: true });
	const result = await runCommand(
		"powershell.exe",
		["-NoProfile", "-NonInteractive", "-Command", PS_SPEAK_TO_WAV],
		120000,
		{ ...process.env, WR_TEXT: text, WR_VOICE: voice, WR_RATE: String(rate), WR_OUT: outputPath },
	);
	if (!result.ok) {
		return pluginFailure(
			`Windows TTS failed: ${result.error ?? result.stderr.trim() ?? "unknown error"}`,
		);
	}
	let bytes = 0;
	try {
		bytes = fs.statSync(outputPath).size;
	} catch {
		bytes = 0;
	}
	if (bytes < 44) {
		return pluginFailure("Windows TTS finished but no WAV file was written.");
	}
	return {
		ok: true,
		resultJson: JSON.stringify({
			ok: true,
			path: outputPath,
			voice: voice || "default Windows voice",
			rate,
			bytes,
			next: `Call importMedia { path: "${outputPath}", kind: "audio" }, then addAudio { assetId, kind: "voiceover" } and transcribe the audio for voiceover captions.`,
		}),
		summary: `generated local voiceover ${path.basename(outputPath)}`,
	};
}

function resolveEdgeTtsPython(view: ConnectorView): string {
	const configured = view.values.python?.trim();
	if (configured) return configured;
	return process.platform === "win32" ? "python" : "python3";
}

function normalizeEdgeTtsRate(raw: unknown, fallback?: string): string {
	const value =
		typeof raw === "number"
			? String(Math.round(raw))
			: typeof raw === "string" && raw.trim()
				? raw.trim()
				: (fallback ?? "").trim();
	if (!value) return "+0%";
	if (/^[+-]?\d+(?:\.\d+)?%$/.test(value)) {
		return value.startsWith("-") || value.startsWith("+") ? value : `+${value}`;
	}
	const number = Number(value);
	if (Number.isFinite(number)) return `${number >= 0 ? "+" : ""}${Math.round(number)}%`;
	return "+0%";
}

export async function generateEdgeTtsVoiceover(args: unknown): Promise<PluginExecution> {
	const a = (args ?? {}) as Record<string, unknown>;
	const text = typeof a.text === "string" ? a.text.trim() : "";
	if (!text) return pluginFailure("edgeTtsVoiceover needs non-empty text.");
	if (text.length > 5000) {
		return pluginFailure("Edge-TTS accepts at most 5000 characters per call; split the script.");
	}
	const def = CONNECTOR_BY_ID.get("edge-tts");
	if (!def) return pluginFailure("The Edge-TTS connector is missing.");
	const view = viewFor(def);
	if (!view.enabled) {
		return pluginFailure("The Edge-TTS plugin is disabled in Settings → AI → Plugins.");
	}
	const python = resolveEdgeTtsPython(view);
	const voice =
		(typeof a.voice === "string" && a.voice.trim()) ||
		view.values.voice?.trim() ||
		"en-US-AriaNeural";
	const rate = normalizeEdgeTtsRate(a.rate, view.values.rate);
	let outputPath =
		typeof a.outputPath === "string" && a.outputPath.trim()
			? path.resolve(a.outputPath.trim())
			: "";
	if (!outputPath) {
		const dir = path.join(userDataDir(), "generated");
		fs.mkdirSync(dir, { recursive: true });
		outputPath = path.join(dir, `voiceover-${Date.now()}.mp3`);
	} else if (!/\.mp3$/i.test(outputPath)) {
		outputPath = /\.(wav|m4a|ogg|webm|flac)$/i.test(outputPath)
			? outputPath.replace(/\.(wav|m4a|ogg|webm|flac)$/i, ".mp3")
			: `${outputPath}.mp3`;
	}
	fs.mkdirSync(path.dirname(outputPath), { recursive: true });
	const result = await runCommand(
		python,
		[
			"-m",
			"edge_tts",
			"--voice",
			voice,
			`--rate=${rate}`,
			"--text",
			text,
			"--write-media",
			outputPath,
		],
		180000,
	);
	if (!result.ok) {
		if (isMissingExecutableError(result.error)) {
			return pluginFailure(
				`Python was not found at "${python}". Install Python or set the Python command in Settings → AI → Plugins → Edge-TTS.`,
			);
		}
		if (/No module named ['"]?edge_tts/i.test(`${result.stderr} ${result.error ?? ""}`)) {
			return pluginFailure(
				`edge-tts is not installed for "${python}". Run: "${python}" -m pip install edge-tts`,
			);
		}
		return pluginFailure(
			`Edge-TTS failed: ${(result.stderr || result.error || "unknown error").trim().slice(0, 400)}`,
		);
	}
	let bytes = 0;
	try {
		bytes = fs.statSync(outputPath).size;
	} catch {
		bytes = 0;
	}
	if (bytes < 44) return pluginFailure("Edge-TTS finished but no MP3 file was written.");
	return {
		ok: true,
		resultJson: JSON.stringify({
			ok: true,
			path: outputPath,
			voice,
			rate,
			bytes,
			next: `Call importMedia { path: "${outputPath}", kind: "audio" }, then addAudio { assetId, kind: "voiceover" } and transcribe the audio for voiceover captions.`,
		}),
		summary: `generated Edge-TTS voiceover ${path.basename(outputPath)}`,
	};
}

export async function executeAsyncPluginTool(
	tool: string,
	args: unknown,
): Promise<PluginExecution> {
	if (tool === "ytDlpDownload") return downloadWithYtDlp(args);
	if (tool === "elevenlabsVoiceover") return generateElevenLabsVoiceover(args);
	if (tool === "localVoiceover") return generateLocalVoiceover(args);
	if (tool === "edgeTtsVoiceover") return generateEdgeTtsVoiceover(args);
	if (tool === "getEditorialWorkspace") return runEditorialWorkspaceTool(args);
	return { ok: false, resultJson: `Unknown plugin tool: ${tool}` };
}

// ── AI plugin tools (listPlugins / readPlugin) ─────────────────────────────────────────

function connectorContent(def: ConnectorDefinition, view: ConnectorView): string {
	const configured = connectorConfigured(def, view);
	const settings =
		def.fields.length === 0
			? "- Settings: built in (no configuration needed)"
			: def.fields
					.map((field) => {
						const value =
							field.kind === "secret"
								? view.hasSecret[field.key]
									? "configured"
									: "not set"
								: view.values[field.key]
									? `"${view.values[field.key]}"`
									: field.optional
										? "default"
										: "not set";
						return `- ${field.label}: ${value}`;
					})
					.join("\n");
	return `${def.guide}

## Connector status
- Enabled: ${view.enabled ? "yes" : "no"}
- Configured: ${configured ? "yes" : "no"}
- Category: ${def.category}
- Docs: ${def.docsUrl}
${settings}`;
}

export function listPlugins(): PluginFile[] {
	const now = new Date().toISOString();
	return CONNECTORS.map((def) => {
		const view = viewFor(def);
		return {
			name: def.id,
			description: def.description,
			content: connectorContent(def, view),
			updatedAt: now,
		};
	});
}

export function readPlugin(name: string): PluginFile | null {
	const def = CONNECTOR_BY_ID.get(name);
	if (!def) return null;
	const view = viewFor(def);
	return {
		name: def.id,
		description: def.description,
		content: connectorContent(def, view),
		updatedAt: new Date().toISOString(),
	};
}

/** Executor for the plugin tools (shared by the in-app agent and MCP). */
export function executePluginTool(tool: string, args: unknown): PluginExecution {
	const a = (args ?? {}) as Record<string, unknown>;
	const name = typeof a.name === "string" ? a.name.trim().toLowerCase() : "";
	try {
		switch (tool) {
			case "listPlugins": {
				const plugins = CONNECTORS.map((def) => {
					const view = viewFor(def);
					return {
						name: def.id,
						description: def.description,
						category: def.category,
						enabled: view.enabled,
						configured: connectorConfigured(def, view),
						docsUrl: def.docsUrl,
					};
				});
				return {
					ok: true,
					resultJson: JSON.stringify({ plugins }),
					summary: `listed ${plugins.length} plugin connector(s)`,
				};
			}
			case "readPlugin": {
				if (!name) return { ok: false, resultJson: "readPlugin needs a plugin name." };
				const plugin = readPlugin(name);
				if (!plugin) {
					return {
						ok: false,
						resultJson: `No plugin named "${name}". Call listPlugins for the available connector names.`,
					};
				}
				return {
					ok: true,
					resultJson: JSON.stringify({ name: plugin.name, content: plugin.content }),
					summary: `read plugin ${plugin.name}`,
				};
			}
			default:
				return { ok: false, resultJson: `Unknown plugin tool: ${tool}` };
		}
	} catch (error) {
		return { ok: false, resultJson: error instanceof Error ? error.message : String(error) };
	}
}

export const PLUGIN_TOOL_NAMES = ["listPlugins", "readPlugin"] as const;

export const PLUGIN_TOOL_DESCRIPTIONS: Record<string, string> = {
	listPlugins:
		"List the connector plugins (yt-dlp, hyperframes, whisper, local-tts, edge-tts, elevenlabs) with description, category, whether enabled and configured, and docs URL. Call this at the start of every task right after listSkills, before reading the project or editing: read the matching connector together with the skills, then inspect the actual video and target.",
	readPlugin:
		"Read one connector plugin by name from listPlugins: returns its usage guide, docs link, what the user configured, and whether it is enabled. Follow it together with the task's skill from readSkill.",
};
