# std/yaml: integer map keys decode as Err — deliberate, documented behavior, not a defect

- **Date**: 2026-10-07
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/implemented/v0_30_0/m-std-yaml.md
- **Searched**: `cannot represent as JSON`, `non-string` across `internal/`, `std/`, `design_docs/`, `docs/`; `yaml` in `design_docs/planned/ailang-core-triage/`
- **Estimate**: (omitted — not a direct fix)

## Why

Verified the reported mechanism and message on the current tree (v1.0.0-rc.4): `ailang run` of
`decode("lane:\n  1: \"Advance\"\n  2: \"Research\"\n")` returns exactly
`Err "yaml: cannot represent as JSON: json: unsupported type: map[interface {}]interface {}"`.
The message originates in `yamlToJSONImpl` (`internal/builtins/yaml.go`, the
`json.Marshal(validated)` validation step — yaml.v3 decodes the `lane` sub-map with int keys
into `map[interface{}]interface{}`, which encoding/json refuses).

But this is **not** an unintended gap — it is a recorded design decision with rationale:

- `design_docs/implemented/v0_30_0/m-std-yaml.md` (decision table, "No silent coercion on
  unconvertible YAML" row): *"Non-string map keys, NaN/±Inf → `json.Marshal` errors →
  `Err(...)`. No coercion. Data-integrity per No-Silent-Fallbacks. A wrong catalogue value
  is worse than a loud failure."* The doc also lists `non-string map key → Err` as an
  acceptance criterion and a planned unit test.
- `docs/docs/reference/std-yaml.md` (non-string map keys bullet) documents the Err
  publicly, so user code can rely on it.
- `internal/builtins/yaml_test.go` (non-string key case) pins the contract with the same
  "loud failure, no coercion" rationale.
- `BuiltinMetadata.LongDesc` in `internal/builtins/yaml.go` states the same contract,
  `Since: v0.30.0`, `StabilityStable`.

The reporter's proposal (stringify scalar keys, `"1"`, `"2"`) contradicts that ruling; note
that stringification is not the "no silent coercion" violation the doc feared (the value
itself is unchanged, only the key spelling), so the ruling *could* be revisited — but that
is a semantics/public-surface change (row 4) requiring a design doc to weigh
stringify-all-scalars vs stringify-numeric-only vs keep-Err, not a triage-level call. The
first-match rubric (row 1: an existing design doc already rules on this) decides here.

Two adjacent observations for whoever revisits:

1. **Error message quality is worse than designed.** The Node-based walker already has the
   clearer message "cannot represent as JSON: non-string mapping key"
   (`orderedYAMLPairs`, same file), but it is unreachable for this input because the
   `json.Marshal(validated)` validation step fails first with the Go-internal
   "unsupported type" text. Surfacing the walker's message would be a small, safe polish
   inside the current contract.
2. Same module and inbox thread as
   `yaml-decode-loses-mapping-key-order.md` (key order / `with`/`recv` / no yaml encode);
   that row's walker rewrite is what makes observation 1 possible. Not a duplicate —
   that report never ruled on non-string keys.

Search for prior coverage: found — `m-std-yaml.md` rules directly; sibling triage row for
the same module listed above.

**If the team wants the stringify behavior anyway**, the path is: overturn the decision
table row in `m-std-yaml.md` via a short design doc (new decision + rationale + test
updates in `internal/builtins/yaml.go` / `yaml_test.go` / `docs/docs/reference/std-yaml.md`),
not a silent change. Until then, the reporter's workaround (quote the keys in the YAML) is
the documented-compliant route.

## Resolution (2026-12-05)

Superseded. The design doc this row asked for was written and implemented the same day:
[m-std-yaml-scalar-keys](../../implemented/v1_0_0/m-std-yaml-scalar-keys.md). Mark ratified
overturning the scalar-key half of m-std-yaml's "no silent coercion" row. A scalar key now decodes
as its source text (`1:` gives `"1"`), duplicate key text stays `Err`, and collection keys get a
readable `mapping key must be a scalar` message, which also covers observation 1 above. Triage PR
#2641 was closed in favour of this note.
