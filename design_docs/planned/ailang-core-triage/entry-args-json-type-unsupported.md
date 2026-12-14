# `--args-json` rejects a `Json`-typed entry parameter

- **Date**: 2026-11-14
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `grep -rli argdecode design_docs/`, `"args decode"`, `"entry argument"`, `Json` across design_docs/planned (incl. the ailang-core-triage backlog and `unknown-type-name-in-signature.md`, `imported-type-generator-skips-json.md`), and `args` in `ailang-core-backlog.md`. No doc rules on what `--args-json` may decode into.
- **Estimate**: omitted (design-doc)

Reproduced locally on v1.0.0 (`32083c8`): a `Json`-typed entry fails with exactly the
reported `failed to decode arguments: unsupported type constructor: Json (only scalars,
list[T], records and record type aliases decode from JSON)`.

Mechanism: `internal/runtime/argdecode/argdecode.go` (`decoder.value`) only accepts
scalar `TCon`s, `list[T]`, records, and record type aliases via `AliasLookup`
(`iface.GetTypeAlias`, fed from `internal/runner/entrypoint.go`
`decodeEntrypointArgs`). `Json` is not an alias — it is a builtin-home nominal
`TCon` (`types.BuiltinHome("Json") == "std/json"`, `internal/types/nominal.go:94`)
whose definition is the ADT `JNull | JBool | JNumber | JString | JArray | JObject |
JInt` (`std/json.ail:14`), so `expand` leaves it untouched and it falls into the
`default:` arm.

One correction to the report's premise: decoding JSON into `Json` is **not** the
identity. `Json` is a user-visible sum type; the decoded value is a tree of
`TaggedValue`s (`internal/builtins/json_decode.go` `valueToJSON`), and the JInt-vs-
JNumber split is a real convention ("integral literal fitting int64 → JInt, everything
else → JNumber", documented on `_json_decode`) that differs from argdecode's own
int/float heuristics. That said, the machinery for the walk already exists and is
shared by both engines: `eval.DecodeJSONString` (`internal/eval/json_decode_core.go:211`), the
same walk `_json_decode` wraps. So the feature is close, not free — the open
questions are design, not plumbing:

1. **Scope**: special-case only the `Json` builtin TCon (routing the raw string
   through `DecodeJSONString`), or introduce general ADT decoding for entry args?
   A special case is small; general ADT decoding is a semantics change with
   constructor-arity, nested-ADT and ambiguity rules.
2. **Plumbing**: `argdecode` currently consumes an already-unmarshalled
   `interface{}` (`unmarshalWithNumbers`), which has thrown away the raw text the
   Json walk wants — the entry path must carry the original string through (or
   re-marshal, which risks reserialisation drift).
3. **Message**: regardless of 1–2, the error should suggest the working
   alternative (declare a record type / use `std/json.decode` on a `string`
   parameter) when the expected type is an unsupported constructor.

This is the public `ailang run --args-json` decode surface (row 4) with at least two
acceptable shapes (row 3), so: design doc.

**Suggested next step**: small design doc deciding special-case vs general ADT
decode and the string-plumbing route; cite `eval.DecodeJSONString` as the existing
single-source-of-truth walk and the `_json_decode` JInt/JNumber convention as the
number semantics to reuse. The message-only improvement (item 3) could land as a
direct fix ahead of the doc if the maintainer wants interim DX relief.
