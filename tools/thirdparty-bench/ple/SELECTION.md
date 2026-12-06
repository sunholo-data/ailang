# PLE long-horizon pilot — task selection

Fixed **before any arm runs**, as [M-EVAL-LONG-HORIZON-PLE](../../../design_docs/planned/v1_1_0/m-eval-long-horizon-ple.md) requires.
Approved by Mark on 2026-12-06.

- **Dataset:** `google/physical-engineerings-last-exam` (dev split, CC BY 4.0), at commit `9ca4de831267dd81750f958c6c6c58df6407104b` (last modified 2026-11-25).
- **Read for selection:** `task.toml` and the agent-facing `instruction.md` only. No grader file was read. Fourteen `tests/instruction.md` files were caught by a download wildcard and deleted unread.

## Chosen tasks

| Task | Discipline | Grading | Deliverables | Brief |
|---|---|---|---|---|
| `seismic-diaphragm-shear` | Structural | `checks` | `design_record.json`, `diaphragm_plan.dxf` (7 layers), `seismic_calculations.xlsx` (6 sheets), `constraint_register.xlsx`, `design_basis.md` | 954 words |
| `heat-rejection-life-cycle-cost` | Mechanical | `checks` | `CT_CALC_P.xlsx`, `CT_SCHEDULE_P.dxf`, `constraint_register.csv`, `design_basis.md` (life-cycle cost minimisation) | 3,272 words |
| `frame-extension-method` | Civil | `checks` | `construction_sequence.csv`, `stability_check.csv`, `occupancy_report.csv`, `temporary_works.json`, `method_note.md`, `constraint_register.csv` (no xlsx or dxf) | 1,997 words |

Each task: 4 CPU, 8 GB, agent time limit 21,600 s, agent and verifier both `no-network`. None sets `verifier_image = "task"`, so all three run under the kit and under standalone Harbor.

## The rule, per task

| Rule | seismic-diaphragm-shear | heat-rejection-life-cycle-cost | frame-extension-method |
|---|---|---|---|
| (a) `checks` grading, no judge | yes | yes | yes |
| (b) constraint register, so hard-constraint caps are visible | yes | yes | yes |
| (c) no timed verifier | **unknown**: needs the grader, which we may not read (P5) | **unknown** (P5) | **unknown** (P5) |
| (d) no 17 GB MCP world image | yes (no task image) | yes | yes |
| (e) at least two disciplines across the set | Structural | Mechanical | Civil |
| (f) at least three deliverables | 5 | 4 | 6 |

Rule (c) cannot be checked from the agent side. If a Phase 2 run shows scores that move with machine load, the
task is replaced by the first alternate from the same discipline, and the change is recorded here.

**Why `frame-extension-method`:** it has no xlsx or dxf, so it shows how much of any AILANG-vs-Python
difference comes from file-format emission rather than from the design model.

**Electrical is not covered:** none of the 12 `checks` tasks in electrical has a constraint register. The
nearest candidate, `lv-cable-sizing`, is `checks-judge` and would add Opus judge cost. It was left out.

## Alternates (in order, same rule)

1. `wind-diaphragm-shear` (Structural; sister task to seismic)
2. `roof-deck-design` (Structural)
3. `cooling-water-flush-plan` (Mechanical; csv-only deliverables)
