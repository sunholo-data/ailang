### Fixed — Security alert cleanup: Dependabot #287, SonarCloud BLOCKER/MAJOR, and CodeQL integer bounds (2026-12-01)

- **Dependabot #287 (critical, `cross-spawn`):** Removed 1,182 stray extraneous `../../../private/tmp/docs-overhaul-int/...` lockfile entries from `docs/package-lock.json` that still referenced `cross-spawn@7.0.6` after the real `node_modules/cross-spawn` was bumped to `7.1.2`.
- **SonarCloud BLOCKER (`gosecurity:S2083`):** Switched `fakeRepo` in `internal/apiserver/docs_tools_smoke_test.go` from `http.ServeFile(w, r, filepath.Join(...))` to `http.ServeFileFS(w, r, os.DirFS(root), rel)`.
- **SonarCloud MAJOR (`go:S2077`, `gosecurity:S6350`):** Replaced string-concatenated DDL in `internal/platform/sharedmem/sqlite.go` (`migrateBrainV2`) with hardcoded `ALTER TABLE` literals, and hardened `internal/coordinator/daemon_github.go` (`syncRepoIssues`) to reject leading-`-` repo/inbox values and pass `--repo=`/`--inbox=`/`--labels=` flags.
- **CodeQL HIGH (`#940`, `#941`):** Tightened `modelInt` (`strconv.ParseInt(..., 0)`) and `unescapeZ3String` (`r > unicode.MaxRune`) in `internal/smt/witness.go`.
