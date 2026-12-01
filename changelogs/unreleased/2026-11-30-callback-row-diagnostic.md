### Fixed — `TC_CALLBACK_ROW_001` instead of an internal invariant for an undeterminable callback hand-off (#2324, #2314)

`ailang check` reported a checker crash as a diagnostic in two shapes:

- `internal invariant: missing or malformed ApplicationEffects (LatentParamMask)` when a function
  literal written with an effect variable (`func(x: int) -> int ! {e} { x + 1 }`) was handed to a
  function that calls it (#2324);
- `internal invariant: missing callback row` when a record, list or tuple of closures
  (`{lower: [float -> float], upper: [float -> float]}`) was handed to a function (#2314, from
  stapledons_godot).

Both now fail with the user-facing `TC_CALLBACK_ROW_001`, which names the function and the call site
and suggests a fix that checks: give the literal a closed effect row (`! {}`, or the effects it
performs such as `! {IO}`) or leave its effects unannotated; for data, write the effect row on the
stored arrow types (`[float -> float ! {}]`). `check --json` reports the code with its line. The
programs stay rejected even when they are effect-correct — a known false rejection, listed under
Known Limitations until arrows carry their parameter tails in their latent row, as #2542 did for
contract tails. Closing the undetermined row to `{}` instead was measured to hide effects.

The two assertions that remain unreachable from source (no published record for a typed
application; fewer callback rows than arguments) still report an internal invariant.

The REPL/WASM module registry (`ModuleRegistry.LoadModule`) gives the CLI's verdict on every repro
of #2324 and #2314; it enforces written effect rows since #2542.
