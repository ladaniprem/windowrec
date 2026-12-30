// Builds the native Go + C++ compositor addon (native/ + go/bridge) and
// vendors it as compositor_view.node beside its Go bridge DLL, both in
// electron/native/compositor-view/build/ and electron/native/bin/<arch>/.

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseArchFlag, resolveTargetArch, winBinDirName } from "./windows-helper-arch.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.join(__dirname, "..");
const BUILD_OUT_DIR = path.join(ROOT, "electron", "native", "compositor-view", "build");

const TARGET_ARCH = resolveTargetArch({
	cliArch: parseArchFlag(process.argv.slice(2)),
	envArch: process.env.WINDOWREC_WIN_HELPER_ARCH,
	hostArch: process.arch,
});

if (process.platform !== "win32") {
	console.log("Skipping native D3D11 compositor addon build: Windows-only.");
	process.exit(0);
}

function resolveFfmpegDir() {
	if (process.env.FFMPEG_DIR && fs.existsSync(process.env.FFMPEG_DIR)) {
		return process.env.FFMPEG_DIR;
	}
	const configPath = path.join(ROOT, "crates", ".cargo", "config.toml");
	if (fs.existsSync(configPath)) {
		const text = fs.readFileSync(configPath, "utf8");
		const match = text.match(/value = "([^"]+)"/);
		if (match) {
			const pinned = path.join(ROOT, "crates", match[1]);
			if (fs.existsSync(pinned)) return pinned;
			if (fs.existsSync(match[1])) return match[1];
		}
	}
	const archBin = path.join(ROOT, "electron", "native", "bin", winBinDirName(TARGET_ARCH));
	if (fs.existsSync(path.join(archBin, "include", "libavformat", "avformat.h"))) return archBin;
	const vendored = path.join(ROOT, "electron", "native", "ffmpeg-sdk");
	if (fs.existsSync(path.join(vendored, "include", "libavformat", "avformat.h"))) return vendored;
	return undefined;
}

const ffmpegDir = resolveFfmpegDir();
if (!ffmpegDir) {
	throw new Error(
		"FFMPEG_DIR not found. Set FFMPEG_DIR to an FFmpeg shared SDK (include/ + lib/ + bin/) " +
			"or vendor it at the crates/.cargo/config.toml pin before building the compositor addon.",
	);
}

const result = spawnSync(
	process.execPath,
	[path.join(ROOT, "scripts", "build-native-bridge.mjs")],
	{
		cwd: ROOT,
		stdio: "inherit",
		env: { ...process.env, FFMPEG_DIR: ffmpegDir },
	},
);
if (result.status !== 0) process.exit(result.status ?? 1);

const builtNode = path.join(BUILD_OUT_DIR, "windowrec_bridge.node");
const builtGoDll = path.join(BUILD_OUT_DIR, "windowrec_go_bridge.dll");
if (!fs.existsSync(builtNode) || !fs.existsSync(builtGoDll)) {
	throw new Error(
		"Bridge build completed but windowrec_bridge.node / windowrec_go_bridge.dll missing.",
	);
}

const archBinDir = path.join(ROOT, "electron", "native", "bin", winBinDirName(TARGET_ARCH));
fs.mkdirSync(archBinDir, { recursive: true });

const buildAddon = path.join(BUILD_OUT_DIR, "compositor_view.node");
fs.copyFileSync(builtNode, buildAddon);
fs.copyFileSync(builtGoDll, path.join(BUILD_OUT_DIR, "windowrec_go_bridge.dll"));

const archAddon = path.join(archBinDir, "compositor_view.node");
fs.copyFileSync(builtNode, archAddon);
fs.copyFileSync(builtGoDll, path.join(archBinDir, "windowrec_go_bridge.dll"));

// libwinpthread is the only GCC runtime the addon still imports (libgcc and
// libstdc++ are statically linked); ship it beside both addon copies.
const gxxDir =
	process.env.CXX && fs.existsSync(process.env.CXX)
		? path.dirname(process.env.CXX)
		: "C:\\msys64\\ucrt64\\bin";
for (const runtimeDll of [
	"libwinpthread-1.dll",
	"libgcc_s_seh-1.dll",
	"libstdc++-6.dll",
	"libiconv-2.dll",
	"zlib1.dll",
	"libintl-8.dll",
	"libgmp-10.dll",
	"libzstd.dll",
	"libboost_python314-mt.dll",
	"libgomp-1.dll",
]) {
	const source = path.join(gxxDir, runtimeDll);
	if (fs.existsSync(source)) {
		fs.copyFileSync(source, path.join(BUILD_OUT_DIR, runtimeDll));
		fs.copyFileSync(source, path.join(archBinDir, runtimeDll));
	}
}

const ffmpegBin = path.join(ffmpegDir, "bin");
if (fs.existsSync(ffmpegBin)) {
	for (const name of fs.readdirSync(ffmpegBin)) {
		if (name.toLowerCase().endsWith(".dll")) {
			fs.copyFileSync(path.join(ffmpegBin, name), path.join(archBinDir, name));
		}
	}
}

console.log(`Built ${builtNode}`);
console.log(`Copied ${buildAddon}`);
console.log(`Copied ${archAddon}`);
