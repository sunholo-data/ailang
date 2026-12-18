Implemented iteration 182. The Codex helper now forwards exported `GOCACHE` and `GOMODCACHE` by exact name, and the role recipe exports both paths before launch.

**Files changed**

- [tools/launchd/lib/codex-env-args.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/lib/codex-env-args.sh)
- [.claude/skills/mission-control/resources/gate-3-route.md](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/.claude/skills/mission-control/resources/gate-3-route.md)
- [tools/launchd/test_codex_controller_env.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_codex_controller_env.sh)
- [changelogs/unreleased/2026-12-08-codex-role-gocache-forwarded.md](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/changelogs/unreleased/2026-12-08-codex-role-gocache-forwarded.md)

**Verification**

| Exact command | Result |
|---|---|
| `/bin/bash tools/launchd/test_codex_controller_env.sh` | rc 1, `==== passed=18 failed=6 skipped=0 ====`. All six real-Codex results are **UNINFORMATIVE UNDER SANDBOX**. |
| `env -i HOME="$HOME" PATH=/usr/bin:/bin TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_codex_controller_env.sh` | rc 0, `==== passed=18 failed=0 skipped=4 ====` |
| `/bin/bash -n tools/launchd/lib/codex-env-args.sh && /bin/bash -n tools/launchd/test_codex_controller_env.sh` | rc 0, pass |
| `shellcheck -x tools/launchd/lib/codex-env-args.sh tools/launchd/test_codex_controller_env.sh` | rc 0, pass. No new findings relative to base. |
| `make check-changelog` | rc 0, pass. All 3 fragments validated. |
| `git --no-optional-locks diff --check` | rc 0, pass |

The original round-trip command and both new Go-cache commands reproduced rc 71 with the exact error `sandbox-exec: sandbox_apply: Operation not permitted`. The existing `bounded` helper matches base byte-for-byte.

**Hand mutation**

Using the test’s fixture and shared predicate, I ran these commands against a scratch copy.

```bash
sed 's/|GOCACHE|/|/' "$HELPER" > "$T/no-gocache.sh"
cmp -s "$HELPER" "$T/no-gocache.sh"
run_block "$T/no-gocache.sh" "$T/block.sh" GOCACHE=/g/cache GOMODCACHE=/g/mod GOFLAGS=-trimpath GOPROXY=off GOTOOLCHAIN=local
has_go_cache_args "$(argv_lines)"
```

```text
mutant cmp rc=1, stub rc=0, arm (a) predicate rc=1
shell_environment_policy.set.GOMODCACHE="/g/mod"
GOCACHE argv line absent
```

The built-in mutation arm passed in both suite runs.

**Pending controller verification:** The 24-pass run outside the sandbox, the `.agents/` mirror comparison, `test_secrets_scope_dry_run.sh`, and `make test-launchd-drivers`.