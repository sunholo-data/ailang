# Terminal decoder wedges session on first unsupported byte/sequence

- **Date**: 2026-12-23
- **Class**: bug (carrying a feature request)
- **Recommend**: design-doc
- **Searched**: `terminal`, `readEvent`, `bracketed paste`, `control byte`, `unsupported control`, `paste`, `0x01`, `Shift-Enter` across `design_docs/`, `internal/`, `std/`; inspected `design_docs/planned/ailang-core-triage/` and `ailang-core-backlog.md`; read `design_docs/implemented/v0_54_0/m-terminal-ui-native-input.md` and `internal/effects/terminal_decoder.go`.
- **Estimate**: ~15–30 lines in `internal/effects/terminal_decoder.go` (bug half) — exceeds `DIRECT_FIX_MAX_LINES` (2), and the recovery semantics it would change are explicitly frozen by the shipped design, so `design-doc` regardless.

The report is accurate and reproduced against the code. In `internal/effects/terminal_decoder.go`, `next()` returns an error without consuming the offending bytes on every failure path: the `b < 32` branch ("unsupported control byte"), `unsupported control character` (U+0080–U+009F), invalid/incomplete UTF-8, and in `escape()`: "unsupported escape sequence", "malformed control sequence", "unsupported control sequence" (unknown CSI/SS3 final), and "incomplete escape sequence" at the ambiguity deadline. Since the bytes stay in `d.pending`, every subsequent `readEvent` re-decodes the same bytes and returns `InputFailure` again — one Ctrl-A (0x01), Alt-Enter, Shift-Tab (`ESC[Z`), Ctrl-Left (`ESC[1;5D`) or bracketed paste permanently kills all later input for the session. Verified against v1.5.0 (7e86a51) / dev d53e0d05.

The shipped design (`design_docs/implemented/v0_54_0/m-terminal-ui-native-input.md`, decoder section) says "malformed/unsupported controls produce InputFailure and never become executable rendering text" and freezes the TerminalError payload, but is **silent on recovery**: it does not say whether the session survives an InputFailure. Consuming before erroring is the obvious remedy, but the contract has multiple acceptable shapes (consume-and-continue; poison the session and surface a distinct closed/wedged state; per-class handling, e.g. treat unknown-CSI as `Escape`/drop vs hard failure) — row 3, and it revises the frozen error semantics of a released public surface (row 4).

The feature half — events for Ctrl+letter, modified Enter/arrows/Tab, and `Paste(string)` with bracketed paste — is explicitly **deferred future work** of the same design ("Mouse reporting, modifier-complete keyboard protocols and bracketed-paste negotiation are future work"); no follow-up design doc exists yet (`grep` for `paste`/`modifier` in `design_docs/` returns only archive/mission-log hits), and `std/terminal.ail`'s `TerminalKey` has no Ctrl/Alt/Shift or Paste variants. That is a new public-surface design building on the v0_54_0 doc, not a duplicate of it.

Recommend one design doc covering both halves: the decoder recovery contract (which paths consume, what a caller sees after InputFailure) plus the extended event surface (kitty/CSU-style modifiers, bracketed paste gated on `withTerminal`). Bug report is otherwise actionable as written — keep the repro table.

No implementation, message acknowledgement, or dispatch performed.
