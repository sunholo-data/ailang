### Changed — Documented that std/process does not contain descendants that leave the process group (#2037)

`docs/LIMITATIONS.md` and the effects reference now state the boundary. A `std/process` timeout, `cancelProcess` or owner exit kills the child's process group. A descendant that calls `setsid` or daemonizes has left that group and keeps running.

Stronger containment (cgroups, a subreaper, `Pdeathsig`) is out of scope. These are Linux-only, and AILANG makes the same containment promise on macOS. Ruled as D-TRIAGE-39.
