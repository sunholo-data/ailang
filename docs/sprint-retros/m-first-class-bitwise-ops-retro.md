# M-FIRST-CLASS-BITWISE-OPS sprint retrospective

The VM and verifier tracks ran in separate worktrees against the approved source pin. Integration was conflict-free. The seven opcodes, W5 modulo lowering, BV64 goals, and chess workload are on the planner's work branch.

- The native-table experiment used the same compiler and opcost inputs as the pinned binary. Opcodes reduced the bitwise loop median from 1.759 s on native dispatch to 1.277 s, with arithmetic at 1.226 s.
- Chess perft improved 1.63× and kept both position counts and all four replay outputs. The head profile's top 30 no longer contains `adaptBuiltin`.
- The verifier corpus preserved every unaffected result. The new `bit` and `knightMask` contracts verify in BV64, and the solver reaches the existing unrolling frontier on `popcount`.
- A focused review exposed an unchecked runtime trap in contracts. The regression fixtures now cover clause order, short-circuiting, helper calls, and specialized predicate lambdas.

Concurrent CLI links exceeded the executor's memory limit. Serial builds and a stripped native-experiment binary recovered the necessary measurements. Whole-repo tests and lint also encountered host limits. The implementation report records the local outcomes and the narrower executable checks that passed.

The planning estimate was five working days and about 1,085 changed lines. This run used parallel implementation tracks and separate timing and verification windows. Implementation, fixtures, and user-facing docs changed 2,099 lines including additions and deletions. Solver rows, profiles, replay snapshots, and sprint paperwork are excluded from that count.
