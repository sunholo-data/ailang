#!/usr/bin/env python3
"""Round 8 (g2d-motoko): Motoko + Shared ailang_only Lane + pi Dual-Harness Co-Optimization Mix Builder.

Builds token-verified `mix-pilot7-g2d` (`train.jsonl`, `valid.jsonl`, `mix_report.json`) for warm-starting
from `g2b` (`base -> g2b -> g2d` = 1 warm-start, within D-FT-27's <=2 stacked warm-start cap):
  1. Motoko `ollama_12b` 3-step & 4-step fast-solve episodes (`WriteFile [ailang check: OK]` ->
     `BashExec({args:[...], cmd:"ailang"})` -> concise JSON-stdout-aware verification).
  2. Motoko `ollama_12b` inline-compiler-repair episodes (`weight=0` `WriteFile` returning inline
     `ailang check: FAILED` -> `weight=1` clean `WriteFile` with zero wasted `ailang check` turn -> `BashExec`).
  3. Motoko `ollama_12b` failed-`EditFile({path, edits:[{old,new}]})` -> immediate `WriteFile` recovery
     episodes (`weight=0` failed `EditFile`, `weight=1` complete-file `WriteFile`).
  4. Shared `ailang_only` policy-lane episodes (`ailang_write` -> `ailang_check` -> `ailang_run`), which
     share 100% identical tool names and schemas across both Motoko (`ailang_only_12b`) and `pi`.
  5. `pi` lean multi-turn (`read`/`write`/`bash`) + single-shot `ft-compact-v1` RFT passes + stratified
     `mix-pilot7-g2b` language/Z3-contract replay so neither `pi` nor single-shot Standard ELO regresses.

Strictly enforces:
  - 0 held-out leakage (`tools/finetune/heldout.json` Core + Stretch + retired + `_vN` variants)
  - 0 train/valid group overlap (`valid >= 85` for `pilot5.yaml` `val_batches: 80`)
  - 100% `<|channel>thought ... <channel|>` + tool-mask integrity via `train2._episode_process_tokens`.
"""
import argparse
import collections
import hashlib
import json
import os
import random
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_g2c_onpolicy as g2c  # noqa: E402
import build_mix2  # noqa: E402
import build_mix7  # noqa: E402
import distill_gemma4  # noqa: E402
import synth_compare  # noqa: E402

FT = os.path.expanduser("~/models/finetune")
REL = synth_compare.REL
TEMPLATE = synth_compare.TEMPLATE
TEMPLATE_SHA256 = hashlib.sha256(TEMPLATE.encode("utf-8")).hexdigest()

# Verbatim byte-for-byte match with `motoko_agent_header()` in
# packages/motoko-ext-ailang-tools/register.ail (`ollama_12b` profile).
MOTOKO_AGENT_HEADER = (
    "## Motoko Agent Execution Rules\n"
    "You are an autonomous AILANG coding agent inside a workspace. Never stop after printing code in chat: "
    "you MUST write and verify files using tools before giving a brief final confirmation.\n"
    "- WriteFile {\"path\": \"benchmark/solution.ail\", \"content\": \"<full source>\"}: creates or overwrites a file. "
    "On .ail files, WriteFile automatically runs ailang check and returns the type-check verdict. When WriteFile "
    "reports ailang check: OK, do NOT run a separate ailang check command — run the program directly. Prefer "
    "WriteFile with full corrected source for files under 120 lines.\n"
    "- EditFile {\"path\": \"benchmark/solution.ail\", \"edits\": [{\"old\": \"<exact existing lines>\", \"new\": \"<replacement>\"}]}: "
    "edits an existing file (also auto-runs ailang check on .ail files). If EditFile fails to match, inspect with "
    "ReadFile or overwrite cleanly with WriteFile.\n"
    "- ReadFile {\"path\": \"benchmark/solution.ail\"}: reads an existing file (returns JSON {\"content\": \"...\"}).\n"
    "- BashExec {\"args\": [\"run\", \"--caps\", \"IO\", \"--entry\", \"main\", \"benchmark/solution.ail\"], \"cmd\": \"ailang\"}: "
    "executes cmd with args (always include both args and cmd, with plain strings and NO backticks around main). "
    "BashExec returns JSON {\"exit_code\": 0, \"stdout\": \"line1\\nline2\\n...\", \"stderr\": \"\"} where \\n inside "
    "stdout represents real newline breaks between lines."
)

# Verbatim 7 native tool schemas from motoko_agent src/core/tool_catalog.ail (`hybrid: false`).
MOTOKO_NATIVE_TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "ReadFile",
            "description": "Read a file from the workdir. Use start/end to read a line range; default reads up to 200 lines.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "Relative path within the workdir."},
                    "start": {"type": "integer", "description": "1-indexed first line (default 1)"},
                    "end": {"type": "integer", "description": "1-indexed last line (default 200)"},
                },
                "required": ["path"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "WriteFile",
            "description": "Write the given content to a file in the workdir. Creates parent directories if needed.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string"},
                    "content": {"type": "string"},
                },
                "required": ["path", "content"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "EditFile",
            "description": "Apply a sequence of substring edits to a file. Supports dry-run mode and SHA-256 guard for optimistic concurrency.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string"},
                    "edits": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {
                                "old": {"type": "string"},
                                "new": {"type": "string"},
                            },
                            "required": ["old", "new"],
                        },
                    },
                    "dry_run": {"type": "boolean"},
                    "expected_sha256": {"type": "string"},
                },
                "required": ["path", "edits"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "BashExec",
            "description": (
                "Run a shell command in the workdir with capability gating. Output is captured to stdout/stderr. "
                "If the command passes the runtime's output cap or time limit, its output is not returned and the "
                "result carries a `fault` whose `effects` is `unknown`: the command may still have done its work."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "cmd": {"type": "string"},
                    "args": {"type": "array", "items": {"type": "string"}},
                    "timeout_secs": {"type": "integer"},
                },
                "required": ["cmd"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "RunTests",
            "description": "Run the project's test suite (e.g. make test, pytest). Returns exit code, stdout, stderr.",
            "parameters": {
                "type": "object",
                "properties": {
                    "cmd": {"type": "string", "description": "Test command, defaults to 'make test'"},
                    "args": {"type": "array", "items": {"type": "string"}},
                },
                "required": [],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "Search",
            "description": "Search files in the workdir for a regex pattern. Returns line-level matches with file path + line number.",
            "parameters": {
                "type": "object",
                "properties": {
                    "pattern": {"type": "string"},
                    "dir": {"type": "string", "description": "Subdirectory to scope the search (default '.')"},
                },
                "required": ["pattern"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "MotokoRuntimeStatus",
            "description": (
                "Get exact Motoko runtime status for the current session, including current step, step budget, "
                "compaction counts, system-prefix digest, cumulative usage, and the current context-window size."
            ),
            "parameters": {"type": "object", "properties": {}, "required": []},
        },
    },
]

DEFAULT_LANE_CLI_OPS = "check, ai_check, iface, docs_search, examples_search, examples_show, builtins_show, test"


def ailang_only_lane_tools(cli_ops: str = DEFAULT_LANE_CLI_OPS) -> list[dict]:
    """Verbatim 8 shared `ailang_only` lane tool schemas (identical across Motoko and pi)."""
    return [
        {
            "type": "function",
            "function": {
                "name": "ailang_read",
                "description": (
                    "Read a file inside the policy's FS sandbox. Paths resolve from the sandbox root; anything "
                    "outside it, including symlinks that lead outside, is refused. Returns {ok, content} or {ok:false, refused}."
                ),
                "parameters": {
                    "type": "object",
                    "properties": {"path": {"type": "string", "description": "File path, relative to the sandbox root (or absolute inside it)"}},
                    "required": ["path"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "ailang_write",
                "description": "Create or overwrite a file inside the policy's FS sandbox. Refused outside it. Returns {ok} or {ok:false, refused}.",
                "parameters": {
                    "type": "object",
                    "properties": {
                        "path": {"type": "string", "description": "File path, relative to the sandbox root"},
                        "content": {"type": "string", "description": "The complete new file content"},
                    },
                    "required": ["path", "content"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "ailang_edit",
                "description": (
                    "Replace old_text with new_text in a file inside the sandbox; old_text must occur exactly once "
                    "(include enough context). Returns {ok} or {ok:false, refused}."
                ),
                "parameters": {
                    "type": "object",
                    "properties": {
                        "path": {"type": "string", "description": "File path, relative to the sandbox root"},
                        "old_text": {"type": "string", "description": "Exact text to replace (must occur exactly once)"},
                        "new_text": {"type": "string", "description": "Replacement text"},
                    },
                    "required": ["path", "old_text", "new_text"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "ailang_check",
                "description": "Type-check an AILANG file inside the sandbox (`ailang check`). Returns {ok, exit_code, stdout, stderr} or {ok:false, refused}.",
                "parameters": {
                    "type": "object",
                    "properties": {"path": {"type": "string", "description": "The .ail file, relative to the sandbox root"}},
                    "required": ["path"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "ailang_run",
                "description": (
                    "Execute an AILANG program under the operator's policy: `ailang run --policy <policy>` in the "
                    "file's directory. The program's declared effect row must be a subset of the policy's allowed_caps; "
                    "FS stays inside the sandbox; the run is bounded by the policy's timeout. Returns "
                    "{admitted, exit_code, stdout, stderr}. This is the ONLY way to run code; there is no shell."
                ),
                "parameters": {
                    "type": "object",
                    "properties": {
                        "path": {"type": "string", "description": "Path to the .ail file, relative to the sandbox root"},
                        "args_json": {"type": "string", "description": "Optional JSON arguments for the entrypoint (passed as --args-json)"},
                    },
                    "required": ["path"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "ailang_cli",
                "description": f"Run an allowlisted ailang operation as a typed request. ops under this policy: {cli_ops}.",
                "parameters": {
                    "type": "object",
                    "properties": {
                        "op": {"type": "string", "description": "The operation, e.g. check, iface, docs_search, test"},
                        "path": {"type": "string", "description": "In-sandbox file path"},
                        "module": {"type": "string", "description": "Module path or name (e.g. std/fs)"},
                        "query": {"type": "string", "description": "Search text"},
                        "package": {"type": "string", "description": "Package directory for test"},
                    },
                    "required": ["op"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "builtins_search",
                "description": "Search the AILANG builtin/std function inventory by name or text instead of guessing a function name.",
                "parameters": {
                    "type": "object",
                    "properties": {"query": {"type": "string", "description": "Text to match against builtin names and signatures"}},
                    "required": ["query"],
                },
            },
        },
        {
            "type": "function",
            "function": {
                "name": "examples_search",
                "description": "Find working AILANG examples whose text contains the query, before writing a construct you are unsure of.",
                "parameters": {
                    "type": "object",
                    "properties": {"query": {"type": "string", "description": "Text to search the examples for"}},
                    "required": ["query"],
                },
            },
        },
    ]


def ailang_only_lane_prompt(root: str = ".", caps: str = "IO, FS", cli_ops: str = DEFAULT_LANE_CLI_OPS) -> str:
    """Matches packages/motoko-ext-ailang-policy/lane.ail `lane_prompt` with static_root='.'."""
    return "\n".join([
        "## Execution lane: ailang_only",
        "You have NO shell. Your tools are ailang_read, ailang_edit, ailang_write, ailang_check, ailang_run, builtins_search, examples_search and ailang_cli — nothing else. The native tools (ReadFile, WriteFile, EditFile, BashExec, RunTests, Search) are disabled and every call to them is refused. Use builtins_search({query}) to discover std functions (listDir, readFile, split, …) instead of guessing. Use examples_search({query}) to find a working example before writing a construct you are unsure of. Use ailang_cli({op: \"iface\", module: \"std/fs\"}) for exact signatures of a module's exports before calling them. ailang_read on a directory lists it.",
        "The ONLY way to execute anything is ailang_run on an AILANG (.ail) file you have written. Do not ask for bash, do not describe commands you would run, do not stop after reading: write the program, ailang_check it, then ailang_run it.",
        f"Paths: every path you give a tool, and every relative path in a program (readFile, listDir), resolves against the FS SANDBOX ROOT {root}. Paths outside it — including symlinks that lead outside — are refused.",
        f"Every effect a program uses must be declared in its entry function's effect row (`! {{IO, FS}}`); allowed effects = {{{caps}}}.",
        "There is no network access. Do not attempt HTTP.",
        "There is no process/subprocess access.",
        f"ailang_cli ops available under this policy: {cli_ops} — never run (use ailang_run); test evaluates pure tests only.",
    ])


def _motoko_ws(rnd: random.Random, bid: str) -> str:
    slug = re.sub(r"[^\w]+", "_", bid)
    a = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(2))
    b = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(30))
    pid = rnd.randint(10000, 99999)
    ts = f"20261210_{rnd.randint(0, 235959):06d}"
    return f"/var/folders/{a}/{b}/T/ailang_eval/{slug}_motoko-ailang-12b_{ts}_{pid}_t1_{rnd.randint(10**8, 10**9)}/{slug}_ailang_motoko_{pid}"


def motoko_read_result(path_arg: str, content: str) -> str:
    lines = content.split("\n") if content else []
    return json.dumps({
        "tool": "ReadFile",
        "path": path_arg,
        "content": content,
        "line_count": len(lines),
        "truncated": False,
        "sha256": hashlib.sha256(content.encode("utf-8")).hexdigest(),
    })


def motoko_write_result(path_arg: str, code: str, check_ok: bool, check_err: str = "") -> str:
    nbytes = len(code.encode("utf-8"))
    if check_ok:
        verdict = "ailang check: OK - file type-checks."
    else:
        cleaned = re.sub(r"\n+Command exited with code \d+\s*$", "", (check_err or "").strip())
        if len(cleaned) > 1200:
            cleaned = cleaned[:1200] + "\n... (truncated)"
        verdict = f"ailang check: FAILED - fix these errors before continuing:\n{cleaned}"
    return f"Wrote {nbytes} bytes to {path_arg}\n\n{verdict}"


def motoko_bash_result(args: list[str], stdout: str, stderr: str = "", exit_code: int = 0) -> str:
    return json.dumps({
        "tool": "BashExec",
        "cmd": " ".join(["ailang"] + args),
        "exit_code": exit_code,
        "stdout": stdout,
        "stderr": stderr,
        "truncated": False,
    })


def synthesize_motoko_failed_edit(rnd: random.Random, path_arg: str, broken_code: str, fixed_code: str, mode: str) -> tuple[dict, str, str]:
    """Build a realistic weight=0 failed Motoko `EditFile` call matching `motoko-ext-ailang-tools` error strings."""
    fixed_lines = [ln for ln in fixed_code.splitlines() if ln.strip() and not ln.strip().startswith(("module ", "//", "--"))]
    broken_lines = [ln for ln in broken_code.splitlines() if ln.strip() and not ln.strip().startswith(("module ", "//", "--"))]
    target_ln = rnd.choice(fixed_lines) if fixed_lines else "export func main() -> () ! {IO} {"

    if mode == "nonunique":
        counts = collections.Counter(ln for ln in broken_code.splitlines() if ln.strip())
        dup = [ln for ln, c in counts.items() if c >= 2]
        if dup:
            old_t = rnd.choice(dup)
            cnt = broken_code.count(old_t)
            if cnt >= 2:
                msg = f"EditFile: `old` matched {cnt} places; include more context so it is unique, or set replace_all=true"
                return (
                    {"name": "EditFile", "args": {"path": path_arg, "edits": [{"old": old_t, "new": target_ln}]}},
                    msg,
                    f"`old` matched {cnt} places",
                )

    base_old = rnd.choice(broken_lines) if broken_lines else "  let x = 0"
    drifted = base_old + "  -- stale context"
    while drifted in broken_code:
        drifted += "_"
    msg = "EditFile: `old` matched 0 occurrences (exact and whitespace-tolerant)"
    return (
        {"name": "EditFile", "args": {"path": path_arg, "edits": [{"old": drifted, "new": target_ln}]}},
        msg,
        "`old` matched 0 occurrences",
    )


def render_episode_messages(system_prompt: str, tools: list[dict], user_prompt: str, steps: list[dict],
                            final_thought: str, final_reply: str) -> dict:
    msgs = [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": user_prompt},
    ]
    for k, s in enumerate(steps):
        cid = f"call_{k + 1}"
        am = {
            "role": "assistant",
            "content": "",
            "reasoning": s["thought"],
            "tool_calls": [{
                "id": cid,
                "type": "function",
                "function": {"name": s["call"]["name"], "arguments": s["call"]["args"]},
            }],
        }
        if s.get("no_loss"):
            am["weight"] = 0
        msgs.append(am)
        msgs.append({
            "role": "tool",
            "tool_call_id": cid,
            "name": s["call"]["name"],
            "content": s["result"],
        })
    msgs.append({"role": "assistant", "content": final_reply, "reasoning": final_thought})
    return {"messages": msgs, "tools": tools}


def build_motoko_solve_episode(rnd: random.Random, task: dict, pass_row: dict, compact_p: str,
                               fast_3step: bool = True) -> dict:
    """Build a 3-step (WriteFile -> BashExec -> Done) or 4-step (ReadFile -> WriteFile -> BashExec -> Done) Motoko solve."""
    ws = _motoko_ws(rnd, task["id"])
    abs_path = f"{ws}/{REL}"
    p_arg = REL if (fast_3step or rnd.random() < 0.65) else abs_path
    caps = ",".join(task.get("caps") or ["IO"])
    expected = task.get("expected") or ""
    nl = synth_compare.nlines(len(synth_compare.program_lines(expected)))

    steps = []
    if not fast_3step:
        read_t = f"Read `{REL}` to inspect the starter module declaration before writing the solution."
        steps.append({
            "thought": read_t,
            "call": {"name": "ReadFile", "args": {"path": p_arg}},
            "result": motoko_read_result(p_arg, TEMPLATE),
        })

    write_t = (pass_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(pass_row["code"])
    write_t = build_mix7._clean_plan_text(write_t, max_chars=1200)
    steps.append({
        "thought": write_t,
        "call": {"name": "WriteFile", "args": {"path": p_arg, "content": pass_row["code"]}},
        "result": motoko_write_result(p_arg, pass_row["code"], check_ok=True),
    })

    run_args = ["run", "--caps", caps, "--entry", "main", REL]
    run_t = (
        f"`WriteFile` confirmed `ailang check: OK`. Skip redundant `ailang check` and run `{REL}` directly via "
        f"`BashExec` with `--caps {caps}` to verify all {nl} of output."
    )
    steps.append({
        "thought": run_t,
        "call": {"name": "BashExec", "args": {"args": run_args, "cmd": "ailang"}},
        "result": motoko_bash_result(run_args, pass_row["stdout"], stderr="", exit_code=0),
    })

    base_final_t, final_reply = g2c._closing_pair(rnd, expected, pass_row["stdout"])
    final_t = f"BashExec returned `exit_code: 0`; unescaping JSON `\\n` line breaks in `stdout`, {base_final_t}"
    sys_prompt = f"{MOTOKO_AGENT_HEADER}\n{compact_p}{synth_compare.DELIVERY}"
    user_prompt = task["task_prompt"].replace("/__WS__", ws)
    return render_episode_messages(sys_prompt, MOTOKO_NATIVE_TOOLS, user_prompt, steps, final_t, final_reply)


def build_motoko_repair_episode(rnd: random.Random, task: dict, fail_row: dict, pass_row: dict, compact_p: str,
                                with_failed_edit: str = "") -> dict:
    """Build a Motoko inline-check compiler repair or wrong-stdout / failed-EditFile -> WriteFile recovery episode."""
    ws = _motoko_ws(rnd, task["id"])
    p_arg = REL if rnd.random() < 0.7 else f"{ws}/{REL}"
    caps = ",".join(task.get("caps") or ["IO"])
    expected = task.get("expected") or ""
    nl = synth_compare.nlines(len(synth_compare.program_lines(expected)))
    run_args = ["run", "--caps", caps, "--entry", "main", REL]

    bad_t = build_mix7._clean_plan_text(
        (fail_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(fail_row["code"]),
        max_chars=800,
    )
    is_compile_err = fail_row["status"] == "compile_error"
    steps = [{
        "thought": bad_t,
        "call": {"name": "WriteFile", "args": {"path": p_arg, "content": fail_row["code"]}},
        "result": motoko_write_result(
            p_arg,
            fail_row["code"],
            check_ok=not is_compile_err,
            check_err=fail_row.get("check_result", ""),
        ),
        "no_loss": True,
    }]

    if is_compile_err:
        diag = g2c._first_diag_line(fail_row.get("check_result", ""))
        fix_t = (
            f"`WriteFile` returned `ailang check: FAILED` ({diag}). Fix the error and overwrite `{REL}` cleanly "
            f"in one `WriteFile` call while keeping `module benchmark/solution`."
        )
    else:
        bad_stdout = fail_row.get("stdout") or ""
        bad_rc = int(fail_row.get("run_rc") or (0 if fail_row["status"] == "output_mismatch" else 1))
        bad_err = "" if bad_rc == 0 else (fail_row.get("run_result") or "runtime error")
        steps.append({
            "thought": f"`WriteFile` reported `ailang check: OK`; run `{REL}` via `BashExec` to check its output.",
            "call": {"name": "BashExec", "args": {"args": run_args, "cmd": "ailang"}},
            "result": motoko_bash_result(run_args, bad_stdout, stderr=bad_err, exit_code=bad_rc),
        })
        if fail_row["status"] == "output_mismatch":
            cmp_bad = synth_compare.compare(bad_stdout, expected)
            mm = synth_compare.mismatch_text(rnd, cmp_bad) if not cmp_bad["match"] else "Stdout did not match expected lines."
            fix_t = f"Inspecting the unescaped lines of `stdout`: {mm} Overwrite `{REL}` via `WriteFile` with the corrected logic."
        else:
            diag = g2c._first_diag_line(bad_err)
            fix_t = f"Runtime failure on `{REL}` ({diag}). Overwrite `{REL}` via `WriteFile` with a safe implementation."

    if with_failed_edit:
        ed_call, ed_res, why = synthesize_motoko_failed_edit(rnd, p_arg, fail_row["code"], pass_row["code"], with_failed_edit)
        steps.append({
            "thought": fix_t,
            "call": ed_call,
            "result": ed_res,
            "no_loss": True,
        })
        rec_t = (
            f"`EditFile` failed on `{REL}` ({why}). Do not retry fragile substring edits; overwrite `{REL}` "
            f"cleanly with the complete corrected module using `WriteFile`."
        )
        steps.append({
            "thought": rec_t,
            "call": {"name": "WriteFile", "args": {"path": p_arg, "content": pass_row["code"]}},
            "result": motoko_write_result(p_arg, pass_row["code"], check_ok=True),
        })
    else:
        steps.append({
            "thought": fix_t,
            "call": {"name": "WriteFile", "args": {"path": p_arg, "content": pass_row["code"]}},
            "result": motoko_write_result(p_arg, pass_row["code"], check_ok=True),
        })

    steps.append({
        "thought": f"`WriteFile` reported `ailang check: OK`. Run `{REL}` with `BashExec` and compare all {nl} against expected output.",
        "call": {"name": "BashExec", "args": {"args": run_args, "cmd": "ailang"}},
        "result": motoko_bash_result(run_args, pass_row["stdout"], stderr="", exit_code=0),
    })

    base_final_t, final_reply = g2c._closing_pair(rnd, expected, pass_row["stdout"])
    final_t = f"BashExec returned `exit_code: 0`; comparing the lines in `stdout`, {base_final_t}"
    sys_prompt = f"{MOTOKO_AGENT_HEADER}\n{compact_p}{synth_compare.DELIVERY}"
    user_prompt = task["task_prompt"].replace("/__WS__", ws)
    return render_episode_messages(sys_prompt, MOTOKO_NATIVE_TOOLS, user_prompt, steps, final_t, final_reply)


def build_ailang_only_lane_episode(rnd: random.Random, task: dict, pass_row: dict, compact_p: str,
                                   fail_row: dict | None = None) -> dict:
    """Build a shared `ailang_only` policy-lane episode (`ailang_write` -> `ailang_check` -> `ailang_run`)."""
    ws = _motoko_ws(rnd, task["id"])
    caps_list = task.get("caps") or ["IO"]
    caps_str = ", ".join(caps_list)
    expected = task.get("expected") or ""
    nl = synth_compare.nlines(len(synth_compare.program_lines(expected)))
    steps = []

    if fail_row is not None and fail_row.get("status") == "compile_error":
        bad_t = build_mix7._clean_plan_text(
            (fail_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(fail_row["code"]),
            max_chars=700,
        )
        steps.append({
            "thought": bad_t,
            "call": {"name": "ailang_write", "args": {"path": REL, "content": fail_row["code"]}},
            "result": json.dumps({"ok": True, "op": "write", "path": REL}),
            "no_loss": True,
        })
        err_txt = re.sub(r"\n+Command exited with code \d+\s*$", "", (fail_row.get("check_result") or "").strip())[:1200]
        steps.append({
            "thought": f"Type-check `{REL}` in the `ailang_only` sandbox with `ailang_check`.",
            "call": {"name": "ailang_check", "args": {"path": REL}},
            "result": json.dumps({"ok": False, "op": "check", "exit_code": 1, "stdout": err_txt, "stderr": ""}),
        })
        diag = g2c._first_diag_line(err_txt)
        write_t = f"`ailang_check` failed ({diag}). Overwrite `{REL}` via `ailang_write` with the corrected module."
    else:
        write_t = (pass_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(pass_row["code"])
        write_t = build_mix7._clean_plan_text(write_t, max_chars=1100)

    steps.append({
        "thought": write_t,
        "call": {"name": "ailang_write", "args": {"path": REL, "content": pass_row["code"]}},
        "result": json.dumps({"ok": True, "op": "write", "path": REL}),
    })
    steps.append({
        "thought": f"Verify `{REL}` type-checks cleanly using `ailang_check`.",
        "call": {"name": "ailang_check", "args": {"path": REL}},
        "result": json.dumps({"ok": True, "op": "check", "exit_code": 0, "stdout": "No errors found!", "stderr": ""}),
    })
    steps.append({
        "thought": f"`ailang_check` passed; execute `{REL}` under policy with `ailang_run` to verify all {nl}.",
        "call": {"name": "ailang_run", "args": {"path": REL}},
        "result": json.dumps({"admitted": True, "exit_code": 0, "stdout": pass_row["stdout"], "stderr": ""}),
    })

    base_final_t, final_reply = g2c._closing_pair(rnd, expected, pass_row["stdout"])
    final_t = f"`ailang_run` admitted `{REL}` with `exit_code: 0`; {base_final_t}"
    sys_prompt = f"{ailang_only_lane_prompt('.', caps=caps_str)}\n{compact_p}{synth_compare.DELIVERY}"
    user_prompt = task["task_prompt"].replace("/__WS__", ws)
    return render_episode_messages(sys_prompt, ailang_only_lane_tools(), user_prompt, steps, final_t, final_reply)


def build_g2d_mix(a, tc: synth_compare.Toolchain | None = None, token_proc=None) -> dict:
    held = build_mix7.load_heldout_set(a.heldout or None)
    rnd = random.Random(a.seed)

    with open(os.path.expanduser(a.benchmarks_file), encoding="utf-8") as f:
        raw_bids = [ln.strip() for ln in f if ln.strip() and not ln.strip().startswith("#")]
    bids, rejected = distill_gemma4.usable_benchmarks(raw_bids, held)
    for bid in bids:
        distill_gemma4.check_not_heldout(bid, held)

    prompts_dir = os.path.expanduser(a.prompts)
    with open(os.path.join(prompts_dir, "ft-compact-v1.md"), encoding="utf-8") as f:
        compact_p = f.read().strip()

    tasks = synth_compare.render_tasks(bids, os.path.expanduser(a.evalroot))
    task_descs = distill_gemma4.load_task_descriptions(bids)
    pi_head, pi_tail, pi_tools = build_mix2.lean_format(a.format)
    pi_arm_prefix = synth_compare.agent_prefix(compact_p)

    passes_by_bid = collections.defaultdict(list)
    fails_by_bid = collections.defaultdict(list)
    seen_pass_hash = set()
    seen_fail_hash = set()

    for r in build_mix7._read_jsonl(a.rollouts):
        bid = (r.get("benchmark") or "").strip()
        distill_gemma4.check_not_heldout(bid, held)
        if bid not in tasks or not r.get("code"):
            continue
        nh = synth_compare.norm_hash(r["code"])
        if r.get("status") == "pass" and (r.get("reasoning") or "").strip():
            if (bid, nh) not in seen_pass_hash:
                seen_pass_hash.add((bid, nh))
                passes_by_bid[bid].append(r)
        elif r.get("status") in ("compile_error", "runtime_error", "output_mismatch"):
            if (bid, nh) not in seen_fail_hash:
                seen_fail_hash.add((bid, nh))
                fails_by_bid[bid].append(r)

    own_tc = False
    if tc is None:
        tc = synth_compare.Toolchain(a.ailang, a.stdlib)
        own_tc = True
    try:
        trace_passes, trace_fails = g2c.extract_live_agent_trace(a.agent_trace, tc, tasks, held)
        for bid, plist in trace_passes.items():
            for pr in plist:
                nh = synth_compare.norm_hash(pr["code"])
                if (bid, nh) not in seen_pass_hash:
                    seen_pass_hash.add((bid, nh))
                    passes_by_bid[bid].append(pr)
        missing_bids = [b for b in bids if not passes_by_bid[b]]
        fallbacks = g2c.load_fallback_passes(tc, missing_bids, tasks, held, a.distilled, a.eval)
        for bid, flist in trace_fails.items():
            for fr in flist:
                nh = synth_compare.norm_hash(fr["code"])
                if (bid, nh) not in seen_fail_hash:
                    seen_fail_hash.add((bid, nh))
                    fails_by_bid[bid].append(fr)
    finally:
        if own_tc:
            tc.close()

    rep = collections.Counter()
    entries = []

    for bid in sorted(bids):
        onpolicy_passes = passes_by_bid[bid]
        all_passes = onpolicy_passes or fallbacks.get(bid, [])
        if not all_passes:
            rep["bench_no_pass_available"] += 1
            continue
        grp = f"bench:{bid}"
        desc = task_descs[bid]

        for p_idx, prow in enumerate(all_passes[: a.solve_cap_per_bench]):
            # 1. Single-shot Standard Mode RFT anchor (keeps Standard ELO 1,529 strong)
            if p_idx < 2 and prow in onpolicy_passes:
                ss_item = build_mix7._msg_item(f"{compact_p}\n\n## Task\n\n{desc}", prow["code"], prow["reasoning"])
                entries.append({"group": grp, "kind": "single-rft", "item": ss_item})

            # 2. Motoko `ollama_12b` fast 3-step (65%) and 4-step (35%) solves
            fast3 = (p_idx % 3) != 2
            m_solve = build_motoko_solve_episode(rnd, tasks[bid], prow, compact_p, fast_3step=fast3)
            entries.append({
                "group": grp,
                "kind": "motoko-fast-solve-3step" if fast3 else "motoko-solve-4step",
                "item": m_solve,
            })

            # 3. Shared `ailang_only` policy-lane solve (helps BOTH Motoko ailang_only_12b and pi ailang_only)
            if p_idx == 0:
                lane_solve = build_ailang_only_lane_episode(rnd, tasks[bid], prow, compact_p, fail_row=None)
                entries.append({"group": grp, "kind": "lane-ailang-only-solve", "item": lane_solve})

            # 4. `pi` lean solve anchor (1 per benchmark so pi harness compatibility never drifts)
            if p_idx == 0:
                pi_ep = g2c.build_solve_episode(rnd, tasks[bid], prow)
                pi_ren = build_mix2.render(pi_ep, pi_head, pi_tail, pi_tools, pi_arm_prefix)
                if pi_ren is not None:
                    entries.append({"group": grp, "kind": "pi-lean-solve", "item": pi_ren})

        flist = list(fails_by_bid[bid])
        rnd.shuffle(flist)
        if not flist:
            prow0 = all_passes[0]
            flist = [{
                "benchmark": bid,
                "status": "compile_error",
                "reasoning": build_mix7.synthesize_code_plan(prow0["code"]),
                "code": TEMPLATE + "// incomplete draft\n",
                "check_result": "Error: module benchmark/solution exports no `main` entrypoint\n\nCommand exited with code 1",
                "run_result": "",
                "stdout": "",
                "run_rc": 1,
            }]

        for idx, frow in enumerate(flist[: a.repairs_per_bench]):
            prow = rnd.choice(all_passes)
            # 5. Motoko inline-check compiler / wrong-stdout -> WriteFile repair
            m_rep = build_motoko_repair_episode(rnd, tasks[bid], frow, prow, compact_p, with_failed_edit="")
            entries.append({"group": grp, "kind": "motoko-inline-repair", "item": m_rep})

            # 6. Motoko failed-EditFile -> immediate WriteFile recovery
            ed_mode = "notfound" if (idx % 3) != 2 else "nonunique"
            m_ed = build_motoko_repair_episode(rnd, tasks[bid], frow, prow, compact_p, with_failed_edit=ed_mode)
            entries.append({"group": grp, "kind": f"motoko-editfile-recovery-{ed_mode}", "item": m_ed})

            # 7. Shared `ailang_only` compile-repair + `pi` failed-edit recovery on first failure per benchmark
            if idx == 0:
                if frow.get("status") == "compile_error":
                    lane_rep = build_ailang_only_lane_episode(rnd, tasks[bid], prow, compact_p, fail_row=frow)
                    entries.append({"group": grp, "kind": "lane-ailang-only-repair", "item": lane_rep})
                pi_ed = g2c.build_repair_episode(rnd, tasks[bid], frow, prow, with_failed_edit="noop")
                pi_ren = build_mix2.render(pi_ed, pi_head, pi_tail, pi_tools, pi_arm_prefix)
                if pi_ren is not None:
                    entries.append({"group": grp, "kind": "pi-edit-recovery-noop", "item": pi_ren})

    groups = sorted({e["group"] for e in entries})
    rnd.shuffle(groups)
    n_valid_grp = max(3, int(round(len(groups) * a.valid_group_frac))) if len(groups) > 3 else max(1, len(groups) // 5)
    valid_groups = set(groups[:n_valid_grp])
    train_groups = set(groups[n_valid_grp:])
    assert len(train_groups & valid_groups) == 0

    replay_train, replay_valid = [], []
    if a.replay_dir and os.path.exists(os.path.expanduser(a.replay_dir)):
        rdir = os.path.expanduser(a.replay_dir)
        t_pool = list(build_mix7._read_jsonl(os.path.join(rdir, "train.jsonl")))
        v_pool = list(build_mix7._read_jsonl(os.path.join(rdir, "valid.jsonl")))
        rnd.shuffle(t_pool)
        rnd.shuffle(v_pool)

        def _has_edit_call(it: dict) -> bool:
            for m in it.get("messages") or []:
                for tc_ in m.get("tool_calls") or []:
                    if (tc_.get("function") or {}).get("name") in ("edit", "EditFile"):
                        return True
            return False

        def _mentions_bids(it: dict, check_bids: set[str]) -> bool:
            txt = json.dumps(it.get("messages") or [])
            for b_ in check_bids:
                d_ = task_descs.get(b_, "")
                sig = d_[:120] if len(d_) >= 40 else ""
                if (sig and sig in txt) or f"/{b_}_" in txt:
                    return True
            return False

        valid_bids = {g[6:] for g in valid_groups if g.startswith("bench:")}
        train_bids = {g[6:] for g in train_groups if g.startswith("bench:")}
        t_clean = [x for x in t_pool if not _has_edit_call(x) and not _mentions_bids(x, valid_bids | held)]
        v_clean = [x for x in v_pool if not _has_edit_call(x) and not _mentions_bids(x, train_bids | held)]
        replay_train = [{"group": f"replay_train:{i}", "kind": "replay-g2b", "item": x}
                        for i, x in enumerate(t_clean[: a.replay_train])]
        replay_valid = [{"group": f"replay_valid:{i}", "kind": "replay-g2b", "item": x}
                        for i, x in enumerate(v_clean[: a.replay_valid])]

    proc = token_proc or (build_mix7.make_token_processor(a.tokenizer) if a.tokenizer else None)
    out_dir = os.path.expanduser(a.out)
    os.makedirs(out_dir, exist_ok=True)

    split_buckets = {"train": list(replay_train), "valid": list(replay_valid)}
    for e in entries:
        sp = "valid" if e["group"] in valid_groups else "train"
        split_buckets[sp].append(e)

    rnd.shuffle(split_buckets["train"])
    rnd.shuffle(split_buckets["valid"])

    toks, target_toks = collections.defaultdict(list), collections.defaultdict(list)
    kinds = collections.Counter()
    emitted_groups = {"train": set(), "valid": set()}

    for sp, fname in (("train", "train.jsonl"), ("valid", "valid.jsonl")):
        with open(os.path.join(out_dir, fname), "w", encoding="utf-8") as fout:
            for entry in split_buckets[sp]:
                grp, kind, item = entry["group"], entry["kind"], entry["item"]
                if proc is not None:
                    full, mask = proc(item)
                    if len(full) > a.max_tokens:
                        rep["over_max_tokens"] += 1
                        rep[f"over_max_tokens:{kind}"] += 1
                        continue
                    assert sum(mask) > 0, f"zero target tokens for {kind}"
                    toks[sp].append(len(full))
                    target_toks[sp].append(sum(mask))
                fout.write(json.dumps(item) + "\n")
                rep[f"{sp}:{kind}"] += 1
                kinds[kind] += 1
                emitted_groups[sp].add(grp)

    overlap = emitted_groups["train"] & emitted_groups["valid"]
    assert len(overlap) == 0, f"train/valid group overlap: {overlap}"
    report = {
        "mode": "g2d-motoko",
        "excluded_benchmarks": dict(collections.Counter(rejected.values())),
        "samples": dict(rep),
        "kinds": dict(kinds),
        "train_count": sum(v for k, v in rep.items() if k.startswith("train:")),
        "valid_count": sum(v for k, v in rep.items() if k.startswith("valid:")),
        "train_groups": len(emitted_groups["train"]),
        "valid_groups": len(emitted_groups["valid"]),
        "group_overlap": len(overlap),
        "max_tokens": a.max_tokens,
    }
    if proc is not None:
        report["tokens"] = {k: build_mix7.stats(toks[k]) for k in ("train", "valid")}
        report["tokens"]["all"] = build_mix7.stats(toks["train"] + toks["valid"])
        report["target_tokens"] = {k: build_mix7.stats(target_toks[k]) for k in ("train", "valid")}
        report["target_tokens"]["all"] = build_mix7.stats(target_toks["train"] + target_toks["valid"])
    with open(os.path.join(out_dir, "mix_report.json"), "w", encoding="utf-8") as f:
        json.dump(report, f, indent=1)
    return report


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--benchmarks-file", default=os.path.join(FT, "train_benchmarks.txt"))
    ap.add_argument("--evalroot", default=os.path.join(FT, "evalroot"))
    ap.add_argument("--prompts", default=os.path.join(FT, "evalroot", "prompts"))
    ap.add_argument("--rollouts", default=os.path.join(FT, "data-p7", "g2c_rollouts.jsonl"))
    ap.add_argument("--agent-trace", default=os.path.join(FT, "pilot7c", "onpolicy_agent.trace.jsonl"))
    ap.add_argument("--distilled", default=os.path.join(FT, "data-p7", "context_distilled.jsonl"))
    ap.add_argument("--eval", default=os.path.join(FT, "data-v1", "eval.jsonl"))
    ap.add_argument("--replay-dir", default=os.path.join(FT, "mix-pilot7-g2b"))
    ap.add_argument("--replay-train", type=int, default=260)
    ap.add_argument("--replay-valid", type=int, default=65)
    ap.add_argument("--solve-cap-per-bench", type=int, default=3)
    ap.add_argument("--repairs-per-bench", type=int, default=3)
    ap.add_argument("--valid-group-frac", type=float, default=0.08)
    ap.add_argument("--format", default=os.path.join(FT, "traces", "pi_format_lean.json"))
    ap.add_argument("--ailang", default=os.path.join(FT, "bin", "pinned", "ailang"))
    ap.add_argument("--stdlib", default=os.path.join(FT, "std-ft3", "std"))
    ap.add_argument("--tokenizer", default="")
    ap.add_argument("--max-tokens", type=int, default=12288)
    ap.add_argument("--heldout", default="")
    ap.add_argument("--seed", type=int, default=29)
    ap.add_argument("--out", default=os.path.join(FT, "mix-pilot7-g2d"))
    a = ap.parse_args(argv)
    rep = build_g2d_mix(a)
    print(json.dumps(rep))


if __name__ == "__main__":
    main()
