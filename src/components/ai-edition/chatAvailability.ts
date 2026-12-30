// "Can the user actually send a chat message right now?"
//
// Mirrors runChat's preflight (electron/ai-edition/chat-service.ts), so the
// composer is disabled exactly when a send would have failed.

import type { AiEditionLlmConfig } from "@/native/contracts";

/** Special connected-provider id reported when the local Command Code CLI is available. */
export const LOCAL_AGENT_PROVIDER_ID = "command-code";

export function canSendChat(
	llmConfig: AiEditionLlmConfig | null,
	connectedProviders: string[] | null,
): boolean {
	// Snapshot not landed yet: unknown, not none. refreshLlm() swallows its
	// errors, so pessimism here would strand the panel behind the welcome view.
	if (connectedProviders === null) return true;
	// No provider chosen: the local CLI agent handles the turn through WindowRec MCP.
	if (llmConfig === null || llmConfig.provider === "") {
		return connectedProviders.includes(LOCAL_AGENT_PROVIDER_ID);
	}
	if (llmConfig.provider === LOCAL_AGENT_PROVIDER_ID) {
		return connectedProviders.includes(LOCAL_AGENT_PROVIDER_ID);
	}
	return connectedProviders.includes(llmConfig.provider);
}
