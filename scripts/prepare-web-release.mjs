// Assembles the deployable landing release in `release/web-<version>/site/`:
//   - copies the Vite build output (dist/) there,
//   - makes the landing page the only page (`/` = index.html) and drops the editor build,
//   - refreshes downloads/ from public/downloads (the installer, portable zip, extension zip).
// Deploy that folder to any static host (Render guide: docs/deploy-to-render.md).

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(fs.readFileSync(path.join(ROOT, "package.json"), "utf8"));
const DIST = path.join(ROOT, "dist");
const RELEASE_DIR = path.join(ROOT, "release", `web-${pkg.version}`);
const SITE = path.join(RELEASE_DIR, "site");

const landingSource = path.join(DIST, "landing.html");
if (!fs.existsSync(landingSource)) {
	console.error(
		"dist/landing.html was not found — build first with `npm run web:release` (tsc + vite build) or `npx vite build`.",
	);
	process.exit(1);
}

fs.rmSync(SITE, { recursive: true, force: true });
fs.mkdirSync(SITE, { recursive: true });
fs.cpSync(DIST, SITE, { recursive: true });

const landing = path.join(SITE, "landing.html");
const index = path.join(SITE, "index.html");
fs.copyFileSync(landing, index);
fs.rmSync(path.join(SITE, "editor.html"), { force: true });

const downloadsSrc = path.join(ROOT, "public", "downloads");
if (fs.existsSync(downloadsSrc)) {
	fs.mkdirSync(path.join(SITE, "downloads"), { recursive: true });
	for (const entry of fs.readdirSync(downloadsSrc)) {
		fs.copyFileSync(path.join(downloadsSrc, entry), path.join(SITE, "downloads", entry));
	}
}

const downloads = fs.existsSync(path.join(SITE, "downloads"))
	? fs.readdirSync(path.join(SITE, "downloads")).length
	: 0;
console.log(
	`web release ready: ${path.relative(ROOT, SITE)} (index.html = landing page, ${downloads} download file(s))`,
);
