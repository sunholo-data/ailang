# std/yaml: scalar mapping keys decode as the text they were written with

**Status**: Implemented (2026-12-05)
**Target**: v1.0.0
**Priority**: P2
**Estimated**: half a day (≈40 implementation + ≈120 test/doc lines)
**Dependencies**: None. Builds on the timestamp rule shipped in 31f13bb7a (dates decode as written).
**Reported by**: `sunholo/filecrm`, inbox_1796478114465_687082b3 (2026-12-05). Triage: PR #2641,
`design_docs/planned/ailang-core-triage/yaml-non-string-map-keys-err-by-design.md`.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | A key is a pure function of the document bytes, and the rule agrees with yaml.v3's own key identity (V4) |
| A2: Replayability | 0 | No effect on traces |
| A3: Effect Legibility | 0 | `decode` stays pure; no effects change |
| A4: Explicit Authority | 0 | No capabilities involved |
| A5: Bounded Verification | 0 | No change |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | Ordinary YAML (numbered lanes, status codes, ports) decodes, as models trained on Python/JS bridges expect; no per-file key quoting |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | No change |
| A10: Composability | +1 | Programs can read YAML they do not own |
| A11: Structured Failure | +1 | Collisions stay `Err`; collection-key and remaining errors name the line, not Go types |
| A12: System Boundary | 0 | Same parse boundary |

**Net Score: +4**, no hard violations on A1/A3/A4/A7 → **Move forward** (subject to D1).

## Problem Statement

`std/yaml.decode` cannot read a mapping whose keys are numbers, booleans or nulls. Reproduced at
HEAD (`ailang.cp` built from 1655581dd, V1):

```text
decode("lane:\n  1: \"Advance\"\n  2: \"Research\"\n")
→ Err "yaml: cannot represent as JSON: json: unsupported type: map[interface {}]interface {}"
```

filecrm hit it in its own `crm.yaml` (pipeline lanes `1..4`). The only workaround is to quote every
key in the data file, which works only when you own the file. A program reading someone else's YAML
has no way past it: the whole document fails, not just the key.

This is not an accident. The v0.30.0 design ([m-std-yaml.md](../../implemented/v0_30_0/m-std-yaml.md),
decision table row "No silent coercion on unconvertible YAML") ruled that non-string keys return
`Err`: "A wrong catalogue value is worse than a loud failure." The triage (PR #2641) correctly
recommends keeping that ruling until a design doc overturns it. **This doc proposes overturning it
for scalar keys only**, on the grounds that turning a key into its source text loses no information
and guesses nothing. It is the same argument that already decided timestamps (31f13bb7a): JSON has no
date type, so a date decodes as the text you wrote, and a date used as a key is already a string key
today.

Two smaller defects ride along:
- The message is Go-internal (`map[interface {}]interface {}`). The Node walker already has a
  readable message (`non-string mapping key`, `orderedYAMLPairs`), but it is unreachable because the
  `json.Marshal(validated)` check fails first (V2).
- A collection used as a key (`? [a, b]\n: c`) gets yaml.v3's `invalid map key: []interface {}{"a", "b"}`
  (V3), also Go-internal.

## Goals

**Primary goal:** every YAML mapping whose keys are scalars decodes, with each key spelled exactly as
it appears in the file; anything that would make two keys indistinguishable stays a loud `Err`.

**Success metrics:**
1. filecrm's repro decodes to `{"lane":{"1":"Advance","2":"Research"}}`, key order kept (TST-YAMLKEY-01).
2. No key collision is ever resolved silently (TST-YAMLKEY-03).
3. Values are untouched: `x: 1` is still `JNumber`, `x: .nan` is still `Err` (TST-YAMLKEY-06).
4. `encodePlain` and `encode` output bytes do not change (TST-YAMLKEY-07).

## The rule

> **A scalar mapping key decodes as the string it was written with**, whatever type the YAML resolver
> gives it: int, float, bool, null or timestamp. Quoted and plain keys are therefore the same key.
> A sequence or mapping used as a key is an `Err`. Two keys with the same text in one mapping are an
> `Err`. Merge keys (`<<`) keep their current meaning.

| YAML | Today | After |
|------|-------|-------|
| `1: a` | Err (Go-internal message) | `{"1":"a"}` |
| `01: a` | Err | `{"01":"a"}` |
| `0x1F: a` | Err | `{"0x1F":"a"}` |
| `1.0: a` / `1e3: a` | Err | `{"1.0":"a"}` / `{"1e3":"a"}` |
| `true: a` / `True: a` | Err | `{"true":"a"}` / `{"True":"a"}` |
| `~: a` / `null: a` | Err | `{"~":"a"}` / `{"null":"a"}` |
| `? \n: a` (empty key) | Err | `{"":"a"}` |
| `.inf: a` | Err | `{".inf":"a"}` |
| `2026-12-03: a` | `{"2026-12-03":"a"}` (since 31f13bb7a) | unchanged |
| `1: a` then `"1": b` | Err (yaml.v3 duplicate) | Err, unchanged (V4) |
| `1: a` then `01: b` | Err | `{"1":"a","01":"b"}`: different text, different keys |
| `? [a, b]\n: c` | Err (Go-internal message) | Err: `yaml: line 1: a mapping key must be a scalar, not a sequence` |
| `x: 1` / `x: .nan` | `{"x":1}` / Err | unchanged |

## High-Impact Decisions

| # | Decision | Options | Recommendation | Who decides | Cost to change later |
|---|----------|---------|----------------|-------------|----------------------|
| D1 | Overturn m-std-yaml's "non-string map keys → Err" row for **scalar** keys | (a) keep Err; (b) stringify scalar keys | **(b)** | **Mark** (it overrides a human-approved row) | High: once programs read int-keyed files, going back breaks them |
| D2 | Which spelling | (a) the source text; (b) a canonical form of the resolved value (`0x1F` → `"31"`, `True` → `"true"`, `1.0` → `"1"`) | **(a) source text** | agent | Medium |
| D3 | Does `encodePlain` start writing numeric-looking keys plain (`1:` instead of `"1":`)? | (a) no, keep quoting; (b) yes | **(a)** | agent | Low |
| D4 | Null-ish keys (`~`, `null`, empty) | (a) source text like every other scalar; (b) keep Err | **(a)** | agent | Low |

**Why source text (D2).**
- **It agrees with yaml.v3's own notion of key identity.** yaml.v3 already rejects `1:` followed by
  `"1":` as a duplicate (V4). Its duplicate check compares key text, so it treats them as one key.
  Source text gives every pair yaml.v3 calls duplicate the same JSON key, and every pair it accepts
  different JSON keys. A canonical form breaks that agreement: `1:` and `01:` pass yaml.v3 (V4), then
  both become `"1"`, and that collision would need a second error rule.
- **It is lossless and needs no formatting policy.** Canonicalising floats means picking among `1e3`,
  `1000`, `1000.0`. The text needs no choice.
- **It is the rule dates already follow.** One sentence covers every scalar kind.
- **Cost:** `0x1F: a` gives `"0x1F"` where Python's `json.dumps(yaml.safe_load(...))` gives `"31"`, and
  `True:` gives `"True"` where Python gives `"true"`. The reference page documents this. A program that
  wants the number calls `std/string` parsing on the key, which it would have to do with any JSON key
  anyway.

**Why encodePlain keeps quoting (D3).** `yamlPlainSafe` writes a string plain only if it decodes back
as the same string in every position, values included (`plainYAMLContexts`, V5). `42` still decodes as
a number in value position, so it stays quoted, and `encodePlain` output does not change without any
code change. That is also the right outcome: a file AILANG writes should mean the same thing to every
other YAML reader, and most of them read `1:` as an integer key.

**Is "stringify" a silent coercion?** The v0.30.0 row feared a *wrong value* ("a wrong catalogue value
is worse than a loud failure"). Here the value is not touched and nothing is guessed: the key is the
exact characters in the file, and JSON requires keys to be strings. The resolved type (int) is the
only thing dropped. The timestamp decision already accepted that for dates. The real silent-loss risk
is two keys merging into one, and that stays an error (TST-YAMLKEY-03).

### Design Freeze

- [x] **D1, Mark:** (ratified 2026-12-05 by Mark asking for this doc to be implemented) overturn the scalar-key half of m-std-yaml's "no silent coercion" row (NaN/±Inf values stay `Err`).
- [x] D2 source text, D3 encodePlain unchanged, D4 null keys as text (agent-resolved above; reopen if D1's ratification says otherwise).

## Solution Design

### Overview

One more pass over the parsed `yaml.Node`, next to `keepTimestampText`. It runs before yaml.v3's
validation decode, so validation, duplicate detection, the alias guard and the ordered JSON walker all
see string keys and need no change.

### Architecture

In `internal/builtins/yaml.go`, `yamlToJSONText`:

```go
// after keepTimestampText(&node):
if err := scalarKeysAsText(&node); err != nil { return "", yamlError(err) }
```

`scalarKeysAsText(n)` walks every `MappingNode`. For each key slot `Content[i]` (even `i`):
- `ScalarNode` with tag `!!merge`: leave it (merge semantics unchanged).
- `ScalarNode` with any other non-`!!str` tag: **replace the slot with a copy**,
  `&yaml.Node{Kind: ScalarNode, Tag: "!!str", Value: k.Value, Line: k.Line, Column: k.Column}`.
- `AliasNode` whose target is a scalar: replace the slot with the same kind of string copy of the
  target's `Value`.
- `SequenceNode`/`MappingNode` (or an alias to one): return
  `line N: a mapping key must be a scalar, not a sequence|mapping`.

It also recurses into values and sequence items.

**Copy, never mutate.** An anchored key can be aliased as a value: in `&k 1: a\nb: *k`, `b` must stay
the number `1`. `keepTimestampText` mutates in place, which is right for timestamps (a timestamp
*value* is also text under that rule) and wrong here, because keys and values follow different rules.
Replacing the slot leaves `*k` pointing at the original int node (TST-YAMLKEY-04).

What stays as it is:
- The `json.Marshal(validated)` check stays as a safety net for values (NaN/±Inf).
- The walker's `non-string mapping key` branch becomes unreachable for well-formed input but stays as
  a defensive check.
- The builtin `LongDesc` and its `_yaml_to_json("1: a\n")` example are rewritten to the new contract.

### Implementation Plan

Single milestone, M1_SCALAR_KEYS. Write the tests first, then the pass, then the docs.

### Files to Modify/Create

- `internal/builtins/yaml.go`: `scalarKeysAsText` (~35 lines), the call, the LongDesc and example text. The file is 284 lines, so it stays well under the 800 limit.
- `internal/builtins/yaml_keys_test.go` (new, ~110 lines): TST-YAMLKEY-01…06, 09.
- `internal/builtins/yaml_test.go`: delete `TestYAMLToJSON_NonStringKeyIsErr`; TST-YAMLKEY-01 replaces it.
- `internal/builtins/yaml_plain_test.go`: TST-YAMLKEY-07.
- `tests/yaml_bridge_test.ail`: flip Test 6 to expect `Ok` with keys `["1","2"]` (TST-YAMLKEY-08).
- `std/yaml.ail`: header comment line 13 (comment only, so the interface is unchanged).
- `docs/docs/reference/std-yaml.md`: replace the "non-string map keys" bullet with the rule, the table above, and the Python-difference note.
- `design_docs/implemented/v0_30_0/m-std-yaml.md`: annotate the decision row "superseded for scalar keys by m-std-yaml-scalar-keys (v1.0.0)" and leave the original text.
- `changelogs/unreleased/<date>-std-yaml-scalar-keys.md`: `### Changed`.
- Any golden that embeds the builtin LongDesc (check `make test-core` / `internal/pipeline/testdata/builtin_types.golden`).

## Examples

```ailang sketch
-- crm.yaml:  lane:\n  1: "Advance"\n  2: "Research"
match decode(text) {
  Ok(j)  => keys(field(j, "lane")),   -- ["1", "2"]
  Err(e) => ...
}
```

## Success Criteria

- [x] Scalar keys of every resolved type decode as their source text, order kept (TST-YAMLKEY-01, -02).
- [x] Every key collision is an `Err`, and the merge rules are unchanged (TST-YAMLKEY-03).
- [x] Aliased and anchored keys follow the rule without changing aliased values (TST-YAMLKEY-04).
- [x] Collection keys fail with a readable message, no Go type names (TST-YAMLKEY-05).
- [x] Value semantics unchanged (TST-YAMLKEY-06); `encode`/`encodePlain` bytes unchanged (TST-YAMLKEY-07).
- [x] The `.ail` bridge test passes on both engines (TST-YAMLKEY-08); deterministic over 20 runs (TST-YAMLKEY-09).
- [x] Reference page, std/yaml comment, builtin LongDesc and the superseded row all say the same thing.

## Testing Strategy

| ID | Level | Given | When | Then |
|----|-------|-------|------|------|
| TST-YAMLKEY-01 | unit | `lane:\n  1: "Advance"\n  2: "Research"\n` (filecrm's repro) | `_yaml_to_json` | `Ok({"lane":{"1":"Advance","2":"Research"}})`, key order kept |
| TST-YAMLKEY-02 | unit | One key each: `01`, `0x1F`, `1.0`, `1e3`, `true`, `True`, `~`, `null`, empty `? `, `.inf`, `2026-12-03`, and the same inside flow `{1: a}` | `_yaml_to_json` | Each key is its exact source text |
| TST-YAMLKEY-03 | unit | `1: a\n"1": b`; `true: a\n"true": b`; `~: a\n"~": b`; merge `<<: {1: x}` beside explicit `1: y` | `_yaml_to_json` | The first three are `Err` containing `already defined`; the merge gives `{"1":"y"}` (explicit wins, as today) |
| TST-YAMLKEY-04 | unit | `&k 1: a\nb: *k\n`; `x: &k 1\n? *k\n: y\n` | `_yaml_to_json` | `{"1":"a","b":1}`; `{"x":1,"1":"y"}`: the alias value stays a number |
| TST-YAMLKEY-05 | unit | `? [a, b]\n: c\n`; `? {a: 1}\n: c\n` | `_yaml_to_json` | `Err` containing `mapping key must be a scalar` and not containing `interface` |
| TST-YAMLKEY-06 | unit | `x: 1`, `x: true`, `x: ~`, `x: .nan` | `_yaml_to_json` | `{"x":1}`, `{"x":true}`, `{"x":null}`, `Err` |
| TST-YAMLKEY-07 | unit | The existing encode/encodePlain golden corpus, plus `{"1":"a","true":"b","~":"c"}` | `encode`, `encodePlain` | Bytes identical to before; keys stay quoted (`"1": a`); `decode` round-trips |
| TST-YAMLKEY-08 | e2e (.ail) | `tests/yaml_bridge_test.ail` Test 6 | evaluator and strict VM | Prints `✓ int keys decode as text` |
| TST-YAMLKEY-09 | unit | TST-YAMLKEY-02's corpus | `-count=20` | Same output every run (`IsPure` builtin) |

## Deferred Decisions

- The error-message wording, as long as it names the line and contains no Go type names.
- Whether `scalarKeysAsText` and `keepTimestampText` merge into one pass (the executor may, if the copy-vs-mutate distinction stays explicit).

## Non-Goals

- Typed keys (`Map[int, …]` from YAML). `std/yaml` decodes to the `Json` ADT, whose object keys are strings.
- NaN/±Inf **values**: they stay `Err`.
- YAML 1.1 bools (`yes`/`on`): yaml.v3 already reads them as strings, so nothing changes.
- Multi-document streams.

## Timeline

Half a day: tests (2 h), pass and messages (1 h), docs, changelog and the superseded note (1 h).

## Risks & Mitigations

| Risk | Likelihood | Mitigation |
|------|-----------|-----------|
| A program relies on `Err` to reject int-keyed files | Low (the Err was undocumented as a validation feature; a search found only the bridge test pinning it, V6) | Changelog `### Changed` says so; the reference page states the new rule |
| Mutating a shared anchored node changes an aliased value | Med if done naively | Copy the key slot (TST-YAMLKEY-04) |
| The `encodePlain` quoting decision shifts because it calls the decoder | Low | It checks value positions too (V5); TST-YAMLKEY-07 pins the bytes |

## Related Documents

- [m-std-yaml.md](../../implemented/v0_30_0/m-std-yaml.md): the row this overturns (scalar keys only).
- [m-std-yaml-mapping-key-order.md](../../implemented/v0_53_0/m-std-yaml-mapping-key-order.md) (neural 0.47): the Node walker this relies on. Distinct: key order, not key type.
- [m-std-yaml-plain-encode.md](../../implemented/v1_0_0/m-std-yaml-plain-encode.md): `encodePlain`'s quoting rule (D3).
- [yaml-roundtrip-date-loss-and-plain-scalars.md](../../planned/ailang-core-triage/yaml-roundtrip-date-loss-and-plain-scalars.md) (neural 0.44): the timestamp rule's triage. Distinct: values, not keys.
- Triage PR #2641: recommends `duplicate-of` m-std-yaml until a doc like this one exists.

## Quorum

Trigger 1 fires (D1 is a design-freeze item a human ratifies). The other triggers do not: no shared
machinery is overridden, there is no cost or schema surface, and every premise is verifiable in-repo.
`ailang design-quorum` has not been run. Run it before D1 is ratified if wanted (cents, off-Anthropic).

## Verification Log

All on 2026-12-05 against dev at 1655581dd.

| # | Claim | How verified | Result |
|---|-------|--------------|--------|
| V1 | The repro fails at HEAD with the reported message | `ailang.cp run` of a module calling `decode("lane:\n  1: \"Advance\"\n  2: \"Research\"\n")` | `err yaml: cannot represent as JSON: json: unsupported type: map[interface {}]interface {}` |
| V2 | The walker's readable message is unreachable for this input | Read `yamlToJSONText`: `json.Marshal(validated)` runs before `orderedYAMLJSON` | Confirmed |
| V3 | yaml.v3 decodes scalar keys with their resolved tag and keeps `Value` as the source text; collection keys error inside yaml.v3 | Standalone probe against the repo's pinned yaml.v3 | `1`→`!!int "1"`, `01`→`!!int "01"`, `0x1F`→`!!int "0x1F"`, `1.0`→`!!float`, `True`→`!!bool "True"`, `~`→`!!null "~"`, empty key→`!!null ""`, `.inf`→`!!float`; `? [a, b]` → `invalid map key: []interface {}{"a", "b"}` |
| V4 | yaml.v3's duplicate check is by key text | Same probe | `1:` + `"1":` → `mapping key "1" already defined`; `null:` + `"null":` → already defined; `1:` + `01:` → accepted |
| V5 | `encodePlain`'s quoting rule checks value positions, so numeric-looking strings stay quoted without code changes | Read `yamlPlainSafe` and `plainYAMLContexts` (`internal/builtins/yaml_plain.go`): the contexts include `k: %s` and `- %s` | Confirmed |
| V6 | Everything that pins the current Err | `grep -rn -i "non-string"` over examples, tests, docs, limitation probes, internal and std; read each hit | `internal/builtins/yaml_test.go:115`, `tests/yaml_bridge_test.ail:55`, `yaml.go` LongDesc and example, `std/yaml.ail:13`, `docs/docs/reference/std-yaml.md:168`, m-std-yaml rows. Not in LIMITATIONS or the active prompt (v0.16.21) |
| V7 | A date key is already a string key | `keepTimestampText` retags keys too; `docs/docs/reference/std-yaml.md:170` says so | Confirmed (31f13bb7a) |

## Implementation Report (2026-12-05)

- `internal/builtins/yaml.go`: `scalarKeysAsText` / `scalarKeyAsText` run right after
  `keepTimestampText`. They replace each non-`!!str` scalar key slot (and each alias key) with a fresh
  `!!str` node holding the source text, so yaml.v3's duplicate check, alias guard and the ordered
  walker see string keys. LongDesc and the `_yaml_to_json("1: a\n")` example now describe the rule.
  `scalarKeysAsText` stays separate from `keepTimestampText` (deferred decision): one mutates, one copies.
- Tests: `yaml_keys_test.go` (TST-YAMLKEY-01…06, 09), `TestYAMLEncodeScalarLookingKeysStayQuoted`
  in `yaml_plain_test.go` (TST-YAMLKEY-07), bridge Test 6 flipped (TST-YAMLKEY-08, evaluator and
  `--strict-bytecode`). YAML tests pass at `-count=20`.
- **Mutation check:** making `scalarKeyAsText` retag the node in place instead of copying fails
  TST-YAMLKEY-04 (`b: *k` became `"1"`), so that test pins the copy rule.
- **Two more tests pinned the old contract** than V6 listed: `TestYAMLToJSON_ValidationCompatibility`
  (`true: x`, `~: x`, `{1: x}` via merge) and `TestYAMLToJSON_ErrorPrefixOnce` (`1: a`). V6's grep
  looked for "non-string" and these fixtures do not say it. The scalar-key inputs were removed (TST-02
  and TST-03 cover them), and the prefix test uses a sequence key instead.
- Wording chosen for the collection-key error: `yaml: line N: a mapping key must be a scalar, not a
  sequence|mapping` (the line of the key, or of the alias used as one).
