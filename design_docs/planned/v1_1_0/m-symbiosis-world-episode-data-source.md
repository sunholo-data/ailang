# M-SYMBIOSIS-WORLD-EPISODE-DATA-SOURCE: World Episodes as a Governed Labelled Data Source (Clauses 2 & 3)

**Status**: Design ratified by Queue Item 7 & Clause 3 ACP parser + D-6 AILANG row-eligibility rules implemented (2026-12-23); host ACP corpus run is `[ATTENDED-RUN]` until `mission-world` adds preset-scoped `Workspace.Read` over non-interactive episode transcripts
**Target**: v1.1.0 / v1.5.x
**Mission**: [Symbiosis Mission](../../symbiosis-mission.md) — Clauses 2 & 3, Queue Item 7
**Traces to**: [m-symbiosis-error-recovery-rate.md](m-symbiosis-error-recovery-rate.md), [m-eval-long-horizon-ple.md](m-eval-long-horizon-ple.md), [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md)

## Goal

Specify how one AILANG World (`ailang-worldd`) episode record maps deterministically to:

1. **Clause 3 per-error-code recovery rows** (`world/symbiosis-recovery-row/v1`), across any ACP-driven harness (`agy`, `claude`, `opencode acp` serving `ollama/marked/ailang-gemma-4-12b:v1.1.0`) through one uniform transcript parser; and
2. **Clause 2 compiler-graded self-training rows** (`world/symbiosis-training-row/v1`), filtered strictly by World's pinned compiler, Z3 contract verifier, and inline-test receipts (`Generator != judge`) while enforcing the sealed Held-Out set (`tools/finetune/heldout.json`) and private-work quarantine (`D-5`).

## Reality Check in Live World Episode (2026-12-23)

Verified directly inside confined World episode `sched-20261223t132318z-ae284306` (`base 7e86a51`, `Release v1.5.0`):

1. **Two earlier World blockers in the charter (2026-12-16/18) are now resolved on the running daemon**:
   - **PR #1024 tools are live**: `episode-summary`, `workspace-checkpoint`, `workspace-checkpoint-diff`, and `workspace-restore` are active in `ailang-world_world`.
   - **Pinned interpreter upgraded to `v1.5.0`**: `ailang-cli {op: "version"}` inside `ailang-symbiosis` now reports `AILANG v1.5.0 (Commit: 7e86a51, Built: 2026-12-23T09:18:09Z)`, resolving Iteration 4's `v1.0.0` vs `_str_fromCharCode` mismatch. `ailang-check`, `ailang-verify` (Z3), and `ailang-cli {op: "test"}` all execute natively inside World in `< 60 ms`.
2. **Critical broker-vs-compiler verdict split discovered via live MCP calls**:
   - Calling `ailang-check` on `tests/errors/lnk_unresolved_symbol.ail` and `tests/errors/export_private.ail` returns:
     ```json
     {
       "error_count": 1,
       "errors": [
         {
           "code": "IMP010",
           "file": "",
           "message": "symbol 'notThere' not exported by 'examples/snippets/v3_3/math/gcd'"
         }
       ],
       "ok": true,
       "passed": false,
       "world": {
         "effects": [{"id": "e1", "record": "sha256:65e71e2f...", "status": "ok"}],
         "plan": "sha256:f642d2fd..."
       }
     }
     ```
   - In World MCP responses, **`"ok": true` means the World broker authorized and executed the effect**, whereas **`"passed": false` + `"errors": [{code, file, message}]` is the AILANG compiler verdict** (and for `IMP010`, `"message"` does not repeat `"IMP010"` inline — `"code"` lives only in `errors[i].code`). Broker/policy denials return `{"ok": false, "refused": "..."}`.
   - Prior to Iteration 6, `_unpack_structured_check_output` in `tools/finetune/error_recovery_rate.py` keyed on `"ok"` and `"diagnostics"` (Motoko's schema), which caused failing World `ailang-check` envelopes to evaluate `ok_flag == True` and misclassify as `passed = True` (`0` exposures).
   - Calling `ailang-verify` returns `{"ok": true, "exit_code": 0, "path": "...", "stdout": "<ailang.verification-evidence/v1 JSON>", "stderr": "...", "world": ...}`. Note that in `internal/errors/codes.go`, `CTR004` is specifically `--verify-contracts is not enforced on the bytecode VM` — Z3 contract refutations (`outcome == "counterexample"` / `counterexample > 0`) have no `CTR###` code and must map to `UNCODED` (`Error: contract counterexample in <fn>`), never fabricating `CTR004`.
3. **Tree path drift fixed**: `internal/executor/motoko/testdata/session_motoko_main_success.jsonl` moved to `internal/ops/executor/motoko/testdata/session_motoko_main_success.jsonl` between `v1.0.0` and `v1.5.0`; updated in `tools/finetune/test_error_recovery_rate.py`.

---

## Anatomy of One World Episode Record

One World episode (`<episode_id>`, e.g. `pkgpar-w1-s1` or `sched-20261223t132318z-ae284306`) produces six structured surfaces across `world.db` and `<sessions>/`:

| Surface | Producer | Key fields | Role in Clauses 2 & 3 |
|---|---|---|---|
| **1. Proposal** | `ailang-write` / `ailang-edit` (`Workspace.Write@worktree`) + optional `workspace-checkpoint` / `workspace-checkpoint-diff` | `path` (`*.ail`), `content` or `(old_text, new_text)` (or ACP `diff` `{path, oldText, newText}`), `ok: bool`, `refused?: string` | Candidate `.ail` code state (Clause 2 SFT target or repair delta) and applied-edit marker between error exposure and re-verification (Clause 3). Proposals with `ok: false` / `refused` did not touch disk and are excluded. |
| **2. Checker / Z3 / Test Verdict & Error Code** | `ailang-check`, `ailang-verify`, `ailang-cli {op: "test"}`, `ailang-run`, profiled `workspace-exec` | `ailang-check`: `{passed: bool, error_count: int, errors: [{code, file, message}]}`; `ailang-verify`: `ailang.verification-evidence/v1` (`outcome`, `verified`, `counterexample`, `inconclusive`, `skipped`, `errors`, `results[]`); `ailang-cli`/`ailang-run`: `{argv, stdout, stderr, exit_code}` | Compiler/Z3/test referee verdict (`Generator != judge`). Supplies the 14-prefix error codes (`internal/errors/codes.go`) + `UNCODED` sub-groups for Clause 3 and the strict pass filter for Clause 2. |
| **3. Broker Receipts & Version Pins** | `ailang-worldd` transition log (`episode report <ep> --json`, `provenance --episode <ep>`, MCP `world` block) | `entry` (monotonic `world.db` index), `tool` (`sha256:...`), `policy_digest`, `package_cache` (`sha256:...`), `interpreter_version` (pinned per entry), `world.plan` (`sha256:...`), `world.effects[]` (`{id, record: "sha256:...", status}`) | Cryptographic proof that the compiler/Z3/test verdict came from a real, replayable effect under a known AILANG version — joining Clause 1's `language_version` pin directly onto every training and recovery row. |
| **4. PR #1024 `episode-summary`** | `episode-summary` MCP tool (live in `ailang-world_world`) | `{ok, episode, budgets_remaining: {"<Effect>@<scope>": int}, checkpoints: [...], modified_files: [...], total_modified: int, recent_failures: [{entry, tool, status, reason}]}` | Fast episode-level triage manifest: detects whether any `.ail` file was modified, whether budgets were exhausted, and which broker calls were `refused`. **Not** a standalone row source: `recent_failures.reason` is truncated (~160 chars) and omits passing turns and intermediate compiler diagnostics. |
| **5. Uniform ACP Transcript** | `<sessions>/<episode>.transcript.jsonl` streamed via ACP v1 (`@agentclientprotocol/sdk`) | JSON-RPC 2.0 `session/prompt` + `session/update` (`agent_message_chunk`, `agent_thought_chunk`, `plan`, `tool_call`, `tool_call_update`) + `stopReason` (`end_turn`, `max_tokens`, `max_turn_requests`, `refusal`, `cancelled`) | Uniform turn-by-turn conversation + tool input/output stream across `agy`, `claude`, and `opencode acp` (serving `AILANG 12B` via Ollama), replacing per-harness JSONL parsers. |
| **6. Host Task Outcome** *(optional, eval/swarm runs)* | `ailang-worldd outcome record` (`world/task-outcome/v1`, `tools/pkgpar_swarm/world_pilot.py:254-273`) | `{agent, arm: "world", episodeId, task, entries: {from, to}, outcome: {class: "PASS"|"FAIL", compileOk, runtimeOk, stdoutOk, solutionSha256}, grading: {graderVersion, toolSha256}, cost}` | External hidden-oracle pass/fail gate (hidden tests never enter the worktree). Required when banking whole-task Clause 2 trajectories from benchmark/package pilots (`pkgpar-*`, `ple-*`). |

---

## Uniform ACP Transcript Format (`<sessions>/<episode>.transcript.jsonl`)

ACP v1 (`design_docs/rejected/m-acp-evaluation.md:295-302`) streams `session/prompt` requests and `session/update` notifications as JSON-RPC 2.0 frames (either raw or wrapped by World with `{ts, episode, agent, model, preset, msg}`):

1. **Episode metadata / session header** *(optional first line)*:
   ```json
   {"type":"episode_start","episode":"pkgpar-w2-s1","agent":"opencode","model":"ollama/marked/ailang-gemma-4-12b:v1.1.0","preset":"pkgpar-chess-12b","interpreter_version":"v1.5.0","prompt_version":"ft-compact-v1"}
   ```
2. **User task prompt** (`session/prompt` or `sessionUpdate == "user_message_chunk"`):
   ```json
   {"jsonrpc":"2.0","id":1,"method":"session/prompt","params":{"sessionId":"ses_01","prompt":[{"type":"text","text":"Implement parseSan in san/san.ail and verify with ailang-check."}]}}
   ```
3. **Tool invocation & streaming updates** (`sessionUpdate: "tool_call"` -> `"tool_call_update"`):
   - `tool_call` introduces `toolCallId`, `title` / `name` / `_meta.toolName`, `kind` (`"read" | "edit" | "delete" | "execute" | "search" | "think" | "fetch" | "other"`), `status` (`"pending" | "in_progress" | "completed" | "failed"`), `rawInput`, and optional `locations: [{"path": "san/san.ail"}]`.
   - Zero or more `tool_call_update` notifications share the same `toolCallId`, streaming `rawInput` (when omitted on `"pending"`), `content` (`ToolCallContent[]`, including `{"type": "content", "content": {"type": "text", "text": "..."}}` and `{"type": "diff", "path": "...", "oldText": "...", "newText": "..."}`), and/or `rawOutput` (structured World MCP JSON), terminating with `status: "completed"` or `"failed"`.
   - **Coalescing invariant**: all `tool_call` and `tool_call_update` frames sharing a `toolCallId` MUST be merged in arrival order and emitted **at most once** when finalized (or at prompt/EOF boundary). Counting intermediate `"in_progress"` updates separately would fabricate duplicate edit and verification denominators.

---

## Derived Row Schemas

### 1. Clause 3 Recovery Row (`world/symbiosis-recovery-row/v1`)

Extracted from **all** non-quarantined episodes (passing, failing, `max_tokens`, `max_turn_requests`, `cancelled` — zero survivorship bias):

```json
{
  "schema": "world/symbiosis-recovery-row/v1",
  "episode_id": "pkgpar-w2-s1",
  "stratum": "ailang-12b-v1.1.0",
  "versions": {
    "language_version": "v1.5.0",
    "prompt_version": "ft-compact-v1",
    "harness_profile": "world-acp:opencode"
  },
  "exposure": {
    "verify_tool": "ailang-check",
    "tool_call_id": "call_02",
    "world_entry": 115902,
    "world_plan": "sha256:f642d2fd...",
    "code": "IMP010",
    "phase": "import",
    "raw_occurrences": 1,
    "uncoded_sig": null,
    "error_excerpt": "IMP010: symbol 'notThere' not exported by 'chess/fen/fen'"
  },
  "resolution": {
    "next_edit": "edit san/san.ail: `import chess/fen/fen (notThere)` -> `import chess/fen/fen (parseFen)`",
    "next_verify_tool_call_id": "call_04",
    "next_verify_world_entry": 115904,
    "recovered_next": 1,
    "passed_next": 1,
    "recovered_episode": 1,
    "abandoned": false
  }
}
```

**Exclusions**:
- World broker refusals (`{"ok": false, "refused": "..."}`) and unapplied edit failures (`old_text` not found / `max_chars` / write fence) are **neither** `.ail` edits **nor** compiler verification events.

### 2. Clause 2 Self-Training Row (`world/symbiosis-training-row/v1`)

Two extraction modes from receipted World episodes:

- **Mode A (`verified_synthesis`)**: task prompt -> clean tool trajectory culminating in the final verified `.ail` file(s).
- **Mode B (`compiler_guided_repair`)**: `(pre-repair .ail snapshot + World ailang-check/ailang-verify failure receipt [CODE])` -> `(applied ailang-edit + subsequent passing World receipt)`. Mode B turns Clause 3 recoveries directly into Clause 2 repair SFT pairs.

```json
{
  "schema": "world/symbiosis-training-row/v1",
  "mode": "compiler_guided_repair",
  "episode_id": "pkgpar-w2-s1",
  "task_id": "pkgpar-chess-r1",
  "versions": {
    "language_version": "v1.5.0",
    "prompt_version": "ft-compact-v1",
    "harness_profile": "world-acp:opencode",
    "generator_model": "ollama/marked/ailang-gemma-4-12b:v1.1.0"
  },
  "proposal": {
    "tool": "ailang-edit",
    "path": "san/san.ail",
    "old_text": "import chess/fen/fen (notThere)",
    "new_text": "import chess/fen/fen (parseFen)",
    "effect_record": "sha256:934ca932..."
  },
  "referee_receipts": {
    "ailang_check": {"passed": true, "error_count": 0, "plan": "sha256:021bc2d6..."},
    "ailang_verify": {"outcome": "verified", "verified": 2, "counterexample": 0, "errors": 0, "plan": "sha256:23cd6cde..."},
    "ailang_test": {"passed": true, "exit_code": 0, "plan": "sha256:b197f180..."},
    "task_outcome_class": "PASS"
  },
  "guards": {
    "heldout_checked": true,
    "heldout_collision": false,
    "neardup_max_jaccard": 0.14,
    "privacy_class": "governed_eval"
  }
}
```

**Mandatory Clause 2 admissibility invariants** (encoded and Z3-verified in `tools/symbiosis_world_data/rules.ail` under `D-6`):
1. `hasAilProposal && checkPassed && z3Counterexamples == 0 && z3Errors == 0 && testsPassed && !brokerRefused` (`Generator != judge`).
2. `task_id` is **not** in `tools/finetune/heldout.json` (`12` `core` + `12` `stretch` + `1` `retired_excluded`: `run_length_encode`), and `tools/finetune/neardup.py` reports no near-duplicate collision against `benchmarks/` held-out solutions.
3. `privacy_class == "governed_eval"` (or explicitly reviewed and cleared by Mark).

---

## World Grants & Privacy / Governance Boundary (`D-5`)

### Grants available today in `ailang-worldd` (verified in `sched-20261223t132318z-ae284306`)

| Scope / Tool | Grant required | What it exposes | Sufficient for cross-episode Clause 2/3 mining? |
|---|---|---|---|
| `episode-summary` (PR #1024) | Active in `ailang-symbiosis-agy` | Current episode's `budgets_remaining`, `checkpoints`, `modified_files`, `recent_failures` | **No** — self-episode only, truncated failure strings, no full checker outputs. |
| `Workspace.Read` @ `worktree` | `5000` in `ailang-symbiosis-agy` | Git worktree files only (`read_fence: true`) | **No** — `<sessions>/*.transcript.jsonl` and `world.db` live under `~/.ailang/world/`, outside the worktree. |
| `Workspace.Read` @ `episode` | Optional World grant | `episode-status`, `workspace-diff`, `world-status` for the active episode | **No** — current episode metadata only. |
| `Workspace.Read` @ `history` | Optional World grant | `world-history` (merged episode history) | **Partial** — commit/merge lineage only, not per-turn ACP `session/update` tool payloads. |

### Narrow World grant to request from `mission-world` (respecting Boundaries)

Why World episodes solve `D-5` cleanly where `~/.claude/projects` could not: `~/.claude/projects` mixes all private host sessions in one untagged folder, whereas every World episode in `world.db` is tagged at mint time with `preset`, `schedule_id`, `allowance`, and `repo`. However, `<sessions>/` **also** holds Mark's attended `ailang-worldd launch` episodes (`launch-*`), so a blanket read over `<sessions>/` would re-introduce `D-5`'s privacy hazard.

Per the charter's Boundaries table (*"It never edits World: World needs go to the `mission-world` inbox"*), the exact World capability needed for unattended in-loop harvesting is:

- **Grant**: `{ "effect": "Workspace.Read", "scope": "episodes:preset=pkgpar-*,ple-*,ailang-eval-*,symbiosis-*" }`
- **MCP surface**: a read-only World tool `episode-transcript` / `episode-export` that refuses any episode whose recorded `preset` does not match the caller's `episodes:preset=<allowlist>` scope (always excluding attended/interactive `launch-*` sessions), returning `{episode, preset, agent, model, interpreter_version, outcome, transcript_jsonl}` with session tokens stripped.

### Privacy & Redaction Rule (effective immediately, same rule as Queue Item 1)

1. **Default attended-episode quarantine**: `tools/finetune/error_recovery_rate.py --acp-glob` skips attended/interactive World episodes (`launch-*` episode IDs or `"attended": true` / `"preset": "interactive"` metadata) by default unless `--include-attended-episodes` is explicitly passed during an attended review, recording the count in `report["skipped_attended_episodes"]`.
2. **`$HOME` scrubbing**: all excerpts pass through `scrub_home()`.
3. **Off-git rule**: whenever `--claude-glob` or `--include-attended-episodes` is used (or before an episode batch's excerpts have been reviewed), keep `--out-md` and `--out-json` in `.ailang/state/symbiosis/` (off git) until Mark reviews any excerpts prior to routing error-code triage docs.

---

## Exact Host Command (`[ATTENDED-RUN]`, no GPU)

Until `mission-world` mints `Workspace.Read` in scope `episodes:preset=...`, run the extended Clause 3 analyzer on the host across World ACP transcripts alongside existing Motoko, `pi`, Claude, and `pilot7d` directories:

```bash
python3 -m unittest -v tools/finetune/test_error_recovery_rate.py

python3 tools/finetune/error_recovery_rate.py \
  --eval-dir eval_results/finetune-pilot5 \
  --eval-dir "$HOME/models/finetune/pilot7d" \
  --motoko-glob "$HOME/dev/mk-*/.motoko/logfile/*.jsonl" \
  --pi-glob "$HOME/.pi/agent/sessions/*/*.jsonl" \
  --claude-glob "$HOME/.claude/projects/*/*.jsonl" \
  --acp-glob "$HOME/.ailang/world/sessions/*.transcript.jsonl" \
  --min-exposures 5 \
  --out-md design_docs/planned/v1_1_0/m-symbiosis-error-recovery-baseline-2026-12.md \
  --out-json .ailang/state/symbiosis/error_recovery_baseline.json
```

*(Note: verify the daemon's active `--sessions-dir` if moved from `$HOME/.ailang/world/sessions/`; attended `launch-*` episodes in `--acp-glob` are skipped automatically unless `--include-attended-episodes` is added. Keep both output files off git until private Claude Code excerpts are reviewed.)*
