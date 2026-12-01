# Fleet mission dashboard — iteration 161

Updated 2026-12-01; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: D-FLEET-50 = A built, NOT landed [HARNESS].** Every launchd suite now takes temp paths through one guard (`tools/launchd/lib/test-tmp.sh`), and a lint over 69 files enforces it. The audit found three suites that would have `rm -rf`'d the caller's directory after a failed `mktemp`, beyond iteration 155's `test_mission_base.sh`.
- **Judge (sonnet, own slot):** PASS 88, then PASS 92 after the controller closed its lint objection (`|| true` after the helper).
- **PR #2578** (`fleet/i161-mktemp-guard`): the record is stacked on it. Its own `lint` red (SC1091 in `shellcheck-autopush`) is fixed.
- **Blocked on dev:** dev's required `checks` is red (`check-planned-status`). `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` says "Superseded" (attended `a177cb6fd`). This is outside fleet scope, so the measured `git mv` fix was sent to Mark (`user` inbox).
- **Latest release: v1.0.0-rc.3 (`facd19b52`).**
- **Open tickets: 21**, unchanged. 12 are in the D-FLEET-46 class, 1 waits on D-FLEET-45 and 1 on D-FLEET-44. The rest are outside fleet Authority or held.
- **Routing:**
  - Controller: opus.
  - Planner and executor: codex `gpt-6.2-sol` (134k, 120k + 275k tok).
  - Judge: sonnet on the Agent tool (80k + 86k tok).
  - Designer: not needed. Undegraded fire.
- **Cost:** metered $0.
- **Parked on Mark:**
  - **The dev `checks` red** above. Not a ledger row; the fix was handed off.
  - **D-FLEET-46:** resolve the attended-fix tickets (A). The highest-yield ruling: 12 tickets.
  - D-FLEET-44, D-FLEET-45 (A-lite) and D-FLEET-51 are unchanged.
- **Next:** merge #2578 once dev's `checks` is green. Then design D-FLEET-49's fleet idle-fingerprint arm, which needs a design.
- **Evidence:** [log](fleet-mission-log.md), [iteration161/](fleet-mission-evidence/iteration161/).
