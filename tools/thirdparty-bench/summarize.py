"""Summarise third-party benchmark runs into docs/static/benchmarks/third_party.json.

Usage: python3 -I summarize.py <out.json> <result_dir> [<result_dir> ...] [--probe <probe_out_dir>]

Reads the eval-suite result rows (tp_pylang_* and tp_esolang_* benchmarks) and
writes per (benchmark, model, language) pass rates. A pass means the visible test
and every withheld test passed. "First try" counts passes where no repair turn was
attempted, which is the protocol both papers used (one generation, no feedback).
Rows that failed for harness reasons are not measurements: they are counted
separately and left out of the rates, as the dashboard loader does.
"""
import datetime
import glob
import json
import os
import re
import sys

HARNESS_ERRORS = {"api_error", "quota_exhausted", "rate_limit", "external_kill"}
ESO_TIERS = {"e": "easy", "m": "medium", "h": "hard", "x": "extra_hard"}
FAMILY = {
    "or-deepseek-v4-1-flash": ("DeepSeek v4.1 Flash", "Open weights"),
    "claude-haiku-5-5": ("Claude Haiku 5.5", "Anthropic"),
    "gpt6-luna": ("GPT-6 Luna", "OpenAI"),
    "gemini-3-5-flash-lite": ("Gemini 3.5 Flash-Lite", "Google"),
    # The papers' own models, still served: same-model rows against their published numbers.
    "gemini-3-1-pro": ("Gemini 3.1 Pro", "Google"),
    "gpt5-4": ("GPT-5.4", "OpenAI"),
}
# Our model id -> the name the paper uses for it, per source.
PAPER_MODEL = {("esolang", "gemini-3-1-pro"): "Gemini 3.1 Pro", ("esolang", "gpt5-4"): "GPT-5.4 xhigh",
               ("pylang", "gpt5-4"): "GPT-5.4"}
# Cells whose first-try rate measures something other than the language. Each is
# shown with its note and left out of the headline gap range, which says so.
NOTES = {
    ("pylang", "claude-haiku-5-5", "python"): (
        "First try understates Python: on these long problem statements Haiku often wrote a line of "
        "reasoning before the program, unfenced, despite \"output only the code\" (95 of 251 first "
        "attempts were repaired; 2 of 60 on our own suite, 0 of 80 on EsoLang-Bench). Reproduced "
        "2026-12-03 with repair off: 4 of 6 re-runs failed the same way. Left out of the headline gap."),
}

SOURCES = [
    {
        "id": "esolang",
        "name": "EsoLang-Bench",
        "problems": 80,
        "paper": "https://arxiv.org/abs/2603.09678",
        "repo": "https://github.com/Lossfunk/EsolangBench",
        "commit": "f09f50d0ad5fbb10aa54a770017ed78885eb8970",
        "licence": "MIT",
        "authors": "Aman Sharma and Paras Chopra (Lossfunk)",
        "title": "EsoLang-Bench: Evaluating Genuine Reasoning in Large Language Models via Esoteric Programming Languages",
        "arxiv": "2603.09678", "published_on": "2026-03-10",
        # Bytes of language documentation in each prompt: esolang_bench/docs/*.md at the pinned commit.
        "documentation": {"bytes": [2933, 4548], "what": "a written guide per language: overview, instruction set, execution model, worked examples, pitfalls"},
        "what": "80 algorithmic problems in four difficulty tiers, each judged on 6 stdin/stdout tests that are withheld from the prompt.",
        "published": "The same models that solve 99-100% of these problems in Python solve at most 6.2% in any of five esoteric languages on the first try, and at most 11.2% with interpreter feedback.",
        "publishedTable": {
            "caption": "Paper Tables 1, 2 and 6. New language = the best of five esoteric languages for that model.",
            "newLanguage": "Best esoteric language",
            "rows": [
                {"model": "GPT-5.4 xhigh", "python": 100.0, "firstTry": 2.5, "withFeedback": 11.2},
                {"model": "Gemini 3.1 Pro", "python": 100.0, "firstTry": 5.0, "withFeedback": 7.5},
                {"model": "Kimi K2.5", "python": 98.8, "firstTry": 2.5, "withFeedback": 2.5},
                {"model": "Qwen3-235B", "python": 98.8, "firstTry": 2.5, "withFeedback": 2.5},
            ],
        },
    },
    {
        "id": "pylang",
        "name": "PyLang (Codeforces subset)",
        "problems": 251,
        "paper": "https://arxiv.org/abs/2605.15607",
        "repo": "https://github.com/amazon-science/pylang",
        "commit": "84d9bad207705f55f1474d78841e4e840a57f76d",
        "authors": "Vinayshekhar Bannihatti Kumar, Disha Makhija, Manoj Ghuhan Arivazhagan and Rashmi Gangadharaiah (Amazon)",
        "title": "Syntax Without Semantics: Teaching Large Language Models to Code in an Unseen Language",
        "arxiv": "2605.15607", "published_on": "2026-05-15",
        # interpreter.py at the pinned commit, which the paper puts in the prompt as the specification.
        "documentation": {"bytes": [21241, 21241], "what": "the interpreter's Python source as the specification, plus code snippets for common patterns"},
        "licence": "Benchmark CC BY-NC 4.0; problems from Codeforces via open-r1/codeforces, CC BY 4.0. Evaluation only, never training data.",
        "what": "251 Codeforces problems read from standard input, 468 tests in all. PyLang is a language no model has seen, with its specification in the prompt.",
        "published": "On these 251 problems, Claude Sonnet 4 and 4.5 trail Python by 45 and 33 points in PyLang on the first try; GPT-5.4 trails by 2, against an unusually low Python score of 45.5%. They choose the same algorithm as in Python about 80% of the time but fail to implement it in the new language.",
        "publishedTable": {
            "caption": "Paper Table 2, Codeforces columns (problem pass rate, first try, PyLang specification snippets in the prompt). Both Claude models were retired by Anthropic on or before 2026-11-30, so they cannot be re-run.",
            "newLanguage": "PyLang",
            "rows": [
                {"model": "Claude Sonnet 4", "python": 86.5, "firstTry": 41.8, "note": "retired"},
                {"model": "Claude Sonnet 4.5", "python": 88.8, "firstTry": 55.4, "note": "retired 2026-11-30"},
                {"model": "GPT-5.4", "python": 45.5, "firstTry": 43.4, "note": "Python score unusually low in the paper"},
            ],
        },
    },
]


def source_of(bid):
    return "pylang" if bid.startswith("tp_pylang_") else "esolang" if bid.startswith("tp_esolang_") else None


def passed(r):
    return bool(r.get("compile_ok") and r.get("runtime_ok") and r.get("stdout_ok"))


def blank():
    return {"runs": 0, "passes": 0, "firstTry": 0}


def probe_summary(d, rows):
    """No-teaching-prompt probe (probe_noprompt.py): per model, how many of the problems compiled and were
    solved, and the first sentence of its answer to "do you know AILANG?"."""
    by = {}
    for f in sorted(glob.glob(os.path.join(d, "*.json"))):
        r = json.load(open(f))
        if r.get("harness_error"):
            raise SystemExit(f"probe row {f} is a harness error; rerun it before publishing")
        m = by.setdefault(r["model"], {"model": r["model"], "problems": 0, "compiled": 0, "solved": 0,
                                       "withPrompt": 0, "ids": set()})
        if r["problem"] == "know":
            first = r["reply"].strip().split("\n")[0]
            m["answer"] = re.split(r"(?<=[.!?])\s", first)[0]
            m["knowProgramCompiles"] = r["compiles"]
        else:
            m["problems"] += 1
            m["compiled"] += r["compiles"]
            m["solved"] += r["compiles"] and r["passed"] == r["of"]
            m["ids"].add(r["problem"])
    models = []
    for m in by.values():
        m["name"] = FAMILY.get(m["model"], (m["model"],))[0]
        # The same problems with the teaching prompt, first try, trial 1 (the main runs).
        m["withPrompt"] = sum(1 for r in rows if r["model"] == m["model"] and r["lang"] == "ailang"
                              and r["id"] in m["ids"] and (r.get("trial") or 1) == 1
                              and passed(r) and not r.get("repair_used"))
        del m["ids"]
        models.append(m)
    return sorted(models, key=lambda m: m["name"])


def main():
    args = sys.argv[1:]
    probe = None
    if "--probe" in args:
        i = args.index("--probe")
        probe = args[i + 1]
        del args[i:i + 2]
    out, dirs = args[0], args[1:]
    rows = []
    for d in dirs:
        for f in glob.glob(os.path.join(d, "**", "tp_*.json"), recursive=True):
            r = json.load(open(f))
            if source_of(r.get("id", "")):
                rows.append(r)
    cells, versions, harness = {}, set(), {}
    for r in rows:
        src, model, lang = source_of(r["id"]), r["model"], r["lang"]
        key = (src, model, lang)
        c = cells.setdefault(key, {"source": src, "model": model, "lang": lang, **blank(),
                                   "costUsd": 0.0, "byTier": {}, "trials": set()})
        if r.get("error_category") in HARNESS_ERRORS:
            harness[key] = harness.get(key, 0) + 1
            continue
        ok, first = passed(r), passed(r) and not r.get("repair_used")
        c["runs"] += 1
        c["passes"] += ok
        c["firstTry"] += first
        c["costUsd"] += r.get("cost_usd") or 0
        c["trials"].add(r.get("trial") or 1)
        versions.add(r.get("ailang_version", ""))
        if src == "esolang":
            tier = ESO_TIERS[r["id"].split("_")[-1][0]]
            t = c["byTier"].setdefault(tier, blank())
            t["runs"] += 1
            t["passes"] += ok
            t["firstTry"] += first
    results = []
    for key, c in sorted(cells.items()):
        if c["runs"] == 0:  # every row was a harness failure: nothing measured
            print(f"skipped {key}: {harness.get(key, 0)} harness errors, no measurements", file=sys.stderr)
            continue
        name, family = FAMILY.get(c["model"], (c["model"], "Other"))
        c.update(name=name, family=family, paperModel=PAPER_MODEL.get((c["source"], c["model"])), note=NOTES.get(key), trials=max(c["trials"]), harnessErrors=harness.get(key, 0),
                 costUsd=round(c["costUsd"], 4))
        results.append(c)
    doc = {
        "generated": datetime.date.today().isoformat(),
        "ailangVersions": sorted(v for v in versions if v),
        "mode": "standard (one model call, then one repair turn on a failure)",
        # `ailang prompt | wc -c` on v1.0.0-rc.4, 2026-12-03: the teaching prompt every AILANG run got.
        "ailangPromptBytes": 123359,
        "sources": SOURCES,
        "results": results,
    }
    if probe:
        doc["trainingProbe"] = {
            "date": datetime.date.today().isoformat(),
            "method": "No AILANG teaching prompt. Each model got 12 EsoLang-Bench problems (3 per tier) naming only "
                      "\"AILANG (Sunholo's programming language for AI code synthesis; source files end in .ail)\", "
                      "and was asked whether it knows the language. Code was taken from the first fenced block "
                      "(more lenient than the main runs), type-checked and run against every test.",
            "models": probe_summary(probe, rows),
        }
    with open(out, "w") as f:
        json.dump(doc, f, indent=1)
        f.write("\n")
    print(f"{len(rows)} rows -> {len(results)} cells -> {out}")


if __name__ == "__main__":
    main()
