# WindowRec Browser Recorder (Brave / Microsoft Edge / Chrome)

A Manifest V3 extension that **records only**: a **browser tab**, a **screen or window**
with a floating recording bar (timer, Pause / Resume, Stop), then saves the recording in the
browser and opens a preview page. From there one click hands the video to the **free
WindowRec desktop app for Windows** — the editor, AI edits and MCP all live there.

Download the desktop app from <https://windowrec.app/>.

## Install in developer mode

### Brave

1. Open `brave://extensions`.
2. Turn **Developer mode** on (top-right switch).
3. Click **Load unpacked**.
4. Select this `chrome-extension` folder (`D:\Downloads\screen-Recording\windowrec\chrome-extension`).
5. Pin **WindowRec Screen Recorder** to the toolbar (puzzle icon → pin).

### Microsoft Edge

1. Open `edge://extensions`.
2. Turn **Developer mode** on (left sidebar).
3. Click **Load unpacked**.
4. Select the same `chrome-extension` folder.
5. Pin the icon to the toolbar.

(Chrome works the same way at `chrome://extensions`.)

Chromium 116 or newer is required (uses the offscreen document API for tab capture).

## How to record

1. Click the WindowRec toolbar icon.
2. Pick a source:
   - **Record this tab** — records the current tab's picture. Tick *Include tab audio* to
     capture the tab's sound too.
   - **Record screen or window** — opens a small WindowRec page; click **Choose screen or
     window…** and pick in the browser's picker. *Include system audio (Windows)* captures
     the computer's sound where the source allows it.
3. A floating **recording bar** appears with the timer, **Pause / Resume** and **Stop**.
4. Press **Stop**. The bar says "Saving recording…", then the recording opens in a
   preview tab:
   - watch the video,
   - rename it and **Save video (.webm)**,
   - **Delete from browser** to discard it,
   - press **Open in WindowRec** — the file is saved to your Downloads folder and handed to
     the desktop app through the `windowrec://import?path=…` deep link, which opens the
     editor with that recording already imported.

## Continue editing in the desktop app (and AI / MCP)

The extension only records; editing happens in WindowRec for Windows:

1. If the app is installed (Windows 10/11, installer from <https://windowrec.app/>), click
   **Open in WindowRec**. Nothing opened? The app is not installed — the page shows a
   **download WindowRec** link.
2. In WindowRec, edit (trim, zoom, captions, voice/music, backgrounds, animations, AI edits
   via the in-app chat) and export an MP4.
3. **Connect an AI with MCP:** the popup and result page show the local endpoint
   `http://127.0.0.1:47821/mcp` with a Copy button. **Open MCP settings** uses
   `windowrec://mcp` to jump straight to *Settings → AI → MCP* in the app, where the server
   is enabled and the bearer token is shown. Register it in your AI client, for example:

   ```bash
   cmd mcp add --transport http --scope user windowrec http://127.0.0.1:47821/mcp \
     --header "Authorization: Bearer <token>"
   ```

The extension UI exposes recording; every other feature (editing, transcript, AI, MCP
guide) links to the desktop app or to the landing page.

## Deep links the extension uses

The Windows installer registers the `windowrec://` protocol and puts the `windowrec`
command on PATH (a shim in `%LOCALAPPDATA%\Microsoft\WindowsApps`):

| Link | Effect |
| --- | --- |
| `windowrec://import?path=<file>` | Open the editor and import the saved recording. |
| `windowrec://mcp` | Open the editor's AI / MCP settings. |
| `windowrec://open` | Open the editor. |

From a terminal: `windowrec bar show`, `windowrec bar hide`, `windowrec bar toggle`.

## Permissions

| Permission | Why |
| --- | --- |
| `activeTab` | Record the tab you clicked the extension on. |
| `tabCapture` | Capture the current tab's video (and tab audio). |
| `desktopCapture` | Let you pick a whole screen or another window. |
| `offscreen` | Keep the `MediaRecorder` running in a hidden document while recording. |
| `storage` | Keep the recording state and the last saved-file info. |
| `downloads` | Save the recording to disk and read its real path for the app hand-off. |
| `system.display` | Place the floating recording bar at the bottom-centre of your screen. |

## Files

| File | Role |
| --- | --- |
| `manifest.json` | MV3 manifest (permissions, action popup, service worker). |
| `background.js` | Service worker: state, tab/screen stream ids, offscreen document, bar window, badge, opens the result page. |
| `links.js` | Landing-page URLs, MCP endpoint and `windowrec://` deep-link helpers. |
| `offscreen.html`, `offscreen.js` | Hidden document that owns the `MediaRecorder`, pause/resume/stop, and stores the blob in IndexedDB (`windowrec` → `recordings`). |
| `bar.html`, `bar.css`, `bar.js` | Floating recording bar window (timer, Pause/Resume, Stop). |
| `popup.html`, `popup.css`, `popup.js` | Toolbar popup: start recording, status, last recording, Open WindowRec / Download, MCP endpoint + Open MCP settings. |
| `picker.html`, `picker.css`, `picker.js` | Page that opens the browser screen/window picker (`desktopCapture`). |
| `result.html`, `result.css`, `result.js` | Preview page: video, rename, **Open in WindowRec** (save + deep link), Save `.webm`, delete, MCP/landing links. |
| `icons/*.png` | Icons generated from the WindowRec mark. |

## Notes

- The floating bar is a separate small always-on-top popup window, so it is **not** part of
  a tab recording. In a whole-screen recording it is a window on the desktop and may appear
  in the frame — move it aside or record the tab/window instead.
- Tab audio works through Chromium's tab capture. System audio for a screen works on Windows
  when the chosen source supports it; window/tab sources usually fall back to video only.
- Recordings stay in the browser's IndexedDB until you delete them or clear extension data.
  Save the ones you want to keep.
- For store publishing use `npm run windowrec:extension:build` → `dist/windowrec-extension.zip`
  (`manifest.json` at the zip root); for local use load the folder unpacked as above.
