# motoko_agent on this machine — the map

**Rig answer (since 2026-12-28):** evals run `/Users/voightkampff/dev/mk-20261228`, branch
`sunholo/main-dst-20261228` @ `7004de52` (§23–§25) = Arni's `main` `dd3cf752` + our eval profiles + a v1.7.0 lock
+ the `compaction_ai` crash fix (upstream PR #372). The local model is Qwen4 35B-A3B since 2026-12-29 (§25).
Before that (2026-12-17..12-28) they ran `/Users/voightkampff/dev/mk-20261217`, branch
`sunholo/main-dst-20261217` @ `d9ca0448` (§21, rebased onto upstream `main` `16b06dc7` + PR #362 `ollama_12b` + carried eval profiles/lane + PR #287 cost-cap). From 2026-12-10..12-17 it ran `mk-20261027` @ `abe9c116` / `5bade94d` (§20, now the 1-line rollback). From 2026-11-10..12-10 it ran `597a6fbf` (§17). 2026-11-04..11-10 it ran `083ef437` (§16). Before 11-04 the rig ran
`835c738b` (§13), which the v0.57.0 compiler rejects. 2026-10-19..10-27: `mk-20261019` / `sunholo/main-dst-20261019` @ `907dd78e` (§12), now
the rollback. 2026-10-15..10-19: `mk-20261015` / `sunholo/main-dst-20261015` @
`965f2ec5` (§11). 2026-10-08..10-15: `mk-20261002` (§10). Before that (2026-09-28..10-07):
`/Users/voightkampff/dev/mk-main`, branch `sunholo/main-dst` = Arni's `main` (DST core, extension ABI 8.0) plus our local commits
(`cloud` and `ollama_microrag` profiles, `motoko_ext_ailang_tools`, rig-lease forwarding).
Its extensions are the in-repo `packages/` copies. The ABI 2.2 fork (`sunholo/eval-canonical`)
and its worktrees were removed on 2026-09-28; the branch survives on our fork. See §9.

This file exists because "which motoko are we actually running?" cost a full
audit once. Read it before touching any `~/dev/mk-*` directory.

---

## 1. There is only ONE clone

```
/Users/voightkampff/dev/arniwesth/motoko_agent     <- the clone
  remotes:  origin = arniwesth/motoko_agent            (upstream, Arni's)
            fork   = sunholo-voight-kampff/motoko_agent (ours)
```

Every `~/dev/mk-*` directory is a **git worktree** of that one clone — not a
separate checkout, not a separate fork. `git worktree list` is the truth.

| Path | Branch | What it is |
|---|---|---|
| `dev/arniwesth/motoko_agent` | `feat/local-eval-profiles` | the clone; stale branch, do not eval from it |
| **`dev/mk-main`** | **`sunholo/main-dst`** | **CANONICAL — what `motoko` on PATH runs** (Arni's `main`, ABI 8.0; see §9) |

Branches `integration/sync-clean-20260624` (was mk-sync) and
`integration/editdecl-timeout` (was mk-integration) still exist but their
worktrees were removed on 2026-07-28: both are fully superseded by mk-ast.

"Fully superseded" was verified by commit-subject comparison, and for the one
commit whose subject was absent (`register ollama/qwen3 context limit =
262144`) by confirming the same content is present in mk-ast under a different
lineage. Removing those worktrees deletes no unique work; the branches survive
regardless.

`dev/sunholo-data/motoko_explore` is an unrelated repo. Ignore it.

## 2. How the eval harness finds motoko

`~/go/bin/motoko` is a shim, not a binary:

```bash
exec /Users/voightkampff/dev/mk-main/scripts/run-agent.sh "$@"
```

`run-agent.sh` prefers a repo-local `ailang/bin/ailang` if one exists — it
currently does **not**, so motoko uses the `ailang` on PATH. If motoko ever
behaves like an old compiler, check for that file first.

## 3. Extensions: the in-repo `packages/` are the source of truth

Upstream `main` resolves every extension by path (`mk-main/ailang.toml`:
`{ path = "packages/motoko-ext-*" }`). The ABI 2.2 registry packages
(`sunholo/motoko_ext_*`) were unpublished on 2026-09-28 — see
`ailang-packages/packages/MOTOKO_EXTENSIONS_RETIRED.md`. Edit an extension in
`mk-main/packages/`, then `make check_core && make verify_extensions`. Ours
(`motoko-ext-ailang-tools`) goes upstream as a PR (arniwesth/motoko_agent#200).

## 4. Profiles decide which extensions actually load

Compiled-in ≠ enabled. A profile's `extensions.order` is what loads at runtime.

| Profile | Extensions | Verify gate | Used by |
|---|---|---|---|
| `cloud` | empty_stop_guard, compaction_ai, context_mode, ailang_docs, ailang_tools, microrag | `ailang check benchmark/solution.ail` | all cloud `motoko-*` models |
| `ollama_microrag` | the `cloud` set, compaction on the local model | — | `motoko-local-qwen4-35b-a3b-microrag` (full local stack) |
| `ollama` | compaction_ai, context_mode (upstream's, 50 steps) | — | `motoko-local-*` lean arms |
| `dogfood` | compaction_ai, context_mode, exa_search | `make check_core` | motoko's own self-hosting work |

`dogfood` is motoko's **development** profile — its `make check_core` gate only
makes sense inside the motoko repo. It is not for benchmarks. Cloud eval models
previously fell through to it by default, which is why their runs had neither
the AILANG-knowledge extensions nor a meaningful verify gate.

Profile selection lives in `internal/eval_harness/models.yml` as
`motoko_profile:`. **Every** motoko model now sets it explicitly — no implicit
defaulting.

## 5. Known deferral: motoko_ext_a2a is not compiled in

`a2a`'s delegate path calls `uuid4()` (Rand), but `motoko_ext_abi` 2.2.0
declares **closed** effect rows on `ExtensionHooks` that exclude Rand, so it
cannot type-check under the post-`1282767ca` effect checker. Re-enabling it
needs an ABI bump (add Rand to the hook rows), which forces a re-annotation
through every extension. No profile references a2a, so nothing is lost today.

## 6. When motoko "won't start"

Startup crashes are silent in the eval output — check the stderr log first:

```bash
ls -t $TMPDIR/motoko-stderr-*.log | head -1 | xargs tail -20
```

Historic causes, in order of likelihood:

1. **Effect-checking failure after an AILANG upgrade.** AILANG's checker gets
   stricter over time; motoko's declared rows must widen to match. This killed
   motoko for six days in July 2026 (`1282767ca`) and 72 runs were banked as
   failures before anyone noticed.
2. **stdlib drift** — the stderr log reads "stdlib version mismatch". The executor
   now exports `AILANG_STDLIB_PATH` only for a std/ identical to the binary's own.
3. **423 from the rig gateway** — a local model called without the rig lease
   (`/Users/Shared/ailang/rig-gate.jsonl`, decision `refused-none`).

Port 8080 is no longer a cause: the executor gives every run its own `ENV_PORT`.

A green boot is:

```bash
cd /Users/voightkampff/dev/mk-main && make check_core && make verify_extensions
```

## 7. Staying mergeable with upstream

Arni is actively refactoring `origin/main` (~18 open PRs). Our branch carries
~45 commits they don't have; we are behind on theirs. Deliberate choices that
keep the merge cheap:

- **Never run `ailang fmt` across motoko sources.** It reflows whole
  expressions and inserts blank lines between imports, producing hundreds of
  lines of conflict surface for no benefit. Keep diffs signature-sized.
- Query our delta with `git log origin/main..sunholo/main-dst`.
- Rebase deliberately, not reflexively — check what Arni has in flight first
  (`gh pr list --repo arniwesth/motoko_agent`).

## 8. Housekeeping

2026-07-28: worktrees for two superseded branches removed; the eval branch
renamed `integration/sync-ast-20260624` -> `sunholo/eval-canonical`.

2026-09-28: worktrees `mk-ast`, `mk-prwork`, `mk-ast-upstream-fix` removed. Every
branch tip is on our fork; `mk-prwork`'s uncommitted snapshot of older upstream
files was committed to `backup/mk-prwork-staged-20260928` first.

Still outstanding: the clone sits on the stale `feat/local-eval-profiles`.

## 9. Migration to upstream `main` (ABI 8.0) — in progress since 2026-09-26

Plan (completed 2026-09-28/30): `design_docs/implemented/v0_48_0/m-motoko-dst-refactor-migration.md` (per-commit verdicts:
`m-motoko-fork-disposition.md`). **The shim was switched to `mk-main` on 2026-09-28 (Mark):**
we are adopting it, so it is measured on its own (before/after per change), not A/B'd
against the old fork.

- `~/dev/mk-main` builds on AILANG **≥ v0.44.1** (v0.42.0–v0.44.0 fail on a `deriving (Eq)`
  regression; v0.44.1 fixed it). `make check_core`: 60/60 core, 9/9 extensions.
- Our delta on top of upstream: `git log origin/main..sunholo/main-dst` (cloud and
  `ollama_microrag` profiles, `motoko_ext_ailang_tools` = PR #200, rig-lease forwarding, and
  one local-only commit that drops `src/core/ailang.toml`). #191, #193 and #198 are merged.
- `make dst` needs **GNU make 4** (`gmake`, via `brew install make`). Stock macOS make 3.81
  skips the parallel targets and still prints "all targets passed".
- Headless runs need `MODEL` set explicitly: without it motoko ignores the profile's model and
  falls back to `anthropic/claude-sonnet-4-6`. The eval executor always sets it.
- **The rig lease.** Since 2026-09-28 the rig's ollama sits behind a gateway that, under a held
  rig lock, refuses long work without the holder's token (M-RIG-GPU-ADMISSION-GATEWAY). The token
  reaches motoko's AILANG child as `AILANG_RIG_LEASE`; mk-main's `buildChildEnv` allowlist dropped
  it, so every local-model step got 423. Fixed on `sunholo/main-dst` (3e09f986, with a test). It
  also needs an ailang whose clients attach the lease (dev after adc59d45b; not in v0.47.2).
- Open questions to Arni (package source of truth, where AILANG extensions live, a post-tool
  hook, versioning): arniwesth/motoko_agent#192. Arni confirms ABI 8.0 is stable.
- Ported: compact-interface auto-read (opt-in `autoread`, OFF in every profile we run),
  per-edit `ailang check` and whitespace-tolerant `EditFile` — all in `motoko_ext_ailang_tools`,
  merged upstream as #208. Not yet ported: fmt, `MOTOKO_MAX_STEPS`.
  ABI 8.0 CAN wrap native tools: a `ToolProvider` advertising `"WriteFile"`/`"EditFile"`/
  `"ReadFile"` receives those calls and `Delegate` falls through to the next provider, then
  native (see `motoko_ext_microrag`). It cannot APPEND to a native result, so the extension
  performs the write/edit itself. Not blocked on Arni.
- Local motoko is IN the GPU rotation (`motoko-local-qwen4-35b-a3b-microrag` since 2026-12-29,
  `motoko-local-qwen3-8-27b-microrag` from 2026-09-29 until then).
  09-29..10-02 on the same benchmarks: motoko 44/53, pi 31/93, opencode 28/86 (pi/opencode
  mostly config faults and budget kills, not the model).

### To do (agreed 2026-09-28)
- **Cloud executors:** once motoko main is stable locally, update the AILANG cloud executor images
  to motoko main + `motoko_ext_ailang_tools` (they still carry the old fork). Mark: "once you are
  happy with motoko locally".
- **Registry packages: RETIRED 2026-09-28 (Mark).** All 14 ABI 2.2 `sunholo/motoko_ext_*`
  packages (96 versions) were unpublished; see `ailang-packages/packages/MOTOKO_EXTENSIONS_RETIRED.md`.
  Still to do: port `fmt` to ABI 8.0 (likely inside `motoko_ext_ailang_tools`).
- ~~Local motoko in the rotation~~ — done (see above).

## 10. Canonical since 2026-10-08: `sunholo/main-dst-20261002` (rig and cloud on `de68fddf`)

Worktree `~/dev/mk-20261002`, fork branch `sunholo/main-dst-20261002`. It is upstream `main`
`4023bf08` (strict extensions #205/#206, `ailang_tools` #208 with Arni's review fixes) plus:

- our profiles and lane (`cloud`, `ollama_microrag`, `ailang_only`, `motoko_ext_ailang_policy`);
- `extensions.strict = true` on `cloud`, `ollama_microrag` and `ollama`: a missing extension now
  refuses to start instead of silently running defaults (registries build 6/6/2 under strict);
- PR #209 cherry-picked. **Upstream `main` without #209 fails every `EditFile` on macOS**
  (`chmod --reference`), so never point the rig at plain upstream `main`;
- a tool-schema dedupe (`tool_catalog.ail`, half of upstream #204). `ailang_tools` and `microrag`
  both wrap ReadFile/WriteFile/EditFile, and each wrap appended a second schema; OpenRouter
  providers Relace and Sail Research reject duplicate tool names with 400 ("Provider returned
  error"). `sunholo/main-dst` (mk-main) still sends the duplicates.
- a portable path guard: motoko's native guard and `ailang_tools`' `inside_workdir` both
  needed GNU `realpath -m`. On macOS the native guard let symlink escapes through and
  `ailang_tools` delegated every `.ail` call (inert on the rig). Both now resolve the deepest
  existing ancestor with plain `realpath`. `sunholo/main-dst` (mk-main) does not have #208's
  guard, so its `ailang_tools` works today — switching to plain upstream would break it.

Verified on it (macOS): `make check_core` passes in full (10/10 path-guard checks, symlink
escapes included), `ailang_tools` unit tests, every profile's registry under strict, and 6
concurrent cloud motoko trials (`motoko-or-deepseek-v4-flash`, 6/6, $0.06, no port collision).

- `agent.context_limit: 262144` on our profiles (e3fa68ec, 2026-10-08): the catalogue lacks every fleet model, so compaction never fired (context limit Unknown); the profile override makes it compact at ~196k.
- the ailang_only lane teaches AILANG (b3347a96, 2026-10-12): the lane's system role was 1,783
  chars against pi's canonical `ailang prompt` (~23k tokens) plus scratch-dir / package-ceiling
  guidance. `motoko_ext_ailang_policy` now reads `ailang prompt` at registration and prepends it
  (AILANG_LANE_TEACHING=0 turns it off, as on pi). On Anthropic/Gemini it only reaches the model
  with ailang ≥ v0.54.6 (those providers dropped system-role messages). Cloud image pins it.
- `repetition_guard` loads in the ailang_only profile (a1ece42e, 2026-10-12): GLM-5.3-Flash sent
  one malformed `ailang_cli` call 153 times on a real task; the guard refuses a call repeated with
  byte-identical output and tells the model to change course. It could never fire on extension
  tools until 6de44ada (upstream #260): each result envelope carries its own `tool_call_id`, so no
  two results were identical (measured: 215 repeats, guard loaded, silent).
- the in-run cost cap prices prompt-cache tokens (d668e630, 2026-10-12): `CostRates` gains cache
  read/write rates (the executor forwards them from the budget), and cache reads come out of input
  on OpenAI-shaped routes, where providers count them inside it. Before, GLM lane runs stopped at a
  self-reported $2.00 that OpenRouter billed at about $0.45.

**Rig switched 2026-10-08:** the `~/go/bin/motoko` shim now execs `~/dev/mk-20261002` (this branch is
checked out in that worktree, so `mk-main` cannot take it; `mk-main` stays on `sunholo/main-dst` as
the rollback — repoint the shim's exec line to go back). The cloud image (`docker/Dockerfile.agent-motoko`) pins `de68fddf` on this
branch since 2026-10-02: the dev plane builds it from `dev`; test/prod get it only via a release +
promote. Until the rig switches, rig and cloud run different motoko commits.

## 11. Canonical since 2026-10-15: `sunholo/main-dst-20261015` (rig and cloud on `965f2ec5`)

Worktree `~/dev/mk-20261015`, fork branch `sunholo/main-dst-20261015`: §10's branch rebased onto
upstream `main` `340fae14` (2026-10-14), 346 upstream commits newer than `4023bf08` (about 300
non-merge; most are chore/docs, ~40 touch behaviour: `refactor(core)`, `fix(tui)`, `fix(tools)`,
spec 037, strict context-limit refusal #237).

What the rebase did to our commits:

- dropped as already upstream: repetition_guard tool_call_id (#260), byte-stable compaction summary
  (#262), and our tool-schema dedupe (40d94780) — upstream landed the same fix as #220 and closed #235;
  the `tool_catalog.ail` conflict was resolved to upstream's version;
- the `verify_native_path_guard` Makefile fix (0992d765) applied empty — its content is in the tree;
- `scripts/smoke_v2_dp7_gate.ail` (touched by the cost-cap commit) was deleted upstream; kept deleted;
- `ailang.lock` taken from upstream and relocked (`d5aa3e31`), which adds `motoko_ext_ailang_policy`;
  no absolute paths.

Upstream's strict context-limit refusal (#237: strict + compactor + unknown limit exits 2) does not
bite our profiles — `cloud`, `ollama`, `ollama_microrag` and `ailang_only` all set
`agent.context_limit: 262144`.

Verified: `make check_core` passes in full on macOS (59/59 core files, 192 `OK` checks, no FAIL).
Not yet verified at switch time: a live eval trial on the new commit (local or cloud).

2026-10-16: fast-forwarded to `965f2ec5` — the TUI's child-env allowlist now forwards
`AILANG_OLLAMA_V1_STREAM`, `AILANG_OLLAMA_IDLE_TIMEOUT_SEC` and `AILANG_OLLAMA_TTFT_TIMEOUT_SEC`
to the runtime (upstream as arniwesth/motoko_agent#266). Before it, the executor's streaming flag
for `ollama/*` models never reached the runtime, every local turn ran buffered, and the idle
watchdog killed long generations (9 of 39 v0.54.9 qwen3.8 rows). Only the env differs; requests
without the flag are byte-identical. Smokes on `d5aa3e31` (the same tree minus this commit):
local qwen3.8 fizzbuzz / json_parse / glob_match_spec, cloud Sol 6.1 and OpenRouter deepseek-v4-flash
fizzbuzz / json_parse, all passed (2026-10-15/16).

**Rollback:** repoint `~/go/bin/motoko`'s exec line to `~/dev/mk-20261002` and the Dockerfile's
`MOTOKO_COMMIT` to `b1ffa339`. Results banked before 2026-10-15 13:00 (including the v0.54.9 OS
rotation) ran `b1ffa339`; do not pool them with later motoko rows as one build.

## 12. Canonical since 2026-10-19: `sunholo/main-dst-20261019` (rig and cloud on `907dd78e`)

Worktree `~/dev/mk-20261019`, fork branch `sunholo/main-dst-20261019`: §11's 20 commits rebased onto
upstream `main` `a94204aa` (2026-10-18), 93 upstream commits newer than `340fae14`. Most of them are
ADR 034 Phase 0 (#277: a tool fault carries a `ToolFault` saying whether its effect may have
happened; `Search` is read-only), the Phase 0b deadline-wrapper probe and its withdrawal (#279),
herdr `DelegateCheck` fixes (#275, #278: park instead of polling, bounded waits) and
`progress_contract_guard` taking its contract from the operator, not a tool result (#270).

The only conflict was `ailang.lock`; it was taken from upstream and relocked (`a241b15d`, whose
message still says "340fae14": it is the same relock step, re-run on the new base). No absolute paths.

Verified 2026-10-19: `make check_core` exit 0 (60/60 core files, 9/9 extensions boot); eval smoke
through a scratch shim, Sol 6.1 on the ChatGPT subscription, fizzbuzz and json_parse both pass, with
the sessions in `mk-20261019/.motoko/logfile/`. Not yet verified: a cloud image build on this commit,
and a local ollama or OpenRouter run.

**Rollback:** repoint `~/go/bin/motoko`'s exec line to `~/dev/mk-20261015` and the Dockerfile's
`MOTOKO_COMMIT` to `965f2ec5`. Results banked before 2026-10-19 ran `965f2ec5` or earlier; do not pool
them with later motoko rows as one build.

## 13. Canonical since 2026-10-27: `sunholo/main-dst-20261027` (rig on `835c738b`; cloud source update in §14)

Worktree `~/dev/mk-20261027`: §12's commits rebased onto upstream `main` `97244396` (2026-10-25),
31 upstream commits newer than `a94204aa`. Most are ADR 034 Phases 1–3 (DST world/fault catalogue,
properties, run report: test infrastructure). The one that changes runs is **#286** (closes #263, raised
from our 2026-10-13 measurement): extension `ai_step` calls go out with no `tools`, so the compaction
summariser can no longer answer with a tool call and fall into its 75 s retry.

Two carried commits were replaced by their reviewed upstream-PR versions:

- **Path guard** → #234 as revised 2026-10-27 (`b127204a` + `60fedfde`). The old carried guard
  (`7349b452`) walked with `$(dirname …)`, which drops trailing newlines: a symlink named `nl\n` was
  walked past and `WriteFile nl\n/x` landed outside the workdir. **That hole was live in `907dd78e`
  and every build before it that carried the guard.** The walk now uses parameter expansion; the guard
  lives in `tool_runtime` and `ailang_tools` (ABI stays 8.0), kept equal by `verify_native_path_guard`.
- **Ollama stream env** → #266 as revised (comment only: deltas reach the session log on AILANG ≥ v0.54.13).

Conflicts: `ailang.lock` (relocked, no absolute paths) and the #266 hunk. 21 carried commits.

Verified 2026-10-27: `make check_core` exit 0 (60/60 core files, 9/9 extensions boot, path guard 13
OK incl. the newline link, each new check mutation-tested); `tsc` clean; TUI jest failures identical
to pristine upstream `main` (20 suites / 1 test, environmental); `ailang_only` resolves through
motoko's resolver and passes every `checkLaneProfile` property; eval smoke via a scratch shim, Sol 6.1
on the ChatGPT subscription, fizzbuzz + json_parse pass (sessions in `mk-20261027/.motoko/logfile/`).
Local ollama smoke 2026-10-27 12:39 (`motoko-local-qwen3-8-27b-microrag`, fizzbuzz) passes in 6 turns,
230 s, with 272 reasoning and 421 thinking deltas journalled during the calls. The rig shim was switched to
`mk-20261027` at 12:43 (atomic `mv`). **Not yet verified:** a cloud run on the rebuilt image.

The rig lock was orphaned 09:18–12:38 that day (`rig.lock.d` holding only a stale `children` file, no
`holder`): `holderAlive` treats a missing holder as alive, so nothing could take it until the 6 h
staleness window, and the rotation yielded every slot. Cleared by hand; cause not found.

**Rollback (rig):** repoint `~/go/bin/motoko`'s exec line to `~/dev/mk-20261019`. Results banked before
2026-10-27 12:43 ran `907dd78e` or earlier; do not pool them with later motoko rows as one build.
**Rollback (cloud):** `MOTOKO_COMMIT` back to `907dd78e`.


## 14. Approved #1958 compiler compatibility migration (2026-10-29)

The first #1958 source-pin migration selected **`af1d56513d3ae314bd831fd149c7b6f2503a361c`** from
our fork `sunholo-voight-kampff/motoko_agent`, PR [#4](https://github.com/sunholo-voight-kampff/motoko_agent/pull/4).
It is exactly one annotation line after `835c738b8ca50ed38f36c117058847c816db32b8`,
targeting our `sunholo/main-dst-20261027` branch. `src/core/test/stub_step.ail`'s
`play_chunks` callback slot narrows `IO, Trace` to `IO`, matching the Ports callback.
The helper's outer `IO, Trace` row and Ports ABI stay unchanged. The stricter compiler
correctly rejects implicit callback widening until width subsumption is implemented.

Before migration, the same 60-file core selection passed **60/60** with the base
compiler and **55/60** with #1958. After migration it passed **60/60 on both arms**.
The real delivery worktree also passed fresh no-cache checks with #1958 compiler
`9eb1ebaed78a0ecf6b232b5b329633ed11438358` and its matching stdlib: **60/60**.
Full `gmake check_core` passed **60 core files, 9 extension boots**, and all runtime
prerequisites. Seven supplemental checks initially hit a 90-second deadline, then
passed at lower concurrency with a 180-second deadline (25–122 seconds); timeouts
remain recorded in the validation artifact. Use GNU make on this Mac.

This updates the cloud **source pin**, not a built/deployed image. The live rig
checkout and shim remain on §13's `835c738b`; neither they nor upstream
`arniwesth/motoko_agent` were modified. Do not infer cloud deployment or rig migration
from this pin. #1958's breaking row guard targets **AILANG v0.56.0**, not a v0.55.x patch.

Fork PR #4 merged normally on 2026-10-29, without an admin override. Its merged
source tree is byte-identical to tested migration head `c3f4c85eec681d8d5d4787da4d9e56c22c0a2457`.
CI's core/extensions gate passed, then its skills fixture failed on an inherited
v0.52.5 pricing-record mismatch. The same error reproduces unchanged on the pinned
base and migrated head; [the PR records the evidence](https://github.com/sunholo-voight-kampff/motoko_agent/pull/4#issuecomment-6491761805).
The broader CI is not claimed green. #1958's final integrated implementation was subsequently accepted in PR #2005; see §15. See `design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness-validation.md`
for preserved original failures and final delivery/integration status.


## 15. Approved explicit-empty callback source migration (2026-10-29)

The current Docker source pin is **`083ef43726981099a0bad4fedda18fc72105d6fa`**,
normal merge of fork PR [#5](https://github.com/sunholo-voight-kampff/motoko_agent/pull/5)
onto `sunholo/main-dst-20261027` after §14's `af1d5651`. It changes exactly four
annotation lines in `src/core/test/ext_fixture.ail`: `describe`, `prompt`, `budget`
and `policy` callback fields gain `! {}`. Effectful siblings, outer factory rows,
runtime behavior, lockfile and Ports ABI are unchanged. The merged source tree is
identical to tested head `8dc0ad84f9a9dc029d624468278def981f807e07`.

With #1958 plus merged #1963, the original fixture hand-off fails 55/60 core checks.
The four annotations also fail before the separately approved explicit-empty
compiler amendment. Actual amended compiler `9ab45c98e071c9c90f1c365ff82cca00d74ef151`
and matching stdlib restore **fresh no-cache 60/60** and actual **`gmake check_core`
60 core files / 9 extension boots**, with all runtime prerequisites. Three initial
180-second no-cache deadlines under two workers pass on serial retries in
127.07s, 79.44s and 67.97s; the initial results remain recorded. This preserves the
original width 60→55, width-migrated 60→60 and combined nested 55/60 measurements.

The fork's old v0.52.5 CI compiler reproduces the same inherited skills pricing
record 2-versus-4-field failure on both `af1d5651` and the four-field candidate.
Relevant actual-compiler gates and root's independent exact-diff review passed;
normal merge used no admin override. Pending/baseline fork CI is not claimed green.
See `design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract-validation.md`
and its compatibility JSON for exact pins, corpus/control results and final gates.

This is the v0.56.0 compiler-compatible **source pin**, not a built/deployed image.
The live rig/shim remain at §13's `835c738b`; upstream `arniwesth/motoko_agent` was
not modified. AILANG PR #2005 is accepted and merged at `80793dbcf42423027be4bab1a0088da54e2323d8`: root PASS 95/100 for row soundness and 95/100 for explicit-empty contracts. Target v0.56.0 remains unreleased; this does not imply a deployment.


## 16. Rig switched to `083ef437` (2026-11-04)

**Why:** the rig binary moved v0.55.0 → v0.57.0 on 2026-11-03 16:47 (the os-rotation filler's
stale-binary fix). v0.57.0 carries #1958, and the rig checkout was still on §13's `835c738b`, so
`ailang check` rejected `src/core/test/ext_fixture.ail` (`fixture_rt`: "Missing effects: AI, Clock,
…") and `stub_step.ail`. motoko's pre-flight canary failed on every eval-suite call and eval-suite
skipped it: **motoko banked ZERO rows on v0.57.0 from 11-03 16:47 to 11-04 ~14:10** while opencode
and pi kept running. Nothing outside `/tmp/ailang-os-filler.log` said so; `tools/rig-model-health.sh`
now alarms on exactly this (filler step 10 + the weekly report).

**What:** `git merge --ff-only 083ef437` in `~/dev/mk-20261027` (branch `sunholo/main-dst-20261027`,
which `fork/` already carried). Diff vs `835c738b`: 2 files, 5 annotation lines, both test fixtures —
no runtime file, lockfile or ABI change, so motoko rows before and after are the same agent build.
The shim's exec line is unchanged (same worktree); only its comment was updated.

**Verified on v0.57.0 (`v0.57.0-7-g4c845b659-dirty`):** both fixture files `ailang check` OK (FAIL on
`835c738b`, same binary — the control); `gmake check_core` exit 0: 60/60 core files, 9/9 extension
boots. **Not yet verified:** a live canary + banked motoko row — the next filler cycle is that test.

**Rollback:** `git -C ~/dev/mk-20261027 reset --hard 835c738b` (only useful together with an AILANG
binary older than v0.56.0).


## 17. Rig + Docker pin moved to `597a6fbf` (2026-11-10)

**Why:** AILANG #2184 (#1443, merged to dev 2026-11-09) makes `pure` mean the *empty* effect row, so a
`pure` function whose row is non-empty no longer type-checks. Fork PR
[#6](https://github.com/sunholo-voight-kampff/motoko_agent/pull/6) (`13beac74`, merged `597a6fbf`) drops
`pure` from those functions: 11 files, 36 lines, annotation-only, no runtime, lockfile or Ports ABI change.
Dropping `pure` is accepted by both the old and the new compiler, so the move is safe in either order;
the release order put it before the rig took a #2184 binary. The rig's installed binary was already
`v0.57.4-120-gb4e97cdbf-dirty` (contains #2184 and #2185) when this was done, so motoko on the rig had
been checking `083ef437` against the new rule from that install until the fast-forward.

**What:** `git merge --ff-only 597a6fbf9` in `~/dev/mk-20261027` (clean tree, no motoko run live), and
`docker/Dockerfile.agent-motoko` `MOTOKO_COMMIT` → `597a6fbf95ee136beb87f4de9bc8d45127ac2fc8`. The cloud
image picks the pin up at the next build that includes it (v0.58.0's test deploy).

**Verified on `v0.57.4-120-gb4e97cdbf-dirty`:** `gmake check_core` exit 0 — 60/60 core files, 9/9
extension boots, orchestrator 90/90 (the dagr contract leg skipped: no dagr binary on the rig, as
before). **Not yet verified:** a banked motoko eval row on this commit, and the cloud image build.

**Fork CI:** the fork's two red CI jobs predate #6 (base red since fork #4/#5: stale `CostRates` in
`scripts/verify_skills_startup.ail:133`, a hook-scope yield pin at 20 vs 21 extensions, five moved
`session.ail` clock anchors). Not claimed green.

**Rollback:** `git -C ~/dev/mk-20261027 reset --hard 083ef437` together with an AILANG binary older than
#2184 (v0.57.4 or earlier).

## 18. Docker pin moved to `2c2f9c8d` (2026-11-13); rig NOT moved

**Why:** v0.60.3 makes a non-exhaustive `match` an error (AILANG #2246, `TC_MATCH_002`). At `597a6fbf`,
`packages/motoko-ext-progress-contract-guard/progress_contract_guard.ail:258` failed it. That broke
`build-agent-motoko` in the v0.60.3 release build (Cloud Build `76c14535`), so v0.60.3 never reached
test and cannot be promoted. Fork PRs #7–#10 (merged 2026-11-10..12) had already fixed it on
`sunholo/main-dst-20261027`, but nobody moved the pin.

**What:** `docker/Dockerfile.agent-motoko` `MOTOKO_COMMIT` → `2c2f9c8d2afdf1290fdb1aa544b28f507a421dab`
(the branch tip). Shipped in v0.60.4.

**Verified:** a fresh clone at `2c2f9c8d`, `ailang lock` then `ailang check src/core/supervisor.ail` with
a v0.60.3 binary reports no errors. That is the same check the image's warm step runs. **Not verified:**
`gmake check_core`, a banked eval row on this commit.

**Rig:** `~/dev/mk-20261027` is still at `597a6fbf`. It fails the same check once the rig installs
≥ v0.60.3. Fast-forward it (`git merge --ff-only 2c2f9c8d`, clean tree, no motoko run live) before or
with that install. That is left to the motoko owner.

## 19. Docker pin moved to `809921f0` (2026-11-24): std/ai `Message.media`; rig NOT moved

**Why:** v0.61.0 (#2458) replaced `std/ai` `Message.images: [ImagePart]` with `Message.media: [MediaPart]`.
At `2c2f9c8d` (and at the branch tip `35ea0660`), `src/core/compaction.ail:143` fails with "record field
mismatch". That broke `build-agent-motoko` in dev build `37a4a4e5` and would have failed every v0.61.x
release build.

**What:** fork PR [#12](https://github.com/sunholo-voight-kampff/motoko_agent/pull/12), branch
`fix/std-ai-message-media` off `sunholo/main-dst-20261027` @ `35ea0660`, head `809921f0`.
`docker/Dockerfile.agent-motoko` `MOTOKO_COMMIT` → `809921f0be3b43fcf220486d1951e31e45873b73`.
**Merge the PR with a merge commit, not a squash,** so the pinned SHA stays reachable from the branch.
- The journal's on-disk key stays `"images"`, and a default-resolution Image encodes and frames exactly as
  an ImagePart did. The new shapes are additive.

**Verified (v0.61.1):**
- `ailang check src/core/supervisor.ail`: no errors.
- Every `.ail` under `src/`, `scripts/` and `packages/`: 144 files fixed, 0 new failures. The 100 that still
  fail fail identically at `35ea0660` on v0.60.6.
- `canonical_message_frame` and `message_json` for an image message are byte-identical to `35ea0660` on
  v0.60.6.
- The `ailang test` rows listed in the PR pass.

**Not verified:** `gmake check_core`, the DST suite, a banked eval row.

**Rig:** `~/dev/mk-20261027` is at `597a6fbf`, which also predates §18's fix. It fails this check under
any AILANG ≥ v0.61.0, and the rig installed v0.61.1 on 2026-11-24. Moving it to `809921f0` (clean tree, no
motoko run live) is left to the motoko owner.

## 20. Rig fast-forwarded to `abe9c116` (2026-12-10)

**Why:** under AILANG `v1.0.0`, `~/dev/mk-20261027` @ `597a6fbf` failed startup compilation on `src/core/compaction.ail:143` (`Message.images` → `Message.media`, §19). `fork/sunholo/main-dst-20261027` tip `abe9c116` (also the `docker/Dockerfile.agent-motoko` pin) carries §18 (`2c2f9c8d`), §19 (`809921f0`), and `3aa509bd` (pre-1.0 deprecated stdlib alias cleanup + ABI 8 lockfile refresh).

**What:** `git merge --ff-only remotes/fork/sunholo/main-dst-20261027` in `~/dev/mk-20261027` (`597a6fbf..abe9c116`, clean tree, no live motoko process).

**Verified on AILANG `v1.0.0`:**
- `ailang check src/core/supervisor.ail`: `✓ No errors found!`
- `gmake verify_extensions`: `9 booted, 0 failed` (`orchestrator.ail`: `90/90` tests passed).
- `~/go/bin/motoko --version`: `git_rev=abe9c116`.

## 21. Canonical since 2026-12-17: `sunholo/main-dst-20261217` (rig on `d9ca0448`)

Worktree `~/dev/mk-20261217`, fork branch `sunholo/main-dst-20261217`: rebased onto upstream `main`
`16b06dc7` (2026-12-16). Upstream `main` already absorbed our earlier PRs (`#234` portable path guard,
`#266` `AILANG_OLLAMA_*` streaming env, `#345` AILANG v1.0.0 migration, `#350` `AILANG_RIG_LEASE` +
`OPENROUTER_SESSION_ID`), while adding `#360` (compaction tool-call counting + active-summary preservation
+ `empty_stop_guard` streak reset), `#358` (`finish_reason: "error"` provider retry), and `#357` (follow-up
turn artifacts).

Carried commits on top of `16b06dc7` (`8` commits, `16b06dc7..d9ca0448`):
- `ac6f2294` — upstream PR [#362](https://github.com/arniwesth/motoko_agent/pull/362): `ollama_12b` 16k
  profile (`microrag: false`, `agent_header: true`, `verify_ailang: true`, `bash_compat: true`), opt-in
  `motoko-ext-ailang-tools` guards (`require_read_before_overwrite`, static `register_with_config` per 031
  ADR-001 D2(a)), `OLLAMA_HOST` forwarding in `buildChildEnv`, and `16,384` / `262,144` catalog entries for
  `marked/ailang-gemma-4-12b*` and `qwen3.8:27b-mxfp8`.
- `5e30b0a1` — carried rig/cloud eval profiles (`cloud`, `ollama_microrag`, `ailang_only`, `ailang_only_12b`,
  `strict: true` + `context_limit: 262144` on `ollama`) and `packages/motoko-ext-ailang-policy`.
- `75f78368..d9ca0448` — upstream PR [#287](https://github.com/arniwesth/motoko_agent/pull/287) rebased onto
  `16b06dc7`: prompt-cache token pricing in `CostRates` + regenerated `contracts.register`.

**Verified on AILANG `v1.0.2` (2026-12-17):**
- `make check_core`: `61/61` core files passed, `0` failed (`582` `.ail` files, `0` breaches).
- `make verify_extensions`: `9/9` booted, `0` failed; `motoko-ext-ailang-policy/register.ail` typechecks clean.
- `make verify_profile_dir_agreement`: `14/14` layouts agreed.
- Live `AILANG 12B v1.1.0` Held-Out Core eval smoke on `ac6f2294`: `3/3` (`100%`) passed (`higher_order_functions`, `contract_bst_validate`, `merge_sort`).
- `~/go/bin/motoko --version`: `git_rev=d9ca0448`.

**Rollback (rig):** repoint `~/go/bin/motoko`'s exec line back to `/Users/voightkampff/dev/mk-20261027/scripts/run-agent.sh` (`5bade94d`, fork PR #13 merged onto `abe9c116`, untouched on disk).

## 22. Docker pin moved to `8e66888a` (2026-12-22): Arni latest `e74e20e9` + AILANG v1.1.0–v1.4.0

**Why:** `docker/Dockerfile.agent-motoko` was still pinned at `abe9c116` (2026-11-26, `sunholo/main-dst-20261027`), which still matched 1-arg `ProcessError::Timeout(ms)`. After `v1.0.2`, `std/process.ail` changed `Timeout(int, bytes, bytes)` to 3 arguments, breaking `build-agent-motoko` in `ailang-core-release` on `v1.1.0`, `v1.2.0`, `v1.3.0`, and `v1.4.0` (`cloudbuild-dev.yaml` masked it with `allowFailure: true`).

**What:** Created fork branch `sunholo/main-dst-20261222` off upstream `arniwesth/motoko_agent` `main` `e74e20e9` (2026-12-20). Upstream `main` has now absorbed **both** remaining feature PRs from §21 (`#362` `ollama_12b` 16k profile + `ailang_tools` guards + `OLLAMA_HOST`, and `#287` prompt-cache `CostRates`), plus `#365` (bounded rolling compaction + nullable schemas), `#366` (AILANG `v1.1.0` 3-arg `ProcessError::Timeout` / `OutputLimitExceeded` / `AbnormalExit`), `#367` (native Tern UI + `bun 1.4.5` + `Rand` cap), and `#368` (`muse-glimmer` profile). Only **1** carried commit remains on top of `e74e20e9`:
- `8e66888a` — carried rig/cloud eval profiles (`cloud`, `ollama_microrag`, `ailang_only`, `ailang_only_12b`, `ollama` `strict: true` + `context_limit: 262144`), `packages/motoko-ext-ailang-policy`, and refreshed `ailang.lock` for AILANG `v1.4.0`.

Updated `docker/Dockerfile.agent-motoko`:
- `MOTOKO_COMMIT` → `8e66888ab4d2e10a91621031e41d9366404a4606`
- Bun installer → `bun-v1.4.5` (matching upstream PR `#367`).

**Verified on AILANG `v1.4.0` (`2e9e27acb`):**
- `ailang lock`: generated `ailang.lock` (25 packages) cleanly.
- `ailang check src/core/supervisor.ail`: `✓ No errors found!` and populated `src/core/.ailang/cache/compile/modules/src__core__session/coretypeinfo.gob`.
- `ailang check packages/motoko-ext-ailang-policy/register.ail`: `✓ No errors found!`.
- `ailang run --quiet --caps IO,FS,Env --entry print_config_json src/core/config.ail -- --workdir /tmp --profile ailang_only`: resolved `"order":["ailang_policy","repetition_guard","empty_stop_guard","compaction_ai"]`, `"strict":true`, `"warnings":[]`.
- `make verify_profile_dir_agreement`: `14/14` layouts agreed.
- `make verify_extensions`: `9/9` booted, `0` failed.

**Rig:** `~/dev/mk-20261217` (`d9ca0448`) is untouched by this Docker pin bump and can be fast-forwarded/rebased onto `sunholo/main-dst-20261222` (`8e66888a`) when the rig upgrades past `v1.0.2`.

## 23. Canonical since 2026-12-28: `sunholo/main-dst-20261228` (rig on `34e3729b`)

**Why:** the rig stayed on `d9ca0448` (§21) after its AILANG binary moved past v1.0.2. AILANG v1.1.0
(PR #2834) widened `ProcessError::Timeout` / `OutputLimitExceeded` from 1 to 3 arguments, so that checkout
no longer type-checks and motoko exited 1 before starting (#3023). Upstream had already adapted (their #366),
and so had the Docker pin (§22). The eval canary dropped the motoko arms, so no false failures were banked:
the motoko rows simply stop after 2026-12-19.

**What:** worktree `~/dev/mk-20261228`, on upstream `main` `dd3cf752` (2026-12-27), plus:
- `2a2fc141`: our carried eval profiles and `packages/motoko-ext-ailang-policy` (same patch as §22's `8e66888a`).
- `34e3729b`: `ailang.lock` regenerated on v1.7.0.
- **Uncommitted**, copied from `mk-20261217`: the five `ollama_35b_*` profiles and two
  `ailang-qwen4-35b-a3b-v1` model-catalog entries used by M-FINETUNE-QWEN4-ONDEVICE-GRPO.

**Bun:** `pi-tui` 19.8.6 needs bun >= 1.4.4 and Homebrew's is 1.3.14. The shim puts
`~/.local/opt/bun-1.4.5` first on PATH for motoko only.

**Verified on AILANG `v1.7.0` (2026-12-28):**
- `make check_core`: exit 0; `61/61` core files, `582` `.ail` files with `0` breaches, `9/9` default extensions booted.
- `make verify_extensions` also passes for `cloud`, `ollama`, `ollama_microrag`, `ollama_12b`, `ollama_35b_v1`.
  `ailang_only` was not live-tested: `ailang_policy` refuses to boot without `AILANG_AGENT_POLICY`, by design.
- Live evals: `3/3` completed runs passed (27B `merge_sort` and `higher_order_functions`, 12B `merge_sort`).
  The 27B `merge_sort` run took 48 turns against a usual 4-5: it kept re-verifying a correct answer.
- TUI: build passes; `556/560` tests. Two are `.failing` tests that now pass (#2034 is fixed), one was
  load-dependent and passes alone, one needs an `rg` binary, which the rig does not have.

**Rollback:** `~/go/bin/motoko.bak-20261228` restores `mk-20261217`, but that checkout only starts on
AILANG v1.0.2, so the binary has to go back too.

**When the rig's AILANG binary moves, run `make check_core` in the canonical checkout.**

## 24. `compaction_ai` crash fix on the rig (2026-12-29): `e5fc382e`

**What:** `mk-20261228` gained one commit, a cherry-pick of
[arniwesth/motoko_agent#372](https://github.com/arniwesth/motoko_agent/pull/372) (`ca1e5897`). Drop it when the rig
next moves to an upstream `main` that has the PR.

**Why:** compaction could fold away the only user message of a headless run. Ollama with Qwen then refuses the
request (`no user query found in messages`), every retry re-applies the same fold, and the run ends.

**Eval boundary:** motoko rows from runs that reached compaction before `e5fc382e` may have ended this way. Look for
that error text in the session log before counting such a row against the model. Runs that never compacted are unaffected.

**Verified on AILANG `v1.8.0`:** `check_core`, `effectful_tests`, `verify_skills_tests` and `compaction_dst` pass in
`mk-20261228`. The live 27B check ran on the PR branch, not in this checkout, one run each: 0 of 14 report lines
before the fix, 14 of 14 after.

**Rollback:** `git revert e5fc382e` in `mk-20261228`.

## 25. Local model is Qwen4 35B-A3B (2026-12-29): `6767a171`, `7004de52`

**What:** profile `ollama_microrag` names `ollama/qwen4:35b-a3b-dflash2-nvfp4` for the agent and for `compaction_ai`,
in place of `qwen3.8:27b-mxfp8`. The nightly eval and the OS rotation moved the same day, and Ollama went
0.40.19 -> 0.40.25 (Qwen4 needs 0.40.22 or later).

**Eval boundary:** do not pool local rows across 2026-12-29. The model and the Ollama version changed together.

**Verified on the rig (AILANG built from `0c73b82b2`, before the commit but with the same profile):**
- `fizzbuzz` passes on opencode, pi and motoko. The nightly's 8 guard benchmarks pass on all three, one trial each
  (24/24), and in 2 more opencode trials (16/16).
- Generation speed: 99 tok/s on a short prompt, 57 tok/s after a 53K-token prompt.
- A 14-file task that forces compaction finished with 14/14 lines and the right answer, one run, with a test profile
  whose `context_limit` is 89536.

**Context limit:** `7004de52` lowers `ollama_microrag`'s `context_limit` from 262144 to 131072, the context Ollama serves on
the rig. With the 50% threshold, compaction now starts near 65536 tokens; before, it started where the server's context
ended. The profile boots (6 of 6 extensions); no run has compacted at the new limit yet.

**Rollback:** `git revert 7004de52 6767a171` in `mk-20261228`, and revert the job scripts in this repo. qwen3.8 was deleted from
the rig later that day, so run `ollama pull qwen3.8:27b-mxfp8` (31.7 GB) and put it back in the opencode and pi configs first.
The older rig checkouts (`mk-20261217` and before) need it too.
