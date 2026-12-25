### Fixed — a recursive value with a local binding gave a wrong answer on the VM (2026-12-25)

`letrec f = { let k = 3; \n. if n == 0 then k else f(n - 1) + k }` lost its inner `let`. If the module had a
top-level `k`, the VM used that one and printed a wrong result without an error. Any `letrec` whose value is not
directly a function literal (a block, an `if`, a `match`, a call, a record) now runs on the VM and gives the
evaluator's result, including `RT_REC_001` when the value is read before it exists.

### Changed — the bytecode VM compiles functions of any size (2026-12-25)

A function needing more than 256 registers, or more than 255 parameters, constructor fields, captured variables or
updated fields, ran on the evaluator, and `--strict-bytecode` refused it with `BC001`. A branch of more than 32767
instructions sent the whole program there. Such functions now compile to a second instruction form that keeps
variables in numbered slots. Functions that compiled before keep the same instructions. First phase of
[M-VM-SINGLE-ENGINE](../design_docs/planned/v1_7_0/m-vm-single-engine.md).

### Changed — a function literal's own `@limit` and `@min` are always enforced (2026-12-25)

A function literal that declares a budget, a `Rand` mode or a `Net` scope now runs on the VM. Its budget holds for
each call. Before, the function around it ran on the evaluator, which ignored the literal's budget when that
function was `main`, so a program that exceeds such a budget now stops with `budget exhausted` or `budget underrun`.
