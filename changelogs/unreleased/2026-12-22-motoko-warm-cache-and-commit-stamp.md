### Fixed — Cloud Run `agent-motoko` warm compile cache & `motoko_commit` telemetry stamp (2026-12-22)

- Stamped `-buildvcs=false` and `-X github.com/sunholo-data/ailang/internal/version.Commit=${COMMIT}`
  in `docker/Dockerfile.agent-base` (`--build-arg COMMIT=$COMMIT_SHA` in `cloudbuild-dev.yaml` and
  `cloudbuild-release.yaml`). Without both (and because Cloud Build clones `ailang-multivac` into
  `/workspace/multivac` alongside `.git/`), `version.Dirty()` fell back to an inode-dependent build
  fingerprint that missed 100% of `/opt/motoko_agent`'s pre-warmed compile cache across BuildKit →
  Cloud Run overlayfs layers (~70s cold recompile per job).
- Skipped `CacheStore.Save()` in `internal/pipeline/cache_runtime.go` when a compilation hits 100%
  cached modules (`!dirty`), eliminating spurious `CACHE_WRITE_FAILED stage=manifest_save` warnings
  against pre-warmed read-only container caches.
- Stamped `pure func motoko_commit()` in `docker/Dockerfile.agent-motoko` with the 8-char
  `MOTOKO_COMMIT` before warming the cache so `session_start` and `run_summary` record the real
  pinned SHA instead of `"dev"`, and added a build-time read-only cache hit assertion as the
  unprivileged `ailang` user.
