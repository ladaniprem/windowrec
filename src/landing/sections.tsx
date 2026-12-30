import { type CSSProperties, Fragment } from "react";
import {
	AudioMixer,
	Brand,
	DiskBar,
	DownloadCta,
	Lyric,
	RecordOrb,
	Rim,
	Shot,
	SupportLink,
	TimelineBand,
	WindowFrame,
} from "./components";
import { Icon } from "./icons";
import { DOWNLOADS, LINKS, NAV, SITE } from "./site";

type Vars = CSSProperties & Record<`--${string}`, string | number>;

/* ---------- Header ---------- */

export function SiteHeader() {
	return (
		<header className="site-header">
			<div className="container bar">
				<a className="brand" href="#top" aria-label="WindowRec, home">
					<Brand height={26} />
				</a>

				<nav className="nav" aria-label="Main">
					<ul role="list">
						{NAV.map((item) => (
							<li key={item.href}>
								<a href={item.href}>{item.label}</a>
							</li>
						))}
					</ul>
				</nav>

				<div className="actions">
					<a className="button button-primary button-small" href={LINKS.download}>
						<Icon name="download" size="18px" />
						Download
					</a>
				</div>
			</div>
		</header>
	);
}

/* ---------- Hero ---------- */

const HERO_LINES = ["Your screen", "is a studio", "with WindowRec."];

export function Hero() {
	let word = 0;
	const lines = HERO_LINES.map((line) => line.split(" ").map((text) => ({ text, at: word++ })));

	return (
		<section className="hero" id="top" aria-labelledby="hero-title">
			<div className="container layout">
				<div className="words">
					<h1 id="hero-title">
						{lines.map((line, lineIndex) => (
							<span key={lineIndex} className="line">
								{line.map(({ text, at }) => (
									<Fragment key={text}>
										<span className="word" style={{ "--at": at } as Vars}>
											{text}
										</span>{" "}
									</Fragment>
								))}
							</span>
						))}
					</h1>
					<p className="section-intro">On Windows, and built for takes up to five hours.</p>
					<DownloadCta
						align="start"
						secondary={
							<a className="button button-secondary" href="#record">
								<Icon name="play-circle" size="22px" />
								See how it works
							</a>
						}
					/>
				</div>

				<div className="stage">
					<div className="record" aria-hidden="true">
						<RecordOrb />
					</div>
					<WindowFrame className="stage-window" theme="dark">
						<Shot name="editor" />
					</WindowFrame>
				</div>
			</div>
		</section>
	);
}

/* ---------- Trust ---------- */

const TRUST_FACTS = ["No account needed.", "No uploads.", "Free for Windows."];

export function Trust() {
	return (
		<section className="side trust" id="glance" aria-labelledby="trust-title">
			<Rim />
			<div className="container">
				<h2 id="trust-title" className="visually-hidden">
					WindowRec at a glance
				</h2>
				<ul role="list">
					{TRUST_FACTS.map((fact) => (
						<li key={fact}>
							<Lyric as="p" text={fact} className="fact" />
						</li>
					))}
				</ul>
				<div className="note">
					<p>
						Your recordings stay on your PC, your keys stay in the OS secure storage, and the MCP
						server only listens on loopback.
					</p>
					<a className="arrow-link" href="#faq">
						See everything WindowRec keeps local <Icon name="arrow-forward" size="20px" />
					</a>
				</div>
			</div>
		</section>
	);
}

/* ---------- Compression ---------- */

export function Compression() {
	return (
		<section className="side web-player" id="record" aria-labelledby="record-title">
			<div className="container">
				<p className="state">Smart compression, built in</p>
				<div className="side-head">
					<Lyric id="record-title" text="Record it all. Keep it small." />
					<p className="section-intro">
						WindowRec spends bits where the picture needs them and stops inflating the bill on
						static screens. Five hours at 1080p60 lands at about 34 GB instead of 69 GB — same
						resolution, frame rate and quality.
					</p>
				</div>

				<ul role="list" className="showcase" aria-label="WindowRec screens">
					<li className="main">
						<WindowFrame theme="dark">
							<Shot name="editor" />
						</WindowFrame>
					</li>
					<li>
						<WindowFrame theme="dark">
							<Shot name="record" />
						</WindowFrame>
					</li>
					<li>
						<WindowFrame theme="dark">
							<Shot name="export" />
						</WindowFrame>
					</li>
				</ul>

				<div className="desk">
					<div className="half" id="download-cta">
						<h3>Try it on your PC</h3>
						<p>
							Free for Windows 10/11. Download the installer, pick a window and start recording — no
							account, no upload, nothing leaves your machine.
						</p>
						<a className="button button-primary open" href={LINKS.download}>
							<Icon name="download" size="22px" />
							Download for Windows
						</a>
						<p className="small">
							Windows 10/11 · 64-bit (x64) · v{DOWNLOADS.version}
						</p>
						<div className="dl-list" aria-label="Downloads">
							<a className="dl-link" href={LINKS.download}>
								<Icon name="download" size="18px" />
								<span className="dl-text">
									<span className="dl-name">WindowRec installer</span>
									<span className="dl-meta">
										Windows .exe · 533 MB · offline transcription included
									</span>
								</span>
							</a>
							<a className="dl-link" href={DOWNLOADS.portable}>
								<Icon name="download" size="18px" />
								<span className="dl-text">
									<span className="dl-name">Portable build</span>
									<span className="dl-meta">Windows .zip · 624 MB · no install</span>
								</span>
							</a>
							<a className="dl-link" href={DOWNLOADS.extension}>
								<Icon name="download" size="18px" />
								<span className="dl-text">
									<span className="dl-name">Browser extension</span>
									<span className="dl-meta">
										.zip · 51 KB · Brave / Edge / Chrome · developer mode
									</span>
								</span>
							</a>
						</div>
						<p className="small">
							Unsigned build — Windows SmartScreen may ask you to confirm the publisher.
						</p>
					</div>

					<div className="half">
						<h3>Long-take budget</h3>
						<DiskBar />
						<ul className="half-facts">
							<li>
								<Icon name="check" size="16px" /> Screen-tuned 0.12 bits per pixel, per frame
							</li>
							<li>
								<Icon name="check" size="16px" /> Frame-rate scaled: 30 fps spends half of 60 fps
							</li>
							<li>
								<Icon name="check" size="16px" /> Streams to disk every second, no memory build-up
							</li>
						</ul>
					</div>
				</div>
			</div>
		</section>
	);
}

/* ---------- Capture (features) ---------- */

const CAPTURE_POINTS = [
	{
		title: "Pick the exact window",
		text: "Record one app window or the full display, at the resolution and frame rate the screen runs.",
	},
	{
		title: "Capture the sound",
		text: "System audio and microphone together, captured with the picture from the very first frame.",
	},
	{
		title: "Camera where you want it",
		text: "A webcam picture-in-picture overlay, sized and placed right inside the recording.",
	},
	{
		title: "HUD and countdown",
		text: "An adjustable recording HUD and countdown, so every take starts cleanly and stays on time.",
	},
	{
		title: "Streams straight to disk",
		text: "One-second chunks are appended as they arrive. A five-hour take never sits in memory.",
	},
	{
		title: "Local-first, always",
		text: "No account, no uploads. Recordings, keys and transcripts stay on your computer.",
	},
];

export function Capture() {
	return (
		<section className="side library" id="capture" aria-labelledby="capture-title">
			<div className="container">
				<div className="side-head">
					<Lyric id="capture-title" text="Any window, in one take." />
					<p className="section-intro">
						A single window or your whole display, with system sound, microphone and your camera
						exactly where you want them.
					</p>
				</div>
				<div className="layout">
					<ul role="list" className="points">
						{CAPTURE_POINTS.map((point) => (
							<li key={point.title}>
								<h3>{point.title}</h3>
								<p>{point.text}</p>
							</li>
						))}
					</ul>
					<div className="pair">
						<WindowFrame className="front" theme="dark">
							<Shot name="capture" />
						</WindowFrame>
						<WindowFrame className="back" theme="dark">
							<Shot name="record" />
						</WindowFrame>
					</div>
				</div>
			</div>
		</section>
	);
}

/* ---------- Editing / AI (amber) ---------- */

export function Editing() {
	return (
		<section className="side listening" id="ai" aria-labelledby="editing-title">
			<div className="container">
				<Lyric
					id="editing-title"
					text="Ask for the edit. Watch it happen."
					className="listening-title"
				/>
				<div className="layout">
					<div>
						<p className="section-intro">
							Connect the provider you already pay for, or let an external AI agent drive WindowRec
							over MCP. It sees the real project, edits the real timeline and leaves every change as
							one undo step.
						</p>
						<AudioMixer />
					</div>
					<div className="pair">
						<WindowFrame className="front" theme="dark">
							<Shot name="ai" />
						</WindowFrame>
						<WindowFrame className="back" theme="dark">
							<Shot name="audio" />
						</WindowFrame>
					</div>
				</div>
			</div>
		</section>
	);
}

/* ---------- Use cases (violet) ---------- */

const USE_CASES = [
	{
		title: "Product demos",
		text: "Show the feature actually working — zoom into the click, caption the moment, export a launch-ready clip in minutes.",
		fact: "20 seconds to 5 hours",
	},
	{
		title: "Bug reports",
		text: "Frame the exact moment it broke, blur anything sensitive and hand over a repro they can watch in one tap.",
		fact: "MP4 · GIF · frames",
	},
	{
		title: "Tutorials",
		text: "Guide the eye with voiceover, click-powered zooms and trimmed pacing that keeps people watching to the end.",
		fact: "Loudness normalised",
	},
	{
		title: "Team updates",
		text: "Turn a half-hour screen share into a crisp, skimmable update the whole team actually finishes.",
		fact: "34 GB for five hours",
	},
];

export function UseCases() {
	return (
		<section className="side together" id="use-cases" aria-labelledby="usecases-title">
			<div className="container">
				<div className="side-head">
					<Lyric id="usecases-title" text="From a 20-second demo to a five-hour session." />
					<p className="section-intro">
						One recorder for the launch walkthrough, the bug repro, the tutorial and the weekly
						update. Same window, same quality — from a quick clip to an all-day capture.
					</p>
				</div>
			</div>

			<TimelineBand />

			<div className="container">
				<ul role="list" className="features">
					{USE_CASES.map((feature) => (
						<li key={feature.title}>
							<h3>{feature.title}</h3>
							<p>{feature.text}</p>
							<p className="fact">{feature.fact}</p>
						</li>
					))}
				</ul>
			</div>
		</section>
	);
}

/* ---------- FAQ ---------- */

const FAQS = [
	{
		id: "faq-free",
		q: "Is WindowRec free?",
		answer: (
			<>
				<p>
					Yes. WindowRec is free to use on Windows 10/11. There is no account and no upload:
					recordings are written to your disk, and your API keys stay in OS secure storage.
				</p>
				<p>
					Grab the installer, portable build or browser extension from the{" "}
					<a href="#community">downloads section</a>.
				</p>
			</>
		),
	},
	{
		id: "faq-compression",
		q: "How does a 5-hour take stay small?",
		answer: (
			<>
				<p>
					WindowRec uses an adaptive H.264 budget tuned for screen content — 0.12 bits per pixel per
					frame, capped at the native encoder budgets (45 / 28 / 18 Mb/s) and scaled by the real
					frame rate.
				</p>
				<p>
					At 1080p60 a 5-hour take drops from ~69 GB to ~34 GB; at 30 fps it drops to ~17 GB, with
					the same resolution and frame rate.
				</p>
			</>
		),
	},
	{
		id: "faq-ai",
		q: "Can AI edit my project?",
		answer: (
			<p>
				Yes — from the built-in agent or from external MCP clients like Claude Code, Codex, Cursor,
				Gemini CLI, Antigravity and OpenCode. Every edit to the open project lands as one undo step,
				and stale edits are rejected instead of overwriting your work.
			</p>
		),
	},
	{
		id: "faq-privacy",
		q: "Where do API keys and recordings live?",
		answer: (
			<p>
				On your computer. Recordings are written locally, API keys are stored in OS secure storage,
				and the AI editor can talk to Claude, OpenAI, Gemini and OpenRouter. The built-in MCP
				server only listens on loopback.
			</p>
		),
	},
	{
		id: "faq-requirements",
		q: "What do I need?",
		answer: (
			<p>
				A 64-bit Windows 10 or 11 PC (the downloads are x64; ARM64 Windows runs the x64 build under
				emulation). Capture, preview, export and the native compositor all run locally on Windows.
				AI features only need a provider key if you turn them on.
			</p>
		),
	},
	{
		id: "faq-transcription",
		q: "Does transcription work offline?",
		answer: (
			<p>
				Yes. The Windows installer bundles the Whisper model and Silero VAD, so speech-to-text and
				captions run on your computer — no model download on first run and no upload.
			</p>
		),
	},
	{
		id: "faq-formats",
		q: "What can it export?",
		answer: (
			<p>
				MP4 with H.264/H.265 and hardware encoding, a palette-aware GIF for chat, and JPEG frames
				rendered straight from the timeline with annotations baked in. Same project, same timeline,
				no round-trips to another editor.
			</p>
		),
	},
];

export function Faq() {
	return (
		<section className="side faq" id="faq" aria-labelledby="faq-title">
			<div className="container layout">
				<div className="intro">
					<Lyric id="faq-title" text="Before you record" className="faq-title" />
					<p>
						Didn't find yours? The answers below cover recording, compression, AI editing,
						transcription and MCP.
					</p>
					<a className="button button-primary" href="#get-stash">
						<Icon name="download" size="22px" />
						Get WindowRec
					</a>
				</div>

				<div className="list">
					{FAQS.map((faq) => (
						<details key={faq.id}>
							<summary>
								{faq.q}
								<span className="sign" aria-hidden="true" />
							</summary>
							<div className="answer" id={faq.id}>
								{faq.answer}
							</div>
						</details>
					))}
				</div>
			</div>
		</section>
	);
}

/* ---------- Community ---------- */

export function Community() {
	return (
		<section className="community" id="community" aria-labelledby="community-title">
			<div className="container">
				<Lyric
					id="community-title"
					text="Get WindowRec on your PC."
					className="community-title"
				/>

				<div className="doors">
					<a className="door installer" href={LINKS.download}>
						<Icon name="download" size="52px" />
						<div className="words">
							<h3>Download for Windows</h3>
							<p>
								WindowRec {DOWNLOADS.version} for 64-bit Windows 10/11 (x64). Pick a window, record,
								then edit and export — no account, no upload, nothing leaves your machine.
							</p>
						</div>
					</a>
					<a className="door portable" href={DOWNLOADS.portable}>
						<Icon name="computer" size="52px" />
						<div className="words">
							<h3>Take it portable</h3>
							<p>
								Prefer no install? Unzip the portable build and run WindowRec.exe from the folder.
								The browser extension is on the shelf below too.
							</p>
						</div>
					</a>
				</div>

				<div className="support">
					<div>
						<h3>Everything in the box</h3>
						<p>
							WindowRec is free for Windows 10/11, with no ads, no account, and no upload. Pick the
							download that suits you.
						</p>
						<p>
							The installer adds the recorder, editor, AI chat, local MCP server and windowrec://
							links.
						</p>
					</div>
					<ul role="list" className="support-links">
						<li>
							<SupportLink href={LINKS.download} icon="download">
								Windows installer
							</SupportLink>
						</li>
						<li>
							<SupportLink href={DOWNLOADS.portable} icon="computer">
								Portable build
							</SupportLink>
						</li>
						<li>
							<SupportLink href={DOWNLOADS.extension} icon="code">
								Browser extension
							</SupportLink>
						</li>
						<li>
							<SupportLink href="#faq-requirements" icon="check">
								System requirements
							</SupportLink>
						</li>
					</ul>
				</div>
			</div>
		</section>
	);
}

/* ---------- Final CTA ---------- */

export function FinalCta() {
	return (
		<section className="side final" id="get-stash" aria-labelledby="final-title">
			<div className="container words">
				<Lyric id="final-title" text="Press record." className="final-title" />
				<p className="section-intro">
					Free, with no account needed. Install WindowRec, pick a window, and record your first
					take.
				</p>
				<DownloadCta />
			</div>
			<div className="horizon" aria-hidden="true">
				<div className="record">
					<RecordOrb />
				</div>
			</div>
		</section>
	);
}

/* ---------- Footer ---------- */

const FOOTER_COLUMNS = [
	{
		title: "WindowRec",
		links: [
			{ href: LINKS.download, label: "Download" },
			{ href: DOWNLOADS.portable, label: "Portable build" },
			{ href: DOWNLOADS.extension, label: "Browser extension" },
			{ href: "#record", label: "Compression" },
			{ href: "#features", label: "Features" },
			{ href: "#faq", label: "FAQ" },
		],
	},
	{
		title: "Product",
		links: [
			{ href: "#ai", label: "AI editing" },
			{ href: "#use-cases", label: "Use cases" },
			{ href: "#faq-ai", label: "MCP editing" },
			{ href: "#faq-formats", label: "Export formats" },
		],
	},
	{
		title: "Downloads",
		links: [
			{ href: DOWNLOADS.installer, label: "Windows installer" },
			{ href: DOWNLOADS.portable, label: "Portable .zip" },
			{ href: DOWNLOADS.extension, label: "Chrome extension" },
			{ href: "#faq-requirements", label: "System requirements" },
		],
	},
];

export function SiteFooter() {
	return (
		<footer className="site-footer">
			<div className="container">
				<div className="top">
					<div className="about">
						<a className="brand" href="#top" aria-label="WindowRec, home">
							<Brand height={32} />
						</a>
						<p>
							Record windows and your screen on Windows, then edit with AI and export polished
							demos. Free for Windows 10/11.
						</p>
					</div>

					{FOOTER_COLUMNS.map((column) => (
						<nav key={column.title} className="column" aria-label={column.title}>
							<h2>{column.title}</h2>
							<ul role="list">
								{column.links.map((link) => (
									<li key={`${column.title}-${link.label}`}>
										<a href={link.href}>{link.label}</a>
									</li>
								))}
							</ul>
						</nav>
					))}
				</div>

				<div className="footer-word" aria-hidden="true">
					{SITE.name.split("").map((letter, index) => (
						<span key={`${letter}-${index}`} style={{ "--i": index } as Vars}>
							{letter}
						</span>
					))}
				</div>
			</div>
		</footer>
	);
}

/* ---------- Mini player ---------- */

const TRACKS = [
	{ timeline: "--play-top", title: "Your screen" },
	{ timeline: "--play-glance", title: "At a glance" },
	{ timeline: "--play-record", title: "Long takes" },
	{ timeline: "--play-capture", title: "One take" },
	{ timeline: "--play-ai", title: "Ask the edit" },
	{ timeline: "--play-usecases", title: "Any demo" },
	{ timeline: "--play-faq", title: "Before you record" },
	{ timeline: "--play-community", title: "Get WindowRec" },
	{ timeline: "--play-end", title: "Press record" },
];

export function MiniPlayer() {
	const jumpToCurrentSection = () => {
		const ids = [
			"top",
			"glance",
			"record",
			"capture",
			"ai",
			"use-cases",
			"faq",
			"community",
			"get-stash",
		];
		const mid = window.innerHeight / 2;
		for (const id of ids) {
			const el = document.getElementById(id);
			if (!el) continue;
			const rect = el.getBoundingClientRect();
			if (rect.top <= mid && rect.bottom >= mid) {
				el.scrollIntoView({ behavior: "smooth", block: "start" });
				return;
			}
		}
		window.scrollTo({ top: 0, behavior: "smooth" });
	};

	return (
		<div className="mini">
			<span className="line" aria-hidden="true" />
			<span className="rec" aria-hidden="true" />
			<a className="art-link" href="#top" aria-label="WindowRec, back to top">
				<img className="art" src="/windowrec.png" alt="" width={46} height={46} />
			</a>
			<button
				type="button"
				className="track"
				onClick={jumpToCurrentSection}
				title="Jump to this section"
			>
				<span className="titles" aria-hidden="true">
					{TRACKS.map(({ timeline, title }) => (
						<span key={timeline} style={{ animationTimeline: timeline } as Vars}>
							{title}
						</span>
					))}
				</span>
				<span className="artist">{SITE.name}</span>
			</button>
			<a className="button button-primary button-small" href={LINKS.download}>
				<Icon name="download" size="18px" />
				Download
			</a>
		</div>
	);
}
