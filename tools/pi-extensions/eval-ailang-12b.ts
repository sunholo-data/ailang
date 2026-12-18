/**
 * eval-ailang-12b.ts — Symmetric pi counterpart to Motoko's `ollama_12b` (`motoko-ext-ailang-tools`).
 *
 * Diffuses all three local-12B harness optimizations to pi (M-DX-PI-HARNESS diffusion doctrine):
 *   1. Failed / no-op `edit` -> immediate `write` redirect with current file contents (<12 KB),
 *      eliminating Gemma 4 alphabetical-key (`newText === oldText`) and drifted-`oldText` edit loops.
 *   2. Inline `ailang check` verdict on `.ail` `write`/`edit`:
 *      - Always appends compiler diagnostics when `ailang check` fails.
 *      - When `PI_AILANG_CHECK_OK=1` (opt-in for `g2d` / v1.1), also appends
 *        `ailang check: OK - file type-checks.` so the agent skips a redundant `ailang check` bash turn.
 *   3. Bounded `turn_end` exit-verification guard (mirroring Motoko's `SolverJudge` `verify_ailang: true`):
 *      - Capped at `MAX_VERIFY_BOUNCES = 2` per run (`[pi-ailang-verify-guard]`).
 *      - Bounces premature Step-0 text dumps (no tool called yet) and attempts to finish while the
 *        workspace `.ail` file (`benchmark/solution.ail` / `solution.ail` / `main.ail`) fails `ailang check`.
 *
 * Kill switch: `PI_EVAL_AILANG_12B=0` -> fully inert.
 */
import * as fs from "node:fs";
import * as path from "node:path";
import { execFileSync } from "node:child_process";

export const VERIFY_GUARD_MARKER = "[pi-ailang-verify-guard]";
export const MAX_VERIFY_BOUNCES = 2;

export function extractText(content: unknown): string {
	if (typeof content === "string") return content;
	if (Array.isArray(content)) {
		return content
			.map((c: any) => (typeof c === "string" ? c : typeof c?.text === "string" ? c.text : ""))
			.join("\n");
	}
	return "";
}

export function appendText(content: unknown, extra: string): any {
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

export function isNonToolStopTurn(message: any): boolean {
	if (!message || message.role !== "assistant") return false;
	if (message.stopReason !== "stop") return false;
	if (!Array.isArray(message.content)) return true;
	let sawToolCall = false;
	let sawText = false;
	for (const part of message.content) {
		if (part?.type === "toolCall") sawToolCall = true;
		else if (part?.type === "text" && typeof part.text === "string" && part.text.trim().length > 0) {
			sawText = true;
		}
	}
	// Empty stops belong to quality-monitor Q1; we handle non-empty text stops where verification failed.
	return !sawToolCall && sawText;
}

export function findTargetAilFiles(workdir: string): string[] {
	for (const candidate of ["benchmark/solution.ail", "solution.ail", "main.ail"]) {
		const full = path.join(workdir, candidate);
		if (fs.existsSync(full) && fs.statSync(full).isFile()) {
			return [candidate];
		}
	}
	const found: string[] = [];
	const walk = (relDir: string, depth: number) => {
		if (depth > 3) return;
		const absDir = path.join(workdir, relDir);
		let entries: fs.Dirent[] = [];
		try {
			entries = fs.readdirSync(absDir, { withFileTypes: true });
		} catch {
			return;
		}
		for (const ent of entries) {
			if (ent.name.startsWith(".motoko") || ent.name.startsWith(".ailang") || ent.name === "node_modules") {
				continue;
			}
			const childRel = relDir ? path.join(relDir, ent.name) : ent.name;
			if (ent.isDirectory()) walk(childRel, depth + 1);
			else if (ent.isFile() && ent.name.endsWith(".ail")) found.push(childRel);
		}
	};
	walk("", 0);
	return found;
}

export function runAilangCheck(
	workdir: string,
	relPath: string,
	execFn: typeof execFileSync = execFileSync,
): { ok: boolean; error: string } {
	try {
		execFn("ailang", ["check", relPath], {
			cwd: workdir,
			timeout: 5000,
			encoding: "utf8",
			stdio: ["ignore", "pipe", "pipe"],
		});
		return { ok: true, error: "" };
	} catch (err: any) {
		const out = `${err?.stdout ?? ""}\n${err?.stderr ?? ""}`.trim().slice(0, 1500);
		return { ok: false, error: out || String(err?.message ?? "ailang check failed") };
	}
}

export default function registerEvalAilang12b(
	pi: any,
	opts?: {
		cwd?: () => string;
		execFn?: typeof execFileSync;
		emitCheckOk?: boolean;
		verifyOnStop?: boolean;
	},
) {
	if (process.env.PI_EVAL_AILANG_12B === "0") return;

	const getCwd = opts?.cwd ?? (() => process.cwd());
	const execFn = opts?.execFn ?? execFileSync;
	const emitCheckOk = opts?.emitCheckOk ?? process.env.PI_AILANG_CHECK_OK === "1";
	const verifyOnStop = opts?.verifyOnStop ?? process.env.PI_AILANG_VERIFY_GUARD !== "0";

	let toolsExecutedThisRun = 0;
	let verifyBouncesThisRun = 0;

	pi.on("agent_start", async () => {
		toolsExecutedThisRun = 0;
		verifyBouncesThisRun = 0;
	});

	pi.on("tool_result", async (event: any) => {
		toolsExecutedThisRun += 1;
		const tool = String(event.toolName ?? "");
		if (tool !== "edit" && tool !== "write") return undefined;

		const text = extractText(event.content);
		const input = event.input ?? {};
		const rawPath = typeof input.path === "string" ? input.path : "benchmark/solution.ail";
		const workdir = getCwd();
		const resolved = path.resolve(workdir, rawPath);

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
			const chk = runAilangCheck(workdir, rawPath, execFn);
			if (!chk.ok && chk.error) {
				return {
					content: appendText(
						event.content,
						`ailang check: FAILED - fix these errors before continuing:\n${chk.error}`,
					),
				};
			}
			if (chk.ok && emitCheckOk) {
				return {
					content: appendText(event.content, "ailang check: OK - file type-checks."),
				};
			}
		}
		return undefined;
	});

	if (verifyOnStop) {
		pi.on("turn_end", async (event: any, ctx: any) => {
			if (verifyBouncesThisRun >= MAX_VERIFY_BOUNCES) return undefined;
			if (event?.toolResults && event.toolResults.length > 0) return undefined;
			if (!isNonToolStopTurn(event?.message)) return undefined;
			if (ctx && typeof ctx.isIdle === "function" && ctx.isIdle()) return undefined;

			let feedback = "";
			if (toolsExecutedThisRun === 0) {
				feedback = `No tool has been called yet — do not stop after printing code in chat. Use the 'write' tool to write your AILANG solution into the workspace and run it via 'bash' before finishing. ${VERIFY_GUARD_MARKER}`;
			} else {
				const workdir = getCwd();
				const targets = findTargetAilFiles(workdir);
				if (targets.length === 0) {
					feedback = `No .ail file exists in the workspace yet. Use 'write' to create the required .ail file and verify it runs before finishing. ${VERIFY_GUARD_MARKER}`;
				} else {
					for (const rel of targets) {
						const chk = runAilangCheck(workdir, rel, execFn);
						if (!chk.ok) {
							feedback = `Workspace AILANG verification failed on ${rel} — fix these errors with 'write' and run the program before finishing:\n${chk.error}\n${VERIFY_GUARD_MARKER}`;
							break;
						}
					}
				}
			}

			if (feedback) {
				verifyBouncesThisRun += 1;
				try {
					await pi.sendUserMessage(feedback, { deliverAs: "steer" });
				} catch {
					/* ignore if session closed */
				}
			}
			return undefined;
		});
	}
}
