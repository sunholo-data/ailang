# Scaffold inventory: what we add around a model, and what can be switched off

**Status**: Audit, 2026-12-28. Read from code and settings on the laptop; nothing was run for it. Companion to
[M-SCAFFOLD-BY-STRENGTH](m-scaffold-by-strength.md), which decides what to do with it.
**Not covered**: anything only the rig can show (it was down). That includes Motoko's extension list per profile . Also not covered: Codex and Gemini settings, and the mission loop's own skill text.

Classes: **Gate** = same for every model. **Fact** = same, kept short. **Guidance** = must earn its place.
**Plumbing** = telemetry and housekeeping, not aimed at the model.

## 1. Agent evals

| Scaffold | Size | Switch | Per model? | Evidence in agent mode |
|---|---|---|---|---|
| Teaching prompt | 124.6 KB, resent as the prefix of every step | `--prompt-version` | `default_prompt_version` (3 rows) | not measured by size in agent mode |
| Agent prompt instead of the full one | 13.3 KB | condition `agent_prompt` (missing from `--help`) | no | none found |
| Full prompt re-sent through the persistent channel | same | `AILANG_EVAL_PERSIST_PROMPT` (off) | no | **hurt**: 1/6 against 3/6, local Qwen |
| Dialect traps card | 2.4 KB | `AILANG_EVAL_TRAPS_CARD` (**on**) | off with `minimal_harness_context` | helped: 1/2 to 2/2, 880k to 246k tokens, one task |
| "Write the file, don't paste it" | 0.8 KB | `AILANG_AGENT_OUTPUT_DELIVERY` (**on**) | no | 44% to 55%, Motoko, 6 tasks x 3 |
| Steps: run, compare, fix, repeat | about 0.5 KB | **none** | no | never tested without |
| Contract and Z3 guidance | about 2 KB | conditions `contract`, `z3_guided`, `tool_aware`, `full` | no | see the advantage program |
| Dev tools prompt | 10 to 39 KB | `--devtools-prompt` | no | none found |
| Example lookup (microrag) | varies | `--microrag` | `default_microrag` (2 rows) | none: 285 against 281 of 410 |
| Format-on-save hook | n/a | `--fmt-hook` (off) | no | none: 30/30 against 29/30, Haiku 4.5 |
| Tool set (all, or AILANG tools only) | n/a | `--tool-policy` | no | not compared here |
| Reasoning effort | n/a | registry only | `reasoning_effort` (5 rows) | not compared here |
| Lean system prompt (pi only) | n/a | registry only | `minimal_harness_context` (2 rows) | not compared here |
| Motoko extension set | n/a | registry only | `motoko_profile` (35 rows) | not compared here |

**Isolation is not yet confirmed: see §4.** `pkg/executor/claude/claude.go` deliberately passes no settings flag and sets no
separate config directory, so by reading, whatever is in the machine's own `~/.claude` loads into a Claude agent eval.

## 2. Claude Code sessions in this repo

| Scaffold | Class | Switch |
|---|---|---|
| `CLAUDE.md` and two always-on rule files (16 KB) | Fact and Guidance mixed | none |
| 11 rule files loaded by path (40 KB in all) | Fact | none |
| About 40 skills | Guidance, loaded on use | none |
| Inbox and approvals at session start | Fact | partly |
| Brain notes on each prompt and at session start | Guidance | `AILANG_BRAIN_HOOKS`, `AILANG_BRAIN_ON_PROMPT` |
| Microrag on prompts, reads and edits | Guidance | `AILANG_MICRORAG_ENABLED` |
| Go and AILANG format hooks | Gate-like, automatic | none |
| Auto-push, git health | Plumbing | `AILANG_AUTOPUSH`, `AILANG_AUTOREBASE`, `AILANG_WORKTREE_SWEEP` |
| Coordinator event hook (9 events) | Plumbing | none |
| Pre-push checks, CI | **Gate** | must stay on |

None of these looks at which model is running.

## 3. The design and sprint process

| Stage | Instructions | Switch |
|---|---|---|
| Design doc | 27 KB | none: separate agents chained by `trigger_on_complete` in the coordinator config |
| Sprint plan | 23 KB | none |
| Sprint execution | 37 KB | none; parallel mode is the agent's choice |
| Sprint evaluation | 17 KB | none |

105 KB of instructions, about 26K tokens, plus a new session per stage. A task sent to the design inbox goes through the chain
whatever the model or the size of the task. The only way to skip it is to send the task to the general `coordinator` agent. **No measurement of this process
against a plain brief was found**, and the eval suite cannot make one today: its agent tasks are mostly one small program,
where planning has nothing to do.

## 4. Isolation check on the rig

Evals normally run on the rig, so that is where isolation matters. On the laptop, `~/.claude` holds AILANG syntax tips and
hooks that inject past notes; that says nothing about the rig. One known lead: on the rig, `~/.claude/skills` links to
`mission-control`, `sprint-*` and `design-doc-creator` ([harness mission loop](m-harness-mission-loop.md), V12).
The rig was down on 2026-12-28. When it is back:

1. **Look, no model calls.** For each harness that runs evals, list its user-level instructions, hooks, skills, plugins and MCP
   servers: Claude (`~/.claude`, `~/.ailang/hooks`), Codex, opencode, pi, agy and Motoko's active profile.
2. **Read what loaded.** Do one Claude agent eval through `eval-suite` and read the stream's opening event for skills, plugins and
   MCP servers, plus any hook output.
3. **Prove the check can see a leak.** Put a nonsense codeword in the `CLAUDE.md` of a throwaway config directory and ask for it.
   It must be found with that directory in use, and not found with the isolated launch.
4. **If it leaks, fix the launcher and mark affected rows.** Reuse World's flags (§5). Do not delete past results: record which
   Claude agent rows ran without isolation, since comparisons between Claude and other models may be affected.

**Acceptance:** each agent eval row records what was loaded (instructions, hooks, skills, plugins, MCP servers), and a run with
anything undeclared is refused.

## 5. AILANG World

World is a separate environment, not just another flag: it replaces the agent's tools and puts a verifier between the agent
and the repo. Read from `ailang-world` at `df5dbbfd`; not run.

| Part | What World does |
|---|---|
| Personal settings, headless Claude | Off: `--setting-sources ""`, `--strict-mcp-config`, slash commands off, auto-memory off, three built-in plugins off |
| Personal settings, headless Codex | Off: `--ignore-user-config`, `--ephemeral`, shell, plugins and web search disabled |
| Personal settings, agy | World passes its own settings and permissions. Whether user settings still load is **not checked** |
| **Interactive launch lines** | The Claude lines World prints for a person (`episode.go`, `hosts.go`) **lack `--setting-sources ""`**, so user settings may load |
| Environment | Only an allowed list of variables is passed on. It keeps `HOME` and `CLAUDE_CONFIG_DIR`, so the flags above do the work |
| Tools | Claude's own tools are removed; ten World tools replace them, confined to the episode's worktree |
| Writes | `.git`, `.claude`, `.github`, `.pi` and `.ailang` are read-only to the agent |
| Guidance added | A context header, plus optional operator skills (`--skills-dir`) |
| Gates | Type and contract checks, grants with budgets, human approval. These stay on for every model |

For the experiments:

- **World's headless launcher is the model for the eval launcher**, and gets the same codeword test (§4, step 3).
- **Measure World as its own environment.** Compare scaffolds inside it, and compare World against a plain agent on the same
  tasks, but never pool the two: tools, confinement and verifier all differ at once.
- **World guidance can vary by model** (header, skills). Its gates cannot.
- A profile in the model registry therefore names its environment: eval harness, Claude Code or World.

## 6. What this means

1. **Prompt size is the largest effect measured, but nearly the only one measured.** How it is delivered matters too:
   re-sending it made results worse.
2. **The process is the largest untested scaffold**, and the likeliest to be wasted on strong models.
3. **There is no single switchboard.** Settings live in eval flags, environment variables, registry fields, the coordinator
   config and files with no switch.

**Order of work:** (a) run the isolation check on the rig and in World, and fix what leaks; (b) give every row above a named switch, recorded on each run; (c) factorial
agent runs on existing tasks for prompt, traps card, steps and tools; (d) long, multi-step tasks for the process, reusing the
staged runner behind `--maintenance-manifest` and the [task pack](m-maintenance-eval-taskpack.md) rather than building another.
