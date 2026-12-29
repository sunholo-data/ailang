### Added — `std/bytes.toStringChecked` refuses bytes that are not UTF-8 (2026-12-29)

`toStringChecked(b) -> Result[string, string]` returns `Ok(text)`, or an `Err` naming the offset and
value of the first byte that is not valid UTF-8. `toString` never checked: its documentation said
bad bytes became U+FFFD, but they stay in the string unchanged. Its behaviour is the same as
before; the documentation now says what it does. Use `toStringChecked` for bytes from a file, a
network peer or a decrypted message. Example: `examples/runnable/bytes_checked_decode.ail`.

### Fixed — `std/datetime.parseInTimezone` follows one rule at clock changes in every zone (2026-12-29)

A local time that the clocks skip was moved forward in some zones (Copenhagen, Beirut), moved back
in others (02:30 in New York became 01:30) and refused where moving back crossed midnight
(`invalid calendar date` for 2001-10-14 00:00 in São Paulo). A time that happens twice gave the
second occurrence east of Greenwich and the first west of it. The rule is now the one in RFC 5545:

- a skipped time moves forward by the length of the gap (02:30 becomes 03:30);
- a repeated time is the first occurrence, unless `%Z` names the other (`01:30 EST`).

This changes the result for skipped times in zones west of Greenwich and for repeated times in
zones east of it. `parseInTimezone` is `@experimental`.
