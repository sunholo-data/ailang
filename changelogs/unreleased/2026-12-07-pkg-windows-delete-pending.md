### Fixed — package leases, checkpoints and content hashing tolerate Windows' delete-pending files

On Windows, opening or re-creating a file that another process is renaming over or
deleting fails with "Access is denied" instead of "not found" or "exists". The
lease and checkpoint `O_EXCL` locks treated that as a hard error, so two agents
claiming at once failed instead of one waiting. `ContentHash` failed when an atomic
writer was replacing a source file. Both now treat that denial as contention: the
locks wait up to their usual timeout, and the hasher retries for about 200 ms. A
denial that outlasts the wait is reported as the access error. Unix behaviour is
unchanged. `test-windows` had failed on every dev push since 2026-12-06.
