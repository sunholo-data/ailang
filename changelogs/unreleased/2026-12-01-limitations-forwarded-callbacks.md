### Changed — Known limitation recorded: static effect checking of forwarded callbacks

`docs/LIMITATIONS.md` and the limitations reference gain a row, backed by two probes
(`docs/limitation_probes/callback_handoff_unchecked.ail`, `callback_result_unchecked.ail`):
`ailang check` can still accept a function whose callback performs undeclared effects when
the callback is forwarded instead of called — a function literal passing its own `! {e}`
callback on inside a list or record (#2551), or an unannotated callback parameter that
returns a function (#2557). The runtime capability gate refuses the effect. Workaround:
write a concrete row on the callback type (`! {IO}`), which #2542 charges at every
caller-supplied position. These are soundness fixes for a 1.0.x release.
