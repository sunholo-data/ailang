### Fixed — std/yaml decode no longer turns unquoted dates into RFC 3339 timestamps (2026-12-05)

Reported by sunholo/filecrm against v0.64.1: `decode("evidence:\n  - date: 2026-12-03\n")` followed by
`encode` wrote `"date": "2026-12-03T00:00:00Z"`. yaml.v3 resolves an unquoted `2026-12-03` to
`!!timestamp` and decodes it as a Go `time.Time`, which `json.Marshal` printed in RFC 3339 form, so the
unquoted date changed value while the quoted `"2026-12-03"` did not. Every `!!timestamp` scalar,
implicit or explicitly tagged, keys included, now decodes as the string exactly as written: a date
stays date-only and an offset such as `+05:00` stays verbatim. An explicit `!!timestamp` whose text is
not a timestamp still returns `Err`. Documented under "Semantics and limits" in the std/yaml reference.

### Fixed — std/yaml error messages no longer read `yaml: yaml: …` (#2146 item 3) (2026-12-05)

yaml.v3's errors already start with `yaml: `, and the bridge prefixed them again. The prefix now
appears once (`yaml: line 1: did not find expected ',' or ']'`).
