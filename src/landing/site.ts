export const SITE = {
	name: "WindowRec",
	url: "https://windowrec.app",
	tagline: "Your screen is a studio with WindowRec.",
	description:
		"WindowRec records any window or your whole display on Windows, with system audio, microphone and webcam, then edits with AI and exports polished demos. Up to 5 hours, compressed without losing the picture. Free for Windows.",
	minWindows: "Windows 10/11",
} as const;

export const DOWNLOADS = {
	version: "1.0.0",
	installer: "/downloads/WindowRec.Setup.1.0.0-x64.exe",
	portable: "/downloads/WindowRec-1.0.0-win-x64-portable.zip",
	extension: "/downloads/windowrec-extension.zip",
} as const;

export const LINKS = {
	site: "https://windowrec.app/",
	download: DOWNLOADS.installer,
	portable: DOWNLOADS.portable,
	extension: DOWNLOADS.extension,
} as const;

export const NAV = [
	{ href: "#record", label: "Compression" },
	{ href: "#features", label: "Features" },
	{ href: "#ai", label: "AI editing" },
	{ href: "#faq", label: "FAQ" },
	{ href: "#community", label: "Download" },
];
