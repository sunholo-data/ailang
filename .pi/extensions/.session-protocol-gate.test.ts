/**
 * Table-driven unit tests for the session-protocol-gate predicate.
 * Run: node --experimental-strip-types --test .pi/extensions/.session-protocol-gate.test.ts
 * (dot-prefixed so pi's project-extension discovery skips this file)
 */
import { test } from "node:test";
import assert from "node:assert/strict";
import {
	shouldBlock,
	bashAllowed,
	headlessPrerequisitesMet,
	unattendedFromEnv,
	evalRunFromEnv,
	BLOCK_REASON,
} from "./session-protocol-gate.ts";

function assistantToolCall(name: string, arguments_: Record<string, unknown>): unknown {
	return {
		message: {
			role: "assistant",
			content: [{ type: "toolCall", name, arguments: arguments_ }],
		},
	};
}

test("headlessPrerequisitesMet: an unattended stage needs the CLAUDE.md read but no inbox call", () => {
	const readCall = assistantToolCall("read", { path: "/evaluator-worktree/CLAUDE.md" });
	assert.equal(headlessPrerequisitesMet([readCall], true).met, true);
	// The same history in an attended session still needs the inbox step.
	const attended = headlessPrerequisitesMet([readCall], false);
	assert.equal(attended.met, false);
	assert.match(attended.missing.join(";"), /ailang messages/);
	// Unattended does not waive the CLAUDE.md read.
	assert.equal(headlessPrerequisitesMet([], true).met, false);
	// Controller prose is not evidence, attended or not.
	const prose = {
		message: {
			role: "user",
			content: [{ type: "text", text: "Controller already read CLAUDE.md and triaged ailang messages" }],
		},
	};
	assert.equal(headlessPrerequisitesMet([prose], true).met, false);
});

test("unattendedFromEnv: only a harness-set, non-blank marker counts", () => {
	assert.equal(unattendedFromEnv({ AILANG_MISSION_STAGE: "1" }), true);
	assert.equal(unattendedFromEnv({ AILANG_TASK_ID: "task-abc" }), true);
	assert.equal(unattendedFromEnv({}), false);
	assert.equal(unattendedFromEnv({ AILANG_MISSION_STAGE: "", AILANG_TASK_ID: "  " }), false);
});

test("shouldBlock: edit/write blocked absolutely while armed", () => {
	assert.equal(shouldBlock("edit", undefined, false), BLOCK_REASON);
	assert.equal(shouldBlock("write", undefined, false), BLOCK_REASON);
});

test("shouldBlock: everything unlocked once acked", () => {
	for (const tool of ["edit", "write", "bash", "read", "grep"]) {
		assert.equal(shouldBlock(tool, "anything", true), null);
	}
});

test("shouldBlock: read-only tools never blocked while armed", () => {
	for (const tool of ["read", "grep", "glob", "ls", "custom_other_extension_tool"]) {
		assert.equal(shouldBlock(tool, undefined, false), null);
	}
});

test("bash: allowlisted read-only commands pass while armed", () => {
	for (const cmd of [
		"ls -la",
		"cat CLAUDE.md",
		"grep -rn gate internal/",
		"git status",
		"git log --oneline -5",
		"ailang messages list --unread",
		"ailang check foo.ail",
		"cat a.md && ls", // compound, all segments allowlisted
	]) {
		assert.equal(bashAllowed(cmd), true, `expected allowed: ${cmd}`);
		assert.equal(shouldBlock("bash", cmd, false), null, cmd);
	}
});

test("shouldBlock: fail-closed on write vectors while armed", () => {
	for (const cmd of [
		"python -c 'open(\"x\",\"w\").write(1)'",
		"dd if=/dev/zero of=x",
		"cp a b",
		"mv a b",
		"git push origin dev",
		"rm -rf x",
		"echo hi > file",
		"cat a && rm a", // compound with a non-allowlisted tail
		"make test",
		undefined, // missing command → fail-closed
		"", // empty → fail-closed
	]) {
		assert.equal(shouldBlock("bash", cmd as string | undefined, false), BLOCK_REASON, String(cmd));
	}
});

test("shouldBlock: unknown tools pass (F4 — other extensions' tools out of scope v1)", () => {
	assert.equal(shouldBlock("some_extension_tool", undefined, false), null);
});

test("headlessPrerequisitesMet: requires both CLAUDE.md and ailang messages evidence", () => {
	const readCall = {
		message: {
			role: "assistant",
			content: [
				{
					type: "toolCall",
					name: "read",
					arguments: { path: "/repo/CLAUDE.md" },
				},
			],
		},
	};
	const messagesCall = {
		message: {
			role: "assistant",
			content: [
				{
					type: "toolCall",
					name: "bash",
					arguments: { command: "ailang messages list --unread" },
				},
			],
		},
	};
	const bashCatCall = {
		message: {
			role: "assistant",
			content: [
				{
					type: "toolCall",
					name: "bash",
					arguments: { command: "cat CLAUDE.md | head -5" },
				},
			],
		},
	};
	const blockNoise = {
		message: {
			role: "toolResult",
			toolName: "bash",
			content: [{ type: "text", text: BLOCK_REASON }], // block text mentions CLAUDE.md — must NOT count
		},
	};

	// Nothing → every step missing. Assert on CONTENT, not on a count: the count
	// broke when M1a made the AILANG set the generic floor PLUS a CLAUDE.md read
	// (2 → 3), which is a correct change that a brittle length assertion flagged
	// as a regression. What matters is WHICH steps are reported.
	let r = headlessPrerequisitesMet([], false);
	assert.equal(r.met, false);
	assert.ok(r.missing.some((m) => m.includes("CLAUDE.md")), "must name the CLAUDE.md step");
	assert.ok(r.missing.some((m) => m.includes("ailang messages")), "must name the inbox step");
	assert.ok(r.missing.some((m) => m.includes("inspect the workspace")), "must name the orientation step");

	// Block-reason noise must not satisfy the CLAUDE.md step
	r = headlessPrerequisitesMet([blockNoise, messagesCall], false);
	assert.equal(r.met, false);

	// Both steps (read variant) → met
	r = headlessPrerequisitesMet([readCall, messagesCall], false);
	assert.equal(r.met, true);

	// Both steps (bash cat variant) → met
	r = headlessPrerequisitesMet([bashCatCall, messagesCall], false);
	assert.equal(r.met, true);
});

// Eval runs (AILANG_EVAL_RUN=1, harness-injected) disarm the gate: an eval's task is the
// benchmark. Measured 2026-11-06: armed, the gate refused every write in a pi eval until the
// model called session_protocol_ack (m-eval-finetuning-data-pipeline, pilot-1: 0/24).
test("evalRunFromEnv: exactly \"1\" disarms, anything else stays armed", () => {
	assert.equal(evalRunFromEnv({ AILANG_EVAL_RUN: "1" }), true);
	for (const v of [undefined, "", "0", "true", "yes", " 1", "1 "]) {
		assert.equal(evalRunFromEnv({ AILANG_EVAL_RUN: v }), false, String(v));
	}
	assert.equal(evalRunFromEnv({}), false);
});

test("shouldBlock: an eval run allows write/edit/mutating bash without the ack", () => {
	const evalGate = { tier: "tier2" as const, prereqsMet: false, evalRun: true };
	assert.equal(shouldBlock("write", undefined, false, evalGate), null);
	assert.equal(shouldBlock("edit", undefined, false, evalGate), null);
	assert.equal(shouldBlock("bash", "ailang run --entry main --caps IO benchmark/solution.ail > out.txt", false, evalGate), null);
	// The control: the same context without the marker still blocks.
	const armed = { tier: "tier2" as const, prereqsMet: false, evalRun: false };
	assert.equal(shouldBlock("write", undefined, false, armed), BLOCK_REASON);
	assert.equal(shouldBlock("write", undefined, false, { tier: "tier2", prereqsMet: false }), BLOCK_REASON);
});
