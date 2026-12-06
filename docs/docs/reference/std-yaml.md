---
reviewBy: 2026-12-28
---

# std/yaml — YAML decoding and encoding

The `std/yaml` module (v0.30.0+) reads YAML into AILANG's existing `Json` ADT. It is a thin, **pure** bridge: a Go-backed builtin parses YAML with `gopkg.in/yaml.v3` and re-emits it as a JSON string, which `std/json.decode` turns into the same `Json` value you'd get from decoding JSON directly. Because the parser is pure Go with no syscalls, `std/yaml` is **WASM-portable** — the same code runs in the browser.

## When to use

Use `std/yaml` when a program needs to read a YAML source — a config file, a tool manifest, a corpus catalogue — inside a single-language AILANG pipeline, instead of shelling out to an external YAML tool. Since YAML 1.2's core schema maps onto JSON types, anything that could equally have been JSON round-trips cleanly.

## API

### `yamlToJson(s: string) -> Result[string, string]`

Converts a YAML string to an equivalent JSON string. Returns `Ok(jsonString)` on success, `Err(message)` on failure.

```ailang
import std/io (println)
import std/yaml (yamlToJson)

func yamlToJsonDemo() -> () ! {IO} {
  match yamlToJson("a: 1\nb: [x, y]\n") {
    Ok(j)  => println(j),          -- {"a":1,"b":["x","y"]}
    Err(e) => println("err: ${e}")
  }
}
```

### `decode(s: string) -> Result[Json, string]`

Decodes a YAML string into the `std/json` `Json` ADT. Equivalent to `yamlToJson` followed by `std/json.decode`, so the entire `std/json` accessor surface (`get`, `getString`, `getInt`, `asNumber`, …) works on the result.

```ailang
import std/io (println)
import std/yaml (decode)
import std/json (getString)

func decodeYamlDemo() -> () ! {IO} {
  match decode("title: Fysik A\nyear: 2026\n") {
    Ok(cat) => match getString(cat, "title") {
      Some(t) => println("title: ${t}"),
      None    => println("no title")
    },
    Err(e) => println("parse failed: ${e}")
  }
}
```

### `encode(j: Json) -> Result[string, string]`

Encodes the shared `Json` ADT into one deterministic block YAML document
(v0.53.0+). It is pure and WASM-portable. Returns `Ok(yamlString)` or
`Err(message)` for non-finite numbers, including nested NaN or infinities.

```ailang
module examples/yaml_encode
import std/yaml (encode)
import std/json (JObject, JString, JInt)
import std/result (Ok, Err)
import std/io (println)

export func main() -> () ! {IO} =
  match encode(JObject([
    {key: "title", value: JString("Fysik A")},
    {key: "year", value: JInt(2027)}
  ])) {
    Ok(s) => println(s),
    Err(e) => println("encode failed: ${e}")
  }
```

The YAML bytes are:

```yaml
"title": "Fysik A"
"year": 2027
```

All keys and string values use double quotes and JSON-compatible escaping.
Multiline strings contain escaped `\n`, with YAML-sensitive control and line
separator characters emitted as Unicode escapes (also U+FFFE/U+FFFF).
Keys whose quoted representation reaches 1024 characters use explicit `? "key"` / `: value` block syntax to avoid YAML’s
simple-key length limit. Nonempty collections use block style and two-space indentation; only empty collections use `[]` or `{}`.
Output ends in exactly one newline, with no wrapping, tags, document markers,
anchors, or block literal/folded strings.

Object pairs emit in their original list order, including duplicate keys.
Re-decoding a duplicate-key object returns `Err` naming the duplicated key.
For finite numbers and recursively unique object keys, matching an encoded
`Ok(s)` and then calling `decode(s)` preserves the Json value **modulo recursive
object key order**: today's decode sorts keys. Exact equality holds for sorted
objects; encode does not depend on the sibling decode-order improvement.
Numbers follow `std/json`'s canonical formatting, including signed zero, except
that a whole-number `JNumber` keeps float syntax (`1.0`, `100000000000000000000.0`)
so it decodes back as `JNumber`, not `JInt`.
Integer payloads from the WASM bridge emit without conversion to float; decoding
still uses the shared Json number representation and its precision limits.
Arbitrary AILANG records and other ADTs are not accepted as input.

### `encodePlain(j: Json) -> Result[string, string]`

The same document as `encode` — layout, indentation, key order, duplicate keys,
numbers and `Err` cases are identical — but keys and strings are written
**plain** (unquoted) wherever that reads back as the same string, and
double-quoted exactly as `encode` would everywhere else (v1.0.0+). Use it for
files people edit by hand: decoding such a file, changing one field and writing
it with `encodePlain` produces a one-line diff instead of re-quoting every line.
`encode`'s always-quoted bytes are unchanged.

```ailang
module examples/yaml_encode_plain
import std/yaml (encodePlain)
import std/json (JObject, JString, JInt)
import std/result (Ok, Err)
import std/io (print)

export func main() -> () ! {IO} =
  match encodePlain(JObject([
    {key: "title", value: JString("Fysik A")},
    {key: "since", value: JString("2026-12-03")},
    {key: "flag", value: JString("true")},
    {key: "year", value: JInt(2027)}
  ])) {
    Ok(s) => print(s),
    Err(e) => print("encode failed: ${e}")
  }
```

The YAML bytes are:

```yaml
title: Fysik A
since: 2026-12-03
flag: "true"
year: 2027
```

**Quoting rule.** A key or string is written plain exactly when it is a
non-empty single line with no control, tab, line-separator, BOM or other
character `encode` would escape, **and** `decode` reads the plain text back as
the same string in every position the layout can put it (whole document,
mapping key, mapping value, sequence item, nested). The rule depends only on
the text, never on where it appears or on the rest of the document. So these
stay quoted: anything YAML resolves to another type (`true`, `True`, `null`,
`~`, `42`, `1.0`, `1e3`, `.inf`, `0x1F`, `012`, `1_000`), text starting with an
indicator (`- a`, `? a`, `#x`, `&a`, `*a`, `!a`, `|`, `>`, `'a'`, `"a"`, `%`,
`@`, `` ` ``, `[`, `{`), text containing `: ` or ` #`, `<<`, `---`, `...`,
leading or trailing spaces, the empty string, and multi-line text. Dates are
written plain, because `decode` reads a date as the text written (see below).

**Interoperability.** The rule is `std/yaml`'s own YAML 1.2 reading. Words
that only YAML 1.1 treats as booleans (`yes`, `no`, `on`, `off`) and dates
are written plain; a YAML 1.1 or timestamp-aware reader (PyYAML, for example)
may read them as a boolean or a date. Use `encode` when the file is read by
such tools.

**Round trip.** For every `Json` value `j` that `encode` accepts, matching
`Ok(s)` from `encodePlain(j)` and calling `decode(s)` gives the same value as
decoding `encode(j)`.

## Semantics and limits

- **Key order.** Mapping keys are emitted in document order, including nested mappings and mappings in sequences. `decode` preserves that order in `std/json.keys`. Merge keys (`<<`) insert inherited keys at the merge position in source order; explicit keys override inherited keys regardless of position, and earlier sources in a merge sequence win conflicts. Nothing is sorted.
- **Single document.** Only the first document of a multi-document stream (`---` separated) is read. `decodeAll` is future work.
- **Mapping keys are the text you wrote.** JSON object keys are strings, so a scalar key decodes as the string it was written with, whatever type YAML gives it: int, float, bool, null or timestamp. A quoted and a plain key with the same text are the same key.

  | YAML | Decodes to |
  |------|-----------|
  | `1: a` / `01: a` / `0x1F: a` | `{"1":"a"}` / `{"01":"a"}` / `{"0x1F":"a"}` |
  | `1.0: a` / `1e3: a` / `.inf: a` | `{"1.0":"a"}` / `{"1e3":"a"}` / `{".inf":"a"}` |
  | `true: a` / `True: a` | `{"true":"a"}` / `{"True":"a"}` |
  | `~: a` / `null: a` / `? ` (empty key) `: a` | `{"~":"a"}` / `{"null":"a"}` / `{"":"a"}` |
  | `2026-12-03: a` | `{"2026-12-03":"a"}` |
  | `1: a` then `01: b` | `{"1":"a","01":"b"}`: different text, different keys |
  | `1: a` then `"1": b` | `Err` (`mapping key "1" already defined`) |
  | `? [a, b]` `: c` | `Err` (`yaml: line 1: a mapping key must be a scalar, not a sequence`) |

  Only keys change: the value `x: 1` is still `JInt(1)`. **This differs from Python:** `json.dumps(yaml.safe_load(...))` turns `0x1F:` into `"31"` and `True:` into `"true"`; `std/yaml` keeps the spelling. To use a key as a number, parse it with `std/string`. `encode` and `encodePlain` still quote number-, bool- and null-looking keys (`"1": a`), so other YAML readers see a string key. (Up to v1.0.0-rc.4 a non-string scalar key returned `Err`.)
- **No silent coercion of values.** A **`NaN` / `±Inf` float value** has no JSON representation and returns `Err` rather than a guessed value.
- **Dates and timestamps decode as the text you wrote.** The parser (like YAML 1.1) resolves an unquoted `2026-12-03` (or `2026-12-03T10:00:00+05:00`) to a timestamp, and JSON has no date type. `std/yaml` keeps such a scalar as the string exactly as written: `date: 2026-12-03` decodes to `JString("2026-12-03")`, the same value as the quoted `date: "2026-12-03"`, and an offset or fractional seconds stay verbatim — nothing is normalised to UTC or RFC 3339. An explicit `!!timestamp` tag is treated the same way, and a date used as a mapping key is a string key. An explicit `!!timestamp` whose text is not a timestamp returns `Err`. (Up to v1.0.0-rc.4 an unquoted date decoded as `"2026-12-03T00:00:00Z"`.)
- **Error messages** start with a single `yaml: ` prefix, for example `yaml: line 1: did not find expected ',' or ']'`.
- **Anchors and aliases work but are not preserved.** `a: &x 1\nb: *x` decodes to `{"a":1,"b":1}`; the output is plain JSON with no anchor structure.
- **Numbers keep YAML's own int/float distinction.** A YAML integer (`2026`, `0x10`, `1_000`) that fits int64 decodes as `JInt(int)`, exactly. A YAML float (`1.0`, `1e3`, `!!float 3`, `2.5`) decodes as `JNumber(float)`, whole or not: `yamlToJson` writes it with float syntax (`1.0`, `1000.0`). An integer outside int64 decodes as `JNumber`, nearest float. `encode` writes a whole-number `JNumber` as `1.0` for the same reason, so `Json → YAML → Json` keeps the constructor.
- **Empty input decodes to `JNull`** (`yamlToJson("")` returns `Ok("null")`).

## Run the examples

```bash
ailang run --caps IO --entry main examples/runnable/yaml_config.ail
# Output:
#   title: Fysik A
#   year: 2026
```

For decode → edit → encode:

```bash
ailang run --caps IO --entry main examples/runnable/yaml_roundtrip.ail
# "title": "Fysik A"
# "year": 2027
```

## See also

- [`std/json`](./stdlib) — the `Json` ADT and its accessors, which `std/yaml.decode` reuses.
