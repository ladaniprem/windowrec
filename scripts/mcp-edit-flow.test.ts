import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { describe, expect, it } from "vitest";
import { createEmptyDocument } from "@/lib/ai-edition/schema";
import {
	type McpApplyResult,
	type McpDocumentHost,
	type McpProjectStore,
	type McpToolDeps,
	startMcpHttpServer,
} from "../electron/mcp/windowrec-mcp-server";

const TOKEN = "mcp-test-token";

function resultText(result: unknown): string {
	const content = (result as { content?: Array<{ text?: string }> }).content ?? [];
	return content.map((part) => part.text ?? "").join("");
}

function isToolError(result: unknown): boolean {
	return (result as { isError?: boolean }).isError === true;
}

describe("MCP HTTP edit flow", () => {
	it("lets an MCP client list tools and edit the open project through the editor host", async () => {
		let document = createEmptyDocument({ projectId: "project_1", title: "Before" });
		let revision = 3;
		let allowEdits = true;
		let nextApplyResult: McpApplyResult = "applied";
		const appliedRevisions: number[] = [];

		const host: McpDocumentHost = {
			snapshot: async () => ({ document, revision }),
			apply: async (next, expectedRevision) => {
				if (nextApplyResult !== "applied") return nextApplyResult;
				if (expectedRevision !== revision) return "conflict";
				appliedRevisions.push(expectedRevision);
				document = next;
				revision += 1;
				return "applied";
			},
		};
		const projects: McpProjectStore = {
			listProjects: async () => [],
			getProjectForUpdate: async () => {
				throw new Error("not used by the open-project path");
			},
			projectOpenInEditor: async () => null,
			saveProjectIfUnchanged: async () => null,
		};
		const deps: McpToolDeps = {
			transport: "http",
			host,
			projects,
			editsAllowed: () => allowEdits,
			version: "1.0.0",
		};

		const server = await startMcpHttpServer({ port: 0, token: TOKEN, deps });
		const transport = new StreamableHTTPClientTransport(
			new URL(`http://127.0.0.1:${server.port}/mcp`),
			{ requestInit: { headers: { Authorization: `Bearer ${TOKEN}` } } },
		);
		const client = new Client({ name: "windowrec-test-client", version: "1.0.0" });
		try {
			await client.connect(transport);

			const tools = await client.listTools();
			const names = tools.tools.map((tool) => tool.name);
			expect(names).toContain("setProjectInfo");
			expect(names).toContain("getCurrentDocument");

			const edited = await client.callTool({
				name: "setProjectInfo",
				arguments: { title: "MCP Edited" },
			});
			expect(isToolError(edited)).toBe(false);
			expect(JSON.parse(resultText(edited))).toMatchObject({ ok: true, title: "MCP Edited" });
			expect(document.project.title).toBe("MCP Edited");
			expect(revision).toBe(4);
			expect(appliedRevisions).toEqual([3]);

			// A stale/conflicting apply must not overwrite the editor's document.
			nextApplyResult = "conflict";
			const conflicted = await client.callTool({
				name: "setProjectInfo",
				arguments: { title: "Stale overwrite" },
			});
			expect(isToolError(conflicted)).toBe(true);
			expect(resultText(conflicted)).toMatch(/NOT applied/i);
			expect(document.project.title).toBe("MCP Edited");

			// With MCP edits switched off, mutating tools are refused before touching the host.
			nextApplyResult = "applied";
			allowEdits = false;
			const blocked = await client.callTool({
				name: "setProjectInfo",
				arguments: { title: "Blocked" },
			});
			expect(isToolError(blocked)).toBe(true);
			expect(resultText(blocked)).toMatch(/MCP edits/i);
			expect(document.project.title).toBe("MCP Edited");
		} finally {
			await client.close().catch(() => undefined);
			await server.close();
		}
	});

	it("rejects unauthenticated MCP requests", async () => {
		const host: McpDocumentHost = {
			snapshot: async () => null,
			apply: async () => "no-live-document",
		};
		const projects: McpProjectStore = {
			listProjects: async () => [],
			getProjectForUpdate: async () => {
				throw new Error("unused");
			},
			projectOpenInEditor: async () => null,
			saveProjectIfUnchanged: async () => null,
		};
		const server = await startMcpHttpServer({
			port: 0,
			token: TOKEN,
			deps: {
				transport: "http",
				host,
				projects,
				editsAllowed: () => true,
				version: "1.0.0",
			},
		});
		try {
			const response = await fetch(`http://127.0.0.1:${server.port}/mcp`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/list" }),
			});
			expect(response.status).toBe(401);
		} finally {
			await server.close();
		}
	});
});
