# AILANG package authoring — start here

Use the installed toolchain first: `ailang version`, `ailang prompt` (read the
whole prompt, including contracts, testing and packages), `ailang docs --help`,
`ailang docs --all-functions <term>`, and `ailang pkg-docs --help` for dependency
documentation. Reproduce suspected limitations with a minimal `ailang check`
before adopting old workarounds. Use web sources for external protocols when needed.

Before writing an adapter or helper, check what exists: `ailang search <term>`
finds registry packages (the stdlib docs above cover only std/). To compose
with a package, read its interface instead of its source:
`ailang pkg docs vendor/name/module` prints one module's types, signatures,
effects and contracts at the version your ailang.lock pins, and
`ailang pkg docs vendor/name --signatures` prints every exported module.

## Structure and style

- Scaffold with `ailang init package --name vendor/name`. Names use underscores.
  It starts with Apache-2.0 and a LICENSE file; `--license <SPDX id>` picks
  another. The licence is the author's choice: tell them which one was set.
- Keep reusable logic in packages; keep application configuration in the demo.
- Separate pure domain logic from small effectful adapters. Prefer ADTs for
  closed states/errors, explicit Result/Option, and exported boundary types.
- Use `import ./module` within a package (module namespace, not filesystem);
  `import pkg/vendor/name/module` between packages. Import Ok/Err explicitly.
- Declare public modules in [exports].modules and the smallest [effects].max.
  Document behavior, examples, effects, limitations and validation in AGENT.md.

## Contracts, tests and effects

Add meaningful requires/ensures to pure functions: express actual invariants,
not `true` to satisfy a count. Test valid, invalid and boundary cases with native
inline `tests [...]`, `test "name" { ... }` blocks and property tests. Properties
are useful for codecs, round trips and normalization. Keep external integration
checks as additional evidence. Contract presence is not proof or test coverage.

Use explicit effect rows and `@limit` budgets where operation counts can be
bounded; document intentionally unbounded work. A package effect ceiling grants
no runtime authority. Keep secrets out of sources, fixtures and logs.

## Validate and report evidence

    ailang lock
    ailang check --package .
    ailang test --package .
    ailang test path/to/module.ail
    ailang pkg quality --strict .
    ailang publish --dry-run

`test --package` discovers *_test.ail; run source modules containing inline tests
explicitly too. A function named test_* alone is not a native test declaration.
Check actual totals and skipped tests: exit zero with no tests is not evidence.
Use `ailang verify --help` for bounded SMT verification and report proved,
counterexample, unknown and skipped outcomes separately.

`pkg quality` builds one quality report: compile, contracts, interface identity,
effects, docs, style, plus attested *_test.ail tests and `_smoke.ail` (skip them
with `--no-run`). `--strict` promotes warn-level badges to failures. It does not
run inline test blocks in source modules, and it cannot assess assertion quality
or establish coverage. `publish` and `publish --dry-run` refuse on the same gates.
Use `--json` for automation; record proof results separately.

A `_namedtest_body_<digits>.ail` is a test-module copy left by an interrupted
`ailang test` of v0.51.0 or older. It is never package source: quality refuses it
(PUB024) and publish excludes it. Delete it, and keep `_namedtest_body_*.ail` in
.gitignore (`ailang init package` adds it).

## Dependencies and publication

Registry packages can be published. `ailang install vendor/name@latest` resolves
once to an exact version. Use path dependencies for local co-development; the
lock records them relative to ailang.toml, so it survives a clone or move of the
tree that contains them. `ailang lock --check` verifies the lock in CI.
Publish dependencies first, then dependents. `ailang publish` rewrites path deps
to registry versions in the tarball and restores the local manifest.

`ailang publish --dry-run` previews packaging (and configured smoke checks); it
returns before remote registry validation. It does not establish test coverage
or proof. After validation, use `ailang publish` when publication is authorized.
Never describe committed/pushed packages as published without a registry result.

## More local detail

The core checkout's .agents/skills/ailang-packages/SKILL.md includes manifest and
error references and scripts/validate_package.sh. Detailed local sources live in
docs/docs/guides/{packages.md,package-publishing.md,testing.md,contracts.mdx} and
docs/docs/reference/capability-budgets.mdx. This compact guide is embedded in the
binary and does not require a checkout or network.
