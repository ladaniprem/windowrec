// Adapted from Cap's recording lock: one writer per recording folder, with
// the lock file kept beside the recording (not inside it) so capturing the
// app can still move or delete its own project folder on Windows.
import { createHash } from "node:crypto";
import fs from "node:fs/promises";
import path from "node:path";

const LOCK_DIR = ".recording-locks";

export interface RecordingLock {
	readonly path: string;
	release(): Promise<void>;
}

const held = new Set<string>();

function lockPathFor(projectDir: string): string {
	const identity = process.platform === "win32" ? projectDir.toLowerCase() : projectDir;
	const hash = createHash("sha256").update(identity).digest("hex").slice(0, 32);
	return path.join(path.dirname(projectDir), LOCK_DIR, `${hash}.lock`);
}

export async function acquireRecordingLock(projectDir: string): Promise<RecordingLock> {
	const canonical = await fs.realpath(projectDir).catch(() => path.resolve(projectDir));
	const lockPath = lockPathFor(canonical);
	if (held.has(lockPath)) {
		throw Object.assign(new Error("Recording is already open for writing."), {
			code: "EEXIST",
		});
	}
	await fs.mkdir(path.dirname(lockPath), { recursive: true });
	const handle = await fs.open(lockPath, "wx");
	await handle.writeFile(JSON.stringify({ pid: process.pid, project: canonical }), "utf8");
	await handle.close();
	held.add(lockPath);

	let released = false;
	return {
		path: lockPath,
		async release() {
			if (released) {
				return;
			}
			released = true;
			held.delete(lockPath);
			await fs.rm(lockPath, { force: true });
		},
	};
}

export function isRecordingLocked(projectDir: string): boolean {
	const canonical = path.resolve(projectDir);
	return held.has(lockPathFor(canonical));
}
