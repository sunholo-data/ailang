# `verify --mutants` compiles mutants in a bare temp dir — every mutant INVALID when the module has external registry deps

- **Date**: 2026-11-18
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `ailang-mutant|mutant` over `internal/` and `cmd/`; `mutant`, `package`, `manifest`, `ailang.toml` across `design_docs/` (incl. `planned/v1_1_0/m-verify-mutation-gate.md`, `planned/ailang-core-triage/`, `ailang-core-backlog.md`); `packageSearchDir|FindManifest|PackageDir` in `internal/pipeline/`
- **Estimate**: ~20–40 lines across `cmd/ailang/verify_mutants.go` + `cmd/ailang/verify.go` (flag threading) — exceeds the direct-fix thresholds (2 lines / 1 file), and the remedy choice is a semantics ruling

## Why design-doc

**The mechanism (confirmed in code).** `cmd/ailang/verify_mutants.go` (`runSingleMutant`) writes the
mutated source to `os.MkdirTemp("", "ailang-mutant-*")` and compiles it via `verifySourceCode` →
`pipeline.Run` with `Config{DryLink: true, RelaxModules: true}` and **no `PackageDir`**. The
pipeline anchors manifest discovery at the entry file's directory (`internal/pipeline/package_resolver.go`,
`packageSearchDir` → `pkg.FindManifest` walks upward), but `/var/folders/.../T/ailang-mutant-*/`
sits outside any workspace, so nothing is found and the compile fails with `no ailang.toml was
found` — every mutant lands `INVALID`, which reads as "gate passed but found nothing to kill"
and silently zeroes the gate's value. Standalone modules (`docparse/services/citation_anchors.ail`,
proof-killed 2/2) work only because they need no manifest at all.

**The existing mitigation is half a fix and it runs too late.** `runMutantTests` mirrors sibling
`.ail` + `ailang.toml` files from the *source* directory into the scratch dir — but only after the
proof stage has already failed, only from the source's own directory (not the workspace root), and
without `ailang.lock`. It also cannot work for registry deps: `internal/pipeline/package_resolver.go`
(`LoadPackageContext`) resolves dependency manifests via `pkg.NewPackageLoader(lf, manifestDir)`
relative to the *original* manifest dir, so a copied `ailang.toml` in a temp dir points a dep tree
at paths that don't exist there. That is exactly why transitive external deps
(`pkg/sunholo/external_backend/runner`) break while siblings work.

**The machinery for the fix already exists.** `pipeline.Config.PackageDir` is implemented and
documented to win in `packageSearchDir` ("explicitPackageDir always wins"), and the named-test
harness already passes it for the same reason (see the comment at `package_resolver.go:150`). The
natural shape is to thread the originating workspace root into `verifyMutantsOptions` and set
`cfg.PackageDir` in both `verifySourceCode` and `runMutantTests` — but the *choice* is not
mechanical, which is why this is not a direct fix:

1. **Auto-detect** the workspace root from the manifest's `source` path (`pkg.FindManifest` on the
   original file's dir) — zero CLI surface, but changes behaviour of every existing manifest
   implicitly.
2. **Explicit manifest field** (e.g. `"package_dir"`) or CLI flag (`--package-dir` reuse from
   `verify.go`) — opt-in, but the reporter has to know it exists.
3. **Copy/symlink `ailang.toml` + `ailang.lock`** into the scratch dir and keep manifest-relative
   resolution — fragile per the dep-path analysis above, and would likely also need the scratch
   source to live under the real workspace.

Each option has different MOD010/`RelaxModules` interaction (the scratch path already requires
`RelaxModules: true` because the copy can't match the declared module path — passing `PackageDir`
may re-open module-layout validation via `declaredModuleMatchesPackageLayout`) and a different
answer for which manifests still pass. Also needs a ruling on retiring the sibling-mirror hack in
`runMutantTests` once a real workspace root is wired, and on whether the mutant `INVALID` status
should distinguish "compile failed because scratch env lacks context" (harness bug) from "compile
failed because the mutation broke the code" (a real signal the gate currently credits as INVALID).
The owning doc is `design_docs/planned/v1_1_0/m-verify-mutation-gate.md`, which specified the
scratch-dir design but assumed self-contained standalone modules and never considered package
context — the fix belongs as an amendment to it, not a competing gate design.

Not a duplicate of `ailang-core-triage/ailang-check-package-context.md` (same disease family —
manifest discovery skipped by a single-file entry point — but a different command, mechanism and
remedy surface: that one is MOD010 in `ailang check`, this one is manifest absence in the mutant
scratch pipeline).

## Reproduction

AILANG v1.3.0 (5fade6d), macOS arm64: `ailang verify --mutants docparse/services/convert_local.ail`
on `sunholo/ailang_parse` → all mutants `INVALID` with `mutated source failed to compile: no
ailang.toml was found`; same repo's dependency-free `citation_anchors.ail` gate kills 2/2 by proof.

---
**TRIAGE_FILE:** `design_docs/planned/ailang-core-triage/verify-mutants-tempdir-missing-package-context.md`
**RECOMMEND:** design-doc

TRIAGE_FILE: design_docs/planned/ailang-core-triage/verify-mutants-tempdir-missing-package-context.md
RECOMMEND: design-doc
