// Welcome view for the LM chat panel.
//
// Shown in the chat body when the chat has nothing it can talk to — see
// canSendChat() in chatAvailability.ts. It replaces the `chat.emptyState` hint
// (a dead end with no provider) only while the conversation is empty, so a user
// who disconnects mid-project keeps their history with the composer disabled.

import { ArrowRight, Info, Plug, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import { useScopedT } from "@/contexts/I18nContext";
import { nativeBridgeClient } from "@/native/client";
import type { AiEditionMcpStatus } from "@/native/contracts";
import styles from "./NewEditorShell.module.css";

const FEATURE_KEYS = [
	"feature1",
	"feature2",
	"feature3",
	"feature4",
	"feature5",
	"feature6",
] as const;

interface ChatWelcomeProps {
	/** Open the provider settings modal so the user can pick + connect one. */
	onOpenProviderSettings: () => void;
	/** Chat is usable right now (connected provider or the local CLI agent). */
	ready?: boolean;
	/** The ready chat runs through the local Command Code CLI (no API key). */
	localAgent?: boolean;
}

export function ChatWelcome({
	onOpenProviderSettings,
	ready = false,
	localAgent = false,
}: ChatWelcomeProps) {
	const t = useScopedT("editor");
	const [mcpStatus, setMcpStatus] = useState<AiEditionMcpStatus | null>(null);

	// The local MCP server is what lets external agents (Command Code, Claude, Cursor…)
	// drive the same project. Show whether it is connected right where the user is deciding
	// how to edit; a failure just hides the line (the chat must not depend on it).
	useEffect(() => {
		let cancelled = false;
		void Promise.resolve()
			.then(() => nativeBridgeClient.aiEdition.mcpGetStatus())
			.then(
				(status) => {
					if (!cancelled) setMcpStatus(status);
				},
				() => undefined,
			);
		return () => {
			cancelled = true;
		};
	}, []);

	return (
		<div className={styles.chatWelcome}>
			<header className={styles.chatWelcomeHero}>
				<Sparkles size={20} className={styles.chatWelcomeIcon} aria-hidden="true" />
				<h2 className={styles.chatWelcomeTitle}>
					{t(ready ? "chat.welcome.readyTitle" : "chat.welcome.title")}
				</h2>
				<p className={styles.chatWelcomeSubtitle}>
					{t(ready ? "chat.welcome.readySubtitle" : "chat.welcome.subtitle")}
				</p>
			</header>

			<ul className={styles.chatWelcomeFeatures}>
				{FEATURE_KEYS.map((key) => (
					<li key={key}>{t(`chat.welcome.${key}`)}</li>
				))}
			</ul>

			<button type="button" className={styles.chatWelcomeCta} onClick={onOpenProviderSettings}>
				{t("chat.welcome.cta")}
				<ArrowRight size={16} />
			</button>

			{mcpStatus ? (
				<p
					className={styles.chatWelcomeDisclaimer}
					data-testid="chat-welcome-mcp"
					data-mcp-running={mcpStatus.running ? "true" : "false"}
				>
					{mcpStatus.running ? (
						<CheckCircleish />
					) : (
						<Plug size={14} className={styles.chatWelcomeDisclaimerIcon} aria-hidden="true" />
					)}
					<span>
						{mcpStatus.running
							? t("chat.welcome.mcpOn", { url: mcpStatus.url })
							: t("chat.welcome.mcpOff")}
					</span>
				</p>
			) : null}

			<p className={styles.chatWelcomeDisclaimer}>
				<Info size={14} className={styles.chatWelcomeDisclaimerIcon} aria-hidden="true" />
				<span>
					{t(ready && localAgent ? "chat.welcome.localDisclaimer" : "chat.welcome.disclaimer")}
				</span>
			</p>
		</div>
	);
}

function CheckCircleish() {
	return (
		<svg
			width="14"
			height="14"
			viewBox="0 0 24 24"
			aria-hidden="true"
			className={styles.chatWelcomeDisclaimerIcon}
		>
			<circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" strokeWidth="2" />
			<path
				d="M8 12.5l2.5 2.5L16 9.5"
				fill="none"
				stroke="currentColor"
				strokeWidth="2"
				strokeLinecap="round"
				strokeLinejoin="round"
			/>
		</svg>
	);
}
