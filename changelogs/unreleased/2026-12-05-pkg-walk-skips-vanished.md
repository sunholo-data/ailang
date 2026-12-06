### Fixed — packages: a file renamed away mid-walk no longer fails `ailang lock`, discovery, `check`, `test` or publish

`filepath.Walk` lists a directory and then lstats each name, so a file deleted in between
reached every package walk as an error and aborted it. In a checkout shared by several
agents that is the normal case: one agent writes its package's source by temp file +
rename while a dependent's `ailang lock` hashes that package. The M-PKG-PARALLEL-AGENTS
shared-checkout spike measured it as the only hard failure class (`failed to hash
spike/core: failed to walk directory: lstat …/.lib.tmp: no such file or directory`).
All six package walks (content hash, module discovery, publish staging copy, tarball,
`check` and `test` package discovery) now go through `pkg.SkipVanished`, which skips an
entry that vanished; the root vanishing and every other error still fail.
