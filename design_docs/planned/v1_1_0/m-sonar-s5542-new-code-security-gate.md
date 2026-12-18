# SonarCloud New-Code Security Gate Regression — go:S5542 at crypto_rsa.go:238

**Status**: Planned (design-only investigation; no triage action taken)
**Target**: v1.1.0 (gate regression introduced by Wave 4, commit d80232125)
**Priority**: P0 (High) — the `dev` branch quality gate is red on every push
**Estimated**: 0.5 day (after approval: one known_fp_rules.md row + one triage API call + verification)
**Dependencies**: None

## Axiom Compliance

This is a triage/governance design, not a language or runtime feature; most axioms are
unaffected (0).

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | No execution-semantics change |
| A2: Replayability | 0 | No trace impact |
| A3: Effect Legibility | 0 | No effect surface change |
| A4: Explicit Authority | +1 | The security-adjacent decision is made explicit, audited in `known_fp_rules.md`, and reserved for a human approver — no silent suppression |
| A5: Bounded Verification | 0 | No verification-surface change |
| A6: Safe Concurrency | 0 | No concurrency change |
| A7: Machines First | 0 | No language/prompt surface change |
| A8: Minimal Syntax | 0 | No syntax change |
| A9: Cost Visibility | 0 | No runtime cost change |
| A10: Composability | 0 | No module surface change |
| A11: Structured Failure | 0 | No error-surface change |
| A12: System Boundary | +1 | Findings, verdicts, and audit trail live in the designated boundary file (`known_fp_rules.md`) rather than inline code pragmas (`NOSONAR`) |

**Net Score: +2** → **Decision: Move forward** (pending human approval, which is the point of this doc)

Hard-violation check: A1/A3/A4/A7 all non-negative — no automatic rejection.

## Problem Statement

The `dev` SonarCloud quality gate condition **Security Rating on New Code** regressed
from **A** (pass) to **D** (fail) between commits `e87e0c8b5` and `d80232125`, and it is
still failing at `898853dc9` (current `origin/dev`). Because `new_security_rating` is a
gate condition, every subsequent "SonarCloud Code Analysis" check-run on `dev` fails.

The GitHub check-runs carry **zero annotations** (verified below), so the failure is
invisible from the GitHub UI alone. This doc identifies the exact Sonar finding behind
the gate from authorized reports (SonarCloud public Web API via the
`sonarcloud-triage` skill's read-only scripts, the GitHub check-runs API, and repository
files), and proposes a narrow remediation and verification plan. **This is a proposal
only — no triage, suppression, or code change has been performed.**

### Evidence chain (all from authorized, public sources)

**1. The regression point is exactly commit d80232125** (GitHub check-runs API, repo
`sunholo-data/ailang`, read-only with this session's repo credential):

| Commit | SonarCloud Code Analysis check-run | Result |
|---|---|---|
| `e87e0c8b5` | 154206892212 (2026-12-17T09:47:06Z) | **success** |
| `d80232125` | [154215908070](https://github.com/sunholo-data/ailang/runs/154215908070) (2026-12-17T10:01:40Z) | **failure** — "Quality Gate failed", `annotations_count: 0` |
| `898853dc9` | [154633144878](https://github.com/sunholo-data/ailang/runs/154633144878) (2026-12-17T20:06:47Z) | **failure** — "Quality Gate failed", `annotations_count: 0` |

`git log` shows `d80232125`'s parent is exactly `e87e0c8b5`, so the regression is
introduced by that single commit: PR #2818, *"feat(v1.1.0): Wave 4 — SMT list/string
verify, SigV4/token-source, std/args, fromCharCode, JWKS, & 8.8x typecheck perf"*.

**2. Current gate state** (`sonarcloud-triage` `scripts/gate_status.sh`, public read —
analysis dated 2026-12-17T20:06:47Z, matching the 898853dc9 run):

```
  FAIL   new_security_rating                      GT            1          4
```

New-code period is `previous_version`; project version is **v1.0.2** (tag created
2026-12-16), so "new code" = changes since the v1.0.2 tag.

**3. Exactly one open vulnerability lies in the new-code period**
(`issues/search?sinceLeakPeriod=true&types=VULNERABILITY` — total: **1**; resolved
new-code vulnerabilities: **0**):

| Severity | Location | Rule | Key | Created |
|---|---|---|---|---|
| CRITICAL | `internal/builtins/crypto_rsa.go:238` | `go:S5542` — "Use a secure mode and padding scheme for this encryption algorithm." | `AaKDdeizJB4vazZy8Wek` | 2026-12-17T09:46:45Z |

The creation timestamp is byte-identical to commit `d80232125`'s author date
(2026-12-17 10:46:45 +0100). The flagged line (verified in the working tree; the file is
unchanged since d80232125):

```go
// internal/builtins/crypto_rsa.go:238 — rsaVerifyJWKImpl, the _crypto_rsa_verify_jwk builtin
if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigVal.Value); err != nil {
```

This is the JWK-based RS256 JWT verification builtin added by Wave 4 (sub-PR #2818
bullet: *"feat(crypto,jwt): add RS256 JWKS verification (#2789)"* — 143 lines added to
`crypto_rsa.go` in d80232125).

**4. All five open vulnerabilities (project-wide), only one of which is new code:**

| Severity | Location | Rule | Created | In new-code period? |
|---|---|---|---|---|
| CRITICAL | `internal/builtins/crypto_rsa.go:238` | `go:S5542` | 2026-12-17 | **YES — sole driver of the D** |
| CRITICAL | `internal/executor/ghapp.go:188` | `go:S5542` | 2026-12-02 | no |
| BLOCKER | `internal/apiserver/docs_tools_smoke_test.go:80` | `gosecurity:S2083` (path traversal) | 2026-11-16 | no |
| MAJOR | `internal/pkg/registry_fetch.go:117` | `go:S2612` | 2026-12-02 | no |
| MAJOR | `internal/coordinator/daemon_github.go:119` | `gosecurity:S6350` | 2026-03-08 | no |

The pre-existing BLOCKER (S2083, old code) is why **overall** Security = E; it does not
affect the new-code gate. New-code security hotspots are 100% reviewed (PASS), so
hotspots play no role. Rating mapping is the observed Sonar behaviour on this project:
new code with exactly one CRITICAL vulnerability → `new_security_rating = 4` (D);
overall with one BLOCKER → 5 (E).

**5. This rule already has a standing, audited per-site verdict in this repo.** The
Sonar history for `go:S5542` in this project has exactly three issues ever:

| Location | Status | Notes |
|---|---|---|
| `internal/builtins/crypto_rsa.go:93` | **RESOLVED** (false positive, 2026-11-12) | the original `_crypto_rsa_verify` builtin (M-STDLIB-CRYPTO-JWT) |
| `internal/executor/ghapp.go:188` | OPEN | old code |
| `internal/builtins/crypto_rsa.go:238` | OPEN | **the new-code finding behind this gate** |

The standing verdict (`.agents/skills/sonarcloud-triage/resources/known_fp_rules.md`,
line 33 — the file that is the repo's source of truth for triage decisions):

> `go:S5542` | `internal/builtins/crypto_rsa.go:89` | **False Positive** | PKCS1v15
> used for signature verification only (required for RS256 JWT interop), not encryption.

`rsaVerifyJWKImpl` at line 238 is the same operation on JWK-supplied keys
(`parseRSAPublicKeyFromJWK` → `rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, …)`), i.e. a
second site of the already-ruled pattern, not a new pattern.

### Impact

- Every push to `dev` fails the "SonarCloud Code Analysis" check (2 consecutive red
  runs confirmed at d80232125 and 898853dc9), masking any future real gate regressions.
- Zero GitHub annotations means a human scanning PR checks sees "Quality Gate failed"
  with no pointer to the cause.

## Goals

**Primary Goal:** Return the `new_security_rating` gate condition to A (1) on `dev`
with a minimal, audited action, without blanket rule suppression and without changing
Wave 4's shipped RS256 semantics.

**Success Metrics:**
- `gate_status.sh` shows `new_security_rating … PASS … 1` (A).
- Open new-code vulnerabilities (`sinceLeakPeriod=true`) = 0.
- The next "SonarCloud Code Analysis" check-run on `dev` is green.
- The 4 pre-existing old-code findings remain untouched (no silent triage).
- The triage decision is recorded in `known_fp_rules.md` before the issue is touched.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Extend the standing `go:S5542` signature-verification FP verdict to `crypto_rsa.go:238` (Option A) vs. change code (Option B) | Determines whether shipped RS256 semantics are kept; it is a security-adjacent judgement, not an implementer detail | **human** | design (before any action) | low |
| Scope: fix only the new-code finding now; defer `ghapp.go:188`, `S2083`, `S2612`, `S6350` to separate decisions | Prevents bundling four unrelated security judgements into one gate fix | human | design | low |
| Where the standing verdict lives: extend the existing row in `known_fp_rules.md` to list both `crypto_rsa.go` sites | `known_fp_rules.md` is the audited source of truth; the guardrail requires the row to exist before marking | human (ratify) / agent (wording) | design | low |

### Design Freeze

Before any triage action begins, a human must have approved:

- [ ] Option A (per-issue false-positive triage with audit comment) is selected over
      Option B (code change) — this doc does not decide it.
- [ ] The four old-code findings are explicitly deferred (not triaged in the same action).

## Solution Design

### Overview

No inference of exposure is made anywhere in this doc: it records what the rule flags,
what the code does, the existing standing verdict for the identical pattern, and hands
the security judgement to the approver. The finding is `rsa.VerifyPKCS1v15` used for
**signature verification** in an RS256 JWT-verification builtin. Sonar rule `go:S5542` ("Encryption algorithms should be used with secure mode and padding
scheme" — CWE-327/CWE-780) is written against insecure cipher modes/padding **for encryption**;
the already-triaged sibling site at line 93 was ruled false positive on the grounds that
PKCS#1 v1.5 is the padding RS256 mandates for verification.

### Options considered

**Option A — extend the existing standing per-site verdict to the new site (recommended).**
Governed, audited, per-issue (not rule-wide) triage:
1. Update the `known_fp_rules.md` row for `go:S5542` to list both sites
   (`crypto_rsa.go:93` and `crypto_rsa.go:238`, the `_crypto_rsa_verify_jwk` builtin),
   with the same verdict and comment. (Guardrail: the row must exist **before** acting.)
2. Run `mark_fp.sh AaKDdeizJB4vazZy8Wek "PKCS1v15 used for signature verification only (required for RS256 JWT interop), not encryption."`
   — the same comment already used for the line-93 issue, giving a like-for-like audit trail.
3. Re-check the gate (see Verification Plan).

This is not rule suppression: the rule stays active, any future `S5542` finding (e.g. a
genuine `EncryptPKCS1v15` or a new file) still raises and still fails the gate; only this
issue, with a justification comment, is transitioned. It matches the repo's documented
doctrine ("fix exclusions rather than mark Safe when config is wrong; consult
known_fp_rules.md first").

**Option B — code change (rejected as a fix; out of scope).** RS256 is defined as
RSASSA-PKCS1-v1_5 signature with SHA-256 (RFC 7518 §3.3); there is no RS256-compatible
alternative padding for a verifier. `rsa.VerifyPSS` verifies PS256 (a different JWT
`alg`, RFC 7518 §3.5) and would silently reject every RS256 token — i.e. it removes the
feature, it does not fix the finding. Adding PS256 support would be a new feature
proposition, not part of a narrow gate remediation.

**Option C — `// NOSONAR` line suppression (rejected).** It suppresses without an audit
trail, hides future findings on that line, and bypasses the `known_fp_rules.md`
governance that exists precisely to record such decisions with review.

### Implementation Plan (post-approval only)

**Phase 1: Record the decision** (~15 min)
- [ ] Extend the `known_fp_rules.md` `go:S5542` row to name both `crypto_rsa.go` sites
      (and optionally update `triage_playbook.md`'s "PKCS1v15 in crypto_rsa.go:89"
      section to cover both lines).

**Phase 2: Triage the single issue** (~5 min)
- [ ] `mark_fp.sh AaKDdeizJB4vazZy8Wek "<standing comment>"` on a machine with `SONAR_PAT`
      exported (not this session — see Unavailable Evidence).

**Phase 3: Verify** (~10 min)
- [ ] Verification Plan below, in order.

### Files to Modify/Create

**Modified files:**
- `.agents/skills/sonarcloud-triage/resources/known_fp_rules.md` — extend the `go:S5542`
  row to cover the second site (~1 line).
- `.agents/skills/sonarcloud-triage/resources/triage_playbook.md` — mention both sites
  in the S5542 section (~2 lines).

No production code is modified under Option A. (Option B would modify
`internal/builtins/crypto_rsa.go`, but it is rejected above.)

## Verification Plan (post-approval)

1. `bash .agents/skills/sonarcloud-triage/scripts/gate_status.sh` → assert
   `new_security_rating` shows `PASS … 1` (A) and Overall gate is no longer red **on this
   condition** (overall Security stays E until the separate S2083 decision — see
   Non-Goals).
2. `curl` re-run of `issues/search?sinceLeakPeriod=true&types=VULNERABILITY` → total 0
   (read-only, no token).
3. Next push to `dev` (or the PR merge) → confirm the "SonarCloud Code Analysis"
   check-run concludes **success** (check-runs API or the run URL).
4. Re-run `fetch_issues.sh` → confirm the 4 old-code findings are still listed OPEN
   (nothing else was touched).
5. Confirm the Sonar issue `AaKDdeizJB4vazZy8Wek` shows status RESOLVED with the audit
   comment visible on its SonarCloud page.

## Success Criteria

- [ ] `gate_status.sh`: `new_security_rating` PASS with actual 1 (A)
- [ ] Open new-code vulnerabilities in the leak period: 0 (verified via `sinceLeakPeriod` query)
- [ ] "SonarCloud Code Analysis" check-run green on the next `dev` analysis
- [ ] `known_fp_rules.md` row updated **before** the issue was transitioned (diff order in the PR shows this)
- [ ] The 4 old-code vulnerabilities unchanged (still OPEN, keys `AaI16dZAyKJO7DXsr2Tj`, `AaHjbKUONOCcsyrCfuIv`, `AaI3kcYMtmdojELoBmtZ`, `AaGiD-54MyNo94SrqGza`)
- [ ] No change to `internal/` production code in the remediation PR

## Testing Strategy

Not applicable in the usual sense (no code change). The "tests" are the gate
verification commands above. Existing crypto tests are the regression guard if anyone
attempts Option B: `internal/builtins/crypto_rsa_jwk_test.go`,
`internal/runner/jwt_jwks_parity_test.go`, `internal/vm/crypto_jwks_parity_test.go`
(all added with the Wave 4 JWKS feature; the `test` check-run was green at
898853dc9).

## Unavailable Evidence (explicit)

The following could not be obtained in this session and is **not** claimed:

1. **`SONAR_PAT` is not set in this environment** — no authenticated (mutating) Sonar
   action was possible; all Sonar evidence above is unauthenticated public read. Any
   triage in Phase 2 must run on a machine with the PAT exported.
2. **SonarCloud `measures/history` API returned 404** — no per-analysis time series of
   `new_security_rating` could be retrieved. The A→D transition is established instead
   from (a) the check-run conclusions at the three named commits and (b) the current
   live gate state; the exact per-run condition payload of runs 154215908070 /
   154633144878 was not independently retrieved (both check-runs carry only the title
   "Quality Gate failed" and `annotations_count: 0`).
3. **Sonar's internal rating formula was not retrieved** — the mapping
   "one CRITICAL on new code → D / one BLOCKER overall → E" is empirically observed on
   this project's live gate, not asserted from Sonar documentation.
4. **No exposure assessment** — this doc does not assert the flagged call is
   exploitable or benign. That judgement is deferred to the approver and rests on the
   existing standing verdict for the identical pattern (plus any review they direct).
5. **RFC texts were not fetched byte-for-byte in this session** — RFC 7518 §3.3/§3.5 are
   cited as normative identifiers only (public standards), not as scanned evidence.

## Non-Goals

**Not attempted here:**
- **Triage of `ghapp.go:188` (`SignPKCS1v15` for GitHub App JWTs, OPEN CRITICAL, old
  code)** — does not affect this gate; same-rule-same-argument could apply, but it is a
  distinct signing (not verifying) site and needs its own decision.
- **Triage of the old-code BLOCKER `gosecurity:S2083`
  (`internal/apiserver/docs_tools_smoke_test.go:80`)** — drives overall Security = E, not
  the new-code gate; separate decision, and worth checking why a `*_test.go` file is in
  scan scope at all given `sonar-project.properties` excludes `**/*_test.go` from
  sources (it is likely classified as a test file via `sonar.test.inclusions`, which
  does not exempt it from issue detection).
- **Triage of the two old-code MAJORs** (`go:S2612` `registry_fetch.go:117`,
  `gosecurity:S6350` `daemon_github.go:119`).
- **Any rule-wide suppression, `NOSONAR`, gate-condition change, or new-code-period
  change.** The period setting (`previous_version`) is reported, not challenged.
- **Any code change to `internal/builtins/crypto_rsa.go` or stdlib semantics.**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| A reviewer reads Option A as "suppressing a security finding" | Med | The doc shows it is a per-issue transition with an audit comment, under the repo's standing-decision file, applying an already-recorded verdict for the identical pattern; the rule remains fully active for future sites. Final judgement is the approver's. |
| The line-238 site differs materially from the line-93 site (JWK-supplied key vs PEM-supplied key) and deserves independent review | Med | The JWK path adds strict key validation (`parseRSAPublicKeyFromJWK`: modulus size bounds, odd-modulus, exponent checks) — documented here for the approver; if they judge the sites materially distinct, they can require an independent review before extending the verdict. |
| Future contributors add a genuine `S5542` encryption finding and assume the rule is "ignored" | Low | The verdict is recorded per-site in `known_fp_rules.md`; any new site raises a fresh issue and fails the gate as usual. |
| Another new-code security finding lands on `dev` before triage, making the gate red again for a different reason | Low | Verification step 2 counts **all** new-code vulnerabilities, not just this one. |

## Related Documents

- [m-stdlib-crypto-jwt](../implemented/v0_10_0/m-stdlib-crypto-jwt.md) — the original
  RS256/PKCS1v15 verification feature (implemented v0.10.0) whose triaged sibling finding
  established the standing verdict.
- [m-stdlib-crypto-jwt-sprint-plan](../implemented/v0_10_0/m-stdlib-crypto-jwt-sprint-plan.md)
  — documents `rsa.VerifyPKCS1v15` with SHA-256 as the deliberate Go implementation for
  `verifyRS256`.
- `.agents/skills/sonarcloud-triage/SKILL.md` and
  `.agents/skills/sonarcloud-triage/resources/known_fp_rules.md` — the triage governance
  and the standing `go:S5542` verdict (line 33).
- `sonar-project.properties` — scan scope and exclusions context.

## References

- SonarCloud issue `AaKDdeizJB4vazZy8Wek`:
  `https://sonarcloud.io/project/issues?id=sunholo-data_ailang&issues=AaKDdeizJB4vazZy8Wek&openEditor=true`
  (public, unauthenticated read verified this session)
- Gate dashboard: `https://sonarcloud.io/dashboard?id=sunholo-data_ailang&branch=dev`
- Sonar rule: `go:S5542` — "Encryption algorithms should be used with secure mode and
  padding scheme" (type VULNERABILITY, default severity CRITICAL, CWE-327/CWE-780,
  OWASP Top 10 2021 A2 — verified via SonarCloud `rules/show` API this session)
- RFC 7518 §3.3 (RS256 = RSASSA-PKCS1-v1_5 with SHA-256), §3.5 (RSASSA-PSS / PS256)
- Commits: `e87e0c8b5` (gate A), `d80232125` (gate D, parent of which is e87e0c8b5),
  `898853dc9` (current dev, gate D)

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| 1 | d80232125's sole parent is e87e0c8b5 | `git show --format=%P d80232125` | Confirmed: `e87e0c8b5ac9deab9dfeb8e2743fc8f6186db3ba` |
| 2 | crypto_rsa.go unchanged since d80232125 | `git log d80232125..898853dc9 -- internal/builtins/crypto_rsa.go` | Confirmed: empty |
| 3 | Line 238 is `rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, …)` in `rsaVerifyJWKImpl` | `grep -n`/`sed -n 238p` on working tree at 898853dc9 | Confirmed |
| 4 | d80232125 added 143 lines to crypto_rsa.go (the JWKS builtin) | `git diff e87e0c8b5 d80232125 -- internal/builtins/crypto_rsa.go` | Confirmed: `+160,142` hunk adds `rsaVerifyJWKImpl`, `parseRSAPublicKeyFromJWK`, etc. |
| 5 | Exactly one open new-code vulnerability (go:S5542, crypto_rsa.go:238, CRITICAL) | SonarCloud `issues/search?sinceLeakPeriod=true&types=VULNERABILITY` (public read) | Confirmed: total = 1 |
| 6 | Zero **resolved** new-code vulnerabilities (nothing else contributed then closed) | SonarCloud `issues/search?sinceLeakPeriod=true&resolved=true&types=VULNERABILITY` | Confirmed: total = 0 |
| 7 | New-code hotspots fully reviewed (hotspots are not the gate driver) | SonarCloud `measures/component` → `new_security_hotspots_reviewed` | Confirmed: 100.0, bestValue=true |
| 8 | Gate condition failing: `new_security_rating` 4 vs threshold 1 | `gate_status.sh` (public read) | Confirmed: FAIL |
| 9 | New-code period = previous_version; project version v1.0.2; tag v1.0.2 dated 2026-12-16 | `gate_status.sh` + SonarCloud navigation API + `git log v1.0.2` | Confirmed |
| 10 | Check-run 154215908070 = d80232125, failure, 0 annotations; 154633144878 = 898853dc9, failure, 0 annotations; e87e0c8b5's check-run 154206892212 = success | GitHub check-runs API (repo credential, read-only) | Confirmed |
| 11 | go:S5542 history = 3 issues; line-93 issue RESOLVED as FP on 2026-11-12; standing verdict in known_fp_rules.md line 33 | SonarCloud `issues/search?rules=go:S5542` + `sed -n 33p known_fp_rules.md` | Confirmed |
| 12 | Only two `rsa.VerifyPKCS1v15` call sites exist in `internal/builtins/crypto_rsa.go` (lines 93, 238); `SignPKCS1v15` at ghapp.go:188 | `grep -n "VerifyPKCS1v15\|SignPKCS1v15"` | Confirmed |
| 13 | No `SONAR_PAT` in this session (no mutating Sonar access) | `env` inspection | Confirmed: absent |
| 14 | "One CRITICAL on new code → D; one BLOCKER overall → E" | Empirical observation of this project's live gate (measures API), NOT from Sonar docs | Observed (not doc-sourced) |
| 15 | Sonar measures/history endpoint unavailable | `curl …/api/measures/history` | Confirmed: HTTP 404 |
| 16 | Rule `go:S5542` exact name/type/severity/standards | SonarCloud `rules/show?key=go:S5542&organization=sunholo-data` (public read) | Confirmed: "Encryption algorithms should be used with secure mode and padding scheme", VULNERABILITY, CRITICAL, CWE-327/CWE-780, OWASP A2:2021 |
| 17 | Cited JWKS test files exist at HEAD | `ls` of `internal/builtins/crypto_rsa_jwk_test.go`, `internal/runner/jwt_jwks_parity_test.go`, `internal/vm/crypto_jwks_parity_test.go` | Confirmed |
| 18 | SonarCloud issue URL for `AaKDdeizJB4vazZy8Wek` resolves publicly | `curl -o /dev/null -w %{http_code}` on the cited URL | Confirmed: HTTP 200 |
| 19 | This doc contains no credential material | grep for token patterns (`x-access-token`, `ghp_`, `github_pat`, `SONAR_PAT=`, `Bearer`) | Confirmed: only benign prose matches |

## Future Work

- Separate human decision on `internal/executor/ghapp.go:188` (`SignPKCS1v15` for GitHub
  App installation JWTs — GitHub requires RS256-signed app tokens).
- Separate decision on the old-code BLOCKER `gosecurity:S2083` in
  `internal/apiserver/docs_tools_smoke_test.go:80` (and whether `*_test.go` files should
  appear in scan scope at all).
- Consider a periodic `gate_status.sh` check in maintenance instrumentation so a red
  new-code condition surfaces with named findings instead of an annotation-free
  "Quality Gate failed" (extension-lane candidate, not part of this remediation).

---

**Document created**: 2026-12-17
**Last updated**: 2026-12-17
