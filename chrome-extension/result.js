import { DEEP_LINKS, LANDING_URL, MCP_URL, openDeepLink } from "./links.js";

const DB_NAME = "windowrec";
const STORE_NAME = "recordings";

const subtitle = document.getElementById("subtitle");
const preview = document.getElementById("preview");
const emptyMessage = document.getElementById("emptyMessage");
const details = document.getElementById("details");
const metaSource = document.getElementById("metaSource");
const metaDuration = document.getElementById("metaDuration");
const metaSize = document.getElementById("metaSize");
const filenameInput = document.getElementById("filenameInput");
const openInAppBtn = document.getElementById("openInAppBtn");
const openInAppLabel = document.getElementById("openInAppLabel");
const saveBtn = document.getElementById("saveBtn");
const deleteBtn = document.getElementById("deleteBtn");
const recordAgainBtn = document.getElementById("recordAgainBtn");
const handoffNote = document.getElementById("handoffNote");
const handoffFallback = document.getElementById("handoffFallback");
const downloadFallbackLink = document.getElementById("downloadFallbackLink");
const downloadLink = document.getElementById("downloadLink");
const openMcpBtn = document.getElementById("openMcpBtn");
const mcpUrl = document.getElementById("mcpUrl");

const params = new URLSearchParams(location.search);
const recordingId = params.get("id");

let recording = null;
let objectUrl = null;
let fallbackTimer = null;

if (downloadFallbackLink) downloadFallbackLink.href = LANDING_URL;
if (downloadLink) downloadLink.href = LANDING_URL;
if (mcpUrl) mcpUrl.textContent = MCP_URL;

function openDb() {
	return new Promise((resolve, reject) => {
		const request = indexedDB.open(DB_NAME, 1);
		request.onupgradeneeded = () => {
			const db = request.result;
			if (!db.objectStoreNames.contains(STORE_NAME)) {
				db.createObjectStore(STORE_NAME, { keyPath: "id" });
			}
		};
		request.onsuccess = () => resolve(request.result);
		request.onerror = () => reject(request.error);
	});
}

async function readRecording(id) {
	const db = await openDb();
	try {
		return await new Promise((resolve, reject) => {
			const tx = db.transaction(STORE_NAME, "readonly");
			const request = tx.objectStore(STORE_NAME).get(id);
			request.onsuccess = () => resolve(request.result ?? null);
			request.onerror = () => reject(request.error);
		});
	} finally {
		db.close();
	}
}

async function deleteRecording(id) {
	const db = await openDb();
	try {
		await new Promise((resolve, reject) => {
			const tx = db.transaction(STORE_NAME, "readwrite");
			tx.objectStore(STORE_NAME).delete(id);
			tx.oncomplete = () => resolve();
			tx.onerror = () => reject(tx.error);
		});
	} finally {
		db.close();
	}
}

function formatDuration(sec) {
	const total = Math.max(0, Math.round(sec || 0));
	const m = Math.floor(total / 60);
	const s = total % 60;
	return `${m}:${String(s).padStart(2, "0")}`;
}

function formatBytes(bytes) {
	if (!Number.isFinite(bytes) || bytes <= 0) return "0 KB";
	if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
	return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function sanitizeFileName(name) {
	const trimmed = String(name || "")
		.trim()
		.replace(/[\\/:*?"<>|]/g, "-");
	if (!trimmed) return "windowrec-recording.webm";
	return trimmed.toLowerCase().endsWith(".webm") ? trimmed : `${trimmed}.webm`;
}

function showEmpty(message) {
	subtitle.textContent = "No recording found";
	emptyMessage.hidden = false;
	emptyMessage.textContent = message;
	preview.hidden = true;
	details.hidden = true;
}

function showRecording(record) {
	recording = record;
	subtitle.textContent = `Recorded ${new Date(record.createdAt).toLocaleString()}`;
	objectUrl = URL.createObjectURL(record.blob);
	preview.src = objectUrl;
	filenameInput.value = record.filename || "windowrec-recording.webm";
	metaSource.textContent = record.source === "tab" ? "Browser tab" : "Screen or window";
	metaDuration.textContent = formatDuration(record.durationSec);
	metaSize.textContent = formatBytes(record.size ?? record.blob?.size ?? 0);
	details.hidden = false;
}

function clickDownload(url, filename) {
	const link = document.createElement("a");
	link.href = url;
	link.download = filename;
	document.body.appendChild(link);
	link.click();
	link.remove();
}

/** Save the blob to the Downloads folder through the downloads API and resolve with the
 *  finished item (its `filename` is the absolute path on disk, which is what the app needs). */
function saveWithDownloadsApi(blobUrl, filename) {
	return new Promise((resolve, reject) => {
		if (!chrome.downloads?.download) {
			reject(new Error("downloads API unavailable"));
			return;
		}
		chrome.downloads.download(
			{ url: blobUrl, filename, saveAs: false, conflictAction: "uniquify" },
			(downloadId) => {
				const error = chrome.runtime.lastError;
				if (error || downloadId === undefined) {
					reject(new Error(error?.message || "download did not start"));
					return;
				}
				let settled = false;
				const finish = (item) => {
					if (settled) return;
					settled = true;
					chrome.downloads.onChanged.removeListener(onChanged);
					clearTimeout(timer);
					item ? resolve(item) : reject(new Error("download finished but could not be found"));
				};
				const onChanged = (delta) => {
					if (delta.id !== downloadId) return;
					if (delta.state?.current === "complete") {
						chrome.downloads.search({ id: downloadId }).then((items) => finish(items[0]));
					} else if (delta.state?.current === "interrupted") {
						reject(new Error(delta.error?.current || "download interrupted"));
					}
				};
				const timer = setTimeout(() => finish(null), 30000);
				chrome.downloads.onChanged.addListener(onChanged);
				// Fast downloads can finish before the listener is attached.
				chrome.downloads.search({ id: downloadId }).then((items) => {
					if (items[0]?.state === "complete") finish(items[0]);
				});
			},
		);
	});
}

function resetOpenButton() {
	openInAppBtn.disabled = false;
	openInAppLabel.textContent = "Open in WindowRec";
}

function markFallbackVisibleLater() {
	if (fallbackTimer) clearTimeout(fallbackTimer);
	fallbackTimer = setTimeout(() => {
		// If WindowRec had handled the protocol link, this tab would usually have lost focus.
		if (document.hasFocus() && handoffFallback) handoffFallback.hidden = false;
	}, 1600);
}

openInAppBtn.addEventListener("click", async () => {
	if (!recording || !objectUrl) return;
	if (handoffNote) handoffNote.hidden = true;
	if (handoffFallback) handoffFallback.hidden = true;
	openInAppBtn.disabled = true;
	openInAppLabel.textContent = "Saving…";
	const filename = sanitizeFileName(filenameInput.value);
	try {
		let savedPath = null;
		try {
			const item = await saveWithDownloadsApi(objectUrl, filename);
			savedPath = typeof item?.filename === "string" ? item.filename : null;
		} catch {
			// No downloads API / it refused the blob URL: fall back to a plain browser save.
			clickDownload(objectUrl, filename);
		}
		if (savedPath) {
			if (handoffNote) {
				handoffNote.textContent = `Saved ${filename} — opening it in WindowRec…`;
				handoffNote.hidden = false;
			}
			openDeepLink(DEEP_LINKS.import(savedPath));
			markFallbackVisibleLater();
		} else if (handoffFallback) {
			handoffFallback.hidden = false;
		}
	} finally {
		resetOpenButton();
	}
});

saveBtn.addEventListener("click", () => {
	if (!recording || !objectUrl) return;
	clickDownload(objectUrl, sanitizeFileName(filenameInput.value));
});

deleteBtn.addEventListener("click", async () => {
	if (!recording) return;
	deleteBtn.disabled = true;
	try {
		await deleteRecording(recording.id);
		if (objectUrl) URL.revokeObjectURL(objectUrl);
		objectUrl = null;
		showEmpty("Recording deleted from the browser. Save recordings you want to keep.");
	} finally {
		deleteBtn.disabled = false;
	}
});

recordAgainBtn.addEventListener("click", () => {
	chrome.tabs.create({ url: chrome.runtime.getURL("popup.html"), active: true });
});

if (openMcpBtn) {
	openMcpBtn.addEventListener("click", () => {
		openDeepLink(DEEP_LINKS.mcp);
		markFallbackVisibleLater();
	});
}

window.addEventListener("beforeunload", () => {
	if (objectUrl) URL.revokeObjectURL(objectUrl);
	if (fallbackTimer) clearTimeout(fallbackTimer);
});

(async () => {
	// The popup page is a normal page too; the button above brings it back.
	recordAgainBtn.hidden = location.protocol !== "chrome-extension:";
	if (!recordingId) {
		showEmpty("No recording id was given.");
		return;
	}
	try {
		const record = await readRecording(recordingId);
		if (!record) {
			showEmpty("This recording is no longer in browser storage. Record again to make a new one.");
			return;
		}
		showRecording(record);
	} catch (error) {
		showEmpty(`Could not open the recording: ${error?.message ?? error}`);
	}
})();

// Export-format chips (same formats as the desktop app). WebM saves right here; the
// rest open this recording in WindowRec, which produces MP4, GIF and frames.
let formatFallbackTimer = null;
const openFormatsInApp = () => {
	if (!openInAppBtn) return;
	openInAppBtn.disabled = false;
	openInAppBtn.click();
	// WindowRec should take over the recording; if it does not answer, still hand the
	// user the browser-recorded file so a format click never ends with nothing.
	if (formatFallbackTimer) clearTimeout(formatFallbackTimer);
	formatFallbackTimer = setTimeout(() => {
		if (document.hasFocus() && handoffFallback && !handoffFallback.hidden) {
			if (saveBtn) {
				saveBtn.disabled = false;
				saveBtn.click();
			}
		}
	}, 1600);
};
for (const chipId of ["fmtMp4", "fmtGif", "fmtFrames"]) {
	const chip = document.getElementById(chipId);
	if (chip) chip.addEventListener("click", openFormatsInApp);
}
const fmtWebm = document.getElementById("fmtWebm");
if (fmtWebm) {
	fmtWebm.addEventListener("click", () => {
		if (!saveBtn) return;
		saveBtn.disabled = false;
		saveBtn.click();
	});
}
