// Local agent fallback for the in-app chat: when the user has no AI provider API key
// configured, drive the installed Command Code CLI in headless mode. The CLI is already
// signed in on this machine and uses the WindowRec MCP server (user scope) to read and edit
// the open project — so the chat composer works with zero API keys.

import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

export const LOCAL_AGENT_PROVIDER = "command-code";
export const LOCAL_AGENT_MODEL = "command-code-cli";

export interface LocalAgentResult {
	ok: boolean;
	text: string;
	cancelled?: boolean;
	error?: string;
}

interface Launcher {
	kind: "node" | "cmd";
	command: string;
	args: string[];
}

function npmGlobalRoots(): string[] {
	const roots: string[] = [];
	if (process.platform === "win32") {
		const appData = process.env.APPDATA || path.join(os.homedir(), "AppData", "Roaming");
		roots.push(path.join(appData, "npm", "node_modules"));
	} else {
		roots.push("/usr/local/lib/node_modules", "/usr/lib/node_modules");
		roots.push(path.join(os.homedir(), ".npm-global", "lib", "node_modules"));
	}
	return roots;
}

function localAgentLaunchers(): Launcher[] {
	const launchers: Launcher[] = [];
	const cliArgs = ["-p", "--output-format", "text", "--no-session", "--yolo", "--max-turns", "60"];
	const override = process.env.WINDOWREC_LOCAL_AGENT_CMD?.trim();
	if (override) {
		return [{ kind: "cmd", command: override, args: cliArgs }];
	}
	for (const root of npmGlobalRoots()) {
		const script = path.join(root, "command-code", "dist", "index.mjs");
		if (!fs.existsSync(script)) continue;
		const npmDir = path.dirname(root);
		const bundledNode = path.join(npmDir, "node.exe");
		const node = fs.existsSync(bundledNode)
			? bundledNode
			: process.platform === "win32"
				? "node.exe"
				: "node";
		launchers.push({ kind: "node", command: node, args: [script, ...cliArgs] });
		// `.cmd` wrapper fallback if the node executable is not on PATH.
		if (process.platform === "win32") {
			const wrapper = path.join(npmDir, "command-code.cmd");
			if (fs.existsSync(wrapper)) {
				launchers.push({
					kind: "cmd",
					command: "cmd.exe",
					args: ["/d", "/s", "/c", `""${wrapper}" ${cliArgs.join(" ")}"`],
				});
			}
		}
	}
	return launchers;
}

export function localAgentAvailable(): boolean {
	return localAgentLaunchers().length > 0;
}

function spawnLauncher(
	launcher: Launcher,
	prompt: string,
	signal: AbortSignal | undefined,
	timeoutMs: number,
): Promise<LocalAgentResult> {
	return new Promise((resolve) => {
		let child: ReturnType<typeof spawn> | null = null;
		let stdout = "";
		let stderr = "";
		let settled = false;
		let timer: ReturnType<typeof setTimeout> | null = null;
		const finish = (result: LocalAgentResult) => {
			if (settled) return;
			settled = true;
			if (timer) clearTimeout(timer);
			signal?.removeEventListener("abort", onAbort);
			resolve(result);
		};
		const onAbort = () => {
			try {
				child?.kill();
			} catch {
				// Already gone.
			}
			finish({ ok: false, text: stdout.trim(), cancelled: true });
		};
		if (signal?.aborted) {
			finish({ ok: false, text: "", cancelled: true });
			return;
		}
		timer = setTimeout(() => {
			try {
				child?.kill();
			} catch {
				// Already gone.
			}
			finish({ ok: false, text: stdout.trim(), error: "Local agent timed out." });
		}, timeoutMs);
		signal?.addEventListener("abort", onAbort, { once: true });
		try {
			child = spawn(launcher.command, launcher.args, {
				cwd: userCwd(),
				windowsHide: true,
				windowsVerbatimArguments: launcher.kind === "cmd",
				env: { ...process.env, NO_COLOR: "1" },
				stdio: ["pipe", "pipe", "pipe"],
			});
		} catch (error) {
			finish({
				ok: false,
				text: "",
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
		child.on("error", (error) => finish({ ok: false, text: stdout.trim(), error: error.message }));
		child.on("close", (code) => {
			const text = stdout.trim();
			if (code === 0 && text) {
				finish({ ok: true, text });
				return;
			}
			finish({
				ok: false,
				text,
				error: stderr.trim() || text || `Local agent exited with code ${code}`,
			});
		});
		try {
			child.stdin?.end(prompt);
		} catch {
			// The child may already have exited.
		}
	});
}

function userCwd(): string {
	try {
		const electron = require("electron") as { app?: { getPath?: (k: string) => string } };
		const dir = electron?.app?.getPath?.("userData");
		if (dir) return dir;
	} catch {
		// Non-Electron host (tests).
	}
	return os.tmpdir();
}

export async function runLocalAgent(input: {
	prompt: string;
	signal?: AbortSignal;
	timeoutMs?: number;
}): Promise<LocalAgentResult> {
	const launchers = localAgentLaunchers();
	if (launchers.length === 0) {
		return {
			ok: false,
			text: "",
			error:
				"No AI provider is configured and the local Command Code CLI was not found. Connect a provider in Settings → AI, or install Command Code (npm i -g command-code).",
		};
	}
	let lastError = "";
	for (const launcher of launchers) {
		const result = await spawnLauncher(
			launcher,
			input.prompt,
			input.signal,
			input.timeoutMs ?? 5 * 60 * 1000,
		);
		if (result.ok || result.cancelled) return result;
		lastError = result.error ?? lastError;
		// Only fall through to the next launcher when the command itself could not start.
		if (!/ENOENT|not recognized|is not recognized/i.test(lastError)) return result;
	}
	return { ok: false, text: "", error: lastError || "Local agent failed." };
}

export function buildLocalAgentPrompt(input: {
	projectId: string;
	title?: string;
	message: string;
}): string {
	return [
		"You are WindowRec's in-app AI video editor, running through the local Command Code CLI.",
		`Act ONLY through the WindowRec MCP server (tools starting with mcp__windowrec__ or windowrec). Target project ID: "${input.projectId}"${input.title ? ` (title: "${input.title}")` : ""}.`,
		"Pass that projectId to every project tool call. If the project is not open in the editor, call createCheckpoint before the first edit.",
		"Follow the ai-edit-flow skill: call listSkills and readSkill (read ai-edit-flow first, then the matching editing skill), read the matching connector with listPlugins/readPlugin, inspect the actual project and video (getCurrentDocument, getContactSheet/getFrames, transcript, audio), then edit with the document tools and verify the result.",
		"Useful edit tools: addTrims/removeWords/addZoom/addZooms/addAnnotation/setAnnotation/setCaptionSettings/addAudio/setAudio/addEffect/setEditorSettings/applyStylePreset/exportVideo. Use transcribe for local Whisper transcription.",
		"Do not edit repository files, do not run shell commands, and do not use any MCP server other than windowrec.",
		"Finish with a short, concrete summary of what you changed (tools, ids, spans).",
		"",
		"User request:",
		input.message,
	].join("\n");
}
