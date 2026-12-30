/**
 * Screen-recording compression budget.
 *
 * 0.12 bits per pixel per frame is a screen-tuned budget: static desktop pixels
 * cost almost nothing under hardware VBR, and text stays crisp at 1080p60 on
 * ~15 Mb/s instead of the old 30.6 Mb/s fixed rate. The resolution caps match
 * what the native Windows WGC encoder has always used (45 / 28 / 18 Mb/s), so
 * the browser path is never larger than the native one at the same frame size.
 */
export const RECORDING_BITS_PER_PIXEL = 0.12;
export const RECORDING_MIN_BITRATE = 2_000_000;

export const RECORDING_BITRATE_4K = 45_000_000;
export const RECORDING_BITRATE_QHD = 28_000_000;
export const RECORDING_BITRATE_BASE = 18_000_000;

const FOUR_K_PIXELS = 3840 * 2160;
const QHD_PIXELS = 2560 * 1440;

export function recordingBitrateCap(width: number, height: number): number {
	const pixels = Math.max(0, width) * Math.max(0, height);
	if (pixels >= FOUR_K_PIXELS) return RECORDING_BITRATE_4K;
	if (pixels >= QHD_PIXELS) return RECORDING_BITRATE_QHD;
	return RECORDING_BITRATE_BASE;
}

/**
 * Bitrate for a screen recording of the delivered frame size and frame rate.
 * The same quality knee as export, capped by the native encoder's per-resolution
 * budgets, and floored for tiny captures.
 */
export function recordingBitrateFor(width: number, height: number, frameRate = 60): number {
	const fps = Number.isFinite(frameRate) && frameRate > 0 ? frameRate : 60;
	const cap = recordingBitrateCap(width, height);
	const knee = Math.round(
		Math.max(0, width) * Math.max(0, height) * fps * RECORDING_BITS_PER_PIXEL,
	);
	return Math.max(RECORDING_MIN_BITRATE, Math.min(cap, knee));
}
