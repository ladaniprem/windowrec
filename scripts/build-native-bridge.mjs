import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const NATIVE = path.join(ROOT, "native");
const GO_DIR = path.join(ROOT, "go");
const OUT_DIR = path.join(ROOT, "electron", "native", "compositor-view", "build");

const gcc =
	process.env.CC && fs.existsSync(process.env.CC)
		? process.env.CC
		: fs.existsSync("C:\\msys64\\ucrt64\\bin\\gcc.exe")
			? "C:\\msys64\\ucrt64\\bin\\gcc.exe"
			: "gcc";
const gxx =
	process.env.CXX && fs.existsSync(process.env.CXX)
		? process.env.CXX
		: fs.existsSync("C:\\msys64\\ucrt64\\bin\\g++.exe")
			? "C:\\msys64\\ucrt64\\bin\\g++.exe"
			: "g++";

fs.mkdirSync(OUT_DIR, { recursive: true });

// g++.exe (and its cc1plus) load MSYS runtime DLLs from its own bin directory; without it on
// PATH a spawn from Node exits 1 with no output.
const gxxDir = path.dirname(gxx);
if (gxxDir && !(process.env.PATH ?? "").split(path.delimiter).includes(gxxDir)) {
	process.env.PATH = `${gxxDir}${path.delimiter}${process.env.PATH ?? ""}`;
}

const dllPath = path.join(OUT_DIR, "windowrec_go_bridge.dll");
const nodePath = path.join(OUT_DIR, "windowrec_bridge.node");

function run(command, args, options = {}) {
	const result = spawnSync(command, args, { stdio: "inherit", ...options });
	if (result.status !== 0) {
		throw new Error(`${command} ${args.join(" ")} failed (${result.status ?? result.error})`);
	}
}

const precompiledInc = path.join(NATIVE, "preview_shaders_dxbc.inc");
const shaderSource = path.join(NATIVE, "shaders.hlsl");
const precompilerSrc = path.join(NATIVE, "tools", "precompile_preview_shaders.cpp");
const incFresh =
	fs.existsSync(precompiledInc) &&
	fs.statSync(precompiledInc).mtimeMs >= fs.statSync(shaderSource).mtimeMs &&
	fs.statSync(precompiledInc).mtimeMs >= fs.statSync(precompilerSrc).mtimeMs;
if (!incFresh) {
	run(
		gxx,
		[
			"-std=c++17",
			"-O2",
			precompilerSrc,
			"-ld3dcompiler",
			"-o",
			path.join(OUT_DIR, "precompile_preview_shaders.exe"),
		],
		{ cwd: ROOT },
	);
	run(path.join(OUT_DIR, "precompile_preview_shaders.exe"), [shaderSource, precompiledInc], {
		cwd: ROOT,
	});
} else {
	console.log("Precompiled preview shaders up to date.");
}

run("go", ["build", "-buildmode=c-shared", "-o", dllPath, "./bridge"], {
	cwd: GO_DIR,
	env: {
		...process.env,
		CGO_ENABLED: "1",
		CC: gcc,
		PATH: `${path.dirname(gcc)};${process.env.PATH ?? ""}`,
	},
});

const ffmpegDir = process.env.FFMPEG_DIR;
let ffmpegInclude = null;
let ffmpegLib = null;
if (ffmpegDir) {
	for (const include of [path.join(ffmpegDir, "include"), ffmpegDir]) {
		if (fs.existsSync(path.join(include, "libavformat", "avformat.h"))) {
			ffmpegInclude = include;
			break;
		}
	}
	for (const lib of [path.join(ffmpegDir, "lib"), path.join(ffmpegDir, "bin")]) {
		if (fs.existsSync(lib)) {
			ffmpegLib = lib;
			break;
		}
	}
}
const ffmpegSources = ffmpegInclude
	? [
			path.join(NATIVE, "remux.cpp"),
			path.join(NATIVE, "audio_loudness.cpp"),
			path.join(NATIVE, "audio_decode.cpp"),
			path.join(NATIVE, "audio_filter.cpp"),
			path.join(NATIVE, "decoder.cpp"),
			path.join(NATIVE, "cpu_frames.cpp"),
			path.join(NATIVE, "shaders.cpp"),
			path.join(NATIVE, "compositor_state.cpp"),
			path.join(NATIVE, "compositor_surface.cpp"),
			path.join(NATIVE, "compositor_draw.cpp"),
			path.join(NATIVE, "compositor_targets.cpp"),
			path.join(NATIVE, "mp4_export.cpp"),
			path.join(NATIVE, "video_encoder.cpp"),
			path.join(NATIVE, "aac_encoder.cpp"),
			path.join(NATIVE, "jpeg_encode.cpp"),
			path.join(NATIVE, "compositor_cursor.cpp"),
			path.join(NATIVE, "compositor_images.cpp"),
			path.join(NATIVE, "compositor_webcam.cpp"),
			path.join(NATIVE, "compositor_layers.cpp"),
			path.join(NATIVE, "compositor_background.cpp"),
			path.join(NATIVE, "image_decode.cpp"),
			path.join(NATIVE, "text_windows.cpp"),
			path.join(NATIVE, "text_anim.cpp"),
			path.join(NATIVE, "annotation_text.cpp"),
		]
	: [];
const ffmpegArgs = ffmpegInclude
	? [
			"-DWINDOWREC_BRIDGE_FFMPEG",
			"-I",
			ffmpegInclude,
			...(ffmpegLib ? ["-L", ffmpegLib] : []),
			"-lavformat",
			"-lavcodec",
			"-lavutil",
			"-lavfilter",
			"-lswresample",
			"-lswscale",
			"-ld3dcompiler",
			"-lwindowscodecs",
			"-ld2d1",
			"-ldwrite",
		]
	: [];

run(
	gxx,
	[
		"-std=c++17",
		"-shared",
		"-DUNICODE",
		"-D_UNICODE",
		"-DNOMINMAX",
		"-DWIN32_LEAN_AND_MEAN",
		"-D_WIN32_WINNT=0x0A00",
		"-static-libgcc",
		"-static-libstdc++",
		"-I",
		NATIVE,
		"-I",
		path.join(NATIVE, "thirdparty", "onnxruntime", "include"),
		path.join(NATIVE, "addon_bridge.cpp"),
		path.join(NATIVE, "live_view.cpp"),
		path.join(NATIVE, "scene_config.cpp"),
		path.join(NATIVE, "cursor_sample.cpp"),
		path.join(NATIVE, "cursor_sprite.cpp"),
		path.join(NATIVE, "shared_ring.cpp"),
		path.join(NATIVE, "segmentation.cpp"),
		path.join(NATIVE, "live_state.cpp"),
		path.join(NATIVE, "live_frames.cpp"),
		...ffmpegSources,
		path.join(NATIVE, "d3d_windows.cpp"),
		...ffmpegArgs,
		"-ld3d11",
		"-ldxgi",
		"-lole32",
		"-o",
		nodePath,
	],
	{ cwd: ROOT },
);

console.log(`Built ${dllPath}`);
console.log(`Built ${nodePath}`);
