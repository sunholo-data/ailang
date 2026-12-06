### Changed — std/yaml: scalar mapping keys decode as the text they were written with (2026-12-05)

`std/yaml.decode` and `yamlToJson` used to return `Err` for any mapping key that YAML resolves to a
number, bool or null (`1: a`, `true: x`, `~: y`), with the Go-internal message
`json: unsupported type: map[interface {}]interface {}`. A scalar key now decodes as the string
exactly as written: `lane:\n  1: Advance` gives `{"lane":{"1":"Advance"}}`, `0x1F:` gives `"0x1F"`,
`True:` gives `"True"` (Python's `yaml.safe_load` gives `"31"` and `"true"`). Two keys with the same
text (`1:` and `"1":`) are still `Err`, and `1:` beside `01:` are two keys. A sequence or mapping
used as a key returns `yaml: line N: a mapping key must be a scalar, not a sequence|mapping`
instead of a Go type dump. Values are unchanged (`x: 1` is still `JInt`, `x: .nan` is still `Err`),
and `encode`/`encodePlain` output is byte-identical: number-, bool- and null-looking keys stay quoted.
A program that relied on `Err` to reject int-keyed files must now check keys itself. Reported by
`sunholo/filecrm`. Design: `design_docs/implemented/v1_0_0/m-std-yaml-scalar-keys.md`.
