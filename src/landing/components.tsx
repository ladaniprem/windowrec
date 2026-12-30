import { type CSSProperties, Fragment, type ReactNode } from "react";
import logoMark from "@/assets/windowrec-mark.svg";
import { Icon, type IconName } from "./icons";
import { DOWNLOADS, LINKS, SITE } from "./site";

type Vars = CSSProperties & Record<`--${string}`, string | number>;

export function cx(...parts: Array<string | false | null | undefined>) {
	return parts.filter(Boolean).join(" ");
}

/* ---------- Brand ---------- */

export function Brand({ height = 28, word = true }: { height?: number; word?: boolean }) {
	return (
		<span className="brand-lockup" style={{ fontSize: height * 0.78 }}>
			<img className="brand-mark" src={logoMark} alt="" width={height} height={height} />
			{word && <span className="brand-word">{SITE.name}</span>}
		</span>
	);
}

/* ---------- Lyric: a line that lights up word by word ---------- */

interface LyricProps {
	text: string;
	as?: "h2" | "p" | "span";
	id?: string;
	className?: string;
}

export function Lyric({ text, as: Tag = "h2", id, className }: LyricProps) {
	const words = text.split(" ");
	return (
		<Tag id={id} className={cx("lyric", className)} style={{ "--words": words.length } as Vars}>
			{words.map((word, index) => (
				<Fragment key={`${word}-${index}`}>
					<span className="word" style={{ "--at": index } as Vars}>
						{word}
					</span>{" "}
				</Fragment>
			))}
		</Tag>
	);
}

/* ---------- Record orb: a giant record button with pulsing rings ---------- */

export function RecordOrb({ children }: { children?: ReactNode }) {
	return (
		<div className="rec-orb">
			<span className="rec-halo" aria-hidden="true" />
			<span className="rec-dial" aria-hidden="true" />
			<svg className="rec-waves" viewBox="-100 -100 200 200" aria-hidden="true" focusable="false">
				{Array.from({ length: 64 }).map((_, index) => {
					const height = 5 + ((index * 53) % 17);
					return (
						<line
							key={index}
							x1="0"
							y1={-60 - height}
							x2="0"
							y2="-60"
							transform={`rotate(${(index / 64) * 360})`}
							style={{ animationDelay: `${-(index * 0.11).toFixed(2)}s` }}
						/>
					);
				})}
			</svg>
			<span className="rec-ping p1" aria-hidden="true" />
			<span className="rec-ping p2" aria-hidden="true" />
			<span className="rec-ping p3" aria-hidden="true" />
			<span className="rec-core" aria-hidden="true">
				<span className="rec-shine" />
				<span className="rec-ring" />
				<span className="rec-dot" />
			</span>
			{children}
		</div>
	);
}

/* ---------- Rim: features printed round the rim ---------- */

const RIM_FEATURES = [
	"Window or full display",
	"System audio + microphone",
	"Webcam picture-in-picture",
	"Recording HUD and countdown",
	"5-hour smart compression",
	"AI editing in the timeline",
	"MCP server for agents",
	"Cursor zoom and clicks",
	"Captions and annotations",
	"Blur and mosaic regions",
	"MP4, GIF and frames",
	"Loudness normalised audio",
	"Streams straight to disk",
	"Free for Windows",
];
const RIM_GAP = "\u2002\u2022\u2002";
const RIM_ONCE = RIM_FEATURES.map((feature) => feature + RIM_GAP).join("");
/** Average glyph width of Space Grotesk bold, in em: measured on the original list (312 chars / 153.3em). */
const AVG_EM = 0.4915;

export function Rim() {
	const prints = [
		{ name: "wide", radius: 966, times: 2 },
		{ name: "narrow", radius: 938, times: 1 },
	].map((print) => ({
		...print,
		size: (2 * Math.PI * print.radius) / (print.times * RIM_ONCE.length * AVG_EM),
	}));

	return (
		<>
			<ul className="visually-hidden" aria-label="Major features">
				{RIM_FEATURES.map((feature) => (
					<li key={feature}>{feature}</li>
				))}
			</ul>
			<div className="rim" aria-hidden="true">
				{prints.map(({ name, radius, size, times }) => (
					<svg key={name} className={name} viewBox="-1000 -1000 2000 2000" focusable="false">
						<path
							id={`rim-${name}`}
							d={`M0 ${-radius}A${radius} ${radius} 0 1 1 -0.01 ${-radius}`}
							fill="none"
						/>
						<text fontSize={size}>
							<textPath
								href={`#rim-${name}`}
								textLength={Math.floor(2 * Math.PI * radius) - 1}
								lengthAdjust="spacing"
							>
								{RIM_ONCE.repeat(times)}
							</textPath>
						</text>
					</svg>
				))}
			</div>
		</>
	);
}

/* ---------- Recording timeline: the editor's tracks, drawn ---------- */

export function TimelineBand() {
	return (
		<div className="studio" aria-hidden="true">
			<div className="studio-inner">
				<div className="studio-meta">
					<span className="studio-live">REC</span>
					<span>Chrome — launch-demo</span>
					<span>1920 × 1080 · 60 fps</span>
					<span>02:14:08</span>
				</div>
				<div className="studio-frames">
					{Array.from({ length: 8 }).map((_, index) => (
						<span key={index} className="studio-frame">
							<span className="studio-frame-bar">
								<i />
								<i />
								<i />
							</span>
							<span className="studio-frame-lines">
								<i />
								<i />
								<i />
							</span>
						</span>
					))}
				</div>
				<div className="studio-ruler">
					<span>0:00</span>
					<span>0:15</span>
					<span>0:30</span>
					<span>0:45</span>
					<span>1:00</span>
				</div>
				<div className="studio-track">
					<span className="studio-clip clip-video">
						<b>Screen take</b>
						<em>Chrome — launch-demo</em>
					</span>
					<span className="studio-clip clip-zoom">Zoom</span>
					<span className="studio-clip clip-trim">Trim</span>
					<span className="studio-clip clip-caption">Caption</span>
					<span className="studio-clip clip-voice">Voiceover</span>
				</div>
				<div className="studio-track studio-track--audio">
					<span className="studio-clip clip-audio">System + mic</span>
					<span className="studio-clip clip-zoom">Zoom</span>
					<span className="studio-clip clip-caption">Caption</span>
					<span className="studio-clip clip-audio">System + mic</span>
				</div>
				<span className="studio-playhead">
					<em>00:23</em>
				</span>
			</div>
		</div>
	);
}

/* ---------- Audio mixer: the machinery's faders, drawn ---------- */

const MIX_BANDS = ["-30", "-24", "-18", "-12", "-6", "0", "+3", "+6", "+9", "+12"];
const MIX_LOOKS: { name: string; bands: number[] }[] = [
	{ name: "Balanced", bands: [0, 0.5, 1, 1.5, 2, 2.5, 2, 1.5, 1, 0.5] },
	{ name: "Mic forward", bands: [-1, -0.5, 1, 2.5, 3.5, 4, 3.5, 2, 1, 0] },
	{ name: "System", bands: [3, 3, 2.5, 2, 1, 0.5, 0, 0, 0, 0] },
	{ name: "Voiceover", bands: [-2, -1.5, -0.5, 0.5, 1.5, 2.5, 3, 2.5, 1.5, 0.5] },
	{ name: "Quiet room", bands: [-1.5, -1, -0.5, 0, 0.5, 1, 1.5, 1.5, 1, 0.5] },
];
const MIX_REST = MIX_LOOKS[0];

export function AudioMixer() {
	return (
		<div className="equalizer">
			<div className="top">
				<h3>Audio mix</h3>
				<p className="looks" aria-hidden="true">
					{MIX_LOOKS.map((look, index) => (
						<span
							key={look.name}
							className={look === MIX_REST ? "rest" : undefined}
							style={{ "--turn": index } as Vars}
						>
							{look.name}
						</span>
					))}
				</p>
			</div>
			<div className="bands" aria-hidden="true">
				{MIX_BANDS.map((band, index) => (
					<span key={band} className="band">
						<span
							className="knob"
							style={
								Object.fromEntries([
									["--db", MIX_REST.bands[index]],
									...MIX_LOOKS.map((look, lookIndex) => [`--look-${lookIndex}`, look.bands[index]]),
								]) as Vars
							}
						/>
					</span>
				))}
			</div>
			<div className="hz" aria-hidden="true">
				{MIX_BANDS.map((band) => (
					<span key={band}>{band}</span>
				))}
			</div>
			<p>
				Mix system sound, microphone and voiceover. Loudness is normalised on export, with speed
				regions conformed through atempo.
			</p>
		</div>
	);
}

/* ---------- App window frame + UI shots ---------- */

export function WindowFrame({
	children,
	theme = "dark",
	className,
	title = "WindowRec",
}: {
	children: ReactNode;
	theme?: "dark" | "light";
	className?: string;
	title?: string;
}) {
	return (
		<div className={cx("app-window", `is-${theme}`, className)}>
			<div className="window">
				<div className="bar" aria-hidden="true">
					<span className="dots">
						<i />
						<i />
						<i />
					</span>
					<span className="title">
						<img src={logoMark} alt="" />
						{title}
					</span>
					<span className="controls">
						<i />
						<i />
						<i />
					</span>
				</div>
				<div className="window-body">{children}</div>
			</div>
		</div>
	);
}

function ShotEditor() {
	return (
		<div className="shot shot-editor">
			<div className="se-top">
				<span className="se-brand">
					<img src={logoMark} alt="" />
					WindowRec
				</span>
				<span className="se-tabs">
					<i>Media</i>
					<i className="on">Edit</i>
					<i>Rec</i>
				</span>
				<span className="se-export">Export</span>
			</div>
			<div className="se-body">
				<div className="se-preview">
					<div className="se-stage">
						<div className="se-win">
							<span className="se-winbar">
								<i />
								<i />
								<i />
								<b>launch-demo.tsx</b>
							</span>
							<span className="se-lines">
								<i />
								<i />
								<i />
								<i />
								<i />
							</span>
						</div>
						<span className="se-zoom" />
						<span className="se-caption">Your screen. A whole studio.</span>
						<span className="se-cam" />
					</div>
					<div className="se-meta">
						<span className="se-rec">REC</span>
						<span>02:14:08</span>
						<span>1920 × 1080</span>
						<span>60 fps</span>
					</div>
				</div>
				<div className="se-side">
					<div className="se-side-head">
						<span>AI editor</span>
						<em>Connected</em>
					</div>
					<p className="se-chat se-me">
						Make this a 30-second demo. Zoom on each click and caption it.
					</p>
					<p className="se-chat se-ai">
						Trimmed pauses, added 4 zooms and 6 captions. Export is ready.
					</p>
					<div className="se-chips">
						<span>addZoom</span>
						<span>addTrim</span>
						<span>addCaption</span>
					</div>
				</div>
			</div>
			<div className="se-tl">
				<div className="se-ruler">
					<span>0:00</span>
					<span>0:10</span>
					<span>0:20</span>
					<span>0:30</span>
				</div>
				<div className="se-track">
					<span className="se-clip se-clip-video">Screen take</span>
					<span className="se-clip se-clip-zoom">Zoom</span>
					<span className="se-clip se-clip-ann">Caption</span>
				</div>
				<div className="se-track">
					<span className="se-clip se-clip-audio">System + mic</span>
					<span className="se-clip se-clip-voice">Voiceover</span>
				</div>
			</div>
		</div>
	);
}

function ShotRecord() {
	return (
		<div className="shot shot-record">
			<div className="sr-top">
				<span className="sr-pill">REC</span>
				<span className="sr-time">02:14:08</span>
				<span className="sr-res">1920 × 1080 · 60 fps</span>
			</div>
			<div className="sr-body">
				<div className="sr-source">
					<span className="sr-thumb">
						<i />
						<i />
						<i />
					</span>
					<span className="sr-source-text">
						<strong>Chrome — launch-demo</strong>
						<small>Window · 1280 × 720</small>
					</span>
				</div>
				<div className="sr-hud">
					<span className="sr-meters">
						{Array.from({ length: 9 }).map((_, index) => (
							<i key={index} style={{ height: `${30 + ((index * 29) % 65)}%` }} />
						))}
					</span>
					<span className="sr-cam" />
					<span className="sr-ring">
						<b>3</b>
					</span>
				</div>
			</div>
			<div className="sr-foot">
				<span>System audio</span>
				<span>Microphone</span>
				<span>Webcam</span>
				<span>Streaming to disk</span>
			</div>
		</div>
	);
}

function ShotExport() {
	return (
		<div className="shot shot-export">
			<div className="sx-tabs">
				<span className="on">MP4</span>
				<span>GIF</span>
				<span>Frames</span>
			</div>
			<div className="sx-file">
				<span className="sx-dot" />
				<span className="sx-text">
					<strong>windowrec-export.mp4</strong>
					<small>H.264 · 1080p60 · 34 MB</small>
				</span>
				<span className="sx-ok">Done</span>
			</div>
			<div className="sx-file">
				<span className="sx-dot sx-dot-gif" />
				<span className="sx-text">
					<strong>bug-repro.gif</strong>
					<small>Palette-aware · 720p · 6.2 MB</small>
				</span>
				<span className="sx-ok">Done</span>
			</div>
			<div className="sx-file">
				<span className="sx-dot sx-dot-frame" />
				<span className="sx-text">
					<strong>docs-frames/</strong>
					<small>24 JPEG frames · annotations baked in</small>
				</span>
				<span className="sx-ok">Done</span>
			</div>
		</div>
	);
}

function ShotCapture() {
	return (
		<div className="shot shot-capture">
			<div className="sc-head">Choose what to record</div>
			<ul className="sc-list">
				<li className="on">
					<i />
					<span>Figma — Launch demo</span>
					<small>Window</small>
				</li>
				<li>
					<i />
					<span>Chrome — windowrec.app</span>
					<small>Window</small>
				</li>
				<li>
					<i />
					<span>Display 1 · 1920 × 1080</span>
					<small>Screen</small>
				</li>
			</ul>
			<div className="sc-foot">
				<span className="sc-toggles">
					<em>System audio</em>
					<em>Microphone</em>
					<em>Webcam</em>
				</span>
				<span className="sc-rec">Record</span>
			</div>
		</div>
	);
}

function ShotAI() {
	return (
		<div className="shot shot-ai">
			<div className="sa-head">
				<span>AI editor</span>
				<em>claude-sonnet</em>
			</div>
			<p className="sa-bubble sa-user">
				Cut the pauses, zoom into every click, add captions and blur my API key while it is on
				screen.
			</p>
			<div className="sa-bubble sa-asst">
				<strong>WindowRec agent</strong>
				<p>Done — 2.1 s removed, 5 zoom regions, 12 captions, 1 blur zone.</p>
				<span className="sa-chips">
					<span>removeSilence</span>
					<span>addZoom</span>
					<span>addCaption</span>
					<span>addBlur</span>
				</span>
			</div>
			<div className="sa-input">
				<span>Tell the editor what to change…</span>
				<Icon name="arrow-forward" size="1.2em" />
			</div>
		</div>
	);
}

function ShotAudio() {
	return (
		<div className="shot shot-audio">
			<div className="sau-head">Audio</div>
			{[
				["System", 74, "0 dB"],
				["Microphone", 58, "0 dB"],
				["Voiceover", 32, "-3 dB"],
			].map(([label, value, level]) => (
				<div key={label} className="sau-row">
					<span>{label}</span>
					<span className="sau-bar">
						<i style={{ width: `${value}%` }} />
					</span>
					<b>{level}</b>
				</div>
			))}
			<div className="sau-note">
				<Icon name="check" size="1.1em" /> Loudness normalised to −14 LUFS on export
			</div>
		</div>
	);
}

export const SHOTS = {
	editor: ShotEditor,
	record: ShotRecord,
	export: ShotExport,
	capture: ShotCapture,
	ai: ShotAI,
	audio: ShotAudio,
} as const;

export type ShotName = keyof typeof SHOTS;

export function Shot({ name }: { name: ShotName }) {
	const Component = SHOTS[name];
	return <Component />;
}

/* ---------- Download CTA ---------- */

export function DownloadCta({
	align = "center",
	secondary,
}: {
	align?: "center" | "start";
	secondary?: ReactNode;
}) {
	return (
		<div className={cx("cta", `align-${align}`)}>
			<div className="buttons">
				<a className="button button-primary download" href={LINKS.download}>
					<Icon name="download" size="22px" />
					Download for Windows
				</a>
				{secondary ?? (
					<a className="button button-secondary" href={DOWNLOADS.extension}>
						<Icon name="code" size="20px" />
						Browser extension
					</a>
				)}
			</div>
			<p className="meta">
				{SITE.minWindows} · v{DOWNLOADS.version} · Free for Windows.{" "}
				<a href={DOWNLOADS.portable}>Portable .zip</a> (no install)
			</p>
		</div>
	);
}

/* ---------- Goal bar (adapted: long-take disk budget) ---------- */

export function DiskBar() {
	return (
		<div className="goal">
			<p className="figures">
				<strong>34 GB</strong> of <span>69 GB</span> for five hours
			</p>
			<div
				className="track"
				role="progressbar"
				aria-label="Disk used by a 5-hour 1080p60 take"
				aria-valuemin={0}
				aria-valuemax={100}
				aria-valuenow={51}
				aria-valuetext="34 GB of 69 GB for five hours"
			>
				<span className="fill" style={{ width: "51%" }} />
			</div>
			<p className="note">Same 1080p60 picture, about half the disk.</p>
		</div>
	);
}

export function SupportLink({
	href,
	icon,
	children,
}: {
	href: string;
	icon: IconName;
	children: ReactNode;
}) {
	return (
		<a className="button button-secondary button-small" href={href}>
			<Icon name={icon} size="18px" />
			{children}
		</a>
	);
}
