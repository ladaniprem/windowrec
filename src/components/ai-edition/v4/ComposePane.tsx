// Compose facet: CapCut/Concat-style presets on the right rail — text presets with live
// typography previews, elements (arrows / blur / badges), motion presets for the selected
// annotation, text colours/plates, look presets, caption styles and format buttons.
// Everything goes through the document store / editor settings, so each click is one
// undoable edit and the AI sees the same document.

import { Clapperboard } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { toast } from "sonner";
import type { AnnotationTextAnimation, AnnotationTextStyle } from "@/components/video-editor/types";
import { useScopedT } from "@/contexts/I18nContext";
import { CAPTION_STYLES, type CaptionStyleId } from "@/lib/ai-edition/captions/settings";
import type { EditorSettingsPatch } from "@/lib/ai-edition/store/editorSettings";
import { useProjectStore } from "@/lib/ai-edition/store/projectStore";
import { useTranscriptionStore } from "@/lib/ai-edition/store/transcriptionStore";
import { useCaptions } from "@/lib/ai-edition/store/useCaptions";
import { useEditorSettings } from "@/lib/ai-edition/store/useEditorSettings";
import type { AnnotationPreset, useTimeline } from "@/lib/ai-edition/store/useTimeline";
import { Pane } from "../RightPanes";

type TimelineApi = ReturnType<typeof useTimeline>;

interface TextPreset {
	label: string;
	hint: string;
	preset: AnnotationPreset;
}

const TEXT_PRESETS: TextPreset[] = [
	{
		label: "Hook title",
		hint: "Big opener · pop",
		preset: {
			type: "text",
			text: "Your hook here",
			position: { x: 50, y: 16 },
			durationSec: 3,
			style: {
				fontSize: 64,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "rgba(0,0,0,0.72)",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Bold subtitle",
		hint: "Bottom caption · rise",
		preset: {
			type: "text",
			text: "Bold subtitle",
			position: { x: 50, y: 86 },
			durationSec: 2.5,
			style: {
				fontSize: 40,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "rgba(0,0,0,0.65)",
				textAnimation: "rise",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Lower third",
		hint: "Name · Role · slide",
		preset: {
			type: "text",
			text: "Name · Role",
			position: { x: 24, y: 84 },
			durationSec: 2.5,
			style: {
				fontSize: 30,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "rgba(15,23,42,0.86)",
				textAlign: "left",
				textAnimation: "slide-left",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Callout label",
		hint: "Blue pill · slide",
		preset: {
			type: "text",
			text: "Feature highlight",
			position: { x: 50, y: 24 },
			durationSec: 2.5,
			style: {
				fontSize: 28,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "#3b82f6",
				textAnimation: "slide-left",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Pop keyword",
		hint: "Amber · pop",
		preset: {
			type: "text",
			text: "KEYWORD",
			position: { x: 50, y: 80 },
			durationSec: 2,
			style: {
				fontSize: 44,
				fontWeight: "bold",
				color: "#111827",
				backgroundColor: "rgba(245,158,11,0.95)",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Body text",
		hint: "Supporting line · fade",
		preset: {
			type: "text",
			text: "Supporting detail line",
			position: { x: 50, y: 76 },
			durationSec: 3,
			style: {
				fontSize: 26,
				fontWeight: "normal",
				color: "#ffffff",
				backgroundColor: "rgba(0,0,0,0.58)",
				textAnimation: "fade",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Quote",
		hint: "Serif · rise",
		preset: {
			type: "text",
			text: "“A short pull quote”",
			position: { x: 50, y: 42 },
			durationSec: 3,
			style: {
				fontSize: 34,
				fontWeight: "bold",
				fontStyle: "italic",
				color: "#ffffff",
				backgroundColor: "rgba(0,0,0,0.55)",
				textAnimation: "rise",
				fontFamily: "Lora",
			},
		},
	},
	{
		label: "CTA end card",
		hint: "Centre · pop",
		preset: {
			type: "text",
			text: "Follow for more",
			position: { x: 50, y: 50 },
			durationSec: 3,
			style: {
				fontSize: 56,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "#2563eb",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Neon title",
		hint: "Oswald · pink glow",
		preset: {
			type: "text",
			text: "NEON",
			position: { x: 50, y: 22 },
			durationSec: 3,
			style: {
				fontSize: 56,
				fontWeight: "bold",
				color: "#f0abfc",
				backgroundColor: "rgba(15,23,42,0.85)",
				textAnimation: "pop",
				fontFamily: "Oswald",
			},
		},
	},
	{
		label: "Handwritten",
		hint: "Caveat · note",
		preset: {
			type: "text",
			text: "a quick note",
			position: { x: 30, y: 76 },
			durationSec: 2.5,
			style: {
				fontSize: 42,
				fontWeight: "normal",
				color: "#fde68a",
				backgroundColor: "rgba(0,0,0,0.45)",
				textAnimation: "fade",
				fontFamily: "Caveat",
			},
		},
	},
	{
		label: "Stat number",
		hint: "Big metric · pop",
		preset: {
			type: "text",
			text: "98%",
			position: { x: 50, y: 46 },
			durationSec: 2.5,
			style: {
				fontSize: 84,
				fontWeight: "bold",
				color: "#34d399",
				backgroundColor: "rgba(15,23,42,0.9)",
				textAnimation: "pop",
				fontFamily: "Oswald",
			},
		},
	},
	{
		label: "Tutorial step",
		hint: "Mono · amber pill",
		preset: {
			type: "text",
			text: "Step 1 · Open the file",
			position: { x: 50, y: 12 },
			durationSec: 3,
			style: {
				fontSize: 28,
				fontWeight: "bold",
				color: "#111827",
				backgroundColor: "#fbbf24",
				textAnimation: "slide-left",
				fontFamily: "IBM Plex Mono",
			},
		},
	},
	{
		label: "Editorial headline",
		hint: "Inter 900 · rise",
		preset: {
			type: "text",
			text: "Build faster",
			position: { x: 50, y: 20 },
			durationSec: 3,
			style: {
				fontSize: 68,
				fontWeight: "bold",
				color: "#14161a",
				backgroundColor: "#f6f3ee",
				textAnimation: "rise",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Italic emphasis",
		hint: "Lora italic · pop",
		preset: {
			type: "text",
			text: "the easy way",
			position: { x: 50, y: 32 },
			durationSec: 2.5,
			style: {
				fontSize: 46,
				fontWeight: "bold",
				fontStyle: "italic",
				color: "#14161a",
				backgroundColor: "#f6f3ee",
				textAnimation: "pop",
				fontFamily: "Lora",
			},
		},
	},
	{
		label: "01 // STEP",
		hint: "Mono eyebrow · slide",
		preset: {
			type: "text",
			text: "01 // STEP",
			position: { x: 22, y: 10 },
			durationSec: 3,
			style: {
				fontSize: 26,
				fontWeight: "bold",
				color: "#e05216",
				backgroundColor: "rgba(246,243,238,0.95)",
				textAnimation: "slide-left",
				fontFamily: "IBM Plex Mono",
			},
		},
	},
	{
		label: "Caption pill",
		hint: "White pill · dark text",
		preset: {
			type: "text",
			text: "2–4 word pill",
			position: { x: 50, y: 52 },
			durationSec: 2.5,
			style: {
				fontSize: 44,
				fontWeight: "bold",
				color: "#14161a",
				backgroundColor: "#ffffff",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
	{
		label: "Orange keyword",
		hint: "Burnt orange · pop",
		preset: {
			type: "text",
			text: "KEYWORD",
			position: { x: 50, y: 44 },
			durationSec: 2,
			style: {
				fontSize: 50,
				fontWeight: "bold",
				color: "#ffffff",
				backgroundColor: "#e05216",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
];

const ELEMENT_PRESETS: TextPreset[] = [
	{
		label: "Arrow →",
		hint: "Right arrow",
		preset: {
			type: "figure",
			position: { x: 62, y: 58 },
			size: { width: 28, height: 22 },
			durationSec: 2.5,
			figureData: { arrowDirection: "right", color: "#3b82f6", strokeWidth: 6 },
		},
	},
	{
		label: "Arrow ↓",
		hint: "Down arrow",
		preset: {
			type: "figure",
			position: { x: 50, y: 56 },
			size: { width: 22, height: 24 },
			durationSec: 2.5,
			figureData: { arrowDirection: "down", color: "#f59e0b", strokeWidth: 6 },
		},
	},
	{
		label: "Arrow ↗",
		hint: "Diagonal arrow",
		preset: {
			type: "figure",
			position: { x: 64, y: 44 },
			size: { width: 26, height: 24 },
			durationSec: 2.5,
			figureData: { arrowDirection: "up-right", color: "#34d399", strokeWidth: 6 },
		},
	},
	{
		label: "Blur privacy",
		hint: "Blur box",
		preset: {
			type: "blur",
			position: { x: 64, y: 62 },
			size: { width: 36, height: 16 },
			durationSec: 3,
			blurData: { type: "blur", shape: "rectangle", color: "white", intensity: 16, blockSize: 12 },
		},
	},
	{
		label: "Mosaic box",
		hint: "Pixelate area",
		preset: {
			type: "blur",
			position: { x: 64, y: 62 },
			size: { width: 36, height: 16 },
			durationSec: 3,
			blurData: {
				type: "mosaic",
				shape: "rectangle",
				color: "black",
				intensity: 16,
				blockSize: 16,
			},
		},
	},
	{
		label: "Badge 🔥",
		hint: "Top-right sticker",
		preset: {
			type: "text",
			text: "🔥 NEW",
			position: { x: 83, y: 14 },
			durationSec: 3,
			style: {
				fontSize: 30,
				fontWeight: "bold",
				color: "#fbbf24",
				backgroundColor: "rgba(15,23,42,0.92)",
				textAnimation: "pop",
				fontFamily: "Inter",
			},
		},
	},
];

const ANIMATIONS: Array<{ id: AnnotationTextAnimation; label: string }> = [
	{ id: "pop", label: "Pop" },
	{ id: "typewriter", label: "Typewriter" },
	{ id: "slide-left", label: "Slide" },
	{ id: "rise", label: "Rise" },
	{ id: "pulse", label: "Pulse" },
	{ id: "fade", label: "Fade" },
	{ id: "none", label: "None" },
];

const TEXT_COLORS = [
	"#ffffff",
	"#e2e8f0",
	"#111827",
	"#0f172a",
	"#fde047",
	"#fbbf24",
	"#f97316",
	"#f87171",
	"#ec4899",
	"#c084fc",
	"#6366f1",
	"#3b82f6",
	"#38bdf8",
	"#2dd4bf",
	"#34d399",
	"#84cc16",
];
const TEXT_BACKGROUNDS = [
	"transparent",
	"rgba(0,0,0,0.72)",
	"rgba(15,23,42,0.9)",
	"#0f172a",
	"#2563eb",
	"#3b82f6",
	"#0891b2",
	"#10b981",
	"#f59e0b",
	"#ec4899",
	"#7c3aed",
	"#dc2626",
	"#f8fafc",
];
const FONTS = ["Inter", "Oswald", "Lora", "Caveat", "IBM Plex Mono", "Vazirmatn"];
const FONT_LABELS: Record<string, string> = {
	Inter: "Inter",
	Oswald: "Oswald",
	Lora: "Lora",
	Caveat: "Caveat",
	"IBM Plex Mono": "Mono",
	Vazirmatn: "Vazir",
};

const LOOKS: Array<{ label: string; hint: string; patch: EditorSettingsPatch }> = [
	{
		label: "Clean demo",
		hint: "Dark gradient · 6% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #0b1220, #1e293b)",
			padding: 6,
			borderRadius: 18,
			shadowIntensity: 0.45,
			frame: "none",
			frameTheme: "dark",
		},
	},
	{
		label: "Soft studio",
		hint: "Light · 8% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #f1f5f9, #cbd5e1)",
			padding: 8,
			borderRadius: 24,
			shadowIntensity: 0.3,
			frame: "none",
			frameTheme: "light",
		},
	},
	{
		label: "Cinematic",
		hint: "Deep black · 9% pad",
		patch: {
			wallpaper: "#06080f",
			padding: 9,
			borderRadius: 8,
			shadowIntensity: 0.65,
			backgroundBlur: 0.3,
			frame: "none",
		},
	},
	{
		label: "Neon studio",
		hint: "Violet gradient",
		patch: {
			wallpaper: "linear-gradient(135deg, #0f172a, #4c1d95, #0f172a)",
			padding: 5,
			borderRadius: 22,
			shadowIntensity: 0.55,
			frame: "none",
		},
	},
	{
		label: "Full bleed",
		hint: "No pad · no radius",
		patch: {
			wallpaper: "#000000",
			padding: 0,
			borderRadius: 0,
			shadowIntensity: 0,
			frame: "none",
		},
	},
	{
		label: "Changelog",
		hint: "Paper-white · crisp",
		patch: {
			wallpaper: "linear-gradient(135deg, #ffffff, #e2e8f0)",
			padding: 7,
			borderRadius: 14,
			shadowIntensity: 0.25,
			frame: "none",
			frameTheme: "light",
		},
	},
	{
		label: "Aurora",
		hint: "Teal/violet glow",
		patch: {
			wallpaper: "linear-gradient(135deg, #062a3a, #0f766e 35%, #6d28d9 100%)",
			padding: 6,
			borderRadius: 20,
			shadowIntensity: 0.5,
			frame: "none",
			frameTheme: "dark",
		},
	},
	{
		label: "Retro film",
		hint: "Warm sepia · 8% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #2b1d12, #7c2d12 55%, #f59e0b)",
			padding: 8,
			borderRadius: 12,
			shadowIntensity: 0.6,
			frame: "none",
			frameTheme: "dark",
		},
	},
	{
		label: "Mint studio",
		hint: "Fresh mint · 7% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #ecfdf5, #6ee7b7)",
			padding: 7,
			borderRadius: 20,
			shadowIntensity: 0.3,
			frame: "none",
			frameTheme: "light",
		},
	},
	{
		label: "Midnight",
		hint: "Navy → blue · 6% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #020617, #0f172a 45%, #1d4ed8)",
			padding: 6,
			borderRadius: 18,
			shadowIntensity: 0.55,
			frame: "none",
			frameTheme: "dark",
		},
	},
	{
		label: "Warm Cream Grid",
		hint: "Editorial cream · 6% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #f6f3ee, #ece4d6)",
			padding: 6,
			borderRadius: 16,
			shadowIntensity: 0.28,
			frame: "none",
			frameTheme: "light",
		},
	},
	{
		label: "Burnt Orange Flutes",
		hint: "Fluted orange · 8% pad",
		patch: {
			wallpaper: "linear-gradient(180deg, #e05216, #f26b24)",
			padding: 8,
			borderRadius: 18,
			shadowIntensity: 0.5,
			frame: "none",
			frameTheme: "dark",
		},
	},
	{
		label: "Dark Studio Slate",
		hint: "Slate studio · 6% pad",
		patch: {
			wallpaper: "linear-gradient(135deg, #111318, #181c24)",
			padding: 6,
			borderRadius: 14,
			shadowIntensity: 0.5,
			frame: "none",
			frameTheme: "dark",
		},
	},
];

const lookPatch = (label: string): EditorSettingsPatch =>
	LOOKS.find((look) => look.label === label)?.patch ?? {};

const FORMATS = [
	{ label: "16:9", hint: "YouTube" },
	{ label: "9:16", hint: "Reel / Short" },
	{ label: "1:1", hint: "Feed" },
	{ label: "4:5", hint: "Portrait" },
] as const;

interface TemplateDef {
	label: string;
	hint: string;
	aspect: "16:9" | "9:16" | "1:1" | "4:5";
	look: EditorSettingsPatch;
	caption: CaptionStyleId;
	animation?: AnnotationTextAnimation;
}

const TEMPLATES: TemplateDef[] = [
	{
		label: "Editorial Reel",
		hint: "9:16 · cream · pill captions",
		aspect: "9:16",
		look: lookPatch("Warm Cream Grid"),
		caption: "editorial",
		animation: "pop",
	},
	{
		label: "Burnt Orange Reveal",
		hint: "9:16 · orange · pill captions",
		aspect: "9:16",
		look: lookPatch("Burnt Orange Flutes"),
		caption: "editorial",
		animation: "pop",
	},
	{
		label: "Dark Studio",
		hint: "16:9 · slate · pill captions",
		aspect: "16:9",
		look: lookPatch("Dark Studio Slate"),
		caption: "editorial",
		animation: "rise",
	},
	{
		label: "Editorial Long-form",
		hint: "16:9 · cream · chapters · pills",
		aspect: "16:9",
		look: lookPatch("Warm Cream Grid"),
		caption: "editorial",
		animation: "rise",
	},
	{
		label: "Reel + captions",
		hint: "9:16 · karaoke · cursor fill",
		aspect: "9:16",
		look: lookPatch("Clean demo"),
		caption: "karaoke",
		animation: "pop",
	},
	{
		label: "Tutorial",
		hint: "16:9 · bold captions · dark",
		aspect: "16:9",
		look: lookPatch("Clean demo"),
		caption: "bold",
		animation: "rise",
	},
	{
		label: "Launch promo",
		hint: "16:9 · Aurora · highlight",
		aspect: "16:9",
		look: lookPatch("Aurora"),
		caption: "highlight",
		animation: "pulse",
	},
	{
		label: "Changelog",
		hint: "16:9 · paper · minimal",
		aspect: "16:9",
		look: lookPatch("Changelog"),
		caption: "minimal",
	},
];

const CAPTION_HINTS: Record<CaptionStyleId, string> = {
	classic: "Inter · dark plate",
	bold: "Oswald · yellow",
	minimal: "Inter · subtle plate",
	light: "Inter · light plate",
	karaoke: "Pop reveal · bold",
	highlight: "Yellow plate · pulse",
	pop: "Inter · pink plate",
	neon: "Oswald · pink on dark",
	editorial: "Inter · white pill",
};

const sectionLabel: CSSProperties = {
	margin: "16px 0 8px",
	font: "600 12.5px/1.3 var(--font-body)",
	color: "var(--fg-2)",
};

const hint: CSSProperties = {
	margin: "0 0 12px",
	font: "400 11.5px/1.5 var(--font-body)",
	color: "var(--muted)",
};

const grid: CSSProperties = {
	display: "grid",
	gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
	gap: 8,
	marginBottom: 4,
};

const stack: CSSProperties = {
	display: "grid",
	gridTemplateColumns: "minmax(0, 1fr)",
	gap: 8,
	marginBottom: 4,
};

const tile: CSSProperties = {
	display: "flex",
	flexDirection: "column",
	alignItems: "flex-start",
	gap: 4,
	padding: "9px 10px",
	borderRadius: 11,
	border: "1px solid var(--border)",
	background: "var(--surface-2)",
	color: "var(--fg)",
	font: "600 12px var(--font-body)",
	cursor: "pointer",
	textAlign: "left",
	minWidth: 0,
};

const smallBtn: CSSProperties = {
	height: 30,
	padding: "0 9px",
	borderRadius: 8,
	border: "1px solid var(--border)",
	background: "var(--surface-2)",
	color: "var(--fg)",
	font: "600 11.5px var(--font-body)",
	cursor: "pointer",
	minWidth: 0,
	overflow: "hidden",
	textOverflow: "ellipsis",
	whiteSpace: "nowrap",
};

function activeChip(active: boolean): CSSProperties {
	return active
		? {
				borderColor: "var(--brand)",
				background: "var(--brand-soft, rgba(59,130,246,0.15))",
				color: "var(--brand)",
			}
		: {};
}

function Tile({
	label,
	hint: hintText,
	onClick,
	preview,
	active,
	title,
}: {
	label: string;
	hint: string;
	onClick: () => void;
	preview?: ReactNode;
	active?: boolean;
	title?: string;
}) {
	return (
		<button
			type="button"
			title={title}
			style={{
				...tile,
				...(active
					? { borderColor: "var(--brand)", background: "var(--brand-soft, rgba(59,130,246,0.12))" }
					: {}),
			}}
			onClick={onClick}
		>
			{preview ? (
				<span style={{ width: "100%", display: "flex", alignItems: "center", minHeight: 26 }}>
					{preview}
				</span>
			) : null}
			<span
				style={{
					overflow: "hidden",
					textOverflow: "ellipsis",
					whiteSpace: "nowrap",
					maxWidth: "100%",
				}}
			>
				{label}
			</span>
			<span style={{ font: "500 10.5px var(--font-body)", color: "var(--muted)" }}>{hintText}</span>
		</button>
	);
}

function TextPresetCard({ item, onClick }: { item: TextPreset; onClick: () => void }) {
	const style = item.preset.style ?? {};
	const background =
		style.backgroundColor && style.backgroundColor !== "transparent"
			? style.backgroundColor
			: "rgba(148,163,184,0.16)";
	const px = Math.max(13, Math.min(22, Math.round((style.fontSize ?? 32) * 0.34)));
	return (
		<button type="button" onClick={onClick} style={{ ...tile, gap: 6, padding: "9px 10px 8px" }}>
			<span
				style={{
					display: "flex",
					alignItems: "center",
					justifyContent: style.textAlign === "left" ? "flex-start" : "center",
					width: "100%",
					minHeight: 34,
					padding: "6px 9px",
					borderRadius: 8,
					background:
						"repeating-conic-gradient(rgba(148,163,184,0.14) 0% 25%, rgba(148,163,184,0.05) 0% 50%) 50% / 12px 12px",
					overflow: "hidden",
				}}
			>
				<span
					style={{
						display: "inline-block",
						maxWidth: "100%",
						padding: "4px 9px",
						borderRadius: 7,
						background,
						color: style.color ?? "#ffffff",
						fontFamily: style.fontFamily ?? "Inter",
						fontWeight: style.fontWeight === "bold" ? 700 : 400,
						fontStyle: style.fontStyle ?? "normal",
						fontSize: px,
						lineHeight: 1.15,
						letterSpacing: style.fontFamily === "Oswald" ? "0.02em" : undefined,
						overflow: "hidden",
						textOverflow: "ellipsis",
						whiteSpace: "nowrap",
					}}
				>
					{item.preset.text}
				</span>
			</span>
			<span
				style={{
					display: "flex",
					alignItems: "baseline",
					justifyContent: "space-between",
					gap: 8,
					width: "100%",
				}}
			>
				<span style={{ font: "600 12px var(--font-body)", color: "var(--fg)" }}>{item.label}</span>
				<span
					style={{ font: "500 10px var(--font-body)", color: "var(--muted)", textAlign: "right" }}
				>
					{item.hint}
				</span>
			</span>
		</button>
	);
}

function ElementPreview({ item }: { item: TextPreset }) {
	const type = item.preset.type;
	if (type === "figure") {
		const arrows: Record<string, string> = {
			right: "→",
			down: "↓",
			"up-right": "↗",
		};
		return (
			<span
				style={{
					fontSize: 20,
					fontWeight: 700,
					color: item.preset.figureData?.color ?? "var(--fg)",
					lineHeight: 1,
				}}
			>
				{arrows[item.preset.figureData?.arrowDirection ?? "right"] ?? "→"}
			</span>
		);
	}
	if (type === "blur") {
		const mosaic = item.preset.blurData?.type === "mosaic";
		return (
			<span
				style={{
					width: 34,
					height: 14,
					borderRadius: 4,
					border: "1px solid var(--border)",
					background: mosaic
						? "repeating-linear-gradient(90deg, #94a3b8 0 4px, #64748b 4px 8px), repeating-linear-gradient(0deg, rgba(255,255,255,0.2) 0 4px, rgba(0,0,0,0.15) 4px 8px)"
						: "linear-gradient(90deg, #94a3b8, #cbd5e1, #94a3b8)",
					filter: mosaic ? undefined : "blur(1.5px)",
				}}
			/>
		);
	}
	const badgeStyle = item.preset.style ?? {};
	return (
		<span
			style={{
				padding: "2px 7px",
				borderRadius: 6,
				background: badgeStyle.backgroundColor ?? "rgba(15,23,42,0.92)",
				color: badgeStyle.color ?? "#fbbf24",
				font: "700 10.5px var(--font-body)",
			}}
		>
			{item.preset.text}
		</span>
	);
}

export function ComposePane({ tl }: { tl: TimelineApi }) {
	const ts = useScopedT("settings");
	const { set, settings } = useEditorSettings();
	const { set: setCaptions, hasTranscript, settings: captionSettings } = useCaptions();
	const document = useProjectStore((s) => s.document);
	const requestTranscription = useTranscriptionStore((s) => s.request);
	const sel = tl.selection;

	const autoCaptions = async () => {
		if (!document) {
			toast.message("Open a project first");
			return;
		}
		const asset =
			document.assets.find((a) => a.id === document.project.primaryAssetId) ??
			document.assets.find((a) => a.kind === "video" || a.kind === "audio");
		if (!asset) {
			toast.error("No media in this project to transcribe.");
			return;
		}
		const already = document.transcripts.some((t) => t.assetId === asset.id);
		await setCaptions({ ...CAPTION_STYLES.bold, enabled: true });
		if (already) {
			toast.success("Captions enabled");
			return;
		}
		toast.message("Transcribing locally with Whisper…");
		void requestTranscription(asset.id).then(
			() => toast.success("Captions ready"),
			(error: unknown) =>
				toast.error("Transcription failed", {
					description: error instanceof Error ? error.message : String(error),
				}),
		);
	};

	const selectedAnnotation =
		sel && sel.kind === "annotation"
			? (tl.annotationRegions.find((a) => a.id === sel.id) ?? null)
			: null;

	const addPreset = async (name: string, preset: AnnotationPreset) => {
		const id = await tl.addAnnotationWith(preset);
		if (id) toast.success(`${name} added`);
	};

	const applyAnimation = (animation: AnnotationTextAnimation) => {
		if (!selectedAnnotation) {
			toast.message("Select a text annotation first");
			return;
		}
		tl.updateAnnotationLive(selectedAnnotation.id, {
			style: { ...selectedAnnotation.style, textAnimation: animation },
		});
		void tl.commitAnnotationChange();
	};

	const liveTextStyle = (patch: Partial<AnnotationTextStyle>) => {
		if (!selectedAnnotation) {
			toast.message("Select a text annotation first");
			return;
		}
		tl.updateAnnotationLive(selectedAnnotation.id, {
			style: { ...selectedAnnotation.style, ...patch },
		});
	};

	const commitStyle = () => {
		if (selectedAnnotation) void tl.commitAnnotationChange();
	};

	const applyTextStyle = (patch: Partial<AnnotationTextStyle>) => {
		liveTextStyle(patch);
		commitStyle();
	};

	const applyTemplate = async (template: TemplateDef) => {
		await set({
			...template.look,
			aspectRatio: template.aspect,
			formatFollowCursor: template.aspect === "9:16",
		});
		await setCaptions({
			...CAPTION_STYLES[template.caption],
			enabled: true,
			...(template.animation ? { animation: template.animation } : {}),
		});
		toast.success(`${template.label} template applied`);
	};

	const selectedColor = selectedAnnotation?.style.color?.toLowerCase();
	const selectedBackground = selectedAnnotation?.style.backgroundColor?.toLowerCase();
	const selectedAnimation = selectedAnnotation?.style.textAnimation ?? "none";
	const selectedFont = selectedAnnotation?.style.fontFamily ?? "Inter";
	const selectedSize = selectedAnnotation?.style.fontSize ?? 32;
	const selectedBold = selectedAnnotation?.style.fontWeight === "bold";
	const selectedItalic = selectedAnnotation?.style.fontStyle === "italic";
	const hexColor = (value: string | undefined, fallback: string) =>
		value && /^#[0-9a-f]{6}$/i.test(value) ? value : fallback;

	return (
		<Pane
			title={ts("compose.title")}
			icon={<Clapperboard size={16} />}
			helpText={ts("compose.help")}
		>
			<div style={{ ...sectionLabel, marginTop: 2 }}>Quick add</div>
			<div style={{ ...grid, marginBottom: 4 }}>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					onClick={() => void tl.addZoom(2.5)}
				>
					+ Zoom at playhead
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					onClick={() => void tl.addAnnotation(2)}
				>
					+ Text at playhead
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="Add a right arrow at the playhead"
					onClick={() => void addPreset("Arrow", ELEMENT_PRESETS[0].preset)}
				>
					+ Arrow
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="Add a privacy blur box at the playhead"
					onClick={() => void addPreset("Blur box", ELEMENT_PRESETS[3].preset)}
				>
					+ Blur box
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="Add a sticker badge at the playhead"
					onClick={() => void addPreset("Badge", ELEMENT_PRESETS[5].preset)}
				>
					+ Badge
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="Transcribe locally with Whisper and turn on bold captions"
					onClick={() => void autoCaptions()}
				>
					Auto captions
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="9:16 vertical format with cursor-following fill"
					onClick={() => void set({ aspectRatio: "9:16", formatFollowCursor: true })}
				>
					Reframe 9:16
				</button>
				<button
					type="button"
					style={{ ...smallBtn, textAlign: "left" }}
					title="Oversized cursor with click bounce, impact and click sound"
					onClick={() =>
						void set({
							cursor: {
								...settings.cursor,
								size: 4.5,
								smoothing: 0.3,
								clickBounce: 1.5,
								clickImpact: true,
								clickSound: true,
							},
						})
					}
				>
					Big cursor + click
				</button>
			</div>

			<div style={sectionLabel}>Templates</div>
			<div style={grid}>
				{TEMPLATES.map((template) => (
					<Tile
						key={template.label}
						label={template.label}
						hint={template.hint}
						preview={
							<span style={{ display: "flex", gap: 3, width: "100%" }}>
								<span
									style={{
										flex: 1,
										height: 20,
										borderRadius: 5,
										border: "1px solid var(--border)",
										background:
											typeof template.look.wallpaper === "string"
												? template.look.wallpaper
												: "var(--surface-3)",
									}}
								/>
								<span
									style={{
										width: 12,
										borderRadius: 3,
										background: template.aspect === "9:16" ? "#f472b6" : "#3b82f6",
									}}
								/>
							</span>
						}
						onClick={() => void applyTemplate(template)}
					/>
				))}
			</div>

			<div style={sectionLabel}>Text presets</div>
			<div style={stack}>
				{TEXT_PRESETS.map((item) => (
					<TextPresetCard
						key={item.label}
						item={item}
						onClick={() => void addPreset(item.label, item.preset)}
					/>
				))}
			</div>

			<div style={sectionLabel}>Elements</div>
			<div style={grid}>
				{ELEMENT_PRESETS.map((item) => (
					<Tile
						key={item.label}
						label={item.label}
						hint={item.hint}
						preview={<ElementPreview item={item} />}
						onClick={() => void addPreset(item.label, item.preset)}
					/>
				))}
			</div>

			<div style={sectionLabel}>Motion</div>
			<div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 6 }}>
				{ANIMATIONS.map((animation) => (
					<button
						key={animation.id}
						type="button"
						style={{
							...smallBtn,
							...(selectedAnnotation ? activeChip(selectedAnimation === animation.id) : {}),
						}}
						title={
							selectedAnnotation
								? `Apply ${animation.label} to the selected annotation`
								: "Select a text annotation first"
						}
						onClick={() => applyAnimation(animation.id)}
					>
						{animation.label}
					</button>
				))}
			</div>
			<p style={hint}>
				{selectedAnnotation?.type === "text"
					? "Applies to the selected text annotation."
					: "Select a text annotation on the canvas or timeline, then pick an animation."}
			</p>

			<div style={sectionLabel}>Text style</div>
			<div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 8 }}>
				{FONTS.map((font) => (
					<button
						key={font}
						type="button"
						title={`Font ${font}`}
						style={{
							...smallBtn,
							fontFamily: font,
							...(selectedAnnotation && selectedFont === font ? activeChip(true) : {}),
						}}
						onClick={() => applyTextStyle({ fontFamily: font })}
					>
						{FONT_LABELS[font] ?? font}
					</button>
				))}
			</div>
			<div
				style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 6, marginBottom: 8 }}
			>
				<button
					type="button"
					title="Smaller text"
					style={smallBtn}
					onClick={() => applyTextStyle({ fontSize: Math.max(16, selectedSize - 4) })}
				>
					A−
				</button>
				<span
					style={{
						minWidth: 42,
						textAlign: "center",
						font: "600 11px var(--font-body)",
						color: "var(--muted)",
					}}
				>
					{selectedSize}px
				</span>
				<button
					type="button"
					title="Bigger text"
					style={smallBtn}
					onClick={() => applyTextStyle({ fontSize: Math.min(140, selectedSize + 4) })}
				>
					A+
				</button>
				<button
					type="button"
					title="Bold"
					style={{
						...smallBtn,
						fontWeight: 800,
						...(selectedAnnotation ? activeChip(selectedBold) : {}),
					}}
					onClick={() => applyTextStyle({ fontWeight: selectedBold ? "normal" : "bold" })}
				>
					B
				</button>
				<button
					type="button"
					title="Italic"
					style={{
						...smallBtn,
						fontStyle: "italic",
						...(selectedAnnotation ? activeChip(selectedItalic) : {}),
					}}
					onClick={() => applyTextStyle({ fontStyle: selectedItalic ? "normal" : "italic" })}
				>
					I
				</button>
			</div>
			<div
				style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 6, marginBottom: 8 }}
			>
				{TEXT_COLORS.map((color) => (
					<button
						key={`c-${color}`}
						type="button"
						aria-label={`Text colour ${color}`}
						title={`Text colour ${color}`}
						onClick={() => applyTextStyle({ color })}
						style={{
							width: 24,
							height: 24,
							borderRadius: 7,
							border: "1px solid var(--border)",
							background: color,
							cursor: "pointer",
							...(selectedColor === color.toLowerCase()
								? { boxShadow: "0 0 0 2px var(--brand)" }
								: {}),
						}}
					/>
				))}
				<label
					title="Custom text colour"
					style={{
						width: 24,
						height: 24,
						borderRadius: 7,
						border: "1px solid var(--border)",
						overflow: "hidden",
						display: "inline-flex",
						position: "relative",
						cursor: "pointer",
						background: "conic-gradient(#f87171, #fbbf24, #34d399, #38bdf8, #c084fc, #f87171)",
					}}
				>
					<input
						type="color"
						aria-label="Custom text colour"
						value={hexColor(selectedColor, "#ffffff")}
						onChange={(event) => liveTextStyle({ color: event.target.value })}
						onBlur={commitStyle}
						style={{ opacity: 0, width: "100%", height: "100%", cursor: "pointer" }}
					/>
				</label>
			</div>
			<div
				style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 6, marginBottom: 6 }}
			>
				{TEXT_BACKGROUNDS.map((background) => (
					<button
						key={`bg-${background}`}
						type="button"
						aria-label={`Plate ${background}`}
						title={`Plate ${background}`}
						onClick={() => applyTextStyle({ backgroundColor: background })}
						style={{
							height: 26,
							padding: "0 9px",
							borderRadius: 7,
							border: "1px solid var(--border)",
							background:
								background === "transparent"
									? "repeating-conic-gradient(#94a3b8 0% 25%, transparent 0% 50%) 50% / 8px 8px"
									: background,
							color:
								background === "transparent" || background === "#f8fafc" ? "var(--fg)" : "#fff",
							font: "500 10px var(--font-body)",
							cursor: "pointer",
							...(selectedBackground === background.toLowerCase()
								? { boxShadow: "0 0 0 2px var(--brand)" }
								: {}),
						}}
					>
						{background === "transparent" ? "No plate" : "Plate"}
					</button>
				))}
				<label
					title="Custom plate colour"
					style={{
						height: 26,
						padding: "0 9px",
						borderRadius: 7,
						border: "1px solid var(--border)",
						display: "inline-flex",
						alignItems: "center",
						gap: 5,
						cursor: "pointer",
						font: "500 10px var(--font-body)",
						color: "var(--fg-2)",
						position: "relative",
						overflow: "hidden",
						background: hexColor(selectedBackground, "#0f172a"),
					}}
				>
					<span
						style={{
							color:
								selectedBackground && selectedBackground.startsWith("#") ? "#fff" : "var(--fg-2)",
						}}
					>
						Custom
					</span>
					<input
						type="color"
						aria-label="Custom plate colour"
						value={hexColor(selectedBackground, "#0f172a")}
						onChange={(event) => liveTextStyle({ backgroundColor: event.target.value })}
						onBlur={commitStyle}
						style={{ opacity: 0, position: "absolute", inset: 0, cursor: "pointer" }}
					/>
				</label>
			</div>

			<div style={sectionLabel}>Edit styles</div>
			<div style={grid}>
				{LOOKS.map((look) => (
					<Tile
						key={look.label}
						label={look.label}
						hint={look.hint}
						preview={
							<span
								style={{
									width: "100%",
									height: 20,
									borderRadius: 6,
									border: "1px solid var(--border)",
									background:
										typeof look.patch.wallpaper === "string"
											? look.patch.wallpaper
											: "var(--surface-3)",
								}}
							/>
						}
						onClick={() => void set(look.patch)}
					/>
				))}
			</div>

			<div style={sectionLabel}>Caption styles</div>
			<div style={grid}>
				{(Object.keys(CAPTION_STYLES) as CaptionStyleId[]).map((id) => {
					const look = CAPTION_STYLES[id];
					const active =
						Boolean(captionSettings.enabled) &&
						captionSettings.color.toLowerCase() === look.color.toLowerCase() &&
						captionSettings.fontFamily === look.fontFamily;
					return (
						<Tile
							key={id}
							label={ts(`captions.styles.${id}`)}
							hint={CAPTION_HINTS[id]}
							active={active}
							preview={
								<span
									style={{
										display: "inline-block",
										padding: "3px 8px",
										borderRadius: 6,
										background: look.backgroundColor,
										opacity: look.backgroundOpacity < 0.7 ? 0.85 : 1,
										color: look.color,
										fontFamily: look.fontFamily,
										fontWeight: look.fontWeight === "bold" ? 700 : 400,
										fontSize: 12,
										lineHeight: 1.2,
									}}
								>
									Aa caption
								</span>
							}
							onClick={() => {
								void setCaptions({
									...look,
									enabled: true,
									...(id === "karaoke" || id === "pop"
										? { animation: "pop" as const }
										: id === "highlight"
											? { animation: "pulse" as const }
											: id === "neon"
												? { animation: "fade" as const }
												: {}),
								});
								toast.success(
									hasTranscript
										? `${ts(`captions.styles.${id}`)} captions applied`
										: "Caption style saved — transcribe the video to show captions",
								);
							}}
						/>
					);
				})}
			</div>

			<div style={sectionLabel}>Format</div>
			<div style={grid}>
				{FORMATS.map((format) => (
					<Tile
						key={format.label}
						label={format.label}
						hint={format.hint}
						active={settings.aspectRatio === format.label}
						onClick={() => void set({ aspectRatio: format.label })}
					/>
				))}
			</div>
			<div style={{ height: 8 }} />
		</Pane>
	);
}
