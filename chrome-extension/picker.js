const chooseBtn = document.getElementById("chooseBtn");
const hint = document.getElementById("hint");
const systemAudio = document.getElementById("systemAudio");
const micAudio = document.getElementById("micAudio");
micAudio?.addEventListener("change", async () => {
	if (!micAudio.checked) return;
	try {
		// Ask for the microphone while this visible page can show the browser prompt;
		// the offscreen recorder has no UI for it.
		const probe = await navigator.mediaDevices.getUserMedia({ audio: true });
		for (const track of probe.getTracks()) track.stop();
	} catch (error) {
		micAudio.checked = false;
		const reason =
			error?.name === "NotAllowedError" ? "access was blocked" : error?.message || "no microphone found";
		setHint(`Microphone could not be opened (${reason}).`, true);
	}
});

const params = new URLSearchParams(location.search);
const initiatorTabId = params.get("tabId") ? Number(params.get("tabId")) : null;
// Fallback mode for browsers where tabCapture is refused: pick a tab in the browser's
// own picker (desktopCapture "tab" source) and capture it through the desktop pipeline.
const pickerMode = params.get("mode") === "tab" ? "tab" : "screen";

function setHint(text, isError = false) {
	hint.textContent = text;
	hint.style.color = isError ? "#f87171" : "";
}

chooseBtn.addEventListener("click", async () => {
	chooseBtn.disabled = true;
	setHint("Pick a screen or window in the browser dialog…");
	let tabs = [];
	try {
		tabs = await chrome.tabs.query({ active: true, currentWindow: true });
	} catch {
		tabs = [];
	}
	const targetTab = tabs[0];
	// The desktop stream ID expires quickly: have the offscreen recorder ready first.
	await chrome.runtime.sendMessage({ type: "wr-prepare" }).catch(() => {});
	const sources = pickerMode === "tab" ? ["tab"] : ["screen", "window"];
	chrome.desktopCapture.chooseDesktopMedia(sources, targetTab, async (streamId) => {
		if (!streamId) {
			setHint("Nothing was chosen. Click the button to try again.", true);
			chooseBtn.disabled = false;
			return;
		}
		setHint("Starting capture…");
		try {
			const response = await chrome.runtime.sendMessage({
				type: "wr-start-screen",
				streamId,
				tabId: initiatorTabId,
				audio: systemAudio.checked,
				mic: Boolean(micAudio?.checked),
			});
			if (!response?.ok) {
				setHint(response?.error || "The capture could not start.", true);
				chooseBtn.disabled = false;
				return;
			}
			setHint("Recording started — use the floating WindowRec bar to pause or stop.");
			setTimeout(() => window.close(), 700);
		} catch (error) {
			setHint(String(error?.message ?? error), true);
			chooseBtn.disabled = false;
		}
	});
});

chrome.runtime.sendMessage({ type: "wr-prepare" }).catch(() => {});
