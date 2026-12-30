# Browser extension (Brave / Microsoft Edge / Chrome)

The WindowRec browser recorder lives in [`chrome-extension/`](../chrome-extension/README.md).
It is a Manifest V3 extension (Chromium 116+) — a **record-only** tool that records a
browser tab, a screen or a window with a floating recording bar, saves and previews the
video, and hands it to the WindowRec desktop app for editing.

## What the extension does

1. **Record** — from the toolbar popup:
   - *Record this tab* (optionally with tab audio), or
   - *Record screen or window* (browser picker, system audio on Windows where supported).
2. **Floating recording bar** — a small always-on-top popup window showing the timer,
   **Pause / Resume** and **Stop**. It is separate from the tab, so a tab recording does not
   include the bar.
3. **Save & preview** — after Stop the recording opens in a preview tab: video player,
   rename, **Save video (.webm)**, **Delete from browser**, and **Open in WindowRec**.
4. **Open in WindowRec (hand-off)** — the file is saved with the downloads API and its real
   path is passed to the installed desktop app through the `windowrec://import?path=…`
   deep link; the editor opens with that recording already imported. If the app is not
   installed the page shows a **download WindowRec** link to the landing page.
5. **AI & MCP** — the popup and result page show the local MCP endpoint
   (`http://127.0.0.1:47821/mcp`, copy button), **Open MCP settings** (`windowrec://mcp` →
   desktop app's *Settings → AI → MCP*) and a link to the MCP guide on the landing page.

The extension does not edit videos — every non-recording feature points to the desktop app
or the landing page. Recordings are stored in the browser's IndexedDB (`windowrec` →
`recordings`) until saved, deleted or the extension data is cleared.

## Install in developer mode

**Brave**

1. Go to `brave://extensions`.
2. Enable **Developer mode**.
3. **Load unpacked** → pick the `chrome-extension` folder in this repository.
4. Pin **WindowRec Screen Recorder** to the toolbar.

**Microsoft Edge**

1. Go to `edge://extensions`.
2. Enable **Developer mode**.
3. **Load unpacked** → pick the `chrome-extension` folder.
4. Pin the extension to the toolbar.

## Publish

- Bundle: `npm run windowrec:extension:build` (validates the files and writes
  `chrome-extension/dist/windowrec-extension.zip`) — or simply zip the folder so
  `manifest.json` sits at the zip root. The zip also ships on the landing page at
  `/downloads/windowrec-extension.zip`.
- Brave / Edge / Chrome store listings accept the same MV3 folder.

## Files

| File | Purpose |
| --- | --- |
| `manifest.json` | MV3 manifest with permissions and the toolbar popup. |
| `background.js` | Service worker — state, stream ids, offscreen recorder, bar window, badge, opens the preview tab. |
| `links.js` | Landing URLs, MCP endpoint, `windowrec://` deep-link helper. |
| `offscreen.html` / `offscreen.js` | Hidden MediaRecorder document (tab + desktop streams), pause/resume/stop, IndexedDB save. |
| `bar.html` / `bar.css` / `bar.js` | Floating recording bar (timer, Pause/Resume, Stop). |
| `popup.html` / `popup.css` / `popup.js` | Toolbar popup: record, status, last recording, Open WindowRec / Download, MCP block. |
| `picker.html` / `picker.css` / `picker.js` | Browser screen/window picker page. |
| `result.html` / `result.css` / `result.js` | Preview, rename, Open in WindowRec (save + deep link), Save `.webm`, delete, AI/MCP card. |
| `icons/` | 16/32/48/128 px icons generated from the WindowRec mark. |

## Deep links (registered by the Windows installer)

| Link | Effect in the desktop app |
| --- | --- |
| `windowrec://import?path=<file>` | Open the editor and import the saved recording. |
| `windowrec://mcp` | Open the editor's AI / MCP settings. |
| `windowrec://open` | Open the editor. |

The installer also puts a `windowrec` command on PATH (`windowrec bar show|hide|toggle`,
`windowrec export …`, `windowrec mcp`). See
[deploy-to-render.md](./deploy-to-render.md) for how the extension zip is published with the
landing page.

## Notes

- A whole-screen recording shows the floating bar as a desktop window (move it aside if the
  capture should not show it); a tab recording never includes it.
- Window and tab sources usually cannot carry system audio — the recorder falls back to
  video only when the audio constraint is refused.
- For editing, recording the desktop (window/app + webcam + cursor + AI) use the WindowRec
  desktop app itself.
- System design walkthrough:
  [system-design-guide.md](./system-design-guide.md) · lessons learned:
  [learnings.md](./learnings.md).
