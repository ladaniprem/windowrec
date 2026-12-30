// @vitest-environment jsdom
// The Transcript panel's Transcribe button sits beside the language list. Without
// auto-transcription it is the only way a first transcript gets made, so it reads
// "Transcribe" until a transcript exists and "Regenerate" after. While a
// transcription runs it stays focusable and hoverable so its tooltip still opens:
// a natively disabled button takes neither, which is what `aria-disabled` is for.

import "@testing-library/jest-dom";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const transcription = vi.hoisted(() => ({
	status: "idle" as "idle" | "running",
	request: vi.fn(),
}));

vi.mock("@/lib/ai-edition/store/transcriptionStore", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/lib/ai-edition/store/transcriptionStore")>();
	return {
		...actual,
		useAssetTranscriptions: () => ({
			"asset-1": { assetId: "asset-1", status: transcription.status },
		}),
		useTranscriptionStore: (select: (state: { request: unknown }) => unknown) =>
			select({ request: transcription.request }),
	};
});

// An echoing translator: the assertions read against keys, not prose that drifts with copy edits.
vi.mock("@/contexts/I18nContext", () => ({
	useI18n: () => ({ locale: "en", setLocale: vi.fn() }),
	useScopedT: () => (key: string) => key,
}));

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() } }));

import { TooltipProvider } from "@/components/ui/tooltip";
import { assetSchema, createEmptyDocument } from "@/lib/ai-edition/schema";
import { useProjectStore } from "@/lib/ai-edition/store/projectStore";
import { MediaStage } from "./MediaStage";

class StubResizeObserver {
	observe = vi.fn();
	unobserve = vi.fn();
	disconnect = vi.fn();
}

beforeEach(() => {
	vi.stubGlobal("ResizeObserver", StubResizeObserver);
	transcription.status = "idle";
	transcription.request.mockClear();
	const document = createEmptyDocument({ projectId: "p", title: "t" });
	useProjectStore.setState({
		projectId: "p",
		document: {
			...document,
			assets: [assetSchema.parse({ id: "asset-1", label: "take", originalPath: "/rec/take.mp4" })],
		},
	});
});

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	useProjectStore.setState({ document: null });
});

async function openDetail(buttonName: string) {
	render(
		<TooltipProvider>
			<MediaStage onAddToTimeline={vi.fn(async () => undefined)} />
		</TooltipProvider>,
	);
	fireEvent.click(await screen.findByRole("button", { name: /take/ }));
	return screen.findByRole("button", { name: buttonName });
}

describe("MediaStage Transcribe button", () => {
	it("reads Transcribe with no transcript, and asks for a transcription", async () => {
		const transcribe = await openDetail("mediaStage.transcribe");
		expect(transcribe).not.toHaveAttribute("title");
		// A keyboard focus: one the mouse gave opens no tooltip.
		fireEvent.keyDown(window, { key: "Tab" });
		act(() => transcribe.focus());
		expect((await screen.findByRole("tooltip")).textContent).toBe("mediaStage.transcribeTip");
		fireEvent.click(transcribe);
		await vi.waitFor(() => expect(transcription.request).toHaveBeenCalledWith("asset-1", "auto"));
	});

	it("reads Regenerate once a transcript exists", async () => {
		const document = useProjectStore.getState().document;
		if (!document) throw new Error("no document");
		useProjectStore.setState({
			document: {
				...document,
				transcripts: [
					{
						assetId: "asset-1",
						language: "en",
						segments: [{ startSec: 0, endSec: 1, text: "hello", wordIds: [] }],
						words: [],
					} as never,
				],
			},
		});
		const regenerate = await openDetail("mediaStage.regenerate");
		fireEvent.keyDown(window, { key: "Tab" });
		act(() => regenerate.focus());
		expect((await screen.findByRole("tooltip")).textContent).toBe("mediaStage.regenerateTip");
		fireEvent.click(regenerate);
		await vi.waitFor(() => expect(transcription.request).toHaveBeenCalledWith("asset-1", "auto"));
	});

	it("stays focusable and keeps its tooltip while a transcription runs, and fires nothing", async () => {
		transcription.status = "running";
		const transcribe = await openDetail("mediaStage.transcribe");

		// Greyed and announced as disabled, but not natively disabled.
		expect(transcribe).toHaveAttribute("aria-disabled", "true");
		expect(transcribe).not.toBeDisabled();
		expect(transcribe).toHaveStyle({ opacity: "0.6", cursor: "not-allowed" });
		expect(transcribe.querySelector("svg")).toHaveClass("animate-spin");

		// A keyboard focus: one the mouse gave opens no tooltip.
		fireEvent.keyDown(window, { key: "Tab" });
		act(() => transcribe.focus());
		expect(transcribe).toHaveFocus();
		expect((await screen.findByRole("tooltip")).textContent).toBe("mediaStage.transcribeTip");

		fireEvent.click(transcribe);
		expect(transcription.request).not.toHaveBeenCalled();
	});

	it("offers no transcription for a still image, which has no sound", async () => {
		const document = useProjectStore.getState().document;
		if (!document) throw new Error("no document");
		useProjectStore.setState({
			document: {
				...document,
				assets: [
					assetSchema.parse({
						id: "asset-1",
						label: "logo",
						originalPath: "/rec/stills/logo_1a2b3c4d_5000.still.mp4",
					}),
				],
			},
		});
		render(
			<TooltipProvider>
				<MediaStage onAddToTimeline={vi.fn(async () => undefined)} />
			</TooltipProvider>,
		);
		fireEvent.click(await screen.findByRole("button", { name: /logo/ }));
		expect(await screen.findByText("mediaStage.addToTimeline")).toBeInTheDocument();
		expect(screen.queryByRole("button", { name: "mediaStage.transcribe" })).toBeNull();
		expect(screen.queryByRole("button", { name: "mediaStage.regenerate" })).toBeNull();
		expect(screen.queryByText("mediaStage.namesAndTerms")).toBeNull();
	});
});
