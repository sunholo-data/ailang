/**
 * eval-autocheck-v2.ts — Minimal, distribution-preserving pi lean-lane extension.
 * Registers zero tools; NEVER blocks tool calls; silent when `.ail` compiles cleanly!
 *
 * 1. Failed / no-op `edit` recovery (`Could not find`, `No changes made`, `Found N occurrences`):
 *    Replaces pi's ambiguous "special characters" hint with an explicit redirect to `write`
 *    plus the current file contents (<12 KB), preventing `newText === oldText` loops.
 * 2. Compiler error feedback ONLY when `ailang check` fails (returns `undefined` when clean
 *    so `Successfully wrote to ...` stays 100% in-distribution and never causes early stop).
 */
import * as fs from "node:fs";
import * as path from "node:path";
import { execFileSync } from "node:child_process";

function extractText(content: unknown): string {
	if (typeof content === "string") return content;
	if (Array.isArray(content)) {
		return content
			.map((c: any) => (typeof c === "string" ? c : typeof c?.text === "string" ? c.text : ""))
			.join("\n");
	}
	return "";
}

function appendText(content: unknown, extra: string): any {
	if (Array.isArray(content) && content.length > 0) {
		const copy = content.map((c: any) => ({ ...c }));
		const last = copy[copy.length - 1];
		if (typeof last.text === "string") {
			last.text = `${last.text}\n\n${extra}`;
			return copy;
		}
	}
	return [{ type: "text", text: `${extractText(content)}\n\n${extra}` }];
}

export default function (pi: any) {
	pi.on("tool_result", async (event: any) => {
		const tool = String(event.toolName ?? "");
		if (tool !== "edit" && tool !== "write") return undefined;

		const text = extractText(event.content);
		const input = event.input ?? {};
		const rawPath = typeof input.path === "string" ? input.path : "benchmark/solution.ail";
		const resolved = path.resolve(process.cwd(), rawPath);

		if (
			tool === "edit" &&
			(event.isError ||
				text.includes("Could not find") ||
				text.includes("No changes made to") ||
				text.includes("occurrences of the text"))
		) {
			let fileBlock = "";
			try {
				const st = fs.statSync(resolved);
				if (st.isFile() && st.size <= 12288) {
					const cur = fs.readFileSync(resolved, "utf8");
					fileBlock = `\n\nCurrent ${rawPath}:\n\`\`\`ailang\n${cur}\n\`\`\``;
				}
			} catch {
				/* ignore missing file */
			}
			return {
				content: [
					{
						type: "text",
						text: `edit did NOT modify ${rawPath}. Do NOT call edit again — use the 'write' tool to write the complete updated ${rawPath} directly.${fileBlock}`,
					},
				],
			};
		}

		if (!event.isError && rawPath.endsWith(".ail")) {
			try {
				execFileSync("ailang", ["check", rawPath], {
					cwd: process.cwd(),
					timeout: 5000,
					encoding: "utf8",
					stdio: ["ignore", "pipe", "pipe"],
				});
				return undefined; // 100% silent on clean compile!
			} catch (err: any) {
				const out = `${err?.stdout ?? ""}\n${err?.stderr ?? ""}`.trim().slice(0, 1800);
				if (out) {
					return {
						content: appendText(event.content, `[ailang check ${rawPath} error:]\n${out}`),
					};
				}
			}
		}
		return undefined;
	});
}
