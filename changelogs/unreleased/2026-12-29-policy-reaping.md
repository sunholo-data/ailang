### Fixed — Policy cancellation test under load (2026-12-29)

The owned cancellation test now waits for supervisor and worker PIDs to disappear within the existing shutdown deadline. This covers delayed reaping after host exit ([#3113](https://github.com/sunholo-data/ailang/issues/3113)).
