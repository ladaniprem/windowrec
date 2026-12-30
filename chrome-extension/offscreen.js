const DB_NAME = "windowrec";
const STORE_NAME = "recordings";
const MIME_CANDIDATES = [
	// Chromium builds with MP4 MediaRecorder support get an .mp4 file directly.
	"video/mp4;codecs=avc1.42E01E,mp4a.40.2",
	"video/mp4;codecs=avc1",
	"video/mp4",
	"video/webm;codecs=vp9,opus",
	"video/webm;codecs=vp8,opus",
	"video/webm;codecs=vp9",
	"video/webm;codecs=vp8",
	"video/webm",
];

let recorder = null;
let stream = null;
let chunks = [];
let startedAt = 0;
let mimeType = "video/webm";
let stopRequested = false;
let cancelled = false;
let startToken = 0;
let audioCtx = null;
let extraTracks = [];

function pickMimeType() {
	for (const candidate of MIME_CANDIDATES) {
		if (MediaRecorder.isTypeSupported(candidate)) return candidate;
	}
	return "";
}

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

async function storeRecording(record) {
	const db = await openDb();
	await new Promise((resolve, reject) => {
		const tx = db.transaction(STORE_NAME, "readwrite");
		tx.objectStore(STORE_NAME).put(record);
		tx.oncomplete = () => resolve();
		tx.onerror = () => reject(tx.error);
	});
	db.close();
}

function buildFilename(createdAt) {
	const stamp = new Date(createdAt)
		.toISOString()
		.replace(/[:.]/g, "-")
		.replace("T", " ")
		.slice(0, 19);
	const ext = mimeType.includes("mp4") ? "mp4" : "webm";
	return `windowrec-recording ${stamp}.${ext}`;
}

function constraintsFor(source, streamId, audio) {
	const video = {
		mandatory: {
			chromeMediaSource: source === "tab" ? "tab" : "desktop",
			chromeMediaSourceId: streamId,
		},
	};
	const audioConstraints = audio
		? {
				mandatory: {
					chromeMediaSource: source === "tab" ? "tab" : "desktop",
					chromeMediaSourceId: streamId,
				},
			}
		: false;
	return { video, audio: audioConstraints };
}

function startRecorder(mediaStream) {
	stream = mediaStream;
	const chosen = pickMimeType();
	mimeType = chosen || "video/webm";
	recorder = new MediaRecorder(stream, chosen ? { mimeType: chosen } : undefined);
	chunks = [];
	startedAt = Date.now();
	stopRequested = false;
	cancelled = false;

	recorder.ondataavailable = (event) => {
		if (event.data && event.data.size > 0) chunks.push(event.data);
	};
	recorder.onerror = (event) => {
		const message = event?.error?.message ?? "The recorder failed";
		chrome.runtime.sendMessage({ type: "wr-offscreen-error", message }).catch(() => {});
	};
	recorder.onstop = () => {
		void finalize();
	};

	for (const track of stream.getTracks()) {
		track.addEventListener("ended", () => {
			if (!stopRequested && recorder && recorder.state !== "inactive") {
				stopRequested = true;
				recorder.stop();
			}
		});
	}

	recorder.start(1000);
	chrome.runtime.sendMessage({ type: "wr-offscreen-started", startedAt, mimeType }).catch(() => {});
}

function releaseStream() {
	for (const track of extraTracks) {
		try {
			track.stop();
		} catch {
			// Already ended.
		}
	}
	extraTracks = [];
	if (audioCtx) {
		audioCtx.close().catch(() => {});
		audioCtx = null;
	}
	if (stream) {
		for (const track of stream.getTracks()) track.stop();
		stream = null;
	}
	recorder = null;
}

/** Mix the microphone (voice) into the captured stream alongside any tab/system audio. */
async function attachMicrophone(captured) {
	let mic;
	try {
		mic = await navigator.mediaDevices.getUserMedia({
			audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
		});
	} catch {
		// No device or permission denied: keep recording without the microphone.
		return captured;
	}
	const micTracks = mic.getAudioTracks();
	const capturedAudio = captured.getAudioTracks();
	try {
		const AudioCtor = window.AudioContext || window.webkitAudioContext;
		audioCtx = new AudioCtor();
		const dest = audioCtx.createMediaStreamDestination();
		for (const track of [...capturedAudio, ...micTracks]) {
			audioCtx.createMediaStreamSource(new MediaStream([track])).connect(dest);
		}
		extraTracks = [...capturedAudio, ...micTracks];
		return new MediaStream([...captured.getVideoTracks(), ...dest.stream.getAudioTracks()]);
	} catch {
		// WebAudio unavailable: append the mic track directly.
		extraTracks = [...micTracks];
		return new MediaStream([...captured.getTracks(), ...micTracks]);
	}
}

async function finalize() {
	if (cancelled) {
		chunks = [];
		releaseStream();
		cancelled = false;
		await chrome.runtime.sendMessage({ type: "wr-offscreen-cancelled" }).catch(() => {});
		return;
	}
	const createdAt = Date.now();
	const durationSec = Math.max(0, (createdAt - startedAt) / 1000);
	const blob = new Blob(chunks, { type: mimeType.split(";")[0] || "video/webm" });
	chunks = [];
	releaseStream();
	if (blob.size === 0) {
		await chrome.runtime
			.sendMessage({ type: "wr-offscreen-error", message: "The recording is empty." })
			.catch(() => {});
		return;
	}
	const id = `rec-${createdAt}`;
	const filename = buildFilename(createdAt);
	try {
		await storeRecording({
			id,
			blob,
			filename,
			createdAt,
			durationSec,
			size: blob.size,
			mimeType: blob.type,
		});
		await chrome.runtime
			.sendMessage({
				type: "wr-offscreen-saved",
				id,
				filename,
				size: blob.size,
				durationSec,
				createdAt,
				mimeType: blob.type,
			})
			.catch(() => {});
	} catch (error) {
		await chrome.runtime
			.sendMessage({
				type: "wr-offscreen-error",
				message: `Could not save the recording: ${error?.message ?? error}`,
			})
			.catch(() => {});
	}
}

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
	if (!message || message.target !== "offscreen") return false;

	if (message.action === "start") {
		(async () => {
			const token = ++startToken;
			try {
				if (recorder && recorder.state !== "inactive") {
					throw new Error("A recording is already running.");
				}
				let mediaStream;
				try {
					mediaStream = await navigator.mediaDevices.getUserMedia(
						constraintsFor(message.source, message.streamId, message.audio),
					);
				} catch (error) {
					// A tab stream ID is single-use: retrying here with the same ID always fails
					// with "Error starting tab capture". The service worker retries tab capture
					// with a fresh ID; desktop streams can still fall back to video only.
					if (!message.audio || message.source === "tab") throw error;
					mediaStream = await navigator.mediaDevices.getUserMedia(
						constraintsFor(message.source, message.streamId, false),
					);
				}
				// The user cancelled while getUserMedia was still resolving: release the stream.
				if (token !== startToken) {
					for (const track of mediaStream.getTracks()) track.stop();
					sendResponse({ ok: true, stale: true });
					return;
				}
				if (message.mic) {
					mediaStream = await attachMicrophone(mediaStream);
					if (token !== startToken) {
						// Cancelled while the microphone permission/devices were opening.
						stream = mediaStream;
						releaseStream();
						sendResponse({ ok: true, stale: true });
						return;
					}
				}
				startRecorder(mediaStream);
				sendResponse({ ok: true });
			} catch (error) {
				chrome.runtime
					.sendMessage({
						type: "wr-offscreen-error",
						message: `Could not start the capture: ${error?.message ?? error}`,
					})
					.catch(() => {});
				sendResponse({ ok: false, error: String(error?.message ?? error) });
			}
		})();
		return true;
	}
	if (message.action === "cancel") {
		startToken++;
		cancelled = true;
		stopRequested = true;
		if (recorder && recorder.state !== "inactive") {
			recorder.stop();
		} else {
			chunks = [];
			releaseStream();
			cancelled = false;
			chrome.runtime.sendMessage({ type: "wr-offscreen-cancelled" }).catch(() => {});
		}
		sendResponse({ ok: true });
		return true;
	}
	if (message.action === "reset") {
		// A failed capture can leave partial state behind; clear it before a retry.
		startToken++;
		stopRequested = true;
		if (recorder && recorder.state !== "inactive") {
			try {
				recorder.stop();
			} catch {
				// Already inactive.
			}
		}
		releaseStream();
		chunks = [];
		cancelled = false;
		stopRequested = false;
		sendResponse({ ok: true });
		return true;
	}
	if (message.action === "pause") {
		if (recorder && recorder.state === "recording") recorder.pause();
		sendResponse({ ok: true });
		return true;
	}
	if (message.action === "resume") {
		if (recorder && recorder.state === "paused") recorder.resume();
		sendResponse({ ok: true });
		return true;
	}
	if (message.action === "stop") {
		stopRequested = true;
		if (recorder && recorder.state !== "inactive") {
			recorder.stop();
		} else if (stream) {
			for (const track of stream.getTracks()) track.stop();
			stream = null;
		}
		sendResponse({ ok: true });
		return true;
	}
	return false;
});
