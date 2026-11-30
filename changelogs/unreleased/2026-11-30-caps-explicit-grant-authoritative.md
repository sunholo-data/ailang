### Changed — an explicit `--caps` list is authoritative; the `E_CAPS_MISSING` pre-flight is for grants nobody chose

`ailang run --caps <list>` no longer refuses to start when the list is narrower than the
entrypoint's declared effects. It prints one stderr line, `Note: entrypoint "main" declares effects
--caps does not grant: …` (suppressed by an explicit `--quiet`), and runs; the first call to an
ungranted effect still fails at runtime, exactly as before. An effect row is an upper bound, so a
multi-mode CLI can grant each mode only what it needs: on rc.1, ailang-parse had to grant `AI` and
`Process` for a DOCX parse to get past the refusal (sunholo-data/ailang-parse#187).

The pre-flight refusal is unchanged where no person chose the grant: `--caps auto`, installed
`[bin]` shims (they pass `--package-dir`), `--policy` runs, and a run with no `--caps`. Shims stay
strict, so a package that wants a narrower command grant points its `[bin]` entry at a narrower
entrypoint rather than pinning narrow `caps` under a wide one. Design:
`design_docs/implemented/v1_0_0/m-v1-caps-explicit-grant-authoritative.md`.
