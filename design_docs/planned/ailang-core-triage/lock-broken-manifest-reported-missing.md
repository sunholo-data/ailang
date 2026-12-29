# `ailang lock` reports a broken ailang.toml as "no ailang.toml found" and suggests `init package`

- **Date**: 2026-12-29
- **Class**: already-covered
- **Recommend**: drop (already fixed at HEAD; see Residuals for two sibling call sites still mislabelling)
- **Searched**: `rg -il "manifestLoadError|no ailang.toml|edition is required" design_docs/` (no hits); `ls design_docs/planned/` (no matching row); `rg -n "no ailang.toml|manifestLoadError" --include=*.go` across cmd/ and internal/
- **Estimate**: n/a — no change required at HEAD; `manifestLoadError` (cmd/ailang/pkg_commands.go) already discriminates missing vs broken and `TestManifestLoadErrorNamesTheRealProblem` (cmd/ailang/pkg_messages_test.go) pins it

Reproduced with the locally installed binary (`ailang version` → v1.8.0, commit 62b6b16): a manifest that exists but lacks `edition` makes `ailang lock` print `Error: no ailang.toml found in DIR: invalid manifest DIR/ailang.toml: [package].edition is required ...` followed by `Run 'ailang init package' first` — wrong first words, wrong advice, matching the report (observed on v1.6.3-11-gbc82a21).

However, the current source at HEAD (cb8332b9) already contains the fix the report asks for. `manifestLoadError(where, err)` (cmd/ailang/pkg_commands.go, `pkgLockCommand` :517 and `pkgLockCheck` :661 both route through it) only prints "no ailang.toml found … Run 'ailang init package' first" when `errors.Is(err, os.ErrNotExist)`; a validation failure is returned unwrapped, so the message starts with `invalid manifest …` and names the real problem, with no `init` advice. The regression test `TestManifestLoadErrorNamesTheRealProblem` writes the exact report scenario (name+version, no edition) and asserts the message does not contain "no ailang.toml" and does contain "edition is required"; its comment ("A broken ailang.toml used to be reported as a missing one") confirms this is the same bug. The shallow clone (history truncated to one commit) prevents pinning the exact fixing commit, but the fix is committed (working tree clean) and postdates the binaries that reproduce it. Action: none for `lock` — the reporter needs a binary rebuilt from current main.

**Residuals of the same family** (each is direct-fix scale, ~2 lines in 1 file; noted here so they can be picked up if the message standard is enforced again, not acted on by this triage):

1. `pkg notify-upgrade` — cmd/ailang/pkg_msg.go:74 (`pkgNotifyUpgradeCommand`): `fmt.Errorf("no ailang.toml found: %w", err)` wraps any `LoadManifest` failure, so a broken manifest still gets the false "no ailang.toml found" prefix (the wrapped "invalid manifest" detail does survive in the middle).
2. Self-only package loader — internal/pkg/loader.go:41 (`NewSelfOnlyPackageLoader`): `not a package (no ailang.toml in %s): %w` labels a present-but-invalid manifest as missing, reached via `ailang run` import resolution.
