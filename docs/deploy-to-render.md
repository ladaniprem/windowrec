# Deploying the WindowRec landing page to Render

## Live deployment (December 2026)

- **Live URL:** https://windowrec-landing-jlgz.onrender.com/
- **Render service:** `windowrec-landing-jlgz` (`srv-dcprbhcipgvc73bo6ra0`), Blueprint `exs-dcprb3p42hec739536dg`
- **Deploy repo:** https://github.com/ladaniprem/windowrec-landing (root = latest `release/web-1.0.0/site`, plus `render.yaml`)
- **Large downloads:** GitHub limits repo files to 100 MB, so `WindowRec.Setup.1.0.0-x64.exe` (533 MB) and `WindowRec-1.0.0-win-x64-portable.zip` (624 MB) are attached to release `v1.0.0`; Render `render.yaml` routes redirect `/downloads/...` to those release assets. The extension zip, `latest.yml` and blockmap live in the repo.
- **Updating:** run `npm run web:release`, copy `release/web-1.0.0/site` (latest build) into the `ladaniprem/windowrec-landing` repo (keep `render.yaml`), commit and push `main`; Render auto-deploys on push.

---

This guide takes the built landing page (and its download files) and puts it on
[Render](https://render.com) as a **Static Site**, step by step. No server code runs on
Render — it only serves files (HTML, JS, CSS, images, the installer, the zips).

The output you publish is the `site/` folder produced by:

```bash
npm run web:release
```

which rebuilds the Vite bundles and assembles `release/web-1.0.0/site/`:

```
release/web-1.0.0/site/
├── index.html              ← the landing page (copy of landing.html — what "/" opens)
├── landing.html            ← same landing page under its original name
├── assets/                 ← hashed JS/CSS chunks + fonts
├── downloads/
│   ├── WindowRec.Setup.1.0.0-x64.exe          ← Windows installer
│   ├── WindowRec.Setup.1.0.0-x64.exe.blockmap
│   ├── WindowRec-1.0.0-win-x64-portable.zip   ← portable build
│   ├── windowrec-extension.zip                ← Brave / Edge / Chrome extension
│   └── latest.yml
├── icons/, cursors/, fonts/, sounds/, wasm/, wallpapers/, windowrec.png …
└── RELEASE.txt
```

> **Important:** `dist/` itself must stay as built — its `index.html` is the **editor web
> build** that the Electron desktop app loads. The release script copies `landing.html`
> over the release folder's `index.html`, so `/` on Render shows the **landing page**.

## Before you deploy: where do the big downloads live?

Render Static Sites deploy from a Git repository (GitHub/GitLab/Bitbucket). **GitHub
rejects any single file over 100 MB**, and the installer (~231 MB) and portable zip
(~306 MB) are both bigger than that. So there are two things to do:

1. **Small files go in the site repo** — `windowrec-extension.zip` (40 KB) and the whole
   HTML/CSS/JS bundle are fine to commit.
2. **Big files go on a release host** — put `WindowRec.Setup.1.0.0-x64.exe` and
   `WindowRec-1.0.0-win-x64-portable.zip` on [GitHub Releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases)
   (up to 2 GB per file, free) or any bucket/CDN (Cloudflare R2, S3…). GitHub Releases
   gives each file a stable URL such as
   `https://github.com/<owner>/<repo>/releases/download/v1.0.0/WindowRec.Setup.1.0.0-x64.exe`.

Then point the landing page's download links at those URLs in
[`src/landing/site.ts`](../src/landing/site.ts):

```ts
export const DOWNLOADS = {
	version: "1.0.0",
	installer: "https://github.com/<owner>/<repo>/releases/download/v1.0.0/WindowRec.Setup.1.0.0-x64.exe",
	portable: "https://github.com/<owner>/<repo>/releases/download/v1.0.0/WindowRec-1.0.0-win-x64-portable.zip",
	extension: "/downloads/windowrec-extension.zip",
} as const;
```

`LINKS.download` is `DOWNLOADS.installer`, so every "Download" button on the page follows
it. Re-run `npm run web:release` after editing, and copy the new `site/` into your deploy
repo.

*(If your repo host allows large files and you would rather keep everything in one place,
leave the `/downloads/...` paths as they are and commit the `downloads/` folder — just
check your host's per-file limit first.)*

## Deploy with Render (Git-connected Static Site)

1. **Put the site in a Git repo.**
   ```bash
   cd release/web-1.0.0/site
   git init
   git add .
   git commit -m "WindowRec landing page 1.0.0"
   git remote add origin https://github.com/<you>/windowrec-landing.git
   git push -u origin main
   ```
   (If you changed the `DOWNLOADS` URLs, rebuild first so the committed site has them.)
2. In the [Render dashboard](https://dashboard.render.com): **New + → Static Site**, and
   connect that repository (authorize GitHub if asked).
3. Fill the form:

   | Field | Value |
   | --- | --- |
   | Name | `windowrec-landing` (anything you like) |
   | Branch | `main` |
   | Root Directory | *(leave empty)* |
   | **Build Command** | *(leave empty — the site is already built)* |
   | **Publish Directory** | `.` |

4. Click **Create Static Site**. Render clones the repo, sees `index.html`, and serves it
   at `https://<name>.onrender.com`.
5. Open the URL: the landing page loads; the Download buttons download the installer and
   the extension zip.

Render redeploys on every push to `main`. To publish a new version: rebuild locally
(`npm run web:release`), copy the updated `site/` into the repo, commit, push.

### Optional: redirects / headers

Render Static Sites read a `_redirects` file (Netlify-style) at the publish root, and
support custom headers in **Settings → Headers** (or in a Blueprint, below). Nothing is
required for this site — every route is a real file, and large `.exe` / `.zip` downloads
just stream.

## Deploy from a Blueprint (`render.yaml`)

Keep a `render.yaml` next to the site files if you prefer infrastructure-as-code:

```yaml
services:
  - type: web
    name: windowrec-landing
    runtime: static
    buildCommand: ""
    staticPublishPath: .
    headers:
      - path: /*
        name: X-Content-Type-Options
        value: nosniff
```

In Render: **New + → Blueprint**, pick the repo — Render creates the same static site.

## Custom domain (optional)

1. In the Render service: **Settings → Custom Domains → Add Custom Domain** and type
   `windowrec.app` (or your domain).
2. Render shows the DNS record to create at your domain registrar (CNAME to
   `<name>.onrender.com` for `www`, or an A / ALIAS record for the apex domain — Render
   lists the exact target values).
3. Wait for DNS to propagate; Render issues the TLS certificate automatically.

The extension links point at `https://windowrec.app/` (`LANDING_URL` in
`chrome-extension/links.js`); if your domain is different, update that constant and rebuild
the extension (`npm run windowrec:extension:build`) before attaching it to a store/release.

## Deploying the browser extension too

`windowrec-extension.zip` on the landing page is the store/developer-mode package
(`manifest.json` at the zip root):

- **Local / developer mode:** unzip, then `brave://extensions` or `edge://extensions` →
  Developer mode → **Load unpacked** → pick the folder (or load the
  `chrome-extension/` source folder directly).
- **Stores:** upload the same zip to the Chrome Web Store Developer Dashboard or the
  Microsoft Edge Partner Center. The extension only records; its "Open WindowRec" /
  "Open MCP settings" buttons use the `windowrec://` deep links the Windows installer
  registers.

## Checklist

- [ ] `npm run web:release` ran after the last code change (`release/web-1.0.0/site/index.html` is the landing page).
- [ ] Installer + portable URLs in `src/landing/site.ts` point at the uploaded release files.
- [ ] Extension zip in `site/downloads/` was rebuilt (`npm run windowrec:extension:build`, then `web:release`).
- [ ] Deploy repo holds `site/` at its root (so `index.html` is at the repo root, Publish Directory `.`).
- [ ] Render Static Site created and the URLs open + download.
- [ ] Optional: custom domain + TLS in Render settings; update `LANDING_URL` in the extension if the domain changed.
