export const LANDING_URL = "https://windowrec.app/";
export const AI_URL = "https://windowrec.app/#ai";
export const MCP_GUIDE_URL = "https://windowrec.app/#faq-ai";
export const MCP_URL = "http://127.0.0.1:47821/mcp";

/** `windowrec://` URLs the desktop app registers (NSIS installer / appx manifest). */
export const DEEP_LINKS = {
	open: "windowrec://open",
	mcp: "windowrec://mcp",
	import: (filePath) => `windowrec://import?path=${encodeURIComponent(filePath)}`,
};

/** Ask the OS to open a `windowrec://` link. A no-op when the app is not installed. */
export function openDeepLink(url) {
	const link = document.createElement("a");
	link.href = url;
	link.rel = "noreferrer";
	link.style.display = "none";
	document.body.appendChild(link);
	link.click();
	link.remove();
}
