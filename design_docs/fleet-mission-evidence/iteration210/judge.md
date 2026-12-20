# Judge report, fleet iter 210 (slot judge-1 @ c1ce6e963, base 80447e000)

Score: 86/100. PASS. RESOLVE: yes, 60% confidence.

## Verified
- Clean env (env -i, /bin/bash 3.2.57): test_agy_directive.sh 19/19 rc=0; test_agy_lane.sh ALL PASS (new arm 6 included) rc=0; test_agents_skills_sync.sh 7/7. `bash -n` OK on the helper and suite. No bash-4 constructs seen (the empty-array guard `${ack[@]+"${ack[@]}"}` is the 3.2-safe form).
- Diff matches the stated list. No `internal/` change. No routing, lane order, ration or billing edit, so it is not a policy-class change. The only env-file touch is prose in the recipe.
- lint on the real fixtures: iter-194 flags `/tmp` (twice) and the stapledon runtime/bin path. iter-193 flags only `<stapledon>/runtime/bin/ailang`. The refused registry file is never named in the iter-193 directive; the agent derived it from the pinned binary at run time. So 193 is covered by the preamble (a request, not a mechanism) plus the exec-path forcing function (lint exits 3 until `--allow-exec` is added deliberately), not by lint. That is the honest ceiling without touching `internal/`.
- My adversarial directives. Flagged: `/etc/hosts`, quoted paths, `dir=/etc`, `$TMPDIR/../../etc`, `~/x`, `$HOME/x`, `/Users/x`, `file:/etc/passwd`, `[md](/etc/p)`, `--out=/etc/z`, `2>/etc/w`, `/dev/null`, `/var/folders`, `/private/tmp`, trailing-dot path, `:line` suffix, sibling prefix `ws-other`, symlink inside the workspace, and `/ws/../ws`. Rc contract is 0/3/2 (bogus flag 2, relative `--allow-exec` 2, missing file 2, bad subcommand 2).
- Preamble TMPDIR: `<AILANG_AGY_HOME_ROOT or $HOME/.ailang/state/agy>/<subscription|apikey>/tmp/` with `api/` giving apikey. This matches route.go (`t.tmp = home/tmp`, `TMPDIR=<tmp>/`) and probe A's printed value. Sentences are consistent with probes A to E: they say the shell is sandboxed, never to shell-read outside paths, and that file tools work only inside the allowed roots. Execute-by-absolute-path is allowed (only the iter-193 run supports that, no dedicated probe).
- Recipe: valid bash. It lints the raw directive before prepend, runs `|| exit $?`, checks size, closes stdin (`< /dev/null`), and bounds the run with a `date +%s` deadline plus kill and kill -9. arm 6 pins the order helper < lint < preamble < body < launch < `--json "$PROMPT"`. The soft-deny diagnosis now matches route.go: allow-all commands in a sandbox, so a file-tool call outside the roots is soft-denied, and a shell call just prints `Operation not permitted`. The old "refused a shell command its allowlist lacks" was stale and is rightly replaced. "Heads the default executor FALLBACK" is true in mission-stapledon.env:15 and mission-world.env:153 (world has Opus ahead of it with codex dry, as the env prose says). The old `not in any chain yet` and `Not an evaluator yet` claims were replaced. The evaluator point still holds via the retained test_evaluator_skill_lane reference. I found nothing true that was lost.
- Python: `python3 -I -B -S` with only stdlib `os`/`re`/`sys`. /opt/homebrew/bin/python3 exists on this rig. CI job `launchd-drivers` runs on `macos-latest` (bash 3.2). Those runners ship python3, and the suite needs no Go. Acceptable. The helper calls `go env` only when go is on PATH.
- Slot restored: `git status --porcelain` empty; helper cmp'd identical to the saved original.

## Mutation table (helper mutated in place, suite rerun)
| id | mutant | result |
|---|---|---|
| M1 | realpath on candidate to normpath (symlink escape) | killed (D12) |
| M2 | startswith(root) with no "/" (sibling prefix) | killed (D12) |
| M3 | drop $TMPDIR expansion | killed (9 arms) |
| M4 | --allow-exec as prefix match | killed (D09) |
| M5 | findings rc 3 to 1 | killed (12 arms) |
| M6 | no trailing .!? strip | killed (D11, D19) |
| M7 | api/ model routed to subscription | killed (D06) |
| M8 | drop GOMODCACHE root | killed (D04, D08, D13) |
| M9 | allow-exec match permitted with ".." component | SURVIVED (no test) |
| M10 | allow ".." in expanded candidate | killed (D12) |
| M11 | add literal "/tmp" root unresolved | SURVIVED (equivalent: realpath gives /private/tmp, never matches) |
| M11b | add physical("/tmp") root | killed (5 arms) |
| M12 | drop the `:` token prefix (PATH=a:/etc/x form) | SURVIVED (no test) |
| M13 | drop backtick delimiter | killed (D05) |
| M14 | strip ~/$ from printed path | killed (D11) |
| M15 | accept agy: model prefix | killed (16 arms) |
| M16 | corrupt preamble scratch sentence | killed (D08) |
| M17 | ignore allow-exec entirely | killed (D01, D02, D05...) |

Real survivors: M9 and M12, two untested branches. M11 is an equivalent mutant.

## Findings
| id | severity | evidence | suggested fix |
|---|---|---|---|
| F1 | NON-BLOCKING | Relative traversal `../../etc/passwd` or `../sibling/x` exits 0. D03 also deliberately passes relative paths. The agent shell starts in the workspace, so `..` escapes are plausible. | Flag any token containing a `..` component, and add a D-arm. |
| F2 | NON-BLOCKING | `file:///etc/passwd` exits 0 (the `:(?!//)` exclusion exists to skip URLs). `$(pwd)/..`, `~user/` and `${TMPDIR}x/` forms are also not parsed. | Treat `file://` as a path prefix; document the rest as out of scope. |
| F3 | NON-BLOCKING | Mutants M12 (`:`-joined PATH-list token) and M9 (`..` in an allow-exec entry) survive. Both are branches the suite never exercises. | Add arms: `PATH=/a:/etc/x` must flag `/etc/x`, and `--allow-exec` equal to `$bin/..`-style paths must not exempt. |
| F4 | NON-BLOCKING | The fix is a recipe the controller follows plus a prompt preamble. Nothing in the driver enforces lint-before-launch; arm 6 only checks the markdown order. iter-193's actual refused read is covered only probabilistically (preamble text). | Accept for now. Re-measure on the next real agy run, and consider a driver-side guard in a later sprint. |
| F5 | NON-BLOCKING | `go env` in a fresh HOME can print `go: downloading go1.26.6` to stderr (seen once). It is harmless, but it could add latency or network use in launchd. | Optional: prefer the GOCACHE/GOMODCACHE env or pass GOTOOLCHAIN=local. |
| F6 | NON-BLOCKING | The helper's cache roots come from `go env`, while route.go uses the GOCACHE/GOMODCACHE env, else `UserCacheDir/go-build`, else `$GOPATH[0]/pkg/mod`. They can diverge under an unusual GOPATH. The preamble printed `~/.cache/ailang-mission-go`. | Fine on the rig; note it in the recipe if the rig's Go env changes. |

RESOLVE rationale: iter-194 (explicit `/tmp` write) is mechanically caught and the preamble redirects scratch to `$TMPDIR`. iter-193 (an inferred read of the pinned runtime's registry) is reduced, not eliminated. The preamble forbids it, lint forces an explicit execute-only acknowledgement, and the recipe tells staging to copy inputs inside the workspace. The remaining risk is a model ignoring the preamble, which is why confidence is 60% and not higher.
