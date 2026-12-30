### Fixed — nested `ailang run` `std/process.execWith` timeout kills child process groups promptly (#3094)

When an AILANG program invoked another `ailang run` via `std/process.exec` or `execWith`, the inner runtime unconditionally marked itself as contained by a supervisor process group (`proctree.StayInOwnerGroup`), causing its own `execWith` timeouts to kill only the direct child and wait 5 seconds on `WaitDelay` while leaving grandchildren running.

`runlife` now distinguishes policy-group-contained sessions (from `--policy` supervisors or nested `exec` calls inside a policy worker) from plain nested `ailang run` sessions, so plain nested runtimes isolate and kill each `exec`/`execWith` process group immediately on timeout. In addition, `std/process` now cancels same-runtime children cooperatively via `runlife` on `timeoutMs`, ensuring an outer timeout cleanly shuts down the inner runtime's own child process groups and receives its cleanup receipt.
