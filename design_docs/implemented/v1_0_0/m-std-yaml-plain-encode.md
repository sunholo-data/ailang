# M-STD-YAML-PLAIN-ENCODE — `std/yaml.encodePlain`: diff-friendly YAML for hand-edited files

**Status**: Implemented 2026-12-05 on dev (ships with v1.0.0).
**Target**: v1.0.0
**Priority**: P2 — additive stdlib function; nothing existing changes.
**Source**: sunholo/filecrm feedback (v0.64.1), relayed with the date-decoding bug fixed in the same change.
**Builds on**: [M-STD-YAML-ENCODE](../v0_53_0/m-std-yaml-encode.md). Its D6 (always-quote dialect) stays frozen; its Future Work named exactly this: "Plain-scalar (unquoted) emission mode as a separate dialect decision … additive behind a new policy, never a change to this dialect's pinned bytes."

## Problem

filecrm keeps records as YAML files that people edit by hand, with unquoted keys, strings and
dates. A program that decodes such a file, changes one field and writes it back with
`std/yaml.encode` gets every key and string double-quoted (D6), so a one-field edit becomes a
whole-file diff and review stops being useful.

## Decision

1. **Additive function, D6 untouched.** `export func encodePlain(j: Json) -> Result[string, string]`
   in `std/yaml`. `encode`'s output bytes do not change; its golden fixtures pass unmodified.
2. **A rewrite of encode's output, not a second emitter.** `encodePlain(j)` is
   `encode(j)` followed by the pure string builtin `_yaml_plain_restyle`, which parses
   encode's canonical text back into the `Json` value (yaml.Node keeps order and duplicate
   keys) and emits it again through encode's own `emitYAML`, with only the string writer
   swapped. Consequences: layout, indentation, key order, duplicate keys, number text and every
   `Err` are encode's by construction; and because the builtin is `string -> string`, the VM runs
   it through the generic bridge, so evaluator and VM give identical bytes without a VM-native
   twin (which `_yaml_encode` needs, because it takes a `Json`). The restyler accepts encode's
   dialect only — double-quoted keys and strings, plain `null`/`true`/`false`, numbers whose text
   re-emits identically, block collections, `[]`/`{}` — and returns `Err` for anything else.

## Quoting rule

A key or string `s` is written plain exactly when:

- `s` is non-empty, valid UTF-8, a single line, and contains no character encode would escape or
  that YAML treats as a break or BOM (C0 controls including tab, DEL, C1 including NEL, U+2028,
  U+2029, U+FEFF, U+FFFE, U+FFFF); **and**
- `std/yaml`'s own decoder (`yamlToJSONText`, the code behind `decode`) reads the plain text
  back as the JSON string `s` in **every** block position the layout can produce: whole document,
  mapping value, mapping key, sequence item, nested sequence item, first key of a mapping in a
  sequence, nested mapping key.

Otherwise `s` is written exactly as encode writes it. The rule is a pure function of the text:
it does not depend on the position or the rest of the document, so the same string is always
written the same way. The oracle is the real decoder rather than a hand-kept list, so reserved
words and case variants, numeric lookalikes (`012`, `1_000`, `0x1F`, `.inf`), indicators, `: `,
` #`, merge keys (`<<`) and document markers (`---`, `...`, caught only by the whole-document
position) are quoted because decode would not give them back, not because a list names them.

**Dates.** After the same change's fix, `decode` reads every `!!timestamp` as the text written,
so `2026-12-03` passes the oracle and is written plain. This is deliberate: filecrm's
hand-written dates stay byte-identical on re-encode. yaml.v3's own encoder would quote them.

**Interop caveat (documented).** The rule is std/yaml's YAML 1.2 reading. `yes`/`no`/`on`/`off`,
`1:20` and dates are written plain; a YAML 1.1 or timestamp-aware reader may resolve them
differently. Use `encode` for such consumers.

## Round-trip contract

For every `Json` value `j` that `encode` accepts, `decode(encodePlain(j))` equals
`decode(encode(j))` — byte for byte in the ordered JSON bridge, so key order included. With no
string that can go plain (only numbers, booleans, nulls), `encodePlain(j)` equals `encode(j)`
byte for byte.

## Tests

`internal/builtins/yaml_plain_test.go`:

- `TestYAMLEncodePlainRoundTripCorpus` — ~150 adversarial strings (every reserved word and case
  variant, YAML 1.1 words, numeric and date lookalikes, every indicator at start/middle/end,
  whitespace, controls, line breaks, unicode, lengths around the 1024-character simple-key
  limit), each as a document, key, value, sequence item and inside nested maps and lists; asserts
  the ordered JSON of `decode(encodePlain(j))` equals that of `decode(encode(j))` and that the
  string comes back.
- `TestYAMLEncodePlainQuotingRule` — pins which strings go plain and which keep encode's form.
- `TestYAMLEncodePlainFixtures` — exact bytes (scalars, empty collections, order and duplicates,
  the filecrm shape, nested layout, explicit long keys) and determinism.
- `TestYAMLEncodePlainOneLineDiff` — a hand-written file re-encodes byte for byte; one edit
  changes one line.
- `TestYAMLEncodePlainNumbersMatchEncode`, `TestYAMLPlainRestyleRejectsNonCanonical`,
  `TestYAMLPlainRestyleRegistration`.

Mutation checks: dropping the decode oracle fails the corpus; keeping only the key and value
positions lets `---` and `...` through and fails the corpus. Example:
`examples/runnable/stdlib/yaml_plain_encode.ail` (same bytes on evaluator and `--strict-bytecode`).
