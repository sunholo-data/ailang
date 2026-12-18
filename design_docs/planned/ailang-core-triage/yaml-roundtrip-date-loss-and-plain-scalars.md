# std/yaml round trip: unquoted dates mutate to RFC3339 strings; encode's always-quote dialect defeats hand-edited files

- **Date**: 2026-12-04
- **Class**: bug (primary) + feature/observation (secondary)
- **Recommend**: design-doc
- **Searched**: `yaml` in design_docs/ (12 hits, all m-std-yaml family), `timestamp`, `date`, `round trip`, `time.Time`; `docs/docs/reference/std-yaml.md` for documented decode semantics
- **Estimate**: n/a (design-doc; both items exceed DIRECT_FIX limits — primary ~40–80 lines in `internal/builtins/yaml.go` + tests + contract docs; secondary re-opens a frozen dialect decision)

## Repro verified this session

`ailang v1.0.0-rc.4`: `decode("account: Tryg\nevidence:\n  - date: 2026-12-03\n")` then `encode` emits
`"date": "2026-12-03T00:00:00Z"` — matches the report byte-for-byte.

**Primary mechanism confirmed:** in `writeOrderedYAMLJSON` (`internal/builtins/yaml.go`, the default/scalar
case), the code does `n.Decode(&value)` then `json.Marshal(value)`. yaml.v3's implicit resolver tags an
unquoted `2026-12-03` as `!!timestamp`, so `value` is a `time.Time` and `json.Marshal` renders it as an
RFC3339 string. The author's original scalar text (`node.Value`) is never consulted — only `float64`
scalars get special treatment today. Timestamps are entirely absent from `docs/docs/reference/std-yaml.md`,
so the loss is silent and undocumented, which contradicts the module's own "no silent coercion" policy
(`_yaml_to_json` `BuiltinMetadata`): a *quoted* `"2026-12-03"` stays a string while the identical *unquoted*
text silently changes value — the output depends on the author's quoting style, not the data.

## Primary: date/timestamp scalars are destroyed by decode — design-doc, not direct-fix

1. **Row 3 — more than one acceptable way, and the reporter names two.** (a) Preserve the scalar's original
   text for every `!!timestamp` node (lossless for full timestamps too: `2026-12-03T10:00:00+05:00` keeps its
   offset verbatim instead of being normalised to `Z`); (b) keep `time.Time` and map only zero-clock values
   back to the date string. These differ materially for full timestamps, non-UTC offsets, and `!!timestamp
   2026-12-03` explicit tags, and the choice rewrites the round-trip contract wording that
   [m-std-yaml-encode](../../implemented/v0_53_0/m-std-yaml-encode.md) *Round-Trip Contract* pins (`decode(encode(j)) == Ok(j)`) — a reviewer could legitimately disagree.
2. **Row 4 — changes a public surface.** `std/yaml.decode`'s output for timestamp input changes value; any
   consumer (including filecrm's `dateOnly()` workaround, which exists precisely because of this behaviour)
   sees different bytes.
3. **Row 6 — size.** Tag inspection in the scalar case, timestamp-vs-string disambiguation, `.ail` test
   fixtures, reference-doc semantics section, and contract wording in the encode doc: ~40–80 lines, past
   `DIRECT_FIX_MAX_LINES`.

Prior coverage: **none found** for timestamp semantics — the v0_53_0 encode doc's decode-side sibling
(yaml-decode-loses-mapping-key-order, since implemented) ruled on key *order* only, and
[design_docs/implemented/v0_30_0/m-std-yaml.md](../../implemented/v0_30_0/m-std-yaml.md) never mentions
timestamps.

## Secondary: plain keys/scalars — an existing design doc already rules here, and deliberately deferred this

`encode`'s always-quote dialect is not an accident: it is **decision D6** of
[m-std-yaml-encode](../../implemented/v0_53_0/m-std-yaml-encode.md) ("strings and keys ALWAYS double-quoted"),
chosen for A7/A1 (no per-scalar judgement, one deterministic byte shape), with the exact cost this report
cites documented in its Risks table ("Always-quoted output surprises users expecting plain scalars") and the
remedy explicitly parked in Future Work: "Plain-scalar (unquoted) emission mode as a *separate dialect
decision* … never a change to this dialect's pinned bytes." So the behaviour is documented, approved, and
pinned byte-for-byte in tests; the reporter's expected behaviour is the anticipated-but-undecided Future Work
item.

That makes this **design-doc rather than duplicate-of**: the existing doc anticipates the change but did not
decide it, and adopting it means overturning a frozen human-approved decision (D6) — the definition of a
decision someone could disagree with. A new doc must weigh plain-scalar resolution rules (the ambiguity tree
D6 was chosen to avoid: `true`, `42`, `null`, `a: b`, `#`, `---`) against the whole-file-diff cost for
human-edited files, and decide one dialect or an opt-in mode. Note the filecrm workaround covers only the
date mutation, not formatting — so today there is no std-level path to diff-friendly YAML output.

## Dispatch note

One report, two independently actionable items touching different halves of `internal/builtins/yaml.go`
(decode-side timestamp policy vs encode-side dialect policy). The sprint planner should split them: the
primary is a bug fix with a clear contract to repair; the secondary is a dialect re-decision gated on
revising D6. Sequence is free — neither blocks the other, though a combined round-trip test corpus should
assert both at once once both land.
