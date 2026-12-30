// @vitest-environment jsdom
import "@testing-library/jest-dom";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { I18nProvider } from "@/contexts/I18nContext";
import { useTranscriptionStore } from "@/lib/ai-edition/store/transcriptionStore";
import { loadUserPreferences, saveUserPreferences } from "@/lib/userPreferences";
import { TranscriptionSettings } from "./TranscriptionSettings";

function renderSection() {
	return render(
		<I18nProvider>
			<TranscriptionSettings />
		</I18nProvider>,
	);
}

describe("TranscriptionSettings", () => {
	afterEach(() => {
		cleanup();
		useTranscriptionStore.setState({ autoTranscribe: false });
		localStorage.clear();
	});

	it("shows automatic transcription off by default", () => {
		renderSection();
		expect(screen.getByTestId("auto-transcribe-toggle")).toHaveAttribute("aria-pressed", "false");
	});

	it("reflects the store's value", () => {
		useTranscriptionStore.setState({ autoTranscribe: true });
		renderSection();
		expect(screen.getByTestId("auto-transcribe-toggle")).toHaveAttribute("aria-pressed", "true");
	});

	it("turns it on and saves the choice", () => {
		renderSection();
		fireEvent.click(screen.getByTestId("auto-transcribe-toggle"));
		expect(screen.getByTestId("auto-transcribe-toggle")).toHaveAttribute("aria-pressed", "true");
		expect(useTranscriptionStore.getState().autoTranscribe).toBe(true);
		expect(loadUserPreferences().autoTranscribe).toBe(true);
	});

	it("turns it back off and saves the choice", () => {
		// Saved as on too, so the check below cannot pass on the default alone.
		saveUserPreferences({ autoTranscribe: true });
		useTranscriptionStore.setState({ autoTranscribe: true });
		renderSection();
		fireEvent.click(screen.getByTestId("auto-transcribe-toggle"));
		expect(screen.getByTestId("auto-transcribe-toggle")).toHaveAttribute("aria-pressed", "false");
		expect(useTranscriptionStore.getState().autoTranscribe).toBe(false);
		expect(loadUserPreferences().autoTranscribe).toBe(false);
	});
});
