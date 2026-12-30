// Adapted from Cap's audio-only source: the display track is a timed
// stand-in, so pause/stop/recovery treat an audio take like any other
// recording while no video is captured.

export const AUDIO_ONLY_CANVAS_WIDTH = 640;
export const AUDIO_ONLY_CANVAS_HEIGHT = 360;
export const AUDIO_ONLY_CANVAS_FPS = 1;
export const AUDIO_ONLY_CLOCK_TICK_MS = 100;

export interface AudioOnlyCanvas {
	width: number;
	height: number;
	fps: number;
	tickMs: number;
}

export function audioOnlyCanvas(): AudioOnlyCanvas {
	return {
		width: AUDIO_ONLY_CANVAS_WIDTH,
		height: AUDIO_ONLY_CANVAS_HEIGHT,
		fps: AUDIO_ONLY_CANVAS_FPS,
		tickMs: AUDIO_ONLY_CLOCK_TICK_MS,
	};
}

export interface AudioOnlyRequest {
	sourceType: "audio";
	outputPath: string;
	captureMic: boolean;
	captureSystemAudio: boolean;
}

export function isAudioOnlyRequest(candidate: unknown): candidate is AudioOnlyRequest {
	if (!candidate || typeof candidate !== "object") {
		return false;
	}
	const value = candidate as Partial<AudioOnlyRequest>;
	return value.sourceType === "audio" && typeof value.outputPath === "string";
}

export function audioOnlyStandInDurationMs(firstTickMs: number, lastTickMs: number): number {
	if (!Number.isFinite(firstTickMs) || !Number.isFinite(lastTickMs)) {
		return 0;
	}
	return Math.max(0, lastTickMs - firstTickMs);
}
