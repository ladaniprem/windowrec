const bar = document.getElementById("bar");
const timer = document.getElementById("timer");
const note = document.getElementById("note");
const pauseBtn = document.getElementById("pauseBtn");
const pauseIcon = document.getElementById("pauseIcon");
const resumeIcon = document.getElementById("resumeIcon");
const stopBtn = document.getElementById("stopBtn");

let current = null;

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

function render(state) {
	current = state;
	if (!state) return;
	bar.dataset.status = state.status || "idle";
	timer.textContent = formatElapsed(elapsedMs(state));
	const paused = state.status === "paused";
	pauseIcon.hidden = paused;
	resumeIcon.hidden = !paused;
	pauseBtn.setAttribute("aria-label", paused ? "Resume recording" : "Pause recording");
	pauseBtn.title = paused ? "Resume" : "Pause";
	if (state.status === "stopping") note.textContent = "Saving recording…";
	else if (paused) note.textContent = "Paused";
	else if (state.status === "recording") note.textContent = "Recording";
	else if (state.status === "starting") note.textContent = "Starting…";
	else note.textContent = state.status === "error" ? state.error || "Error" : "Ready";
	const busy = state.status === "recording" || state.status === "paused";
	pauseBtn.disabled = !busy;
	stopBtn.disabled = !busy;
}

async function refresh() {
	try {
		const response = await chrome.runtime.sendMessage({ type: "wr-get-state" });
		if (response && response.state) render(response.state);
	} catch {
		// worker asleep: next tick tries again
	}
}

pauseBtn.addEventListener("click", () => {
	if (!current) return;
	const action = current.status === "paused" ? "resume" : "pause";
	chrome.runtime.sendMessage({ type: "wr-control", action }).catch(() => {});
});

stopBtn.addEventListener("click", () => {
	chrome.runtime.sendMessage({ type: "wr-control", action: "stop" }).catch(() => {});
});

chrome.runtime.onMessage.addListener((message) => {
	if (message && message.type === "wr-state-changed" && message.state) render(message.state);
});

setInterval(() => {
	if (current) timer.textContent = formatElapsed(elapsedMs(current));
}, 250);
setInterval(refresh, 1500);
void refresh();

const cancelBtn = document.getElementById("cancelBtn");
cancelBtn?.addEventListener("click", () => {
	void chrome.runtime.sendMessage({ type: "wr-control", action: "cancel" }).catch(() => {});
});
