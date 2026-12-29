# `ailang pkg install` of a library-only dependency also writes `[bin]` shims into the shared `~/.ailang/bin`

- **Date**: 2026-12-29
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `terminal_ui|terminal-ui`, `[bin]`, `pkg install`, `no-bin`, `~/.ailang/bin` across `design_docs/`; backlog `ailang-core-backlog.md` for install/bin rows
- **Estimate**: not a direct fix — default-inversion touches `cmd/ailang/pkg_install.go` (`pkgInstallCommand`, `lockInstalledDependency`) plus its tests, and the "mark as example" remedy additionally touches `internal/pkg/manifest.go` and `internal/pkg/bin.go`

The current behavior is deliberate, not an accident: `design_docs/implemented/v0_40_1/m-pkg-bin-entrypoints.md` chose "install = get the command" as the primary user story (§"Primary": `ailang install vendor/name` on a package that declares `[bin]` puts a working command on PATH), with `--no-bin` as the library-only opt-out (`cmd/ailang/pkg_install.go:21`). The report asks to invert that default for dependency installs — or to let a manifest mark a command as an example that is never shimmed — which is an amendment to that ruling, not a bug against it. There is more than one acceptable way to fix it, and they differ in what authors vs consumers must do:

1. **Opt-in flag on dependency installs**: `ailang install <pkg>` used to add a dependency writes no shims unless `--bin` is passed; installing a package *for its command* stays as-is. But there is only one install command today — "dependency install" and "install for the command" are the same call, distinguished only by whether the cwd has an `ailang.toml` that gains a dependency row (`lockInstalledDependency`). Splitting them is a public-surface decision.
2. **Manifest-side marking**: extend `BinSpec` (`internal/pkg/manifest.go`) with an `example = true` (or an `[bin.example]` table) that `publish`/`install` skip when shimming, e.g. for demo entrypoints like `terminal_ui`'s `terminal-ui-demo`. Changes the manifest format, so it needs a format ruling and a shim/removal story for already-installed shims.
3. **Project-scoped shim dir** instead of the shared `~/.ailang/bin`, reducing cross-project collision (`installBinsWithGrant` → `internal/pkg/bin.go` `WriteShimPinned`).

A design doc should pick one remedy (or a combination), rule on whether the default flip is a breaking change needing a version note (v1.8.0 behavior today), and specify how `ailang bin list`/`uninstall` and the lock file interact with un-shimmed bins. Related but not covering this: `m-pkg-authority-chokepoint.md` (implemented, v0_56_0) guards *where* shims are written (`$HOME` write, row 17), not *whether* they are written; `m-cli-unified-package-flag.md` explicitly left `[bin]` shims untouched. Searched `example.*bin`, `no-bin`, `pkg install` across `design_docs/planned/` and `design_docs/implemented/` — no existing doc rules on dep-install bin suppression.
