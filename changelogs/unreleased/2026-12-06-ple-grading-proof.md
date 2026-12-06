### Added — PLE pilot grading tools (`tools/thirdparty-bench/ple/`)
- `fetch.sh` downloads the three pilot tasks' agent-side files at the pinned dataset commit and refuses if any grader path arrives.
- `grade.py` runs a task's own grader on Cloud Build, reproducing Harbor 0.20's separate-verifier contract without local Docker, and records rewards to `~/.ailang/state/ple-grades.jsonl`. Requires a dedicated build service account; refuses the default compute SA.
