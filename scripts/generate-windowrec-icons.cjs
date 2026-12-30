// Generates every desktop icon from src/assets/windowrec-mark.svg:
//   icons/icons/png/<N>x<N>.png   (Linux + master icon)
//   icons/icons/win/icon.ico      (Windows installer/executable)
//   icons/icons/mac/icon.icns     (macOS app bundle)
//   public/windowrec.png          (Electron tray + in-app empty-state logo)
//   public/trayTemplate(.@2x).png (macOS menu-bar template silhouette)
//   build/trayTemplate.svg        (source of the monochrome tray mark)
//
// Rendering uses Electron's offscreen Chromium so SVG gradients and masks are
// rasterized exactly like the app renders the mark. Run:
//   node scripts/generate-windowrec-icons.cjs
// or via `npm run assets:icons`. Afterwards `npm run assets:appx` regenerates
// the Store tiles from icons/icons/png/1024x1024.png.

const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

if (!process.versions.electron) {
	const electron = require("electron");
	const result = spawnSync(electron, [__filename, ...process.argv.slice(2)], {
		stdio: "inherit",
	});
	process.exit(result.status ?? 1);
}

const { app, BrowserWindow } = require("electron");
const { deflateSync } = require("node:zlib");

const ROOT = path.resolve(__dirname, "..");
const SOURCE_SVG = path.join(ROOT, "src", "assets", "windowrec-mark.svg");
const OUT_ICONS = path.join(ROOT, "icons", "icons");
const PUBLIC_DIR = path.join(ROOT, "public");

const TRAY_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" fill="none">
  <defs>
    <mask id="tray-mark">
      <rect width="32" height="32" fill="black"/>
      <rect width="32" height="32" rx="7.5" fill="white"/>
      <path d="M6 10l4.5 12L16 12l5.5 10L24 15.5" fill="none" stroke="black" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>
      <circle cx="25.5" cy="9.5" r="2.75" fill="black"/>
    </mask>
  </defs>
  <!-- Monochrome WindowRec mark for the macOS menu bar. Rasterize at 16 and 32 px. -->
  <rect width="32" height="32" fill="black" mask="url(#tray-mark)"/>
</svg>
`;

// --- PNG encoding (same Paeth + deflate approach as generate-appx-assets.mjs) -----

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

const CRC_TABLE = (() => {
	const table = new Int32Array(256);
	for (let n = 0; n < 256; n++) {
		let c = n;
		for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
		table[n] = c;
	}
	return table;
})();

function crc32(buffer) {
	let c = -1;
	for (let i = 0; i < buffer.length; i++) c = CRC_TABLE[(c ^ buffer[i]) & 0xff] ^ (c >>> 8);
	return (c ^ -1) >>> 0;
}

function paethPredictor(a, b, c) {
	const p = a + b - c;
	const pa = Math.abs(p - a);
	const pb = Math.abs(p - b);
	const pc = Math.abs(p - c);
	if (pa <= pb && pa <= pc) return a;
	return pb <= pc ? b : c;
}

function chunk(type, body) {
	const length = Buffer.alloc(4);
	length.writeUInt32BE(body.length, 0);
	const typed = Buffer.concat([Buffer.from(type, "ascii"), body]);
	const crc = Buffer.alloc(4);
	crc.writeUInt32BE(crc32(typed), 0);
	return Buffer.concat([length, typed, crc]);
}

function encodePng(width, height, pixels) {
	const stride = width * 4;
	const raw = Buffer.alloc(height * (stride + 1));
	for (let y = 0; y < height; y++) {
		const dst = y * (stride + 1);
		raw[dst] = 4;
		const src = y * stride;
		const prev = src - stride;
		for (let x = 0; x < stride; x++) {
			const left = x >= 4 ? pixels[src + x - 4] : 0;
			const up = y > 0 ? pixels[prev + x] : 0;
			const upLeft = y > 0 && x >= 4 ? pixels[prev + x - 4] : 0;
			raw[dst + 1 + x] = (pixels[src + x] - paethPredictor(left, up, upLeft)) & 0xff;
		}
	}
	const ihdr = Buffer.alloc(13);
	ihdr.writeUInt32BE(width, 0);
	ihdr.writeUInt32BE(height, 4);
	ihdr[8] = 8;
	ihdr[9] = 6;
	const out = Buffer.concat([
		PNG_SIGNATURE,
		chunk("IHDR", ihdr),
		chunk("IDAT", deflateSync(raw, { level: 9 })),
		chunk("IEND", Buffer.alloc(0)),
	]);
	return out;
}

// --- Resampling (premultiplied-alpha box filter) -----------------------------------

function resample(src, srcWidth, srcHeight, dstWidth, dstHeight) {
	const out = new Uint8ClampedArray(dstWidth * dstHeight * 4);
	const xRatio = srcWidth / dstWidth;
	const yRatio = srcHeight / dstHeight;
	for (let dy = 0; dy < dstHeight; dy++) {
		const y0 = dy * yRatio;
		const y1 = (dy + 1) * yRatio;
		const sy0 = Math.floor(y0);
		const sy1 = Math.min(srcHeight, Math.ceil(y1));
		for (let dx = 0; dx < dstWidth; dx++) {
			const x0 = dx * xRatio;
			const x1 = (dx + 1) * xRatio;
			const sx0 = Math.floor(x0);
			const sx1 = Math.min(srcWidth, Math.ceil(x1));
			let r = 0;
			let g = 0;
			let b = 0;
			let alpha = 0;
			let weight = 0;
			for (let sy = sy0; sy < sy1; sy++) {
				const wy = Math.min(sy + 1, y1) - Math.max(sy, y0);
				if (wy <= 0) continue;
				for (let sx = sx0; sx < sx1; sx++) {
					const wx = Math.min(sx + 1, x1) - Math.max(sx, x0);
					if (wx <= 0) continue;
					const w = wx * wy;
					const o = (sy * srcWidth + sx) * 4;
					const a = (src[o + 3] / 255) * w;
					r += src[o] * a;
					g += src[o + 1] * a;
					b += src[o + 2] * a;
					alpha += a;
					weight += w;
				}
			}
			const o = (dy * dstWidth + dx) * 4;
			if (alpha > 0) {
				out[o] = Math.round(r / alpha);
				out[o + 1] = Math.round(g / alpha);
				out[o + 2] = Math.round(b / alpha);
			}
			out[o + 3] = Math.round((alpha / weight) * 255);
		}
	}
	return out;
}

// --- ICO + ICNS writers (mirrors scripts/generate-desktop-icons.py) ---------------

function writeIco(frames, dest) {
	const payloads = frames.map((f) => encodePng(f.width, f.height, f.pixels));
	const count = frames.length;
	const header = Buffer.alloc(6);
	header.writeUInt16LE(0, 0);
	header.writeUInt16LE(1, 2);
	header.writeUInt16LE(count, 4);
	let offset = 6 + count * 16;
	const directory = Buffer.alloc(count * 16);
	frames.forEach((frame, index) => {
		const base = index * 16;
		directory[base] = frame.width >= 256 ? 0 : frame.width;
		directory[base + 1] = frame.height >= 256 ? 0 : frame.height;
		directory[base + 2] = 0;
		directory[base + 3] = 0;
		directory.writeUInt16LE(1, base + 4);
		directory.writeUInt16LE(32, base + 6);
		directory.writeUInt32LE(payloads[index].length, base + 8);
		directory.writeUInt32LE(offset, base + 12);
		offset += payloads[index].length;
	});
	fs.mkdirSync(path.dirname(dest), { recursive: true });
	fs.writeFileSync(dest, Buffer.concat([header, directory, ...payloads]));
}

function packIcnsRleChannel(data) {
	const out = [];
	let i = 0;
	const n = data.length;
	while (i < n) {
		let runLen = 1;
		while (i + runLen < n && runLen < 130 && data[i + runLen] === data[i]) runLen++;
		if (runLen >= 3) {
			out.push(runLen - 3 + 128, data[i]);
			i += runLen;
			continue;
		}
		const litStart = i;
		i++;
		while (i < n && i - litStart < 128) {
			if (i + 2 < n && data[i] === data[i + 1] && data[i] === data[i + 2]) break;
			i++;
		}
		const lit = data.subarray(litStart, i);
		out.push(lit.length - 1);
		for (const value of lit) out.push(value);
	}
	return Buffer.from(out);
}

function legacyIcnsChunks(frame, colorTag, maskTag) {
	const rgba = frame.pixels;
	const r = new Uint8Array(frame.width * frame.height);
	const g = new Uint8Array(frame.width * frame.height);
	const b = new Uint8Array(frame.width * frame.height);
	const a = new Uint8Array(frame.width * frame.height);
	for (let i = 0; i < r.length; i++) {
		r[i] = rgba[i * 4];
		g[i] = rgba[i * 4 + 1];
		b[i] = rgba[i * 4 + 2];
		a[i] = rgba[i * 4 + 3];
	}
	const color = Buffer.concat([
		packIcnsRleChannel(r),
		packIcnsRleChannel(g),
		packIcnsRleChannel(b),
	]);
	return [
		[colorTag, color],
		[maskTag, Buffer.from(a)],
	];
}

function writeIcns(framesBySize, dest) {
	const chunks = [];
	chunks.push(...legacyIcnsChunks(framesBySize[16], "is32", "s8mk"));
	chunks.push(...legacyIcnsChunks(framesBySize[32], "il32", "l8mk"));
	const pngSpecs = [
		["ic11", 32],
		["ic12", 64],
		["ic07", 128],
		["ic13", 256],
		["ic08", 256],
		["ic14", 512],
		["ic09", 512],
		["ic10", 1024],
	];
	for (const [tag, size] of pngSpecs) {
		const frame = framesBySize[size];
		chunks.push([tag, encodePng(frame.width, frame.height, frame.pixels)]);
	}
	const body = Buffer.concat(
		chunks.map(([tag, payload]) => {
			const head = Buffer.alloc(8);
			head.write(tag, 0, 4, "ascii");
			head.writeUInt32BE(payload.length + 8, 4);
			return Buffer.concat([head, payload]);
		}),
	);
	const header = Buffer.alloc(8);
	header.write("icns", 0, 4, "ascii");
	header.writeUInt32BE(body.length + 8, 4);
	fs.mkdirSync(path.dirname(dest), { recursive: true });
	fs.writeFileSync(dest, Buffer.concat([header, body]));
}

// --- Electron rendering -------------------------------------------------------------

async function renderSvgRaw(svgMarkup, size) {
	const b64 = Buffer.from(svgMarkup, "utf8").toString("base64");
	const win = new BrowserWindow({
		show: false,
		width: size,
		height: size,
		webPreferences: { offscreen: true },
	});
	try {
		const html = `<!doctype html><style>html,body{margin:0;background:transparent}img{display:block;width:${size}px;height:${size}px}</style><img id="m" src="data:image/svg+xml;base64,${b64}">`;
		await win.loadURL("data:text/html;charset=utf-8," + encodeURIComponent(html));
		const b64Data = await win.webContents.executeJavaScript(`new Promise((resolve, reject) => {
			const img = document.getElementById("m");
			const draw = () => {
				const c = document.createElement("canvas");
				c.width = ${size}; c.height = ${size};
				const ctx = c.getContext("2d");
				ctx.drawImage(img, 0, 0, ${size}, ${size});
				const data = ctx.getImageData(0, 0, ${size}, ${size}).data;
				let binary = "";
				for (let i = 0; i < data.length; i += 0x8000) {
					binary += String.fromCharCode.apply(null, data.subarray(i, i + 0x8000));
				}
				resolve(btoa(binary));
			};
			if (img.complete && img.naturalWidth > 0) draw();
			else { img.onload = draw; img.onerror = () => reject(new Error("SVG load failed")); }
		})`);
		const raw = Buffer.from(b64Data, "base64");
		if (raw.length !== size * size * 4) {
			throw new Error(`expected ${size * size * 4} RGBA bytes, got ${raw.length}`);
		}
		return { width: size, height: size, pixels: new Uint8ClampedArray(raw) };
	} finally {
		win.destroy();
	}
}

// --- Main ----------------------------------------------------------------------------

app.whenReady().then(async () => {
	try {
		const logoSvg = fs.readFileSync(SOURCE_SVG, "utf8");
		const master = await renderSvgRaw(logoSvg, 1024);

		const frameAt = (size) => ({
			width: size,
			height: size,
			pixels: size === 1024 ? master.pixels : resample(master.pixels, 1024, 1024, size, size),
		});

		const pngSizes = [16, 24, 32, 48, 64, 128, 256, 512, 1024];
		const frames = new Map(pngSizes.map((size) => [size, frameAt(size)]));
		for (const size of pngSizes) {
			const frame = frames.get(size);
			const dest = path.join(OUT_ICONS, "png", `${size}x${size}.png`);
			fs.mkdirSync(path.dirname(dest), { recursive: true });
			fs.writeFileSync(dest, encodePng(frame.width, frame.height, frame.pixels));
		}

		const masterPng = encodePng(1024, 1024, master.pixels);
		fs.writeFileSync(path.join(OUT_ICONS, "png", "1024x1024.png"), masterPng);
		fs.writeFileSync(path.join(PUBLIC_DIR, "windowrec.png"), masterPng);

		const icoSizes = [16, 24, 32, 48, 64, 128, 256];
		writeIco(
			icoSizes.map((size) => frames.get(size)),
			path.join(OUT_ICONS, "win", "icon.ico"),
		);

		const icnsFrames = {
			16: frames.get(16),
			32: frames.get(32),
			64: frames.get(64),
			128: frames.get(128),
			256: frames.get(256),
			512: frames.get(512),
			1024: master,
		};
		writeIcns(icnsFrames, path.join(OUT_ICONS, "mac", "icon.icns"));

		// Monochrome menu-bar template: render at 128, box-resample to 32/16.
		const trayMaster = await renderSvgRaw(TRAY_SVG, 128);
		const tray32 = resample(trayMaster.pixels, 128, 128, 32, 32);
		const tray16 = resample(trayMaster.pixels, 128, 128, 16, 16);
		fs.writeFileSync(path.join(PUBLIC_DIR, "trayTemplate.png"), encodePng(16, 16, tray16));
		fs.writeFileSync(path.join(PUBLIC_DIR, "trayTemplate@2x.png"), encodePng(32, 32, tray32));
		fs.writeFileSync(path.join(ROOT, "build", "trayTemplate.svg"), TRAY_SVG);

		console.log("WindowRec icons regenerated from src/assets/windowrec-mark.svg");
	} catch (error) {
		console.error(error?.stack ?? error);
		process.exitCode = 1;
	}
	app.quit();
});
