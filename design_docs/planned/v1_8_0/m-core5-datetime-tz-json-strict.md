# M-CORE5-DATETIME-TZ-JSON-STRICT: `std/datetime` IANA Timezones & strftime/strptime, and `std/json` Strict Decode

**Status**: Implementing
**Parent**: [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) (Track B, Core-5)
**Target**: v1.8.0 (`@experimental` pure exports in `std/datetime` and `std/json`)

## Goal

Close two foundational pure-stdlib gaps required by Wave 3 packages (scheduling/cron, ETL, logging, API validation, and config loading):

1. **`std/datetime`**: deterministic, host-independent IANA timezone lookup and strftime/strptime formatting/parsing using Go's embedded `time/tzdata` database.
2. **`std/json`**: strict RFC 8259 decoding (`decodeStrict`) that rejects duplicate object keys at any depth (with offending key path), rejects trailing data and invalid UTF-8 / control bytes / lone surrogates, and preserves exact int64 numbers via `JInt`.

## Public API (all `@experimental`, pure, `Since: "v1.8.0"`)

### `std/datetime`

| Export | Signature | Builtin | VM Handler |
|--------|-----------|---------|------------|
| `formatWith` | `(tsMs: int, pattern: string) -> Result[string, string]` | `_dt_formatWith` | `builtinDtFormatWith` |
| `parseFormat` | `(input: string, pattern: string) -> Result[int, string]` | `_dt_parseFormat` | `builtinDtParseFormat` |
| `formatInTimezone` | `(tsMs: int, tzName: string, pattern: string) -> Result[string, string]` | `_dt_formatInTimezone` | `builtinDtFormatInTimezone` |
| `tzOffsetMs` | `(tsMs: int, tzName: string) -> Result[int, string]` | `_dt_tzOffsetMs` | `builtinDtTzOffsetMs` |
| `tzAbbrev` | `(tsMs: int, tzName: string) -> Result[string, string]` | `_dt_tzAbbrev` | `builtinDtTzAbbrev` |
| `localComponentsInTz` | `(tsMs: int, tzName: string) -> Result[{ year: int, month: int, day: int, hour: int, minute: int, second: int, offsetMs: int }, string]` | `_dt_localComponentsInTz` | `builtinDtLocalComponentsInTz` |
| `parseInTimezone` | `(input: string, pattern: string, tzName: string) -> Result[int, string]` | `_dt_parseInTimezone` | `builtinDtParseInTimezone` |

#### Supported Format Directives

`%Y` (4-digit year), `%m` (01–12), `%d` (01–31), `%H` (00–23), `%M` (00–59), `%S` (00–59), `%f` (microseconds, 6 digits on format / 1–6 digits on parse), `%Z` (zone abbreviation), `%z` (`+HHMM`/`-HHMM` on format; also accepts `+HH:MM`/`-HH:MM`/`Z` on parse), `%A`/`%a` (full/short English weekday), `%B`/`%b` (full/short English month), `%%` (literal `%`).

Unknown directives and trailing `%` return `Err`.

#### Determinism Rules

- `internal/builtins/datetime_tz.go` blank-imports `_ "time/tzdata"`, embedding the IANA timezone database in the binary so results do not depend on host OS tz files.
- Empty timezone names (`""`) and `"Local"` are explicitly rejected so pure functions never silently consult the host OS timezone.
- Loaded `*time.Location` values are cached in a `sync.Map`.
- `parseFormat` and `parseInTimezone` use a dedicated strftime parser (not Go magic-date layout translation), validate calendar dates (e.g., reject Feb 30), validate weekday consistency when `%A`/`%a` is provided, reject conflicting month directives (`%m` vs `%B`/`%b`), and reject trailing input.
- In `parseInTimezone`, if an explicit `%z` offset is present in the input it overrides the timezone's default offset for that instant.

### `std/json`

| Export | Signature | Builtin | VM Handler |
|--------|-----------|---------|------------|
| `decodeStrict` | `(input: string) -> Result[Json, string]` | `_json_decode_strict` | `builtinJsonDecodeStrict` |

#### Strict RFC 8259 Rules

Implemented as a single generic recursive-descent parser `DecodeJSONStrict[V any](input string, sink eval.JSONSink[V]) (V, error)` shared by the evaluator (`eval.TaggedJSONSink{}`) and bytecode VM (`vmJSONSink{}`):

1. Rejects duplicate object keys at any nesting depth (after JSON string unescaping, so `"\u0061"` and `"a"` collide) with the offending JSON path (e.g., `decodeStrict: duplicate object key "a" at $.items[1].a`).
2. Rejects trailing non-whitespace bytes after the single top-level value with byte offset (`decodeStrict: trailing data at offset N`).
3. Strictly enforces RFC 8259 whitespace (` `, `\t`, `\n`, `\r`), UTF-8 validity, string escapes (rejecting unescaped U+0000–U+001F and lone UTF-16 surrogates; decoding valid surrogate pairs), number syntax (rejecting leading zeros, leading `+`, trailing `.`), and no trailing commas.
4. Enforces a maximum nesting depth (`1024`) to prevent stack overflow on pathological inputs.
5. Preserves exact 64-bit integer numbers via `eval.JSONNumber`: integer-syntax literals fitting `int64` (except `"-0"`) become `JInt(int)`; fractions, exponents, `"-0"`, and integers outside `int64` become `JNumber(float)`; out-of-range floats (e.g. `1e400`) return `Err`.

## Non-Goals

- Changing existing `std/json.decode` (remains backward compatible).
- Locale-specific month/weekday names (English POSIX names only for determinism).
