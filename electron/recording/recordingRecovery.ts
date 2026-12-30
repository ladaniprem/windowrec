// Adapted from Cap's crash recovery: a recording that dies before its stop
// leaves a partial output behind. Fragmented MP4s are still readable, so
// recovery promotes them instead of discarding the take.
import fs from "node:fs/promises";
import path from "node:path";

const PARTIAL_PATTERN = /^(.+?)\.windowrec-[0-9a-f-]+\.partial$/i;

export interface RecoveredRecording {
	partialPath: string;
	recoveredPath: string | null;
	bytes: number;
}

export interface RecoveryOptions {
	minAgeMs?: number;
	now?: number;
}

function recoveredPathFor(partialPath: string): string {
	const dir = path.dirname(partialPath);
	const name = path.basename(partialPath);
	const match = PARTIAL_PATTERN.exec(name);
	const base = match ? match[1] : `${name}.recovered`;
	const extension = path.extname(base) || ".mp4";
	const stem = path.basename(base, extension);
	return path.join(dir, `${stem}.recovered${extension}`);
}

export async function recoverInterruptedRecordings(
	dir: string,
	options: RecoveryOptions = {},
): Promise<RecoveredRecording[]> {
	const minAgeMs = options.minAgeMs ?? 0;
	const now = options.now ?? Date.now();
	let entries: string[];
	try {
		entries = await fs.readdir(dir);
	} catch {
		return [];
	}

	const recovered: RecoveredRecording[] = [];
	for (const entry of entries) {
		if (!PARTIAL_PATTERN.test(entry)) {
			continue;
		}
		const partialPath = path.join(dir, entry);
		const stats = await fs.stat(partialPath).catch(() => null);
		if (!stats || !stats.isFile()) {
			continue;
		}
		if (now - stats.mtimeMs < minAgeMs) {
			continue;
		}
		if (stats.size === 0) {
			await fs.rm(partialPath, { force: true }).catch(() => undefined);
			recovered.push({ partialPath, recoveredPath: null, bytes: 0 });
			continue;
		}
		const recoveredPath = recoveredPathFor(partialPath);
		await fs.rename(partialPath, recoveredPath);
		recovered.push({ partialPath, recoveredPath, bytes: stats.size });
	}
	return recovered;
}
