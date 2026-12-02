### Fixed — a locked registry dependency missing from the cache is fetched, not a raw `lstat` (2026-12-02)

When `ailang.lock` pinned a registry version this machine had never fetched (a fresh machine, CI, a
coordinator sandbox, or a lock bumped upstream), every `ailang check`, `run` and `test` failed with
`failed to hash registry dependency … lstat …: no such file or directory`, and the loader's hint
(`ailang install`) rewrote `ailang.toml`. Nothing fetched the locked version, so the failure kept
coming back until someone installed the package by hand.

The compile gate now fetches every locked registry package that is absent from the cache: exactly
the locked version, never a re-resolution, and never a write to the lock or the manifest. The
download is extracted into a staging directory, checked against the lock's `content_hash`, and only
then renamed into `~/.ailang/cache/registry`, so a refused download leaves nothing behind for a later
compile to trust. Each failure names the package@version and its cause: offline (the registry URL and
the dial error), a version the registry does not have, or a hash mismatch (locked vs downloaded).
`ailang lock` uses the same staged write.

Nothing changes when `AILANG_PACKAGE_ROOT` is set (that root is operator-provisioned and exclusive)
or under `AILANG_AGENT_POLICY` (the registry client refuses, so a confined compile still makes no
network request and writes nothing under HOME). Otherwise, a compile with an uncached locked
dependency now makes one registry request per missing package. Before this change that compile
failed anyway, so no working setup gains network access it did not need. The loader and the
content-hash check now locate a registry package the same way, so the directory that is verified is
the directory that is compiled.
