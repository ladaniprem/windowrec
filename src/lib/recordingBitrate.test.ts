import { describe, expect, it } from "vitest";
import {
	RECORDING_BITRATE_4K,
	RECORDING_MIN_BITRATE,
	recordingBitrateFor,
} from "./recordingBitrate";

describe("recordingBitrateFor", () => {
	it("uses the screen-tuned budget instead of the old 31 Mb/s browser rate at 1080p60", () => {
		const bitrate = recordingBitrateFor(1920, 1080, 60);
		expect(bitrate).toBe(14_929_920);
		expect(bitrate).toBeLessThan(30_600_000);
	});

	it("scales with the delivered frame rate", () => {
		expect(recordingBitrateFor(1920, 1080, 30)).toBe(7_464_960);
		expect(recordingBitrateFor(1920, 1080, 24)).toBe(5_971_968);
	});

	it("caps larger frames at the native encoder budgets", () => {
		expect(recordingBitrateFor(2560, 1440, 60)).toBe(26_542_080);
		expect(recordingBitrateFor(3840, 2160, 60)).toBe(RECORDING_BITRATE_4K);
		expect(recordingBitrateFor(3840, 2160, 30)).toBe(29_859_840);
	});

	it("floors tiny captures and tolerates invalid frame rates", () => {
		expect(recordingBitrateFor(640, 480, 30)).toBe(RECORDING_MIN_BITRATE);
		expect(recordingBitrateFor(1920, 1080, 0)).toBe(14_929_920);
		expect(recordingBitrateFor(1920, 1080, Number.NaN)).toBe(14_929_920);
	});

	it("cuts a 5-hour 1080p60 take from about 69 GB to about 34 GB", () => {
		const fiveHours = 5 * 60 * 60;
		const oldBytes = (30_600_000 / 8) * fiveHours;
		const newBytes = (recordingBitrateFor(1920, 1080, 60) / 8) * fiveHours;
		expect(Math.round(oldBytes / 1_000_000_000)).toBe(69);
		expect(Math.round(newBytes / 1_000_000_000)).toBe(34);
		expect(newBytes).toBeLessThan(oldBytes * 0.5);
	});
});
