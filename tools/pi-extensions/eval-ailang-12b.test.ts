import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { test } from "node:test";
import registerEvalAilang12b, {
	MAX_VERIFY_BOUNCES,
	VERIFY_GUARD_MARKER,
} from "./eval-ailang-12b.ts";

function makeFakePi() {
	const handlers: Record<string, Array<(...args: any[]) => any>> = {};
	const steers: Array<{ msg: string; opts: any }> = [];
	return {
		handlers,
		steers,
		on(event: string, fn: (...args: any[]) => any) {
			(handlers[event] ??= []).push(fn);
		},
		async sendUserMessage(msg: string, opts: any) {
			steers.push({ msg, opts });
		},
		async emit(event: string, payload: any, ctx: any = { isIdle: () => false }) {
			let last: any;
			for (const fn of handlers[event] ?? []) {
				const res = await fn(payload, ctx);
				if (res !== undefined) last = res;
			}
			return last;
		},
	};
}

test("failed edit redirects to write with current file contents", async () => {
	const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "pi-12b-ext-"));
	try {
		fs.mkdirSync(path.join(tmp, "benchmark"), { recursive: true });
		fs.writeFileSync(path.join(tmp, "benchmark", "solution.ail"), "module benchmark/solution\nlet a = 1\n");

		const pi = makeFakePi();
		registerEvalAilang12b(pi, { cwd: () => tmp });

		const out = await pi.emit("tool_result", {
			toolName: "edit",
			isError: true,
			input: { path: "benchmark/solution.ail" },
			content: [{ type: "text", text: "No changes made to benchmark/solution.ail." }],
		});
		assert.ok(out);
		assert.match(out.content[0].text, /Do NOT call edit again — use the 'write' tool/);
		assert.match(out.content[0].text, /module benchmark\/solution/);
	} finally {
		fs.rmSync(tmp, { recursive: true, force: true });
	}
});

test("write appends ailang check OK when emitCheckOk=true and FAILED on compiler error", async () => {
	const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "pi-12b-chk-"));
	try {
		let shouldFail = false;
		const fakeExec: any = () => {
			if (shouldFail) {
				const e: any = new Error("check failed");
				e.stdout = "TC_UNIFY: int vs string";
				e.stderr = "";
				throw e;
			}
			return "OK";
		};

		const pi = makeFakePi();
		registerEvalAilang12b(pi, { cwd: () => tmp, execFn: fakeExec, emitCheckOk: true });

		const okRes = await pi.emit("tool_result", {
			toolName: "write",
			isError: false,
			input: { path: "benchmark/solution.ail" },
			content: [{ type: "text", text: "Successfully wrote to benchmark/solution.ail" }],
		});
		assert.match(okRes.content[0].text, /ailang check: OK - file type-checks\./);

		shouldFail = true;
		const failRes = await pi.emit("tool_result", {
			toolName: "write",
			isError: false,
			input: { path: "benchmark/solution.ail" },
			content: [{ type: "text", text: "Successfully wrote to benchmark/solution.ail" }],
		});
		assert.match(failRes.content[0].text, /ailang check: FAILED/);
		assert.match(failRes.content[0].text, /TC_UNIFY: int vs string/);
	} finally {
		fs.rmSync(tmp, { recursive: true, force: true });
	}
});

test("turn_end guard bounces Step-0 text dumps and broken .ail stops up to MAX_VERIFY_BOUNCES", async () => {
	const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "pi-12b-guard-"));
	try {
		fs.mkdirSync(path.join(tmp, "benchmark"), { recursive: true });
		fs.writeFileSync(path.join(tmp, "benchmark", "solution.ail"), "module benchmark/solution\n");

		let checkPasses = false;
		const fakeExec: any = () => {
			if (!checkPasses) {
				const e: any = new Error("fail");
				e.stdout = "PAR_001: unexpected EOF";
				throw e;
			}
			return "OK";
		};

		const pi = makeFakePi();
		registerEvalAilang12b(pi, { cwd: () => tmp, execFn: fakeExec });
		await pi.emit("agent_start", {});

		// 1. Step-0 text dump without any tool call -> bounce #1
		await pi.emit("turn_end", {
			message: { role: "assistant", stopReason: "stop", content: [{ type: "text", text: "```ailang\n..." }] },
			toolResults: [],
		});
		assert.equal(pi.steers.length, 1);
		assert.match(pi.steers[0].msg, /No tool has been called yet/);
		assert.ok(pi.steers[0].msg.includes(VERIFY_GUARD_MARKER));

		// Simulate a write tool call whose file still fails ailang check
		await pi.emit("tool_result", {
			toolName: "write",
			isError: false,
			input: { path: "benchmark/solution.ail" },
			content: [{ type: "text", text: "Successfully wrote" }],
		});

		// 2. Agent tries to finish while solution.ail still fails ailang check -> bounce #2
		await pi.emit("turn_end", {
			message: { role: "assistant", stopReason: "stop", content: [{ type: "text", text: "Done!" }] },
			toolResults: [],
		});
		assert.equal(pi.steers.length, 2);
		assert.match(pi.steers[1].msg, /Workspace AILANG verification failed/);

		// 3. Budget exhausted (MAX_VERIFY_BOUNCES === 2) -> no bounce #3
		await pi.emit("turn_end", {
			message: { role: "assistant", stopReason: "stop", content: [{ type: "text", text: "Giving up." }] },
			toolResults: [],
		});
		assert.equal(pi.steers.length, MAX_VERIFY_BOUNCES);
	} finally {
		fs.rmSync(tmp, { recursive: true, force: true });
	}
});
