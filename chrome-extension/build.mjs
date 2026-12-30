import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.dirname(fileURLToPath(import.meta.url));
const VERIFY_ONLY = process.argv.includes("--verify");

const FILES = [
	"manifest.json",
	"background.js",
	"links.js",
	"offscreen.html",
	"offscreen.js",
	"bar.html",
	"bar.css",
	"bar.js",
	"popup.html",
	"popup.css",
	"popup.js",
	"picker.html",
	"picker.css",
	"picker.js",
	"result.html",
	"result.css",
	"result.js",
	"icons/icon16.png",
	"icons/icon32.png",
	"icons/icon48.png",
	"icons/icon128.png",
];

function fail(message) {
	console.error(`chrome-extension: ${message}`);
	process.exit(1);
}

for (const rel of FILES) {
	const abs = path.join(ROOT, rel);
	if (!fs.existsSync(abs) || fs.statSync(abs).size === 0) fail(`missing or empty file: ${rel}`);
}

const manifest = JSON.parse(fs.readFileSync(path.join(ROOT, "manifest.json"), "utf8"));
if (manifest.manifest_version !== 3) fail("manifest_version must be 3");
const referenced = [
	manifest.background?.service_worker,
	manifest.action?.default_popup,
	...(Object.values(manifest.icons ?? {}) ?? []),
	...(Object.values(manifest.action?.default_icon ?? {}) ?? []),
].filter(Boolean);
for (const rel of referenced) {
	if (!fs.existsSync(path.join(ROOT, rel))) fail(`manifest references missing file: ${rel}`);
}
for (const js of FILES.filter((f) => f.endsWith(".js"))) {
	try {
		execFileSync(process.execPath, ["--check", path.join(ROOT, js)], { stdio: "pipe" });
	} catch (error) {
		fail(`${js} failed a syntax check: ${String(error.stderr ?? error)}`);
	}
}
console.log(
	`chrome-extension: ${FILES.length} files OK, manifest v${manifest.version} (${manifest.name})`,
);

if (VERIFY_ONLY) process.exit(0);

const outDir = path.join(ROOT, "dist");
fs.mkdirSync(outDir, { recursive: true });
const outZip = path.join(outDir, "windowrec-extension.zip");
if (fs.existsSync(outZip)) fs.rmSync(outZip);
const entries = [...FILES, "README.md"];
try {
	execFileSync("tar", ["-a", "-c", "-f", outZip, "-C", ROOT, ...entries], { stdio: "inherit" });
	console.log(`chrome-extension: packaged ${outZip}`);
} catch (error) {
	fail(
		`could not create the zip (tar failed): ${error instanceof Error ? error.message : String(error)}`,
	);
}
