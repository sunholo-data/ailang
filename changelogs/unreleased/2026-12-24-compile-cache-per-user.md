### Changed — One compile cache per user, and none in projects

Compiled modules now live in the user's cache directory: `$AILANG_CACHE_DIR/compile`, or
`$XDG_CACHE_HOME/ailang/compile`, or `~/.cache/ailang/compile`. A project's `.ailang/cache/compile` is never read again. That
directory holds executable code, so a cloned project could bring code that its source does not show.

- Every project of a user shares one cache. In a new project, `std` and shared packages are compiled already. `ailang_parse` in
  a second directory starts with 0.7 s of CPU time instead of 4.6 s.
- Two projects with a module `main`, or two AILANG builds, no longer replace each other's entries.
- **Old caches stay on disk.** AILANG does not delete them. `ailang cache compile-stats` names the one in the current directory, and
  `ailang cache compile-clear --project` removes it. You can delete any `.ailang/cache/compile` by hand.
- `ailang cache compile-clear` clears the user's cache, for all projects.
- A relative `AILANG_CACHE_DIR` is refused with one line, and the run uses no cache. It named another directory in each project.
- AILANG does not use a cache directory that belongs to another user (root is allowed) or that others can write. With no home
  directory there is no cache. It never uses the project folder instead. The prompt cache follows the same rule.
- An empty cache costs 1 to 6% more CPU time to fill than before.
- The cache cleans itself. It removes entries unused for 14 days, and the least recently used ones above 512 MB.
- **Container images and CI:** a cache that was baked into a project folder is no longer used. Set `AILANG_CACHE_DIR` to the same absolute
  path when you build and when you run. Fill it as root or as the user who runs.
- **Tools that read the cache's files:** `compile/manifest.json` and `compile/modules/<module>/` are gone. An entry is
  `compile/<format>/<key>/`, and its `artifacts.json` names the module. The layout is private and can change again.
- A restricted `run --policy` program cannot write a compile cache that lies inside its `fs_sandbox`.
  `ailang policy-tool` (write, edit, delete) follows the same rule when `ailang-ops` is built with this release.

### Fixed — A warm compile cache gave the answer of another run

The cache key now holds everything that a module's compile reads, and a test fails when somebody adds an input without it.

- `std/debug` positions show the path as seen from the current directory, not from the directory of the first run.
- `AILANG_RECORDS_V2` works on a warm cache.
- `--debug-types` and `--track-instantiations` always compile, so their output is complete.
- An edit to a private function could remove a numeric variant that another module calls. That module is now compiled again and reports it.
- Several AILANG processes that start at once no longer lose each other's entries.
- Directory names in the cache no longer contain the module id. An id with a drive letter made them invalid on Windows.
