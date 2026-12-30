const OFFSCREEN_URL = "offscreen.html";
const BAR_URL = "bar.html";
const RESULT_URL = "result.html";
const BADGE_COLOR = "#ef4444";

const IDLE_STATE = {
	status: "idle",
	source: null,
	tabId: null,
	startedAt: null,
	pausedAt: null,
	totalPausedMs: 0,
	hasAudio: false,
	barWindowId: null,
	lastSaved: null,
	error: null,
};

let state = { ...IDLE_STATE };
let loaded = false;

async function ensureLoaded() {
	if (loaded) return;
	const stored = await chrome.storage.session.get("wrState").catch(() => null);
	if (stored && stored.wrState) {
		state = { ...IDLE_STATE, ...stored.wrState };
	}
	loaded = true;
}

async function saveState() {
	await chrome.storage.session.set({ wrState: state });
	await chrome.action.setBadgeBackgroundColor({ color: BADGE_COLOR });
	const busy = state.status !== "idle" && state.status !== "error";
	await chrome.action.setBadgeText({ text: busy ? "REC" : "" });
}

function broadcastState() {
	chrome.runtime.sendMessage({ type: "wr-state-changed", state }).catch(() => {});
}

async function ensureOffscreenDocument() {
	const existing = await chrome.runtime.getContexts({
		contextTypes: ["OFFSCREEN_DOCUMENT"],
		documentUrls: [chrome.runtime.getURL(OFFSCREEN_URL)],
	});
	if (existing.length > 0) return;
	await chrome.offscreen.createDocument({
		url: OFFSCREEN_URL,
		reasons: ["USER_MEDIA"],
		justification: "Record the browser tab or screen with a MediaRecorder.",
	});
}

async function sendToOffscreen(payload) {
	await ensureOffscreenDocument();
	const message = { target: "offscreen", ...payload };
	try {
		return await chrome.runtime.sendMessage(message);
	} catch (error) {
		// A freshly created offscreen document can still be registering its listener.
		if (!/Receiving end does not exist|Could not establish connection/i.test(String(error?.message ?? error))) {
			throw error;
		}
		await new Promise((resolve) => setTimeout(resolve, 150));
		return chrome.runtime.sendMessage(message);
	}
}

async function openBarWindow() {
	if (state.barWindowId) {
		try {
			await chrome.windows.get(state.barWindowId);
			return state.barWindowId;
		} catch {
			state.barWindowId = null;
		}
	}
	const width = 480;
	const height = 86;
	let left;
	let top;
	try {
		const displays = await chrome.system.display.getInfo();
		const display = displays[0];
		if (display) {
			left = Math.round(display.workArea.left + (display.workArea.width - width) / 2);
			top = Math.round(display.workArea.top + display.workArea.height - height - 16);
		}
	} catch {
		// system.display unavailable: Chrome picks a spot for the popup.
	}
	const created = await chrome.windows.create({
		url: chrome.runtime.getURL(BAR_URL),
		type: "popup",
		width,
		height,
		focused: false,
		alwaysOnTop: true,
		...(left !== undefined && top !== undefined ? { left, top } : {}),
	});
	state.barWindowId = created.id ?? null;
	await saveState();
	return state.barWindowId;
}

async function closeBarWindow() {
	if (!state.barWindowId) return;
	const id = state.barWindowId;
	state.barWindowId = null;
	try {
		await chrome.windows.remove(id);
	} catch {
		// Closed by the user already.
	}
	await saveState();
}

async function startRecording({ source, streamId, tabId, audio, mic }) {
	if (state.status !== "idle" && state.status !== "error") {
		throw new Error("A recording is already running. Stop it first.");
	}
	state = {
		...IDLE_STATE,
		status: "starting",
		source,
		tabId: tabId ?? null,
		hasAudio: Boolean(audio),
		hasMic: Boolean(mic),
		lastSaved: state.lastSaved,
	};
	await saveState();
	broadcastState();
	try {
		const result = await sendToOffscreen({
			type: "wr-offscreen",
			action: "start",
			source,
			streamId,
			audio: Boolean(audio),
			mic: Boolean(mic),
		});
		// The offscreen page reports a failed getUserMedia with ok:false rather than
		// rejecting — surface it so callers can retry with a fresh stream ID.
		if (result && result.ok === false) {
			throw new Error(result.error || "Could not start the capture.");
		}
	} catch (error) {
		state = {
			...IDLE_STATE,
			status: "error",
			error: String(error?.message ?? error),
			lastSaved: state.lastSaved,
		};
		await saveState();
		broadcastState();
		throw error;
	}
}

async function stopRecording() {
	if (state.status !== "recording" && state.status !== "paused") return;
	state.status = "stopping";
	await saveState();
	broadcastState();
	await sendToOffscreen({ type: "wr-offscreen", action: "stop" }).catch(() => {});
}

async function cancelRecording() {
	// Always reset the visible state, even if the offscreen page is already gone.
	await sendToOffscreen({ type: "wr-offscreen", action: "cancel" }).catch(() => {});
	await closeBarWindow().catch(() => {});
	state = { ...IDLE_STATE, lastSaved: state.lastSaved };
	await saveState();
	broadcastState();
}

async function togglePause() {
	if (state.status === "recording") {
		state.status = "paused";
		state.pausedAt = Date.now();
		await saveState();
		broadcastState();
		await sendToOffscreen({ type: "wr-offscreen", action: "pause" }).catch(() => {});
	} else if (state.status === "paused") {
		if (state.pausedAt) state.totalPausedMs += Date.now() - state.pausedAt;
		state.pausedAt = null;
		state.status = "recording";
		await saveState();
		broadcastState();
		await sendToOffscreen({ type: "wr-offscreen", action: "resume" }).catch(() => {});
	}
}

async function handleOffscreenStarted(payload) {
	if (state.status !== "starting") return;
	state.status = "recording";
	state.startedAt = Number.isFinite(payload?.startedAt) ? payload.startedAt : Date.now();
	state.pausedAt = null;
	state.totalPausedMs = 0;
	await saveState();
	await openBarWindow().catch(() => {});
	broadcastState();
}

async function handleOffscreenSaved(payload) {
	const saved = {
		id: payload.id,
		filename: payload.filename,
		size: payload.size,
		durationSec: payload.durationSec,
		createdAt: payload.createdAt ?? Date.now(),
		source: state.source,
		mimeType: payload.mimeType,
	};
	state = { ...IDLE_STATE, lastSaved: saved };
	await saveState();
	await closeBarWindow();
	broadcastState();
	const url = chrome.runtime.getURL(`${RESULT_URL}?id=${encodeURIComponent(saved.id)}`);
	await chrome.tabs.create({ url, active: true });
}

async function handleOffscreenError(payload) {
	state = {
		...IDLE_STATE,
		status: "error",
		error: String(payload?.message ?? "Recording failed"),
		lastSaved: state.lastSaved,
	};
	await saveState();
	await closeBarWindow();
	broadcastState();
}

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
	if (!message || typeof message.type !== "string") return false;

	if (message.type === "wr-offscreen-started") {
		ensureLoaded()
			.then(() => handleOffscreenStarted(message))
			.catch(console.error);
		return false;
	}
	if (message.type === "wr-offscreen-saved") {
		ensureLoaded()
			.then(() => handleOffscreenSaved(message))
			.catch(console.error);
		return false;
	}
	if (message.type === "wr-offscreen-cancelled") {
		ensureLoaded()
			.then(async () => {
				await closeBarWindow();
				if (state.status !== "idle") {
					state = { ...IDLE_STATE, lastSaved: state.lastSaved };
					await saveState();
					broadcastState();
				}
			})
			.catch(console.error);
		return false;
	}
	if (message.type === "wr-offscreen-error") {
		ensureLoaded()
			.then(() => handleOffscreenError(message))
			.catch(console.error);
		return false;
	}
	if (message.type === "wr-get-state") {
		ensureLoaded()
			.then(() => sendResponse({ state }))
			.catch((error) => sendResponse({ state, error: String(error) }));
		return true;
	}
	if (message.type === "wr-prepare") {
		// Warm the offscreen document BEFORE a stream ID is issued: those IDs expire in
		// a few seconds and creating the document afterwards is a common cause of
		// "Error starting tab capture".
		(async () => {
			try {
				await ensureOffscreenDocument();
				sendResponse({ ok: true });
			} catch (error) {
				sendResponse({ ok: false, error: String(error?.message ?? error) });
			}
		})();
		return true;
	}
	if (message.type === "wr-start-tab") {
		(async () => {
			await ensureLoaded();
			try {
				await ensureOffscreenDocument();
				const tab = await chrome.tabs.get(message.tabId).catch(() => null);
				if (!tab) throw new Error("The tab to record is gone. Open the tab and try again.");
				const url = String(tab.url ?? tab.pendingUrl ?? "");
				const blocked =
					/^(chrome|edge|brave|about|devtools|view-source|chrome-extension|moz-extension|extension):/i.test(url) ||
					url.startsWith("https://chromewebstore.google.com") ||
					url.startsWith("https://chrome.google.com/webstore") ||
					url.startsWith("https://microsoftedge.microsoft.com/addons");
				if (blocked) {
					throw new Error(
						"This page cannot be recorded by the browser. Switch to a normal website tab and try again.",
					);
				}
				// tabCapture needs the tab to be the active one in its window.
				if (!tab.active) await chrome.tabs.update(message.tabId, { active: true }).catch(() => {});
				// getMediaStreamId is single-use: request a fresh ID for each attempt.
				const attempt = async (withAudio) => {
					const streamId = await chrome.tabCapture.getMediaStreamId({
						targetTabId: message.tabId,
					});
					await startRecording({
						source: "tab",
						streamId,
						tabId: message.tabId,
						audio: withAudio,
						mic: message.mic,
					});
				};
				try {
					await attempt(message.audio);
				} catch (first) {
					// Chrome can refuse tab audio on some builds/tabs ("Error starting tab capture"),
					// and row: a failed attempt leaves partial state — reset, wait, then try again with
					// a new stream ID, video-only if audio was requested.
					await chrome.runtime
						.sendMessage({ target: "offscreen", action: "reset" })
						.catch(() => {});
					await new Promise((resolve) => setTimeout(resolve, 200));
					if (message.audio) {
						try {
							await attempt(false);
						} catch {
							throw first;
						}
					} else {
						await attempt(false);
					}
				}
				sendResponse({ ok: true });
			} catch (error) {
				sendResponse({ ok: false, error: String(error?.message ?? error) });
			}
		})();
		return true;
	}
	if (message.type === "wr-start-screen") {
		(async () => {
			await ensureLoaded();
			try {
				await ensureOffscreenDocument();
				await startRecording({
					source: "screen",
					streamId: message.streamId,
					tabId: message.tabId ?? null,
					audio: message.audio,
					mic: message.mic,
				});
				sendResponse({ ok: true });
			} catch (error) {
				// A refused system-audio constraint must not lose the screen take: reset the
				// recorder and retry video-only before reporting an error.
				if (message.audio) {
					try {
						await chrome.runtime
							.sendMessage({ target: "offscreen", action: "reset" })
							.catch(() => {});
						await new Promise((resolve) => setTimeout(resolve, 150));
						await startRecording({
							source: "screen",
							streamId: message.streamId,
							tabId: message.tabId ?? null,
							audio: false,
							mic: message.mic,
						});
						sendResponse({ ok: true });
						return;
					} catch (retryError) {
						sendResponse({
							ok: false,
							error: String(retryError?.message ?? retryError),
						});
						return;
					}
				}
				sendResponse({ ok: false, error: String(error?.message ?? error) });
			}
		})();
		return true;
	}
	if (message.type === "wr-control") {
		(async () => {
			await ensureLoaded();
			if (message.action === "stop") await stopRecording();
			else if (message.action === "pause" || message.action === "resume") await togglePause();
			else if (message.action === "cancel") await cancelRecording();
			sendResponse({ ok: true });
		})().catch((error) => sendResponse({ ok: false, error: String(error) }));
		return true;
	}
	if (message.type === "wr-dismiss-error") {
		(async () => {
			await ensureLoaded();
			if (state.status === "error") {
				state = { ...IDLE_STATE, lastSaved: state.lastSaved };
				await saveState();
				broadcastState();
			}
			sendResponse({ ok: true });
		})();
		return true;
	}
	return false;
});

chrome.windows.onRemoved.addListener((windowId) => {
	if (state.barWindowId === windowId) {
		state.barWindowId = null;
		ensureLoaded()
			.then(() => saveState())
			.catch(() => {});
	}
});

ensureLoaded().catch(() => {});
