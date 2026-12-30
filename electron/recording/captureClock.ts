// Adapted from Cap's capture_clock: device audio clocks drift from the
// capture clock, so timestamps outside the capture window are rebased onto
// the observed times instead of being trusted blindly.

export const MAX_CAPTURE_CLOCK_SKEW_MS = 5_000;

interface Anchor {
	sourceSeconds: number;
	mappedMs: number;
}

export class CaptureClock {
	private anchor: Anchor | null = null;

	constructor(private readonly referenceMs: number) {}

	timestamp(capturedMs: number, observedMs: number, bufferDurationMs = 0): number {
		const sourceSeconds = (capturedMs - this.referenceMs) / 1_000;
		const observedSeconds = (observedMs - this.referenceMs) / 1_000;

		if (this.anchor) {
			const elapsed = sourceSeconds - this.anchor.sourceSeconds;
			if (elapsed >= 0) {
				const mapped = this.anchor.mappedMs + elapsed * 1_000;
				if (Math.abs(mapped - observedMs) <= MAX_CAPTURE_CLOCK_SKEW_MS) {
					return mapped;
				}
			}
		} else if (Math.abs(sourceSeconds - observedSeconds) <= MAX_CAPTURE_CLOCK_SKEW_MS / 1_000) {
			return capturedMs;
		}

		const mapped = observedMs - bufferDurationMs;
		this.anchor = { sourceSeconds, mappedMs: mapped };
		return mapped;
	}
}
