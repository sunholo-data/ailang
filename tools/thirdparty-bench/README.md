# Third-party benchmarks

Runs benchmarks built by other people — PyLang and EsoLang-Bench — through `ailang eval-suite`, in AILANG
and Python, and publishes the results to the [Third-Party Benchmarks](https://ailang.sunholo.com/docs/benchmarks/third-party)
page. Design context: Phase 4 of `design_docs/planned/v1_0_0/m-v1-benchmark-baseline-curation.md`.

| Source | Licence | Used |
|---|---|---|
| [EsoLang-Bench](https://github.com/Lossfunk/EsolangBench) | MIT | all 80 problems, 6 withheld tests each |
| [PyLang](https://github.com/amazon-science/pylang) | CC BY-NC 4.0 (problems: Codeforces, CC BY 4.0) | the 251 Codeforces (stdin) problems, 468 tests |

**The generated benchmarks are never committed and never enter training data.** PyLang is non-commercial
and its authors ask that it not be used for training. Keep the output outside `benchmarks/` and outside
anything the fine-tune pipeline reads.

## Steps

```bash
T=tools/thirdparty-bench; W=$(mktemp -d)
$T/fetch.sh $W/src                                         # pinned upstream commits
uv run --no-project --with pyyaml python -I $T/gen.py $W/src $W/bench 251
uv run --no-project --with pyyaml python -I $T/check_pylang.py $W/src $W/bench   # expect: mismatch 0
B=$(jq -r '[.pylang[],.esolang[]]|join(",")' $W/bench/pilot_ids.json)
ailang eval-suite --models <model,...> --benchmark-dir $W/bench --benchmarks "$B" \
  --langs ailang,python --trials 1 --output $W/results --budget-usd <cap>
python3 -I $T/summarize.py docs/static/benchmarks/third_party.json $W/results [more result dirs]
```

`gen.py <src> <out> <n>` takes `n` PyLang problems (a seeded sample; 251 = all) and `n/4` EsoLang problems
per difficulty tier (capped at 20 = all). Each benchmark is `tier: experimental`; the first test is the
visible `stdin`/`expected_stdout` (not rendered into a standard-mode prompt) and the rest are
`hidden_tests_dir` cases, so a pass needs every test.

`check_pylang.py` runs PyLang's own reference solutions in its interpreter on the converted tests: any
mismatch means the conversion is wrong, not the model.

**Cost (2026-12-03, all 331 problems × 2 languages, one trial):** DeepSeek v4.1 Flash ~$0.9, Claude Haiku
5.5 ~$1.8, GPT-6 Luna ~$3.6, Gemini 3.5 Flash-Lite ~$9.5. Quote before running.

**Resuming:** `--skip-existing` skips a (benchmark, language, model) once ANY trial has a valid row, so
it cannot resume a multi-trial run partway; restart those into a fresh directory.

**Training-data probe.** `probe_noprompt.py` asks each model about AILANG and gives it 12 EsoLang problems
with **no teaching prompt**, then type-checks and runs the answers. Pass its output dir to the summariser
as `--probe <dir>`. Gemini goes through Vertex (`ailang-dev`, as in `models.yml`), so export
`VERTEX_TOKEN=$(gcloud auth application-default print-access-token)`. Cost 2026-12-03: under $1 for six models.

**Publishing.** The page reads `third_party.json` from the benchmarks bucket first and falls back to the copy
in `docs/static/benchmarks/`. After regenerating, upload it too:
`gcloud storage cp docs/static/benchmarks/third_party.json gs://ailang-multivac-dev-benchmarks/third_party.json --cache-control="public, max-age=60"`.
