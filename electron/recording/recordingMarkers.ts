// Adapted from Cap's recording markers: a sidecar written beside the segments
// while recording, so crash recovery keeps the markers a normal stop would
// have saved.
import fs from "node:fs/promises";
import path from "node:path";

export const RECORDING_MARKERS_FILE = "markers.json";
export const MAX_RECORDING_MARKERS = 10_000;

export interface RecordedMarker {
	segment: number;
	/** Seconds since the segment's capture epoch, or null for a marker pressed while paused. */
	offsetSeconds: number | null;
}

interface SegmentClock {
	segment: number;
	startMs: number;
	pausedAtMs: number | null;
}

export class RecordingMarkers {
	private segments: SegmentClock[] = [];
	private markers: RecordedMarker[] = [];
	private stoppedAtMs: number | null = null;
	private revision = 0;
	private written = 0;
	private readonly filePath: string | null;

	constructor(
		recordingDir: string | null,
		private readonly now: () => number = Date.now,
	) {
		this.filePath = recordingDir ? path.join(recordingDir, RECORDING_MARKERS_FILE) : null;
	}

	segmentStarted(segment: number, startMs: number): void {
		this.segments.push({ segment, startMs, pausedAtMs: null });
	}

	segmentPaused(segment: number): void {
		const clock = this.segments[this.segments.length - 1];
		if (clock && clock.segment === segment && clock.pausedAtMs === null) {
			clock.pausedAtMs = this.now();
		}
	}

	segmentDropped(segment: number): void {
		this.segments = this.segments.filter((clock) => clock.segment !== segment);
		if (!this.markers.some((marker) => marker.segment === segment)) {
			return;
		}
		const before = segment > 0 ? segment - 1 : null;
		this.markers = this.markers.flatMap((marker) => {
			if (marker.segment !== segment) {
				return [marker];
			}
			return before === null ? [] : [{ segment: before, offsetSeconds: null }];
		});
		this.revision += 1;
		this.persist();
	}

	stopped(): void {
		if (this.stoppedAtMs === null) {
			this.stoppedAtMs = this.now();
		}
	}

	snapshot(): RecordedMarker[] {
		return [...this.markers];
	}

	count(): number {
		return this.markers.length;
	}

	add(atMs: number = this.now()): number | null {
		if (this.markers.length >= MAX_RECORDING_MARKERS) {
			return null;
		}
		const marker = this.locate(atMs);
		if (!marker) {
			return null;
		}
		this.markers.push(marker);
		this.revision += 1;
		this.persist();
		return this.markers.length;
	}

	private locate(atMs: number): RecordedMarker | null {
		if (this.stoppedAtMs !== null && atMs >= this.stoppedAtMs) {
			return null;
		}
		const clock =
			[...this.segments].reverse().find((candidate) => candidate.startMs <= atMs) ??
			this.segments[0];
		if (!clock) {
			return null;
		}
		if (clock.pausedAtMs !== null && atMs >= clock.pausedAtMs) {
			return { segment: clock.segment, offsetSeconds: null };
		}
		return { segment: clock.segment, offsetSeconds: (atMs - clock.startMs) / 1_000 };
	}

	private persist(): void {
		const filePath = this.filePath;
		if (!filePath) {
			return;
		}
		const revision = this.revision;
		const payload = JSON.stringify({ markers: this.markers });
		void fs
			.mkdir(path.dirname(filePath), { recursive: true })
			.then(() => fs.writeFile(filePath, payload, "utf8"))
			.then(() => {
				if (revision > this.written) {
					this.written = revision;
				}
			})
			.catch(() => undefined);
	}
}
