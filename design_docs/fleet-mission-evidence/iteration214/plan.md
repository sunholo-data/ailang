# Fleet 214 · FLEET-I214-QUORUM-CONTENT-FREE

World 594 filed `quorum:content-free-reject:gemini-4-neon`. Give a seated reviewer one budgeted chance to replace a one-word response with a usable vote. Keep substantive vetoes and name every remaining absence.

Allow one day for an estimated 360 changed lines including tests and contingency. The comparable salvage change added 490 Go lines (`git show --format= --numstat 514ca3bc3 -- internal/mission/quorum`). Registry reuse is **none** for all milestones. This work uses existing Go internals, test doubles and operator docs. No package or language capability is involved.

## Reproduction and source map

Run from the root in zsh. Bracketed keys below refer to these inspection commands. Bank counts are a snapshot, so use deterministic local stubs in tests.

```sh
git rev-parse --short=9 HEAD  # 3086e9ccc
Q=./internal/ops/mission/quorum
# B1
jq -s 'def n:gsub("^\\s+|\\s+$";"")|length; [.[]|.reviewers[]?|select(.present)|.result] | [length,(map([(.strongest_objection|n),.verdict])|sort[:6]),(map(select((.strongest_objection|n)>=40 and .verdict=="reject")|.strongest_objection|n)|min),(map(select((.strongest_objection|n)>=40)|.catch|n)|min)]' ~/.ailang/state/mission-quorum{,-world}/*.json ~/dev/sunholo-data/ailang{,-world,-motoko}/.ailang/state/mission-quorum/*.json
# B2
jq -c '[.iso_ts,.synthesis.absent_reviewers, (.reviewers|length),(.reviewers[]|select(.model=="gemini-4-neon")|.present,.tokens_out,.result),(.synthesis.blocking_objections|map(.[0:26]))]' ~/.ailang/state/mission-quorum-world/w-schedule-blocked-reason-and-profile-reload-2026-12-22*.json
# C1
sed -n '35,61p;129,167p' "$Q/reviewer.go" && sed -n '108,141p' "$Q/escalate_test.go"
# C2
sed -n '46,185p' "$Q/run.go" && tail -26 "$Q/salvage.go"
tail -35 "$Q/codex_reviewer.go" && tail -42 "$Q/claude_reviewer.go" && tail -44 "$Q/agentic_caller.go"
# C3
sed -n '113,162p' "$Q/seating.go" && sed -n '78,97p;141,210p' "$Q/quorum.go"
sed -n '43,93p' "$Q/tier2.go" && sed -n '92,104p;145,158p' "$Q/artifact.go"
# C4
sed -n '90,105p;193,210p' cmd/ailang/design_quorum.go && tail -17 cmd/ailang/design_quorum_codex_seat.go
sed -n '48,64p' cmd/ailang/design_review.go && sed -n '11,29p;41,58p' "$Q/run.go" && sed -n '42,80p' "$Q/call.go"
# F
rg -n 'func Test|strongest_objection|StrongestObjection|passVerdictJSON|salvageValidPass|validPass|codexVerdictStream|func stub|type stub' "$Q" -g '*test.go'
rg -n 'ParseReviewResult\(|ValidateReviewResult\(' -g '*.go'
# Cross-check the lengths listed in the fixture table below
python3 -B - <<'PY'
import pathlib, re
table = pathlib.Path("design_docs/fleet-mission-evidence/iteration214/plan.md").read_text().rsplit('| File and original lines', 1)[1].split('\n\n')[0]
valid = set(re.findall(r'\b\w+_test\.go:\d+', table)) | {"reviewer_test.go:44"}
for f in sorted(pathlib.Path("internal/ops/mission/quorum").glob("*test.go")):
    for i, line in enumerate(f.read_text().splitlines(), 1):
        m = re.search(r'(?:strongest_objection"|StrongestObjection):\s*"([^"]+)"', line.replace(r'\"', '"'))
        if m and f"{f.name}:{i}" in valid:
            print(f"{f.name}:{i}", len(m[1].strip()), m[1][:32])
            valid.remove(f"{f.name}:{i}")
assert not valid, valid
PY
# D
sed -n '275,287p' .claude/skills/mission-control/resources/gate-2-pick.md
head -26 tools/launchd/sync-agents-skills.sh && cat changelogs/unreleased/README.md
```

[B1] Of 1,146 present results, trimmed objections start at 4, 4 (rejects), then 130, 177, 195, 216 (passes). Excluding the two incidents, minimum reject is 219 and minimum catch is 40.

[B2] Both rounds show three reviewers, no absences and a present 55-output-token Gemini reject repeating “Oops” or “Wait” in all three text fields. Both also have Claude and Codex blockers. Removing Gemini alone would leave both rounds blocked.

[C4] Keep CLI, pool, selection, seat count, order, vendor rules, quotas, model rows and default cap untouched. No edits under `cmd/ailang/`. Paths below are relative to `$Q` unless qualified.

## M1_CLASSIFY · morning · 150 lines (105 tests, 45 implementation)

Write the following tests first in new `content_free_test.go`. Start with observable outcomes so the old code fails on presence. Add sentinel assertions once the error is declared.

- TST-CF-01 `TestContentFreeBoundary` exercises both `ParseReviewResult` and `ValidateReviewResult` for pass and reject. Surround 39 and 40 multibyte runes with Unicode whitespace. At 39 require a nil parse result and `errors.Is(err, ErrContentFree)`. At 40 require success. Kills byte counting, missing trim, reject-only checks and inclusive cutoff.
- TST-CF-02 `TestContentFreeContract` keeps blank objection, empty catch even with short objection, unknown verdict and broken JSON ordinary errors. A 40-rune objection with one-character catch and omitted, null, empty or short fix succeeds. Kills gate reordering and fix/catch length tests.
- TST-CF-03 `TestContentFreeReviewerPaths` feeds both incident rejects and a short pass through [F] `stubCaller` + `cheapModel`, `stubCodex` stream, `stubClaude` envelope and `stubAgenticRunner`. Assert quoted verdict and objection, exact usage, Present=false, AbsentReason=content_free and nil Result and Salvaged. Include an API length finish. Kills a missed path, overwritten diagnostic or salvage veto. Run serially because subscription stubs swap globals [F].
- TST-CF-04 `TestContentFreeInvalidControls` feeds malformed reject F2 through the same paths. Expect invalid, preserved Tier-1 salvage and no agentic salvage. Kills global salvage suppression or newly salvaging Tier 2 [C2,F].


[C1] In `reviewer.go`, add `minObjectionRunes = 40` with [B1] numbers and the `ErrContentFree` sentinel via `errors.New`. Update field and validator comments. After existing verdict, blank objection and blank catch checks in `ValidateReviewResult`, wrap the sentinel with `%w` and quote received verdict and objection with `%q` when `utf8.RuneCountInString(strings.TrimSpace(r.StrongestObjection)) < minObjectionRunes`. `ParseReviewResult` already propagates validation errors. Leave schema and optional fix semantics intact.

[C2] In `run.go`, document and add `ReasonContentFree = "content_free"` and shared `recordContentFree(out, err) bool`. On `errors.Is` match set reason and Err, clear Present, Result and Salvaged, preserve usage and identity, return true. On mismatch leave outcome untouched.

[C2] Return early on that helper at each inner parse error in `run.go:runReviewerWith`, `codex_reviewer.go:RunCodexSubscriptionReviewer`, `claude_reviewer.go:RunClaudeSubscriptionReviewer` and `agentic_caller.go:RunAgenticReviewer`. Keep transport and budget checks before parsing. Preserve existing invalid paths including API truncation diagnostics. Leave `salvage.go:recordInvalid` untouched because [C3] `foldAbsent` vetoes any salvaged reject.

### Fixture edits before turning on the check [F,C1,C2]

Change only the objection in these 13 valid definitions. R = “The cited file is missing so the premise cannot be verified.” P = “The budget estimate still needs a check on a larger document.” Preserve all escaping and fix variants.

| File and original lines | Test or fixture and edit |
|---|---|
| reviewer_test.go:104 | TestParseReviewResult_NullProposedFixPreservesContract → R |
| reviewer_test.go:115 | TestParseReviewResult_StripsCodeFences → “The public name could be confused with the existing parser.” |
| reviewer_test.go:162, reviewer_test.go:284 | TestRunReviewerWith_ValidVerdict and TestRunReviewerWith_DefaultCapAdmitsAstraOnAWorldSizedDoc → P |
| escalate_test.go:112, escalate_test.go:116 | TestProposedFix_OptionalNotValidated → identical R in both |
| escalate_test.go:126, escalate_test.go:136 | TestProposedFix_ParsesFromJSON → identical “The cited foo.go lacks BarFunc so premise X is unverified.” |
| claude_reviewer_test.go:23, codex_reviewer_test.go:26 | Both ParsesVerdictAndTokens tests → R inside the envelope and stream |
| cap_hit_test.go:20 | validPass → P for TestRunReviewerWith_CapHit at line 82 |
| salvage_test.go:192 | salvageValidPass → P for TestSalvageProduction at lines 223 and 240 |
| tokens_test.go:28 | passVerdictJSON → P for TestTextTierRecordsProviderTokens and TestAgenticTierRecordsExecutorTokens at lines 37 and 71 |

[F,C1–C3] Keep reviewer_test.go:44 (exactly 40). Keep reviewer_test.go:129–132,189 and agentic_caller_test.go:88 as invalid controls. Keep agentic_caller_test.go:63 (“none”) to demonstrate budget precedence. Leave cap_hit_test.go:18, reviewer_test.go:212 and salvage_test.go:15–17,102,104–105,115–116,193 malformed or scanner-only. The legacy artifact at salvage_test.go:283 and direct outcomes at quorum_test.go:28 and seating_test.go:84 bypass validation.

## M2_SEATED_RETRY · afternoon after M1 · 200 lines (150 tests, 50 implementation)

Write new `seating_retry_test.go` first. Use a mutex-protected per-model sequence runner returning fresh outcomes. Check per-seat order and call counts independently of goroutine scheduling [C3].

- TST-CF-05 `TestContentFreeRetryMatrix` covers every row below, unchanged model/path/body, one JSON reviewer per seat, retry metadata even on success, and unequal nonzero costs and token pairs in reviewer and synthesis totals. Kills recursive retries, retry on invalid, discarded usage, duplicate votes and stale errors.
- TST-CF-06 `TestContentFreeRetryBudget` checks explicit $0.20 minus $0.07, nonpositive initial cap resolving to $0.30, exact exhaustion, overspend, zero-cost subscriptions and actual `runReviewerWith` preflight refusal with positive remainder below estimate. Assert refused stub never invoked and the final reason stays content_free. Kills full-cap reuse, default reset and masking as budget.
- TST-CF-07 `TestContentFreeRefillAndVeto` runs Oops → Wait via `runReviewerWith` with passing peers and a passing reserve. Require one named absence without salvage and proceed. Replace Wait with F2 and require refill plus a salvaged veto. Also keep a peer reject blocking. Kills presence leakage, accidental veto and lost real veto.
- TST-CF-08 `TestContentFreeSeatCoverage` exercises recovery without refill, retry on reserve and recalled vendor with tier retained, refused model never called, all short passes with controller pass still blocked, and direct `RunQuorum` single call. Kills primary-only wrapping, retry outside seating and counting absences as signal.


[C3,C4] In `seating.go:RunSeatedQuorum` wrap the original injected runner once via new `withContentFreeRetry` before `RunQuorum` and both `runParallel` sites. Call the original router again, including quota checks. Never recurse. Leave direct `RunReviewer`, unseated `RunQuorum` and `RunTier2` single-shot. Preserve refused entries, reserve order, recall and final `synthesize`.

[C2,C4] For initial cap ≤ 0 use `DefaultMaxCostUSD` once. Retry only an absent content_free with positive remainder, passing exactly effective cap minus A.CostUSD. Never pass zero or negative remainder because `RunReviewer` restores the default. Each replacement gets its own full cap.

[C2,C3] Add `Retried bool` and `FirstError string` to `run.go:ReviewerOutcome` as `retried,omitempty` and `first_error,omitempty`. Set both only when the second runner invocation occurs, including preflight refusal. Keep first quoted diagnosis in FirstError. Copy B as final outcome except on budget refusal, where A remains absent with B's refusal appended to Err. Append exhaustion detail on skip. Keep successful Err empty.

A and B denote first and second runner outcomes. Usage adds CostUSD, TokensIn and TokensOut once each, including billed failures. Veto describes only this seat [C3].

| A | B | Final vote or absence reason | Veto | Usage | Retried |
|---|---|---|---|---|---|
| Anything except content_free | skipped | unchanged | original | A | no |
| content_free | skipped, remainder ≤ 0 | content_free | no | A | no |
| content_free | present pass / reject | present B | reject only | A+B | yes |
| content_free | content_free | content_free, B diagnosis | no | A+B | yes |
| content_free | budget refusal | content_free | no | A+B (normally B zero) | yes |
| content_free | invalid with salvaged reject | invalid, retain salvage | yes | A+B | yes |
| content_free | invalid with pass or no salvage | invalid, retain audit | no | A+B | yes |
| content_free | other absence including quota | B reason and error | no | A+B | yes |

Risks [B1,C2–C4] include a concise real objection below 40, verbose filler above it and one extra call's latency. The API cap gates estimated spend only. Actual usage can exceed the estimate. Record it in full, never clamp it or alter model limits. Subscription calls consume quota even at zero USD.

## M3_GUIDANCE · end of day after M2 · 10 lines

[D] Add one bullet beside `invalid` in `.claude/skills/mission-control/resources/gate-2-pick.md` only. Suggested wording follows.

- For `content_free`, the quorum already retried once when budget allowed and used the reserve if available. Quote `<model> absent (content_free)` and do not re-run.

[D] Controller owns the `.agents` mirror via `tools/launchd/sync-agents-skills.sh`. Add `changelogs/unreleased/2026-12-22-quorum-content-free-verdict.md` opening with `### Fixed — Design quorum retries content-free verdicts (2026-12-22)`. Explain the threshold, retry, reserve and preserved vetoes. Link this plan.

## Acceptance and measured baseline at 3086e9ccc

Use [C1–C4,F,D] to review scope and the bullet. Baseline used Go 1.26.12 with a worktree-local home, temp directory and build cache. Execute from root with Q as above.

| Command | Baseline | Required after implementation |
|---|---|---|
| `go test -count=1 -v -run '^TestContentFree' "$Q"` | No tests to run | See all eight named tests execute and pass after first reproducing the bug |
| `go test -count=1 "$Q"` | PASS | PASS including old fixtures, invalid salvage, truncation and zero signal |
| `go test -race -count=1 "$Q"` | PASS | PASS without races |
| `gofmt -l "$Q"/*.go` and `git diff --check` | Both clean | Both clean |
| `make VERSION=3086e9ccc check-changelog check-file-sizes` | PASS, 3 fragments and 5,170 Go files | PASS including new files |
| `make VERSION=3086e9ccc TEST_CHANGED_BASE=HEAD test-changed` | No changed Go packages, make exit 2 during test-core from socket failures in effects, effects/testctx and pipeline | Socket failures are UNINFORMATIVE UNDER SANDBOX. Require green in socket-capable CI and investigate any other failure |
