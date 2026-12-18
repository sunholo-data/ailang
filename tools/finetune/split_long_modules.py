#!/usr/bin/env python3
"""Split long verified AILANG modules (>150 lines) into declaration-continuation slices.

Reads ailang-check-verified modules (e.g., data-p5/repo.split.jsonl), excludes held-out
task paths/groups (tools/finetune/heldout.json + _vN variants), skips short modules
covered by desc.jsonl, and emits prefix -> target declaration slices capped per group.
"""
import argparse
import collections
from dataclasses import dataclass
import hashlib
import json
import os
import random
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)
import quarantine  # noqa: E402
from stdlib_reference import heldout_path, load_heldout  # noqa: E402

DECL_RE = re.compile(r"^(?:type |export type |func |pure func |export func |export pure func |let )")
VN_RE = re.compile(r"_v\d+$")


@dataclass
class Decl:
    start: int
    end: int
    hdr_idx: int
    is_type: bool
    sig: str


def is_heldout_record(path: str, group: str, ids: set[str]) -> bool:
    """Return True if path or group matches heldout IDs or their _vN variants."""
    if path:
        if heldout_path(path, ids):
            return True
        parts = path.replace("\\", "/").split("/")
        if any(VN_RE.sub("", seg) in ids for seg in parts[:-1] + [os.path.splitext(parts[-1])[0]]):
            return True
    g = str(group)
    if g and heldout_path(g, ids):
        return True
    return any(cand in ids or VN_RE.sub("", cand) in ids for cand in (g, g.split(":", 1)[-1]))


def extract_sig(line: str) -> str:
    """Extract declaration header up to body '{' or '=', preserving return/effect braces."""
    pdepth, bdepth = 0, 0
    for i, ch in enumerate(line):
        if ch in "([":
            pdepth += 1
        elif ch in ")]":
            pdepth = max(0, pdepth - 1)
        elif pdepth == 0:
            if ch == "=" and bdepth == 0:
                if line[i + 1 : i + 2] not in (">", "=") and line[i - 1 : i] not in ("!", "<", ">", "="):
                    return line[:i].strip()
            elif ch == "{":
                before = line[:i].rstrip()
                if bdepth == 0 and not (before.endswith("->") or before.endswith("!")):
                    return line[:i].strip()
                bdepth += 1
            elif ch == "}" and bdepth > 0:
                bdepth -= 1
    return line.strip()


def parse_declarations(lines: list[str]) -> list[Decl]:
    """Identify column-0 top-level declarations and attach preceding -- / // doc comments."""
    hdrs = [i for i, ln in enumerate(lines) if DECL_RE.match(ln)]
    if not hdrs:
        return []
    starts, prev_floor = [], 0
    for hdr in hdrs:
        s = hdr
        while s > prev_floor and lines[s - 1].startswith(("--", "//")):
            s -= 1
        starts.append((s, hdr))
        prev_floor = hdr + 1
    decls = []
    for idx, (s, hdr) in enumerate(starts):
        e = starts[idx + 1][0] if idx + 1 < len(starts) else len(lines)
        while e > hdr + 1 and not lines[e - 1].strip():
            e -= 1
        decls.append(Decl(s, e, hdr, lines[hdr].startswith(("type ", "export type ")), extract_sig(lines[hdr])))
    return decls


def extract_header_lines(preamble: list[str]) -> list[str]:
    """Extract module declaration and complete (possibly multiline) import statements."""
    out, in_imp, pdepth = [], False, 0
    for ln in preamble:
        if in_imp:
            out.append(ln)
            pdepth += ln.count("(") - ln.count(")")
            if pdepth <= 0:
                in_imp, pdepth = False, 0
        elif ln.startswith("module "):
            out.append(ln)
        elif ln.startswith("import "):
            out.append(ln)
            pdepth = ln.count("(") - ln.count(")")
            in_imp = pdepth > 0
    return out


def build_prefix(lines: list[str], decls: list[Decl], slice_idx: int, max_prefix_lines: int) -> tuple[str, bool]:
    """Build prefix up to decls[slice_idx], windowing if over max_prefix_lines."""
    full_lines = list(lines[: decls[slice_idx].start])
    while full_lines and not full_lines[-1].strip():
        full_lines.pop()
    if len(full_lines) <= max_prefix_lines:
        return "\n".join(full_lines), False

    header = extract_header_lines(lines[: decls[0].start])[:max_prefix_lines]
    used, kept = len(header), set()
    # Reserve types in source order, then most recent non-type helpers in reverse order.
    order = [i for i in range(slice_idx) if decls[i].is_type] + [
        i for i in range(slice_idx - 1, -1, -1) if not decls[i].is_type
    ]
    for idx in order:
        cost = (1 if used > 0 else 0) + (decls[idx].end - decls[idx].start)
        if used + cost <= max_prefix_lines:
            kept.add(idx)
            used += cost
    out = list(header)
    for idx in sorted(kept):
        if out:
            out.append("")
        out.extend(lines[decls[idx].start : decls[idx].end])
    return "\n".join(out[:max_prefix_lines]), True


def format_task(path: str, prefix: str, target_sigs: list[str]) -> str:
    """Render deterministic continuation prompt for target signatures given module prefix."""
    short_path = path.replace("\\", "/").split("/dev/")[-1] if path else "module.ail"
    sigs_block = "\n".join(f"- `{s}`" for s in target_sigs)
    return (
        f"Continue the AILANG module `{short_path}` by implementing the following "
        f"declaration(s) in order, outputting valid AILANG declarations only "
        f"(no markdown fences, no module/import lines):\n\n"
        f"{sigs_block}\n\nModule prefix:\n\n{prefix}"
    )


def slice_module(
    code: str,
    path: str,
    group,
    split: str,
    min_target_lines: int = 25,
    max_target_lines: int = 110,
    max_prefix_lines: int = 220,
) -> list[dict]:
    """Slice one verified long module into declaration-boundary continuation items."""
    lines = code.splitlines()
    decls = parse_declarations(lines)
    if len(decls) < 2:
        return []
    parent_hash = hashlib.sha256(code.encode()).hexdigest()[:16]
    slices, i = [], 1
    while i < len(decls):
        if decls[i].is_type:
            i += 1
            continue
        picked, j = None, i
        while j < len(decls) and not decls[j].is_type:
            n_lines = decls[j].end - decls[i].start
            if n_lines > max_target_lines:
                break
            if n_lines >= min_target_lines:
                picked = j
                break
            j += 1
        if picked is None:
            i += 1
            continue
        s_line, e_line = decls[i].start, decls[picked].end
        target_code = "\n".join(lines[s_line:e_line])
        sigs = [decls[k].sig for k in range(i, picked + 1)]
        prefix, windowed = build_prefix(lines, decls, i, max_prefix_lines)
        slices.append({
            "id": f"{parent_hash}:{s_line + 1}-{e_line}",
            "hash": hashlib.sha256(target_code.encode()).hexdigest()[:16],
            "group": str(group),
            "split": str(split),
            "path": path,
            "kind": "long_split",
            "prompt_mode": "none",
            "task": format_task(path, prefix, sigs),
            "code": target_code,
            "_windowed": windowed,
            "_prefix_lines": len(prefix.splitlines()),
            "_target_lines": e_line - s_line,
        })
        i = picked + 1
    return slices


def _stats(vals: list[int]) -> dict:
    if not vals:
        return {}
    s = sorted(vals)
    return {"min": s[0], "median": s[len(s) // 2], "p95": s[min(len(s) - 1, int(len(s) * 0.95))], "max": s[-1]}


def main(argv=None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--in", dest="src", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--report", required=True)
    ap.add_argument("--min-module-lines", type=int, default=151)
    ap.add_argument("--min-target-lines", type=int, default=25)
    ap.add_argument("--max-target-lines", type=int, default=110)
    ap.add_argument("--max-prefix-lines", type=int, default=220)
    ap.add_argument("--max-per-group", type=int, default=4)
    ap.add_argument("--seed", type=int, default=17)
    ap.add_argument("--heldout", default=os.path.join(HERE, "heldout.json"))
    ap.add_argument("--quarantine", default=os.path.join(HERE, "quarantine.json"))
    a = ap.parse_args(argv)

    spec = quarantine.QuarantineSpec.load(path=a.quarantine, heldout_path=a.heldout)
    heldout_ids = load_heldout(a.heldout) | spec.eval_benchmark_stems | set(spec.eval_benchmark_ids)
    rep = collections.Counter()
    by_group: dict[str, list[dict]] = collections.defaultdict(list)
    with open(a.src, encoding="utf-8") as f:
        for line in f:
            if not line.strip():
                continue
            rec = json.loads(line)
            rep["input_records"] += 1
            path = rec.get("path") or rec.get("source_path") or ""
            group = rec.get("group") if rec.get("group") is not None else (rec.get("family_group") or "")
            code = rec["code"]
            if (
                is_heldout_record(path, group, heldout_ids)
                or spec.is_banned_path(path)[0]
                or spec.is_banned_benchmark_id(str(group))[0]
                or spec.is_banned_text(code)[0]
            ):
                rep["heldout_excluded"] += 1
                continue
            if len(code.splitlines()) < a.min_module_lines:
                rep["skipped_short"] += 1
                continue
            rep["long_modules"] += 1
            items = slice_module(
                code, path, group, rec.get("split", "train"),
                a.min_target_lines, a.max_target_lines, a.max_prefix_lines,
            )
            if items:
                rep["modules_with_slices"] += 1
            for it in items:
                rep["candidate_slices"] += 1
                by_group[it["group"]].append(it)

    rng = random.Random(a.seed)
    kept = []
    for grp in sorted(by_group):
        cands = sorted(by_group[grp], key=lambda r: (r["path"], r["id"]))
        if len(cands) > a.max_per_group:
            rng.shuffle(cands)
            rep["dropped_group_cap"] += len(cands) - a.max_per_group
            cands = cands[: a.max_per_group]
        kept.extend(cands)
    rng.shuffle(kept)

    os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
    os.makedirs(os.path.dirname(os.path.abspath(a.report)), exist_ok=True)
    split_counts, target_lens, prefix_lens = collections.Counter(), [], []
    with open(a.out, "w", encoding="utf-8") as out_f:
        for rec in kept:
            if rec.pop("_windowed"):
                rep["prefix_windowed"] += 1
            prefix_lens.append(rec.pop("_prefix_lines"))
            target_lens.append(rec.pop("_target_lines"))
            split_counts[rec["split"]] += 1
            out_f.write(json.dumps(rec) + "\n")

    report = {
        **{k: rep[k] for k in (
            "input_records", "heldout_excluded", "skipped_short", "long_modules",
            "modules_with_slices", "candidate_slices", "dropped_group_cap", "prefix_windowed",
        )},
        "emitted_slices": len(kept),
        "groups_emitted": len(by_group),
        "by_split": dict(split_counts),
        "target_lines": _stats(target_lens),
        "prefix_lines": _stats(prefix_lens),
        "config": {k: getattr(a, k) for k in (
            "min_module_lines", "min_target_lines", "max_target_lines",
            "max_prefix_lines", "max_per_group", "seed",
        )},
    }
    with open(a.report, "w", encoding="utf-8") as rf:
        json.dump(report, rf, indent=2)
    print(json.dumps(report))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
