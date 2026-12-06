### Added — `ailang pkg docs <vendor/name>/<module>`: read a dependency's interface instead of its source

Composing registry packages used to mean reading the dependency's source: `ailang pkg docs`
printed only AGENT.md, and `ailang docs` knew only the stdlib (reported by `sunholo/filecrm`).

- `ailang pkg docs vendor/name/module` (and its twin `ailang docs pkg/vendor/name/module`)
  prints one module's types and constructors, function signatures with effect rows,
  `requires`/`ensures` contracts, and a copy-pasteable import line. Exported `test*`
  helpers are listed apart from the API.
- `ailang pkg docs vendor/name --signatures` prints every exported module, one line per export.
- Inside a package the page describes the version your `ailang.lock` pins, resolved and
  type-checked exactly as your build does (through your flat lock, under the dependency's own
  package identity), so a module that imports other packages renders too. Outside a package
  it reads the highest cached version by semver, and the header says
  `from the registry cache, not your lock`. `vendor/name@0.3.0/module` pins a version.
- The package-authoring guide now says to run `ailang search <term>` before writing an adapter.

Design: M-PKG-PARALLEL-AGENTS C7 (`design_docs/planned/v0_63_0/m-pkg-parallel-agents.md`).
