# Fleet iteration 182 — Forward Go cache paths to Codex roles

Base `376c6b7b0` · World iteration 494 · `recipe:codex-role-gocache-not-forwarded`

## Design and reach

Add exactly `GOCACHE` and `GOMODCACHE` to the helper's forwarding allowlist for Codex controllers and roles. The existing `compgen -e` loop forwards exported variables only, so unset names emit no overrides and Go uses its own defaults. The role recipe exports both paths from `go env` before spawning the wrapper. Forwarding tells Go which paths to use, and `--add-dir` grants writes to those paths. Keep the shared build-cache rule and use Bash 3.2 and BSD tools throughout, with no Go changes or network calls.

- The controller measured both names missing from the helper argv and the default macOS cache selected inside Codex. The driver exports `GOCACHE` at `mission-control.sh:2505`. It does not export `GOMODCACHE`, so editing the helper alone leaves the recipe's unexported module-cache assignment invisible to the wrapper.
- Call-site scan: `rg --hidden -n '\bcodex (exec|sandbox)\b|mc_codex_(env_args|command|exec)|mission codex-exec' tools/launchd scripts .claude/skills .agents/skills`. The controller launch (`mission-control.sh:2744–2747`) and role wrapper (`mission_scoped_run.sh:17–22`) both use the helper. The managed controller path parses `-c` into `Config` and supplies it to `thread/start` (`cmd/ailang/mission_codex_exec.go`, `internal/executor/codex/daemon.go`). The driver dry-run preview at `:2176` uses the helper but exits before the later cache export. `lib/lane-probe.sh:129–145` invokes the managed or legacy launcher directly, without the helper, for a text-only probe. The Gate 3 text probe uses the wrapper. No other Go-running Codex role launch surfaced in the scanned paths.
- Keep `GOFLAGS`, `GOPROXY`, `GONOSUMDB`, `GOPRIVATE`, `GOAUTH`, `GOTOOLCHAIN` and other `GO*` names outside the allowlist. The exact-name check excludes `GOAUTH` before the deny rule runs.

## Executor edits

In `tools/launchd/lib/codex-env-args.sh`, add these two header lines after the `inherit=all` comment:

```bash
# Forward exported GOCACHE and GOMODCACHE so Codex shells use the Go cache paths granted to the role.
# This fixes recipe:codex-role-gocache-not-forwarded under inherit = "core".
```

Replace the allowlist arm in `mc_codex_env_args` with:

```bash
      AILANG_SECRETS_LANE|CODEX_HOME|AILANG_CODEX_RUNTIME|MISSION_*|AILANG_DRIVER_*|AILANG_STORAGE_MESSAGING|AILANG_MESSAGES_PROJECT|AILANG_MISSION_REGISTRY|AILANG_STATE_DIR|CONTROLLER_PROVIDER|CONTROLLER_ID|GOCACHE|GOMODCACHE) ;;
```

In `.claude/skills/mission-control/resources/gate-3-route.md`, replace line 174 and the last two lines of the planner's shared-cache paragraph. Keep the directory flags and the prohibition on overriding or copying the shared cache.

Before

```text
     GOCACHE=$(go env GOCACHE); GOMODCACHE=$(go env GOMODCACHE)
       always inherit `$GOCACHE` (`$HOME/.cache/ailang-mission-go`) via `--add-dir "$GOCACHE"` so Go's
       build cache stays shared and auto-trimmed instead of stranding 10–100 GB per iteration.
```

After

```text
     export GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)"
       `codex-env-args.sh` forwards `$GOCACHE` (`$HOME/.cache/ailang-mission-go`) into the role so Go
       selects that path. `--add-dir "$GOCACHE"` grants write access. Both are required to keep Go's
       build cache shared and auto-trimmed instead of stranding 10–100 GB per iteration.
```

## Test edits and observations

Use the real driver block, stub argv, `run_block`, and fixture `CODEX_HOME/config.toml` in `tools/launchd/test_codex_controller_env.sh`. Keep all test writes under `$T`. In `bounded`, launch `(cd "$T" && export TMPDIR="$T" && "$@")` with the existing capture files and `date +%s` deadline.

- **(a) Exported.** Add a Go-cache assertion to arm (a). Run `run_block "$HELPER" "$T/block.sh" GOCACHE=/g/cache GOMODCACHE=/g/mod GOFLAGS=-trimpath GOPROXY=off GOTOOLCHAIN=local`. Add a shared predicate for both complete argv lines using `grep -Fxq`: `shell_environment_policy.set.GOCACHE="/g/cache"` and `shell_environment_policy.set.GOMODCACHE="/g/mod"`. Observe one pass when both match. The synthetic paths are argv values only.
- **(b) Unset.** In the existing empty-env run, after checking the stub executed, observe one pass when argv contains no `^shell_environment_policy\.set\.(GOCACHE|GOMODCACHE)=` match. The `env -i` fixture leaves both names unset.
- **(c) Other Go variables.** In the same argv capture as (a), observe one pass when no `^shell_environment_policy\.set\.(GOFLAGS|GOPROXY|GOTOOLCHAIN)=` line appears.
- **(d) Real Codex.** Inside the existing `command -v codex` block, make `$T/go-cache`. Set `export GOCACHE="$T/go-cache"` in both cases. With forwarding, source `$HELPER`, require `mc_codex_env_args` to succeed, and run `codex sandbox "${MC_CODEX_ENV_ARGS[@]}" -- /bin/bash -c 'printf %s "$GOCACHE"'`. In the control run the same command with zero overrides (`codex sandbox -- /bin/bash -c 'printf %s "$GOCACHE"'`). Use `bounded 120` for each case. Assert rc 0 and stdout equal to `$T/go-cache` for one pass, and rc 0 and empty stdout for another. Add two corresponding skips in the existing no-Codex branch.
- **(e) Mutation.** In section (d) of the script, generate `$T/mut/no-gocache.sh` with `sed 's/|GOCACHE|/|/' "$HELPER"`. Require `cmp -s "$HELPER" "$T/mut/no-gocache.sh"` to return 1, which proves the files differ. Run the exact input from (a) through the mutant with the original block. Require the stub call to succeed, the `GOMODCACHE` line to remain exact, and the same predicate from (a) to fail because the `GOCACHE` line is absent. Count that red result as one suite pass.

The controller measured 18 base passes with working Codex. The planner measured 14 base passes and 2 skips with a clean PATH excluding Codex. The new suite adds four stub/mutation passes and two real-sandbox passes.

## Prose audit and release note

`rg --hidden -in -C 2 'GOCACHE|GOMODCACHE' docs .claude/skills/mission-control .agents/skills/mission-control docs/internal/runbooks` at base found these locations (the explicit runbooks scope duplicates the hit under `docs`).

| Location | Disposition |
| --- | --- |
| Both Gate 3 copies, 174 | Update the shell assignment to export both paths. |
| Both Gate 3 copies, 177 and 203 | Keep the flags and their write-access description. |
| Both Gate 3 copies, 247–249 | Keep both flags and the shared-cache prohibition. |
| Both Gate 3 copies, 250–251 | Update the explanation of forwarding and write access. |
| `docs/internal/runbooks/mission-worktree-slots.md`, 89, 92, 94 | Keep the size log, trim guidance, and maintenance example. Line 25 correctly describes the driver export. |
| `docs/sprint-retros/iter338-gate1-ref-drift-eval-r2.md`, 154, 173, 424 | Keep the historical scratch-cache test commands. |
| `docs/sprint-retros/iter338-gate1-ref-drift-eval-r3.md`, 39, 82 | Keep the historical sandbox observation and test command. |

Create `changelogs/unreleased/2026-12-08-codex-role-gocache-forwarded.md` with:

```markdown
### Fixed — Codex mission roles use the configured Go caches (2026-12-08)

Codex role shells lost the Go cache paths under `inherit = "core"`, which could send Go builds to a directory the sandbox blocked. The role recipe now exports both cache paths and the shared Codex helper forwards them when exported.

This fixes recipe:codex-role-gocache-not-forwarded.
```

## Verification gates

1. `/bin/bash tools/launchd/test_codex_controller_env.sh` returns rc 0 with `==== passed=24 failed=0 skipped=0 ====` with working real Codex. With Codex absent, `env -i PATH=/usr/bin:/bin TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_codex_controller_env.sh` returns rc 0 with `==== passed=18 failed=0 skipped=4 ====` if that PATH excludes Codex. Permission or socket denials make the real-Codex arms **UNINFORMATIVE UNDER SANDBOX**. Record that result and let the controller verify those arms outside. The mutation gate is red for predicate (a) inside the otherwise green suite.
2. Syntax and ShellCheck compare against base. Expect both syntax checks to return rc 0, with no added diagnostics after dropping file locations. Run from the repo root:

   ```bash
   (
     set -eo pipefail
     scratch=$(mktemp -d "${TMPDIR:-/tmp}/codex-cache-lint.XXXXXX")
     trap 'rm -rf "$scratch"' EXIT
     sc() {
       local findings rc=0
       findings=$(shellcheck -x -f gcc -) || rc=$?
       [ "$rc" -le 1 ] || return "$rc"
       printf '%s\n' "$findings" | sed -E 's/^[^:]*:[0-9]+:[0-9]+: //' | LC_ALL=C sort
     }
     for f in tools/launchd/lib/codex-env-args.sh tools/launchd/test_codex_controller_env.sh; do
       /bin/bash -n "$f"
       git show "376c6b7b0:$f" | sc > "$scratch/base"
       sc < "$f" > "$scratch/current"
       LC_ALL=C comm -13 "$scratch/base" "$scratch/current" > "$scratch/new"
       if [ -s "$scratch/new" ]; then cat "$scratch/new"; exit 1; fi
     done
   )
   ```

3. `make check-changelog` returns rc 0, including the fragment fold check.
4. Controller outside the sandbox: copy the edited `.claude/skills/mission-control/resources/gate-3-route.md` to its `.agents/skills/mission-control/resources/gate-3-route.md` mirror and verify `cmp -s` returns 0. Run `/bin/bash tools/launchd/test_secrets_scope_dry_run.sh` (rc 0, healthy and degraded summaries and Codex marker/root forwarding verified). It executes the real dry-run block with fixture state and probes.
5. Controller outside the sandbox: run `make test-launchd-drivers` (rc 0) in a checkout under a disposable test directory with synthetic `HOME` and `TMPDIR`. In that copy only, redirect the two driver `LOG` assignments (`mission-control.sh:87,105`) into the disposable directory. The suite's `test_mission_iteration.sh:37,49` starts the full driver and its fake home alone cannot redirect the hardcoded `/tmp/ailang-mission-*.log` paths.

Use disposable fixtures throughout verification. Leave real checkouts, `$HOME/.ailang/state`, `/tmp/ailang-mission-*.log` and `~/.codex` untouched, and use only the generated Codex config. The controller owns git writes.
