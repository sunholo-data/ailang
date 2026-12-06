# PLE long-horizon pilot: task data and grading

Design: [`design_docs/planned/v1_1_0/m-eval-long-horizon-ple.md`](../../../design_docs/planned/v1_1_0/m-eval-long-horizon-ple.md).
Tasks: [`SELECTION.md`](SELECTION.md) (dataset commit pinned there).

**Fair play.** Nobody, person or agent, reads a task's `tests/` or `solution/`. `fetch.sh` never
downloads them; `grade.py` downloads `tests/` into `~/.ailang/state/ple-graders/`, uploads it to
Cloud Build as bytes and reads back only its own `GRADE_*` lines.

```bash
./fetch.sh <dest>                                   # agent-side files for the 3 tasks
./grade.py <task> --empty --dry-run                 # stage the build, submit nothing
PLE_GRADER_SA=ple-grader@ailang-dev.iam.gserviceaccount.com \
PLE_GRADER_BUCKET=ailang-dev-ple-grader \
  ./grade.py <task> --submission out/submission.zip --label <arm/run>
uvx --with pytest pytest -q test_grade.py           # unit tests (pure helpers)
```

`grade.py` prints `GRADE_REWARD: <float>` and appends a row to `~/.ailang/state/ple-grades.jsonl`.
It exits non-zero with no reward line when grading itself failed: a missing reward is never
reported as 0. Judge-graded tasks are refused (no judge runs here).
