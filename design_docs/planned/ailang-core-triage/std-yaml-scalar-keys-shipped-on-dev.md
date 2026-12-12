# Shipped on dev: std/yaml integer/bool/null map keys decode as their source text

- **Date**: 2026-12-05
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/implemented/v1_0_0/m-std-yaml-scalar-keys.md
- **Searched**: `scalarKeyAsText` in `internal/`, yaml docs in `design_docs/implemented/v1_0_0/` and `design_docs/planned/ailang-core-triage/`
- **Estimate**: (omitted — not a direct fix)

## Why

This message is not a new report — it is the ship notice for a change that was
already proposed, designed, reviewed, implemented and merged:

- The underlying report (`sunholo/filecrm`, inbox_1796478114465_687082b3) was
  triaged in `yaml-non-string-map-keys-err-by-design.md` (PR #2641), which asked
  for a design doc to overturn the v0.30.0 "no silent coercion" ruling for the
  scalar-key half.
- That design doc exists and is marked Implemented (2026-12-05):
  [m-std-yaml-scalar-keys](../../implemented/v1_0_0/m-std-yaml-scalar-keys.md).
  The ship notice's content — `1:` → `"1"`, `0x1F:` stays `"0x1F"`,
  `True:` stays `"True"`, duplicate key text stays `Err`, collection keys get a
  readable `a mapping key must be a scalar` message, values unchanged,
  encode/encodePlain still quote — matches the doc's Implementation Report
  line for line.
- Verified on this tree: `internal/builtins/yaml.go:170` calls `scalarKeyAsText`
  (defined `:186`), and the pinning tests exist in `internal/builtins/yaml_keys_test.go`
  plus `TestYAMLEncodeScalarLookingKeysStayQuoted` in `yaml_plain_test.go`. Note the
  ship notice cites dev commit 9dea4f919, which is not in this checkout's history —
  the code itself is, so this is a branch-topology note, not a gap.

No open work remains. The only forward-looking item in the notice — shipping in
the next release after v1.0.0-rc.4 — is a release-manager concern, not a
triage item; and the compatibility note ("on v0.64.1 keep quoting the keys") is
already the documented behaviour until that release.
