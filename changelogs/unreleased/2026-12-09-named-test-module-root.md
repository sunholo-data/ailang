### Fixed — named tests outside a package can import other modules by canonical path

A `test "…" { … }` block in a file outside any package that imported another module by
its canonical path (`import tools/gate/rules (…)`) failed with `LDR001: module not found`,
while `ailang check` and the same file's inline `tests [...]` passed. The test body was
compiled with the file's own directory as the import root, so the import was looked for
at `tools/gate/tools/gate/rules.ail`. Outside a package, named tests now resolve imports
from the root that the file's `module` line implies; inside a package nothing changes.
Present in v1.0.0; found while porting the stable-surface gate to AILANG.
