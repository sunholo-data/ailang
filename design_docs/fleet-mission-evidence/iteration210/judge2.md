Score: 88/100. PASS. RESOLVE: yes, 78% confidence.

## Verified
- env -i clean runs: test_agy_directive 23/0, test_agy_lane ALL PASS, test_agents_skills_sync 7/0. bash -n ok on 3 scripts.
- .claude and .agents gate-3-route.md are byte-identical (diff clean).
- Round-1 fixtures D01/D02/D10/D18 still pass with the same pinned output.
- Diff since c1ce6e963 is exactly 4 files (helper, suite, two gate-3 copies), as listed. Slot clean afterwards (cmp restore + empty status).

## Round-1 findings
| Finding | Status | Evidence |
|---|---|---|
| F1 `../` traversal | CLOSED for leading `../` tokens; residual gap `./../x`, `a/../../x`, bare `..` (see N-A) | `../../etc/passwd`, quoted, `x=../..`, `../out/x`, `../ws/sub/../..` flagged; `../ws/a` and `../home/.ailang/.../tmp/x` pass |
| F2 file://, $(pwd), ~user | OPEN-acceptable | `file:///etc/passwd` and `file://../..` rc=0 still; lint is a heuristic with the preamble as backstop. Should be documented |
| F3 M12 / M9 | CLOSED | M12 -> D20 fails; M9 -> D21 fails (22/1 each, re-run by me) |
| F4 lint-before-launch unenforced | OPEN-acceptable | recipe-level control only; out of scope (no internal/ change) |
| F5 go env download | CLOSED in code, untested | GOTOOLCHAIN=local present; my mutant N6 (remove it) survives, 23/0 |
| F6 cache roots divergence | OPEN-acceptable | unusual GOPATH only |

## Mutation drills
| Mutant | Result |
|---|---|
| M12 drop `:(?!//)` | killed (D20) |
| M9 drop `..` check on allow-exec | killed (D21) |
| N1 normpath instead of realpath | killed (D12, D22) |
| N2 join against tmp instead of ws | killed (D23) |
| N3 remove `../` token alternative | killed (D22) |
| N4 startswith(r) without `/` | killed (D12) |
| N5 disable `../` branch | killed (D23) |
| N6 remove GOTOOLCHAIN=local | SURVIVES |

## New findings
| ID | Finding | Class |
|---|---|---|
| N-A | `./../etc/x`, `dir/../../etc/x`, `cd ..`, bare `..` are not tokenised, so exit 0 (the `../` alternative needs a delimiter before it). Same family as F1, narrower. | NON-BLOCKING |
| N-B | `file://` forms pass (F2) | NON-BLOCKING |
| N-C | No arm for GOTOOLCHAIN=local (N6 survives) | NON-BLOCKING |
| N-D | Backslash/Windows forms not parsed; irrelevant on macOS | NON-BLOCKING |
| N-E | No false positive on URL `https://x/../y` or prose `a/../b`; a trailing `../` or `..` before a period gets flagged or trimmed (`../foo.` -> `../foo`), which is safe. | none |
