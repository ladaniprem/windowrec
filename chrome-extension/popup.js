import { DEEP_LINKS, LANDING_URL, MCP_GUIDE_URL, MCP_URL, openDeepLink } from "./links.js";

const statusCard = document.getElementById("statusCard");
const badge = document.getElementById("badge");
const statusText = document.getElementById("statusText");
const statusHint = document.getElementById("statusHint");
const timer = document.getElementById("timer");
const statusActions = document.getElementById("statusActions");
const choices = document.getElementById("choices");
const pauseBtn = document.getElementById("pauseBtn");
const stopBtn = document.getElementById("stopBtn");
const cancelBtn = document.getElementById("cancelBtn");
const micAudio = document.getElementById("micAudio");
const recordTabBtn = document.getElementById("recordTabBtn");
const recordScreenBtn = document.getElementById("recordScreenBtn");
const tabAudio = document.getElementById("tabAudio");
const lastSection = document.getElementById("lastSection");
const openLastBtn = document.getElementById("openLastBtn");
const openAppBtn = document.getElementById("openAppBtn");
const downloadLink = document.getElementById("downloadLink");
const fallbackDownloadLink = document.getElementById("fallbackDownloadLink");
const mcpGuideLink = document.getElementById("mcpGuideLink");
const mcpUrl = document.getElementById("mcpUrl");
const copyMcpBtn = document.getElementById("copyMcpBtn");
const openMcpBtn = document.getElementById("openMcpBtn");
const appFallback = document.getElementById("appFallback");

let activeTabId = null;
let current = null;
let lastSaved = null;
let fallbackTimer = null;

if (downloadLink) downloadLink.href = LANDING_URL;
if (fallbackDownloadLink) fallbackDownloadLink.href = LANDING_URL;
if (mcpGuideLink) mcpGuideLink.href = MCP_GUIDE_URL;
if (mcpUrl) mcpUrl.textContent = MCP_URL;

function pad(n) {
	return String(n).padStart(2, "0");
}

function formatElapsed(ms) {
	const total = Math.max(0, Math.floor(ms / 1000));
	const hours = Math.floor(total / 3600);
	const minutes = Math.floor((total % 3600) / 60);
	const seconds = total % 60;
	return hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${pad(minutes)}:${pad(seconds)}`;
}

function elapsedMs(state) {
	if (!state || !state.startedAt) return 0;
	const end = state.status === "paused" && state.pausedAt ? state.pausedAt : Date.now();
	return end - state.startedAt - (state.totalPausedMs || 0);
}

const BADGE_LABELS = {
	idle: "Ready",
	starting: "Starting",
	recording: "Recording",
	paused: "Paused",
	stopping: "Saving",
	error: "Error",
};

function render(state) {
	current = state;
	if (!state) return;
	const status = state.status || "idle";
	statusCard.dataset.status = status;
	if (badge) {
		badge.dataset.status = status;
		badge.textContent = BADGE_LABELS[status] || "Ready";
	}
	const busy =
		status === "recording" || status === "paused" || status === "starting" || status === "stopping";
	choices.hidden = status !== "idle" && status !== "error";
	statusActions.hidden = !(status === "recording" || status === "paused" || status === "starting");
	timer.hidden = !(status === "recording" || status === "paused" || status === "stopping");
	pauseBtn.textContent = status === "paused" ? "Resume" : "Pause";
	pauseBtn.disabled = status !== "recording" && status !== "paused";
	stopBtn.disabled = status !== "recording" && status !== "paused";

	if (status === "recording") {
		statusText.textContent = "Recording";
		statusHint.textContent =
			state.source === "tab"
				? "Recording this tab. Use the floating WindowRec bar to pause or stop."
				: "Recording the screen or window. Use the floating WindowRec bar to pause or stop.";
	} else if (status === "paused") {
		statusText.textContent = "Paused";
		statusHint.textContent = "Recording is paused. Resume or stop from the bar.";
	} else if (status === "starting") {
		statusText.textContent = "Starting…";
		statusHint.textContent =
			"Waiting for the capture to start. Keep this page open if a picker appears.";
	} else if (status === "stopping") {
		statusText.textContent = "Saving…";
		statusHint.textContent = "Finishing the recording and preparing the preview.";
	} else if (status === "error") {
		statusText.textContent = "Could not record";
		statusHint.textContent = state.error || "Something went wrong. Try again.";
	} else {
		statusText.textContent = "Ready to record";
		statusHint.textContent = "Pick what to record. The recording bar floats on screen.";
	}
	timer.textContent = formatElapsed(elapsedMs(state));

	if (state.lastSaved && state.lastSaved.id) {
		lastSaved = state.lastSaved;
		lastSection.hidden = false;
	} else if (!busy) {
		lastSaved = null;
		lastSection.hidden = true;
	}
}

async function refresh() {
	try {
		const response = await chrome.runtime.sendMessage({ type: "wr-get-state" });
		if (response && response.state) render(response.state);
	} catch {
		// worker asleep; retry on next tick
	}
}

chrome.runtime.onMessage.addListener((message) => {
	if (message && message.type === "wr-state-changed" && message.state) render(message.state);
});

recordTabBtn.addEventListener("click", async () => {
	// Re-query the active tab at click time: the tab selected when the popup opened may
	// have changed, and tabCapture only works on the tab the user is actually looking at.
	let tabId = activeTabId;
	try {
		const [tab] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
		if (tab?.id != null) tabId = tab.id;
	} catch {
		// Keep the tab captured when the popup opened.
	}
	if (tabId == null) return;
	recordTabBtn.disabled = true;
	try {
		const response = await chrome.runtime.sendMessage({
			type: "wr-start-tab",
			tabId,
			audio: tabAudio.checked,
			mic: Boolean(micAudio?.checked),
		});
		if (!response?.ok) {
			const errorText = String(response?.error || "");
			if (/tab capture/i.test(errorText)) {
				// tabCapture is refused on this browser/tab: fall back to the browser's own
				// tab picker (desktopCapture "tab" source), which works without tabCapture.
				const url = chrome.runtime.getURL(
					`picker.html?tabId=${tabId}&mode=tab`,
				);
				await chrome.tabs.create({ url, active: true });
				window.close();
				return;
			}
			statusCard.dataset.status = "error";
			statusText.textContent = "Could not record";
			statusHint.textContent = response?.error || "The tab could not be captured.";
		}
	} catch (error) {
		statusCard.dataset.status = "error";
		statusText.textContent = "Could not record";
		statusHint.textContent = String(error?.message ?? error);
	} finally {
		recordTabBtn.disabled = false;
		await refresh();
	}
});

recordScreenBtn.addEventListener("click", async () => {
	const url = chrome.runtime.getURL(
		`picker.html${activeTabId != null ? `?tabId=${activeTabId}` : ""}`,
	);
	await chrome.tabs.create({ url, active: true });
	window.close();
});

pauseBtn.addEventListener("click", async () => {
	if (!current) return;
	const action = current.status === "paused" ? "resume" : "pause";
	await chrome.runtime.sendMessage({ type: "wr-control", action }).catch(() => {});
	await refresh();
});

stopBtn.addEventListener("click", async () => {
	await chrome.runtime.sendMessage({ type: "wr-control", action: "stop" }).catch(() => {});
	await refresh();
});

cancelBtn?.addEventListener("click", async () => {
	await chrome.runtime.sendMessage({ type: "wr-control", action: "cancel" }).catch(() => {});
	await refresh();
});

openLastBtn.addEventListener("click", () => {
	if (!lastSaved) return;
	const url = chrome.runtime.getURL(`result.html?id=${encodeURIComponent(lastSaved.id)}`);
	chrome.tabs.create({ url, active: true });
});

/** Hand off to the desktop app; if the protocol goes nowhere (app not installed), point at
 *  the landing page so the user can download it. */
function handOff(deepLink) {
	if (appFallback) appFallback.hidden = false;
	openDeepLink(deepLink);
	if (fallbackTimer) clearTimeout(fallbackTimer);
	fallbackTimer = setTimeout(() => {
		// If WindowRec had handled the link, the popup has usually lost focus already.
		if (document.hasFocus() && appFallback) appFallback.hidden = false;
	}, 1200);
}

openAppBtn.addEventListener("click", () => {
	handOff(DEEP_LINKS.open);
});

// Show the MCP connect steps inline. Never fire `windowrec://` from the popup for this:
// Chrome's external-protocol dialog renders as a huge blank panel and bloats the popup.
openMcpBtn.addEventListener("click", () => {
	const steps = document.getElementById("mcpSteps");
	if (!steps) return;
	const open = steps.hidden;
	steps.hidden = !open;
	openMcpBtn.setAttribute("aria-expanded", String(open));
	openMcpBtn.textContent = open ? "Hide steps" : "How to connect";
});

// Links open in a normal tab, then the popup closes (no oversized popup shell).
for (const link of [mcpGuideLink, document.getElementById("downloadLink"), document.getElementById("fallbackDownloadLink")]) {
	if (!link?.href || link.href.endsWith("#")) continue;
	link.addEventListener("click", (event) => {
		event.preventDefault();
		const url = link.href;
		chrome.tabs.create({ url, active: true }).finally(() => window.close());
	});
}

copyMcpBtn.addEventListener("click", async () => {
	try {
		await navigator.clipboard.writeText(MCP_URL);
		copyMcpBtn.textContent = "Copied";
		setTimeout(() => {
			copyMcpBtn.textContent = "Copy";
		}, 1400);
	} catch {
		copyMcpBtn.textContent = "Select the URL to copy";
	}
});

setInterval(() => {
	if (current) timer.textContent = formatElapsed(elapsedMs(current));
}, 250);
setInterval(refresh, 1500);

(async () => {
	try {
		const tabs = await chrome.tabs.query({ active: true, currentWindow: true });
		activeTabId = tabs[0]?.id ?? null;
	} catch {
		activeTabId = null;
	}
	await refresh();
})();

// Warm the offscreen recorder page now so the stream ID is issued right before capture.
chrome.runtime.sendMessage({ type: "wr-prepare" }).catch(() => {});

// Recording options (tab audio / microphone) are remembered between opens.
chrome.storage?.local?.get({ wrTabAudio: true, wrMicAudio: false }).then((prefs) => {
	if (tabAudio) tabAudio.checked = prefs.wrTabAudio !== false;
	if (micAudio) micAudio.checked = Boolean(prefs.wrMicAudio);
}).catch(() => {});
tabAudio?.addEventListener("change", () => {
	chrome.storage?.local?.set({ wrTabAudio: tabAudio.checked }).catch(() => {});
});
micAudio?.addEventListener("change", async () => {
	chrome.storage?.local?.set({ wrMicAudio: micAudio.checked }).catch(() => {});
	if (!micAudio.checked) return;
	try {
		// Ask for microphone permission now — the offscreen recorder cannot show a prompt.
		const probe = await navigator.mediaDevices.getUserMedia({ audio: true });
		for (const track of probe.getTracks()) track.stop();
	} catch (error) {
		micAudio.checked = false;
		chrome.storage?.local?.set({ wrMicAudio: false }).catch(() => {});
		if (statusHint) {
			const reason = error?.name === "NotAllowedError" ? "access was blocked" : error?.message || "no microphone found";
			statusHint.textContent = `Could not open the microphone (${reason}). Allow microphone access for WindowRec in the browser, then tick the box again.`;
		}
	}
});
