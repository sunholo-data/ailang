"""Join the resolver diagnostic to decided goals in the raw corpus reports."""

import json
import sys
from pathlib import Path

decided = set()
pairs = set()
errors = []
for capture in sorted(Path(sys.argv[1]).glob("*.json")):
    entry = json.loads(capture.read_text())
    source = entry["source"]
    try:
        report = json.loads(entry["report"])
    except json.JSONDecodeError:
        errors.append(source)
        continue
    for result in report.get("results") or []:
        if result["status"] in {"verified", "counterexample"}:
            decided.add((source, result["function"]))
    for line in entry["diagnostics"].splitlines():
        if line.startswith("BITOPS_CALLEE\t"):
            _, caller, callee, kind, builtin = line.split("\t")
            pairs.add((source, caller, callee, kind, builtin))

pairs = sorted(pair for pair in pairs if pair[:2] in decided)
print(json.dumps({
    "decided_goals": len(decided),
    "decided_goals_with_bitwise_fallback": len({pair[:2] for pair in pairs}),
    "opaque": len({pair[:2] for pair in pairs if pair[3] == "opaque"}),
    "contract_only": len({pair[:2] for pair in pairs if pair[3] == "contract"}),
    "pairs": [dict(zip(("source", "caller", "callee", "kind", "builtin"), pair))
              for pair in pairs],
    "invalid_reports": errors,
}, indent=2))
