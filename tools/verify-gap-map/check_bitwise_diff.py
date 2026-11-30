"""TST-BITOP-08: compare decided goals and report the previous bitwise skips."""

import gzip
import json
import sys
from pathlib import Path

bitwise_builtins = {
    "bitwiseAnd_Int", "bitwiseOr_Int", "bitwiseXor_Int", "bitwiseNot_Int",
    "shiftLeft_Int", "shiftRight_Int", "shiftRightLogical_Int",
}
decided = {"verified", "counterexample"}


def results(path):
    rows = {}
    failures = []
    with gzip.open(path, "rt") as stream:
        for line in stream:
            entry = json.loads(line)
            try:
                report = json.loads(entry["report"])
            except json.JSONDecodeError:
                failures.append(entry["source"])
                continue
            for row in report.get("results") or []:
                model = row.get("numeric_model", report.get("numeric_model")) or {}
                rows[(entry["source"], row["function"])] = {
                    "status": row["status"],
                    "reason": row.get("reason", ""),
                    "reason_code": row.get("reason_code", ""),
                    "int_sort": model.get("int_sort", ""),
                }
    return rows, failures


old, old_failures = results(Path(sys.argv[1]))
new, new_failures = results(Path(sys.argv[2]))
regressions = []
bitwise_changes = []
for key, before in sorted(old.items()):
    after = new.get(key, {})
    change = {"source": key[0], "function": key[1], "before": before, "after": after}
    if before["status"] in decided and before != after:
        regressions.append(change)
    if before["status"] == "skipped" and any(op in before["reason"] for op in bitwise_builtins):
        bitwise_changes.append(change)

print(json.dumps({
    "previously_decided": sum(row["status"] in decided for row in old.values()),
    "bitwise_skip_to_decision": sum(
        row["after"].get("status") in decided for row in bitwise_changes
    ),
    "scalar_only_skips": sum(
        row["status"] == "skipped" and "scalar-only" in row["reason"] for row in new.values()
    ),
    "old_collection_errors": old_failures,
    "new_collection_errors": new_failures,
    "decided_regressions": regressions,
    "previous_bitwise_skips": bitwise_changes,
}, indent=2))
sys.exit(bool(regressions or old_failures or new_failures))
