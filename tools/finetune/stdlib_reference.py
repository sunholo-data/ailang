#!/usr/bin/env python3
"""Fine-tune round 6, mix f2: one verified reference entry per exported standard-library function
(design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md, Phase 1).

Enumeration: every `export func` of the PINNED stdlib, read from the pinned compiler's module
pages (`ailang docs std/<module>`, the "## Exports" section), one module per .ail file under the
pinned stdlib, sub-directories included (std/ai/streaming, std/stream/bridge). The result is
reconciled against two independent counts, a source grep of `export (pure )?func` and
`ailang docs --all-functions`, and every difference is written to the report.

Entry source (this script implements the MINED source only): the shortest split == "train"
repository program from desc.jsonl of at most --max-lines lines that imports the function from
its module (`import std/m (name)` or `import std/m as A` + `A.name(`) and calls it. Held-out
tasks (tools/finetune/heldout.json: core, stretch, retired_excluded) are never used: a program
whose path has a directory or file stem named after a held-out task is skipped and listed.

Each entry's program, and the rendered target (a `-- module: signature` comment line followed by
the program), must pass `ailang check` with the pinned compiler on their own (indist_test.check:
written to <tmp>/<module path>.ail). Functions with no verified program are listed in the report
as still lacking an entry.

Second source (--written FILE): entries written for functions with no mined call site (the plan's
Opus-written source), one JSON object per line with at least module, name, signature, program and
source == "written". This script does not trust them: each is re-verified exactly as a mined entry
is (the function is an enumerated export, the signature equals the enumerated one, the program
imports and calls it, is at most --max-lines lines, and both program and rendered target pass the
pinned check; the target is re-rendered here, never read from the file). Failures are dropped and
counted by reason. Mined wins when both sources cover a function. The report then gives entries and
yield by source and in total against N and the 70% floor.

  python3 -I tools/finetune/stdlib_reference.py [--desc FILE] [--out DIR] [--max-lines 40] [--workers 4]
                                                [--written FILE]

Writes DIR/reference.jsonl and DIR/reference_report.json (default DIR ~/models/finetune/data-p6);
with --written both hold the merged result.
"""
import argparse
import collections
import concurrent.futures as cf
import hashlib
import json
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
FT = os.path.expanduser("~/models/finetune")
AILANG = FT + "/bin/pinned/ailang"
STD = FT + "/std-ft3/std"
ANSI = re.compile(r"\x1b\[[0-9;]*m")
SRC_EXPORT = re.compile(r"^\s*export\s+(?:pure\s+)?func\s+([A-Za-z_]\w*)", re.M)
IMPORT = re.compile(r"^[ \t]*import\s+(std/[\w/]+)[ \t]*(?:\(([^)]*)\)|as\s+([A-Za-z_]\w*))?", re.M)
FLOOR = 0.70


def pinned(*args):
    """Run the pinned compiler; stdout only (its stderr carries a stdlib-version line and
    sometimes an Observatory warning block, both harmless)."""
    env = dict(os.environ, AILANG_STDLIB_PATH=STD)
    r = subprocess.run([AILANG, *args], env=env, capture_output=True, text=True, timeout=120)
    return ANSI.sub("", r.stdout)


def list_modules(std_dir=STD):
    mods = []
    for dp, _, fns in os.walk(std_dir):
        for fn in fns:
            if fn.endswith(".ail"):
                rel = os.path.relpath(os.path.join(dp, fn), std_dir)[:-4]
                mods.append("std/" + rel.replace(os.sep, "/"))
    return sorted(mods)


def parse_exports(page):
    """[(name, signature)] from a module page's '## Exports' section: the two-space-indented
    lines, exactly as printed (doc lines are indented four spaces)."""
    out, on = [], False
    for line in ANSI.sub("", page).splitlines():
        if line.startswith("## "):
            on = line.strip() == "## Exports"
            continue
        if on and line.startswith("  ") and not line.startswith("   ") and line.strip():
            m = re.match(r"([A-Za-z_]\w*)\s*[\[(]", line.strip())
            if m:
                out.append((m.group(1), line.strip()))
    return out


def all_functions_index(text):
    """{(module, name): line} from `ailang docs --all-functions` (std/ lines only)."""
    idx = {}
    for line in text.splitlines():
        m = re.match(r"(std/[\w/]+)\.([A-Za-z_]\w*):", line)
        if m:
            idx[(m.group(1), m.group(2))] = line.strip()
    return idx


def enumerate_functions(std_dir=STD, docs=pinned):
    """All exported functions with their printed signature, plus the reconciliation."""
    funcs, recon = [], {"modules": 0, "source_grep": 0, "module_pages": 0, "all_functions": 0,
                        "only_in_source": [], "only_in_pages": [], "missing_from_all_functions": []}
    allf = all_functions_index(docs("docs", "--all-functions"))
    recon["all_functions"] = len(allf)
    for mod in list_modules(std_dir):
        recon["modules"] += 1
        src = SRC_EXPORT.findall(open(os.path.join(std_dir, mod[4:] + ".ail"), encoding="utf-8").read())
        recon["source_grep"] += len(src)
        page = parse_exports(docs("docs", mod))
        recon["module_pages"] += len(page)
        seen = set()
        for name, sig in page:
            if name in seen:
                continue
            seen.add(name)
            funcs.append({"module": mod, "name": name, "signature": sig, "all_functions_line": allf.get((mod, name), "")})
            if (mod, name) not in allf:
                recon["missing_from_all_functions"].append(f"{mod}.{name}")
        recon["only_in_source"] += [f"{mod}.{n}" for n in sorted(set(src) - seen)]
        recon["only_in_pages"] += [f"{mod}.{n}" for n in sorted(seen - set(src))]
    return funcs, recon


def load_heldout(path=os.path.join(HERE, "heldout.json")):
    h = json.load(open(path))
    return set(h["core"] + h["stretch"] + h.get("retired_excluded", []))


def heldout_path(path, ids):
    """True if a directory or the file stem of PATH is named after a held-out task
    (e.g. benchmarks/prompt_injection/expected_ailang_safe.ail). Deliberately broad."""
    parts = path.replace("\\", "/").split("/")
    return bool(ids & set(parts[:-1])) or os.path.splitext(parts[-1])[0] in ids


def _body(code):
    code = IMPORT.sub("", code)
    return re.sub(r"--[^\n]*", "", code)


def calls(code, module, name):
    """Does CODE import NAME from MODULE and call it (`name(` or `Alias.name(`)?"""
    body = None
    for mod, items, alias in IMPORT.findall(code):
        if mod != module:
            continue
        body = _body(code) if body is None else body
        if alias:
            if re.search(rf"(?<![\w.]){re.escape(alias)}\.{re.escape(name)}\s*\(", body):
                return True
            continue
        for it in items.split(","):
            parts = it.split()
            if not parts or parts[0] != name:
                continue
            local = parts[2] if len(parts) == 3 and parts[1] == "as" else name
            if re.search(rf"(?<![\w.]){re.escape(local)}\s*\(", body):
                return True
    return False


def target_text(entry):
    # The docs print a multi-parameter function type as `(b, a -> b)`, which the compiler rejects
    # when written as an annotation (it reads a tuple). A training target must not teach that form,
    # so the comment line uses the form the compiler accepts. Imported here: build_mid_prompt
    # imports this module.
    from build_mid_prompt import annotation_form
    return f"-- {entry['module']}: {annotation_form(entry['signature'])}\n{entry['program'].strip()}\n"


def mine(funcs, recs, check, ids, max_lines=40, workers=4):
    """One entry per function from the shortest verified training program; returns (entries, stats)."""
    stats = collections.Counter()
    heldout_skipped = []
    cands = []
    for r in recs:
        if r.get("split") != "train":
            stats["not_train_split"] += 1
            continue
        if heldout_path(r.get("path", ""), ids):
            heldout_skipped.append(r.get("path", ""))
            continue
        code = r["code"].strip()
        n = len(code.splitlines())
        if n > max_lines:
            continue
        cands.append((n, r["hash"], r.get("path", ""), code))
    cands.sort()
    stats["candidates_le_max_lines"] = len(cands)
    users = {}
    for f in funcs:
        users[(f["module"], f["name"])] = [c for c in cands if calls(c[3], f["module"], f["name"])]
    need = {c[1]: c[3] for lst in users.values() for c in lst}
    with cf.ThreadPoolExecutor(workers) as ex:
        ok = dict(zip(need, ex.map(lambda code: bool(check(code)[0]), need.values())))
    stats["candidate_programs_checked"] = len(ok)
    stats["candidate_programs_failing_check"] = sum(not v for v in ok.values())
    entries = []
    for f in funcs:
        for n, h, path, code in users[(f["module"], f["name"])]:
            if not ok[h]:
                continue
            e = {"module": f["module"], "name": f["name"], "signature": f["signature"],
                 "program": code, "source": "mined", "source_path": path, "source_hash": h, "lines": n}
            e["target"] = target_text(e)
            if not check(e["target"])[0]:
                stats["target_fails_check"] += 1
                continue
            entries.append(e)
            break
        else:
            stats["no_entry"] += 1
    return entries, stats, sorted(set(heldout_skipped))


def verify_written(funcs, written, check, max_lines=40, workers=4):
    """Re-verify written entries with the mined rules; returns (kept, stats, dropped).
    dropped is [{module, name, reason}] with reason one of: not_source_written, not_exported,
    signature_mismatch, no_call, too_long, duplicate, fails_check, target_fails_check."""
    sig = {(f["module"], f["name"]): f["signature"] for f in funcs}
    stats, dropped, cands, seen = collections.Counter(), [], [], set()
    stats["read"] = len(written)

    def drop(e, reason):
        stats[reason] += 1
        dropped.append({"module": e.get("module"), "name": e.get("name"), "reason": reason})

    for e in written:
        key = (e.get("module"), e.get("name"))
        code = (e.get("program") or "").strip()
        if e.get("source") != "written":
            drop(e, "not_source_written")
        elif key not in sig:
            drop(e, "not_exported")
        elif e.get("signature") != sig[key]:
            drop(e, "signature_mismatch")
        elif not calls(code, *key):
            drop(e, "no_call")
        elif len(code.splitlines()) > max_lines:
            drop(e, "too_long")
        elif key in seen:
            drop(e, "duplicate")
        else:
            seen.add(key)
            ent = dict(e, program=code, lines=len(code.splitlines()))
            ent["target"] = target_text(ent)
            cands.append(ent)
    with cf.ThreadPoolExecutor(workers) as ex:
        res = list(ex.map(lambda e: (bool(check(e["program"])[0]), bool(check(e["target"])[0])), cands))
    kept = []
    for e, (prog_ok, target_ok) in zip(cands, res):
        if not prog_ok:
            drop(e, "fails_check")
        elif not target_ok:
            drop(e, "target_fails_check")
        else:
            kept.append(e)
    stats["verified"] = len(kept)
    return kept, stats, dropped


def merge_entries(funcs, mined, written):
    """One entry per function in enumeration order; mined wins. Returns (merged, superseded keys)."""
    by = {(e["module"], e["name"]): e for e in written}
    mined_keys = {(e["module"], e["name"]) for e in mined}
    superseded = sorted(f"{m}.{n}" for (m, n) in by if (m, n) in mined_keys)
    for e in mined:
        by[(e["module"], e["name"])] = e
    return [by[(f["module"], f["name"])] for f in funcs if (f["module"], f["name"]) in by], superseded


def yield_by_source(entries, n):
    """Entries and yield per source and in total against N and the floor."""
    counts = collections.Counter(e["source"] for e in entries)
    out = {s: {"entries": c, "yield": round(c / max(n, 1), 3)} for s, c in sorted(counts.items())}
    floor_entries = int(-(-FLOOR * n // 1))
    out["total"] = {"entries": len(entries), "yield": round(len(entries) / max(n, 1), 3), "n": n,
                    "floor": FLOOR, "floor_entries": floor_entries, "floor_met": len(entries) >= floor_entries}
    return out


def report(funcs, recon, entries, stats, heldout_skipped):
    have = {(e["module"], e["name"]) for e in entries}
    per = collections.defaultdict(lambda: [0, 0])
    for f in funcs:
        per[f["module"]][0] += 1
        per[f["module"]][1] += (f["module"], f["name"]) in have
    n = len(funcs)
    return {"enumerated": n, "reconciliation": recon, "entries": len(entries),
            "by_source": dict(collections.Counter(e["source"] for e in entries)),
            "yield": round(len(entries) / max(n, 1), 3), "floor": FLOOR, "floor_entries": int(-(-FLOOR * n // 1)),
            "floor_met": len(entries) >= FLOOR * n, "stats": dict(stats),
            "heldout_paths_skipped": heldout_skipped,
            "programs_used": len({e["source_hash"] for e in entries}),
            "per_module": {m: {"exports": v[0], "entries": v[1]} for m, v in sorted(per.items())},
            "no_entry": [f"{f['module']}.{f['name']}" for f in funcs if (f["module"], f["name"]) not in have]}


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--desc", default=FT + "/data-p5/desc.jsonl")
    ap.add_argument("--out", default=FT + "/data-p6")
    ap.add_argument("--max-lines", type=int, default=40)
    ap.add_argument("--workers", type=int, default=4)
    ap.add_argument("--written", default="", help="written entries (JSONL) to re-verify and merge; mined wins")
    a = ap.parse_args(argv)
    sys.path.insert(0, HERE)
    from indist_test import check
    funcs, recon = enumerate_functions()
    recs = [json.loads(line) for line in open(a.desc)]
    entries, stats, skipped = mine(funcs, recs, check, load_heldout(), a.max_lines, a.workers)
    written_rep = None
    if a.written:
        written = [json.loads(line) for line in open(a.written) if line.strip()]
        kept, wstats, dropped = verify_written(funcs, written, check, a.max_lines, a.workers)
        entries, superseded = merge_entries(funcs, entries, kept)
        wstats["superseded_by_mined"] = len(superseded)
        written_rep = {"file": a.written, "sha256": hashlib.sha256(open(a.written, "rb").read()).hexdigest(),
                       "stats": dict(wstats), "dropped": dropped, "superseded_by_mined": superseded}
    rep = report(funcs, recon, entries, stats, skipped)
    rep["inputs"] = {"desc": a.desc, "desc_sha256": hashlib.sha256(open(a.desc, "rb").read()).hexdigest(),
                     "compiler": AILANG, "stdlib": STD, "max_lines": a.max_lines}
    if written_rep is not None:
        rep["written"] = written_rep
        rep["yield_by_source"] = yield_by_source(entries, len(funcs))
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "reference.jsonl"), "w") as f:
        for e in entries:
            f.write(json.dumps(e) + "\n")
    json.dump(rep, open(os.path.join(a.out, "reference_report.json"), "w"), indent=1)
    worst = sorted(rep["per_module"].items(), key=lambda kv: (kv[1]["entries"] / kv[1]["exports"], -kv[1]["exports"]))[:8]
    print(json.dumps({k: rep[k] for k in ("enumerated", "entries", "yield", "floor_entries", "floor_met", "programs_used", "stats")}))
    print("reconciliation:", json.dumps({k: v for k, v in recon.items()}))
    print("worst modules:", ", ".join(f"{m} {v['entries']}/{v['exports']}" for m, v in worst))
    if written_rep is not None:
        print("written:", json.dumps(written_rep["stats"]))
        print("yield by source:", json.dumps(rep["yield_by_source"]))


if __name__ == "__main__":
    main()
