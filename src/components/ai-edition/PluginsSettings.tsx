// AI Plugins settings: connector-style integrations (yt-dlp, HyperFrames, Whisper,
// ElevenLabs). Each connector has its own settings form (paths, commands, API keys, voice
// id), an enable switch, a connection test and a docs link. Backed by
// `electron/ai-edition/plugins.ts` (plugins:list / plugins:save / plugins:test).

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { useScopedT } from "@/contexts/I18nContext";
import type {
	ConnectorTestResult,
	ConnectorView,
	ElevenLabsVoiceOption,
} from "../../../electron/ai-edition/plugins";
import styles from "./NewEditorShell.module.css";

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

function statusDisplay(
	connector: ConnectorView,
	test: ConnectorTestResult | undefined,
	testing: boolean | undefined,
): { label: string; color: string } {
	if (!connector.enabled) return { label: "Disabled", color: "var(--muted)" };
	if (testing) return { label: "Testing…", color: "var(--muted)" };
	if (!test) return { label: connector.builtin ? "Built in" : "Ready", color: "var(--muted)" };
	if (test.status === "connected") return { label: "Connected", color: "#34d399" };
	if (test.status === "not_configured") return { label: "Needs setup", color: "#f59e0b" };
	if (test.status === "not_found") return { label: "Not found", color: "#f87171" };
	return { label: "Error", color: "#f87171" };
}

export function PluginsSettings({ open }: { open: boolean }) {
	const te = useScopedT("editor");
	const [connectors, setConnectors] = useState<ConnectorView[]>([]);
	const [selected, setSelected] = useState<string | null>(null);
	const [values, setValues] = useState<Record<string, string>>({});
	const [enabled, setEnabled] = useState(true);
	const [hasSecret, setHasSecret] = useState<Record<string, boolean>>({});
	const [clearSecrets, setClearSecrets] = useState<string[]>([]);
	const [tests, setTests] = useState<Record<string, ConnectorTestResult>>({});
	const [testing, setTesting] = useState<Record<string, boolean>>({});
	const [voices, setVoices] = useState<ElevenLabsVoiceOption[]>([]);
	const [voicesLoading, setVoicesLoading] = useState(false);
	const [voicesError, setVoicesError] = useState<string | null>(null);
	const [busy, setBusy] = useState(false);
	const [dirty, setDirty] = useState(false);
	const [focusedField, setFocusedField] = useState<string | null>(null);

	const fetchVoices = useCallback(async (connectorId: string) => {
		setVoicesLoading(true);
		try {
			const result = await window.electronAPI
				?.listPluginVoices?.(connectorId)
				.catch((error: unknown) => ({
					ok: false,
					voices: [] as ElevenLabsVoiceOption[],
					error: error instanceof Error ? error.message : String(error),
				}));
			if (result) {
				setVoices(result.voices ?? []);
				setVoicesError(result.ok ? null : (result.error ?? null));
			}
		} finally {
			setVoicesLoading(false);
		}
	}, []);

	const applySelection = useCallback(
		(connector: ConnectorView) => {
			setSelected(connector.id);
			setValues({ ...connector.values });
			setEnabled(connector.enabled);
			setHasSecret({ ...connector.hasSecret });
			setClearSecrets([]);
			setDirty(false);
			if (
				(connector.id === "elevenlabs" && connector.hasSecret.apiKey) ||
				connector.id === "local-tts"
			) {
				void fetchVoices(connector.id);
			} else {
				setVoices([]);
				setVoicesError(null);
			}
		},
		[fetchVoices],
	);

	const runTest = useCallback(
		async (id: string, announce: boolean) => {
			setTesting((prev) => ({ ...prev, [id]: true }));
			try {
				const result = await window.electronAPI?.testPlugin?.(id).catch(
					(error: unknown): ConnectorTestResult => ({
						ok: false,
						status: "error",
						message: error instanceof Error ? error.message : String(error),
					}),
				);
				if (result) {
					setTests((prev) => ({ ...prev, [id]: result }));
					if (result.ok && (id === "elevenlabs" || id === "local-tts")) {
						void fetchVoices(id);
					}
					if (announce) {
						if (result.ok) toast.success(result.message);
						else toast.error(result.message);
					}
				}
			} finally {
				setTesting((prev) => ({ ...prev, [id]: false }));
			}
		},
		[fetchVoices],
	);

	const load = useCallback(
		async (selectId?: string | null, autoTest = true) => {
			const list = (await window.electronAPI?.listPlugins?.().catch(() => [])) ?? [];
			setConnectors(list);
			if (autoTest) for (const item of list) void runTest(item.id, false);
			const target = (selectId ? list.find((item) => item.id === selectId) : undefined) ?? list[0];
			if (target) applySelection(target);
		},
		[applySelection, runTest],
	);

	useEffect(() => {
		if (!open) return;
		void load();
	}, [open, load]);

	const save = async () => {
		if (!selected) return;
		setBusy(true);
		try {
			const result = await window.electronAPI?.savePlugin?.({
				id: selected,
				enabled,
				values,
				...(clearSecrets.length ? { clearSecrets } : {}),
			});
			if (!result) return;
			if (!result.ok) {
				toast.error(te("plugins.failed"), { description: result.error });
				return;
			}
			toast.success(te("plugins.saved"));
			await load(result.plugin.id, false);
			void runTest(result.plugin.id, true);
		} finally {
			setBusy(false);
		}
	};

	if (!open) return null;

	const connector = connectors.find((item) => item.id === selected) ?? null;

	return (
		<section
			data-testid="plugins-settings"
			style={{
				marginTop: 20,
				paddingTop: 16,
				borderTop: "1px solid var(--line, rgba(127,127,127,0.2))",
			}}
		>
			<div className={styles.title} style={{ marginBottom: 6 }}>
				<h3>{te("plugins.title")}</h3>
			</div>
			<p className={styles.hint} style={{ marginBottom: 10 }}>
				{te("plugins.description")}
			</p>

			<div style={{ display: "grid", gridTemplateColumns: "190px minmax(0, 1fr)", gap: 12 }}>
				<div style={{ display: "flex", flexDirection: "column", gap: 6, minWidth: 0 }}>
					{connectors.length === 0 ? (
						<p className={styles.hint}>{te("plugins.empty")}</p>
					) : (
						connectors.map((item) => {
							const status = statusDisplay(item, tests[item.id], testing[item.id]);
							const active = selected === item.id;
							return (
								<button
									key={item.id}
									type="button"
									onClick={() => applySelection(item)}
									title={item.description}
									style={{
										display: "flex",
										alignItems: "center",
										justifyContent: "space-between",
										gap: 8,
										textAlign: "left",
										padding: "8px 10px",
										borderRadius: 9,
										border: `1px solid ${active ? "var(--brand)" : "var(--border)"}`,
										background: active
											? "var(--brand-soft, rgba(59,130,246,0.15))"
											: "var(--surface-2)",
										color: "var(--fg)",
										font: "600 12px var(--font-body)",
										cursor: "pointer",
										minWidth: 0,
									}}
								>
									<span
										style={{
											overflow: "hidden",
											textOverflow: "ellipsis",
											whiteSpace: "nowrap",
										}}
									>
										{item.name}
									</span>
									<span
										style={{
											flex: "none",
											display: "inline-flex",
											alignItems: "center",
											gap: 4,
											font: "500 10.5px var(--font-body)",
											color: status.color,
										}}
									>
										<span
											style={{
												width: 6,
												height: 6,
												borderRadius: "50%",
												background: status.color,
											}}
										/>
										{status.label}
									</span>
								</button>
							);
						})
					)}
				</div>

				<div style={{ display: "flex", flexDirection: "column", gap: 10, minWidth: 0 }}>
					{!connector ? (
						<p className={styles.hint}>{te("plugins.empty")}</p>
					) : (
						<>
							<div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
								<strong style={{ font: "600 13.5px var(--font-body)", color: "var(--fg)" }}>
									{connector.name}
								</strong>
								<span
									style={{
										padding: "2px 8px",
										borderRadius: 999,
										border: "1px solid var(--border)",
										color: "var(--muted)",
										font: "500 10.5px var(--font-body)",
									}}
								>
									{connector.builtin ? "Built in" : "Connector"}
								</span>
								<span
									style={{
										padding: "2px 8px",
										borderRadius: 999,
										border: "1px solid var(--border)",
										color: "var(--muted)",
										font: "500 10.5px var(--font-body)",
									}}
								>
									{connector.category}
								</span>
								{(() => {
									const status = statusDisplay(
										connector,
										tests[connector.id],
										testing[connector.id],
									);
									return (
										<span
											style={{
												marginLeft: "auto",
												display: "inline-flex",
												alignItems: "center",
												gap: 5,
												padding: "2px 8px",
												borderRadius: 999,
												border: `1px solid ${status.color}`,
												color: status.color,
												font: "600 10.5px var(--font-body)",
											}}
										>
											<span
												style={{
													width: 6,
													height: 6,
													borderRadius: "50%",
													background: status.color,
												}}
											/>
											{status.label}
										</span>
									);
								})()}
							</div>
							<p className={styles.hint}>{connector.description}</p>

							<div style={{ display: "flex", alignItems: "center", gap: 10 }}>
								<label
									style={{
										display: "flex",
										alignItems: "center",
										gap: 10,
										font: "500 12.5px var(--font-body)",
										color: "var(--fg-2)",
										cursor: "pointer",
									}}
								>
									<button
										type="button"
										className={`${styles.toggle} ${enabled ? styles.isOn : ""}`}
										aria-pressed={enabled}
										disabled={busy}
										onClick={() => {
											setEnabled((value) => !value);
											setDirty(true);
										}}
									/>
									Enabled for the AI
								</label>
							</div>

							{connector.builtin ? (
								<p className={styles.hint}>
									Ships with WindowRec — no extra install or API key needed. Transcription runs
									offline on this computer.
								</p>
							) : null}

							{connector.fields.map((field) => {
								const secretStored = field.kind === "secret" && Boolean(hasSecret[field.key]);
								const clearing = clearSecrets.includes(field.key);
								const focused = focusedField === field.key;
								const isSecret = field.kind === "secret";
								const placeholder =
									field.kind === "secret" && secretStored && !clearing
										? "•••••••• (stored — type to replace)"
										: (field.placeholder ?? "");
								const fieldInputStyle: React.CSSProperties = {
									...inputStyle,
									...(isSecret
										? {
												border: `1px solid ${focused ? "#fbbf24" : "rgba(245, 158, 11, 0.65)"}`,
												boxShadow: focused
													? "0 0 0 3px rgba(245, 158, 11, 0.3)"
													: "inset 0 0 0 1px rgba(245, 158, 11, 0.08)",
												caretColor: "#fbbf24",
											}
										: focused
											? { border: "1px solid var(--accent)" }
											: {}),
								};
								return (
									<label
										key={field.key}
										style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 12 }}
									>
										<span style={{ display: "flex", alignItems: "center", gap: 8 }}>
											<span style={{ color: "var(--fg-2)" }}>{field.label}</span>
											{field.optional ? (
												<span style={{ color: "var(--muted)", fontSize: 11 }}>Optional</span>
											) : null}
											{secretStored ? (
												<span style={{ color: "#34d399", fontSize: 11 }}>Stored securely</span>
											) : null}
											{field.kind === "secret" && secretStored ? (
												<button
													type="button"
													onClick={() => {
														setClearSecrets((prev) =>
															clearing
																? prev.filter((key) => key !== field.key)
																: [...prev, field.key],
														);
														setDirty(true);
													}}
													style={{
														marginLeft: "auto",
														height: 22,
														padding: "0 8px",
														borderRadius: 6,
														border: "1px solid var(--border)",
														background: "transparent",
														color: clearing ? "#34d399" : "var(--danger, #f87171)",
														font: "500 11px var(--font-body)",
														cursor: "pointer",
													}}
												>
													{clearing ? "Undo remove" : "Remove key"}
												</button>
											) : null}
										</span>
										{((connector.id === "elevenlabs" && field.key === "voiceId") ||
											(connector.id === "local-tts" && field.key === "voice")) &&
										voices.length > 0 ? (
											<select
												value={values[field.key] ?? ""}
												onChange={(event) => {
													const value = event.target.value;
													setValues((prev) => ({ ...prev, [field.key]: value }));
													setDirty(true);
												}}
												onFocus={() => setFocusedField(field.key)}
												onBlur={() => setFocusedField(null)}
												style={fieldInputStyle}
											>
												<option value="">
													{connector.id === "local-tts"
														? "System default Windows voice"
														: "Auto — first available voice"}
												</option>
												{voices.map((voice) => (
													<option key={voice.id} value={voice.id}>
														{voice.name}
														{voice.label ? ` · ${voice.label}` : ""}
													</option>
												))}
												{values[field.key] &&
												!voices.some((voice) => voice.id === values[field.key]) ? (
													<option value={values[field.key]}>{values[field.key]}</option>
												) : null}
											</select>
										) : (
											<input
												type={field.kind === "secret" ? "password" : "text"}
												value={values[field.key] ?? ""}
												onChange={(event) => {
													const value = event.target.value;
													setValues((prev) => ({ ...prev, [field.key]: value }));
													setDirty(true);
													if (field.kind === "secret" && value) {
														setClearSecrets((prev) => prev.filter((key) => key !== field.key));
													}
												}}
												placeholder={placeholder}
												onFocus={() => setFocusedField(field.key)}
												onBlur={() => setFocusedField(null)}
												style={fieldInputStyle}
												spellCheck={false}
												autoComplete="off"
											/>
										)}
										{(connector.id === "elevenlabs" && field.key === "voiceId") ||
										(connector.id === "local-tts" && field.key === "voice") ? (
											voicesLoading ? (
												<span className={styles.hint}>Loading voices…</span>
											) : voicesError ? (
												<span className={styles.hint} style={{ color: "#f59e0b" }}>
													{voicesError}
												</span>
											) : voices.length > 0 ? (
												<span className={styles.hint}>
													{voices.length} voice{voices.length === 1 ? "" : "s"} loaded from{" "}
													{connector.id === "local-tts" ? "Windows" : "ElevenLabs"}.
												</span>
											) : null
										) : null}
										{field.hint ? <span className={styles.hint}>{field.hint}</span> : null}
									</label>
								);
							})}

							<div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
								<button type="button" onClick={() => void save()} disabled={busy} style={btnStyle}>
									{te("plugins.save")}
								</button>
								<button
									type="button"
									onClick={() => {
										if (dirty) void save();
										else void runTest(connector.id, true);
									}}
									disabled={Boolean(testing[connector.id]) || busy}
									style={btnStyle}
								>
									{testing[connector.id] ? "Testing…" : "Test connection"}
								</button>
								{connector.id === "elevenlabs" ? (
									<button
										type="button"
										onClick={() =>
											void window.electronAPI?.openExternalUrl?.(
												"https://elevenlabs.io/app/settings/api-keys",
											)
										}
										style={btnStyle}
									>
										Get API key
									</button>
								) : null}
								<button
									type="button"
									onClick={() => void window.electronAPI?.openExternalUrl?.(connector.docsUrl)}
									style={btnStyle}
								>
									Open docs
								</button>
							</div>

							{tests[connector.id] ? (
								<p
									className={styles.hint}
									style={{ color: tests[connector.id]?.ok ? "#34d399" : "#f59e0b" }}
								>
									{tests[connector.id]?.message}
								</p>
							) : null}

							<span className={styles.hint}>{te("plugins.aiHint")}</span>
						</>
					)}
				</div>
			</div>
		</section>
	);
}
