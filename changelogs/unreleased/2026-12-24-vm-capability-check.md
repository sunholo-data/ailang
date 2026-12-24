### Security — The VM ran `std/zip` without the FS capability (2026-12-24)

The bytecode VM is the default engine since v1.6.0. It left the capability check to each built-in, and
the five `std/zip` built-ins (`listEntries`, `readEntry`, `readEntryBytes`, `createArchive`,
`createArchiveWithBytes`) had none. A program run without `--caps FS` could read and create archives.
Its type still had to declare `! {FS}`, and a sandbox (`AILANG_FS_SANDBOX`) still applied.

Affected: v1.6.0 by default, and v1.4.1 and v1.5.0 with `--bytecode`. `--evaluator` was not affected.

Both engines now use the same check before a built-in runs, so budgets agree too:

- `@limit`, `@min` and the operator budget count calls to `std/zip`, `httpRequest`, `httpRequestBytes`,
  `httpGet` and `httpPost`. The VM did not count them.
- `asyncExecProcess`, `asyncExecProcessLines` and `asyncExecProcessStream` count towards `Process`, as
  on the evaluator. They already needed the Process capability.
- `std/debug` `log` and `check` count once, not twice. With `Debug @limit=1` the first call failed.
- `cancelProcessSource` counts once towards `Process`. The evaluator counted it twice.

A program that stayed inside a limit only because the VM did not count can now stop with
`budget exhausted`.
