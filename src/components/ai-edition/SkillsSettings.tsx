// AI Skills settings: list, read, edit, create and delete the markdown skill files the AI
// uses (stored as <name>.md in <userData>/skills). The same files are readable and writable
// by the AI through the listSkills / readSkill / saveSkill / deleteSkill tools.

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { useScopedT } from "@/contexts/I18nContext";
import styles from "./NewEditorShell.module.css";

interface SkillSummary {
	name: string;
	description: string;
	updatedAt: string;
	chars: number;
}

const NEW_SKILL_TEMPLATE = `# My skill

## Steps
1. Call \`getCurrentDocument\` first.
2. ...`;

const textareaStyle: React.CSSProperties = {
	width: "100%",
	minHeight: 180,
	padding: "10px 12px",
	borderRadius: 10,
	border: "1px solid var(--border)",
	background: "var(--surface-2)",
	color: "var(--fg)",
	font: "12px/1.6 var(--font-mono)",
	resize: "vertical",
};

const inputStyle: React.CSSProperties = {
	width: "100%",
	height: 34,
	padding: "0 10px",
	borderRadius: 9,
	border: "1px solid var(--border)",
	background: "var(--surface-2)",
	color: "var(--fg)",
	font: "12.5px var(--font-body)",
};

const btnStyle: React.CSSProperties = {
	height: 32,
	padding: "0 12px",
	borderRadius: 9,
	border: "1px solid var(--border)",
	background: "var(--surface-2)",
	color: "var(--fg)",
	font: "600 12.5px var(--font-body)",
	cursor: "pointer",
};

export function SkillsSettings({ open }: { open: boolean }) {
	const te = useScopedT("editor");
	const [skills, setSkills] = useState<SkillSummary[]>([]);
	const [selected, setSelected] = useState<string | null>(null);
	const [name, setName] = useState("");
	const [description, setDescription] = useState("");
	const [content, setContent] = useState("");
	const [confirmDelete, setConfirmDelete] = useState(false);
	const [busy, setBusy] = useState(false);

	const refresh = useCallback(async (select?: string | null) => {
		const list = (await window.electronAPI?.listSkills?.().catch(() => [])) ?? [];
		setSkills(list);
		const target = select === undefined ? null : select;
		if (target) {
			const skill = await window.electronAPI?.readSkill?.(target).catch(() => null);
			if (skill) {
				setSelected(skill.name);
				setName(skill.name);
				setDescription(skill.description);
				setContent(skill.content);
				setConfirmDelete(false);
			}
		}
	}, []);

	useEffect(() => {
		if (!open) return;
		void refresh().then(() => undefined);
	}, [open, refresh]);

	const openSkill = async (skillName: string) => {
		const skill = await window.electronAPI?.readSkill?.(skillName).catch(() => null);
		if (!skill) return;
		setSelected(skill.name);
		setName(skill.name);
		setDescription(skill.description);
		setContent(skill.content);
		setConfirmDelete(false);
	};

	const startNew = () => {
		setSelected(null);
		setName("");
		setDescription("");
		setContent(NEW_SKILL_TEMPLATE);
		setConfirmDelete(false);
	};

	const save = async () => {
		const skillName = name.trim().toLowerCase();
		if (!skillName || !content.trim()) {
			toast.error(te("skills.needNameAndContent"));
			return;
		}
		setBusy(true);
		try {
			const result = await window.electronAPI?.saveSkill?.({
				name: skillName,
				description: description.trim() || undefined,
				content,
			});
			if (!result) return;
			if (!result.ok) {
				toast.error(te("skills.failed"), { description: result.error });
				return;
			}
			toast.success(te("skills.saved"));
			await refresh(result.skill.name);
		} finally {
			setBusy(false);
		}
	};

	const remove = async () => {
		if (!selected) return;
		if (!confirmDelete) {
			setConfirmDelete(true);
			return;
		}
		setBusy(true);
		try {
			const result = await window.electronAPI?.deleteSkill?.(selected);
			if (result?.deleted) {
				toast.success(te("skills.deleted"));
				setSelected(null);
				setName("");
				setDescription("");
				setContent("");
				setConfirmDelete(false);
				await refresh();
			}
		} finally {
			setBusy(false);
		}
	};

	if (!open) return null;

	return (
		<section
			data-testid="skills-settings"
			style={{
				marginTop: 20,
				paddingTop: 16,
				borderTop: "1px solid var(--line, rgba(127,127,127,0.2))",
			}}
		>
			<div className={styles.title} style={{ marginBottom: 6 }}>
				<h3>{te("skills.title")}</h3>
			</div>
			<div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 10 }}>
				<p className={styles.hint} style={{ margin: 0, flex: 1 }}>
					{te("skills.description")}
				</p>
				<button
					type="button"
					style={btnStyle}
					title="Open Documents/WindowRec AI Video Editor — Raw Footage, assets, style references, export, MASTER-PROMPT.md"
					onClick={async () => {
						const result = await window.electronAPI?.openEditorialWorkspace?.().catch(() => null);
						if (result?.ok) {
							toast.success("Opened editorial workspace", { description: result.root });
						} else if (result && !result.ok) {
							toast.error("Could not open the editorial workspace", {
								description: result.error,
							});
						}
					}}
				>
					Open editorial workspace
				</button>
			</div>

			<div style={{ display: "grid", gridTemplateColumns: "190px minmax(0, 1fr)", gap: 12 }}>
				<div style={{ display: "flex", flexDirection: "column", gap: 6, minWidth: 0 }}>
					{skills.length === 0 ? (
						<p className={styles.hint}>{te("skills.empty")}</p>
					) : (
						skills.map((skill) => (
							<button
								key={skill.name}
								type="button"
								onClick={() => void openSkill(skill.name)}
								title={skill.description}
								style={{
									textAlign: "left",
									padding: "7px 9px",
									borderRadius: 9,
									border: `1px solid ${selected === skill.name ? "var(--brand)" : "var(--border)"}`,
									background:
										selected === skill.name
											? "var(--brand-soft, rgba(59,130,246,0.15))"
											: "var(--surface-2)",
									color: "var(--fg)",
									font: "600 12px var(--font-body)",
									cursor: "pointer",
									overflow: "hidden",
									textOverflow: "ellipsis",
									whiteSpace: "nowrap",
								}}
							>
								{skill.name}
							</button>
						))
					)}
					<button type="button" onClick={startNew} style={{ ...btnStyle, marginTop: 4 }}>
						{te("skills.new")}
					</button>
				</div>

				<div style={{ display: "flex", flexDirection: "column", gap: 8, minWidth: 0 }}>
					<label style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 12 }}>
						<span>{te("skills.nameLabel")}</span>
						<input
							value={name}
							onChange={(e) => {
								setName(e.target.value);
								setConfirmDelete(false);
							}}
							placeholder="my-skill"
							style={inputStyle}
							spellCheck={false}
						/>
					</label>
					<label style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 12 }}>
						<span>{te("skills.descriptionLabel")}</span>
						<input
							value={description}
							onChange={(e) => setDescription(e.target.value)}
							style={inputStyle}
						/>
					</label>
					<label style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 12 }}>
						<span>{te("skills.contentLabel")}</span>
						<textarea
							value={content}
							onChange={(e) => setContent(e.target.value)}
							style={textareaStyle}
							spellCheck={false}
						/>
					</label>
					<div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
						<button type="button" onClick={() => void save()} disabled={busy} style={btnStyle}>
							{te("skills.save")}
						</button>
						<button
							type="button"
							onClick={() => void remove()}
							disabled={busy || !selected}
							style={{ ...btnStyle, color: "var(--danger, #f87171)" }}
						>
							{confirmDelete ? te("skills.confirmDelete") : te("skills.delete")}
						</button>
						{confirmDelete ? (
							<button type="button" onClick={() => setConfirmDelete(false)} style={btnStyle}>
								{te("skills.cancel")}
							</button>
						) : null}
						<span className={styles.hint} style={{ marginLeft: "auto" }}>
							{te("skills.aiHint")}
						</span>
					</div>
				</div>
			</div>
		</section>
	);
}
