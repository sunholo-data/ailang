### Fixed — `ailang publish` notifies dependents again (2026-12-31)

Since the platform split on 2026-12-24, `ailang publish`, `ailang pkg notify-upgrade` and the lockfile ratchet check had no route to the message plane in `ailang-ops`, so no dependent package was told about a release. They now run `ailang-ops pkg-hook`, and say so on stderr when that fails. Needs an `ailang-ops` with the `pkg-hook` command; an older one gives a warning, and the publish itself is not affected.
