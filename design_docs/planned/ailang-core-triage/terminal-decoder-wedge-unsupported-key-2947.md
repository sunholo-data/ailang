# Terminal decoder wedges permanently after one unsupported key (#2947)

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `InputFailure`, `decoder`, `unsupported`, issue `2947`, `terminal` across design_docs/ (planned, implemented, issue-sweep); read `internal/effects/terminal_decoder.go` and `internal/effects/terminal.go`.
- **Estimate**: omitted (design-doc)

**The report.** Issue #2947: one unsupported key breaks all later input on a native
terminal session. Workaround found by the reporter: leave `withTerminal` and enter it
again — the fresh session gets a fresh decoder and input resumes; only bytes read
together with the bad key are lost (verified with Ctrl-A, Alt-Enter, Ctrl-Left,
Shift-Enter). The fix is still wanted because those lost bytes can be real typing, and
the reporter asks that the workaround be documented.

**Mechanism, verified in this tree.** `terminalDecoder.next` / `escape`
(`internal/effects/terminal_decoder.go`) return errors — `unsupported control byte`,
`unsupported escape sequence`, `unsupported control sequence`, `unsupported control
character` — **without calling `d.consume`**, so the offending bytes stay in
`d.pending`. `terminalSession.nextEvent` (`internal/effects/terminal.go`) surfaces the
error as `InputFailure`, and every subsequent read re-decodes the same stuck prefix and
errors again: the session is wedged until teardown. That matches the report exactly.

**Why design-doc, not direct-fix.** The behavior sits on a **recorded design decision**:
[M-TERMINAL-UI-NATIVE-INPUT](../../implemented/v0_54_0/m-terminal-ui-native-input.md)
(v0.54.0) froze the surface at M0 — "malformed/unsupported controls produce InputFailure
and never become executable rendering text" and "Never silently drop keys". Every
remedy contradicts or extends that ruling, so one must be re-ruled, not patched:
- **Skip-and-continue**: consume the bad bytes and report `InputFailure` once — a
  "silent drop" the current design explicitly forbids;
- **New `TerminalKey` case** (e.g. `Unknown`) — changes the frozen `TerminalKey`/ADT
  payload structure (public surface, package-facing);
- **Auto-resync** (scan forward to the next plausible key boundary) — risks eating real
  typing after a genuinely malformed sequence.
Choosing among these, updating the v0.54.0 decision record, and deciding where the
workaround gets documented (docs/reference limitations or the `std/terminal` guide —
it is a product statement about losing bytes) is a design decision, not a 2-line fix.
No existing doc covers recovery after a decode error; the v0.54.0 doc designed the
failure, not the recovery.

Related but out of scope here: `design_docs/planned/m-terminal-ui-loop-lab-hardening.md`
targets the `terminal_ui` *package* (strict-bytecode, keymap), not the core decoder's
error path.
