### Fixed — `ailang verify --exercise` hung on a function that never returns (2027-01-02)

`verify --exercise` accepted `--timeout` but did not apply it to the functions it ran, so one verified function that
never returns hung the command. Each function is now stopped at the limit, and the next one is exercised:

```
VERIFIED (not exercised: time limit of 2s reached on x=520)
```

The evaluation itself is stopped, on the bytecode VM and on the evaluator; nothing keeps running in the background. Both
engines check for the stop when they enter an AILANG function, so a single long built-in call finishes first. The limit
is for all the random inputs of a function together, and inputs found by Z3 get the same time again. A function that
passed some inputs before the limit is still `not_exercised`, and the reason counts those inputs. Computing the module's
top-level values has the same limit. Exit codes are unchanged.

Slice S1 of `design_docs/planned/v1_11_0/m-intent-assurance.md` (TST-INTENT-17).
