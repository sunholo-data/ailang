# VER002 tells a package with floor ">=1.7.0" to "raise" to ">=0.38.0" — already fixed in tree, missing from the released binary

- **Date**: 2026-12-29
- **Class**: already-covered
- **Recommend**: duplicate-of `internal/stdlibhistory/history.go` (`Ledger.Check` removed-in-range guard; regression test `TestRemovedSymbolNeverSuggestsALowerFloor` in `internal/stdlibhistory/history_test.go`)
- **Searched**: `VER002` (design_docs/ + *.go), `stdlib-floor`, `stdlib floor` in design_docs/, `MaxSuggestedFloor`, `SuggestedFloor` (cmd/ + internal/), `2923` (design_docs/, docs/)
- **Estimate**: n/a (no change needed)

## Why

Reproduced the report verbatim on the prebuilt v1.8.0 binary (`/usr/local/bin/ailang`, commit 62b6b16, md5 d2f748bf…): floor `">=1.7.0"`, `import std/list (member)` → both the per-violation line ("migrate to contains **and raise [package] ailang to \">=0.38.0\"**") and the `Fix: raise [package] ailang to ">=0.38.0" in ailang.toml.` line appear, followed by the correct IMP010. The advice is a lowering, not a raise — `0.38.0 < 1.7.0`.

**But the working tree (HEAD `cb8332b9`, clean) does not have this bug.** In `internal/stdlibhistory/history.go`, the removed-in-range branch of `Ledger.Check` sets `SuggestedFloor` **only when** `!floorVer.gte(replVer)` — i.e. only when the declared floor does not already admit the replacement's introduction release (comment: "A floor that already excludes them would otherwise be told to go down"). For the reported fixture: floor 1.7.0 ≥ replacement `contains` introduced 0.38.0 → `SuggestedFloor` stays `""` → `FormatViolation` prints only "migrate to contains", and `floorWarning`'s `Fix:` line (`cmd/ailang/check_skew.go`, `MaxSuggestedFloor(viols)`) is skipped entirely. That is exactly the asker's requested shape (rename only, no floor advice). Every other consumer (`internal/pkg/quality.go` PUB027 publish gate) routes through the same `Violation.SuggestedFloor`, so all surfaces inherit the fix.

This is pinned by a dedicated regression test, `TestRemovedSymbolNeverSuggestsALowerFloor` (`internal/stdlibhistory/history_test.go`), which asserts for floors `">=0.60.3"` **and `">=1.7.0"`** that `MaxSuggestedFloor` is `""` and the message contains `migrate to nthOr` but not `raise` — the reporter's case with a different symbol pair (`nth_or`/`nthOr`, introduced v0.60.3, same code path as `member`/`contains`, ledger rows verified in `internal/stdlibhistory/data/stdlib-history.json`).

So: no design doc rules on this (none found for this exact symptom — the planned `design_docs/planned/v1_5_1/m-ver002-package-floor-scope.md` is about audit *scope*, per-file vs package-wide, and even asserts the floor arithmetic "correct as shipped"), but the code does. The residual issue is only that the released binary the reporter ran predates the tree state; the fix needs to ship, not be written.

## Notes for whoever closes this

- **Verify on the next build, then close.** Re-run the report's fixture (`[package] ailang = ">=1.7.0"` + `std/list (member)`) against a binary built from a post-`cb8332b9` tree: expected output is the VER002 header, the violation line ending in "— migrate to contains", **no** "and raise …" clause and **no** `Fix: raise …` line, then IMP010 with the swapped-argument hint.
- **Reporter metadata is inconsistent** ("Seen on v1.8.0" but attached binary v1.6.3-11-gbc82a21 / commit bc82a21, which is not in this repo's history — the repo snapshot is a single squashed commit, so the guard's landing version cannot be dated from git). Both binaries named predate the tree, which is consistent with the symptom.
- **GitHub issue #2923** is not referenced anywhere in-repo; per the report it concerns VER002 but a different defect. No merge needed.
- No test gap: the exact scenario (declared floor above the replacement's introduction) is already covered for two floor values; adding a `member`/`contains` twin would be redundant.
