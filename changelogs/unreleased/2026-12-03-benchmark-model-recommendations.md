### Added — "Which model to use" at the top of the benchmark page

The dashboard publisher now computes a `recommendations` block in `latest.json` from the saved results, and the
Models page shows it first. Four use cases: a coding agent writing AILANG, hard AILANG work with an agent,
AILANG in one call, and Python in one call for reference. For each it names the strongest model (highest pass
rate), the best value (cheapest per solved task within 5 points of the strongest) and, for agent work, the
fastest. Only runs on the current release are compared. Models with too few runs, or local models, are listed
as not compared, with the reason. The same block says what each benchmark tier stands for in real AILANG work,
from the smoke floor to long exact specifications. Rules: `internal/eval_analysis/recommendations.go`.
