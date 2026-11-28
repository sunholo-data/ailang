#!/usr/bin/env python3
"""Fine-tune round 6: build prompts/ft-mid-v1.md, the compact prompt plus signature tables for the
standard-library modules most often imported by TRAINING-split repository programs
(design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md, Phase 0 arm 0e / Phase 1).

Module ranking: the number of split == "train" programs in desc.jsonl with at least one
`import std/<module>` line (programs, not lines; both are printed). Signatures come from the
PINNED compiler's module pages (`ailang docs std/<module>`, "## Exports"), one line per exported
function exactly as printed, no doc text.

  python3 -I tools/finetune/build_mid_prompt.py [--modules 8] [--out prompts/ft-mid-v1.md]
  ~/models/finetune/.venv/bin/python -I tools/finetune/build_mid_prompt.py --tokenizer ~/models/gemma-4-12B-it-4bit

With --tokenizer (transformers, CPU only; no MLX) it also prints exact token counts of the
prompt text at 4, 6 and 8 modules. --check compares the existing --out file instead of writing.
"""
import argparse
import collections
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
sys.path.insert(0, HERE)
import stdlib_reference as sr  # noqa: E402

HEADING = "## Standard Library Signatures"


def module_counts(recs):
    progs, lines = collections.Counter(), collections.Counter()
    for r in recs:
        if r.get("split") != "train":
            continue
        mods = re.findall(r"^\s*import\s+(std/[\w/]+)", r["code"], re.M)
        lines.update(mods)
        progs.update(set(mods))
    return progs, lines


def render(compact, modules, docs=sr.pinned):
    parts = [compact.rstrip("\n"), "", HEADING]
    for m in modules:
        sigs = [sig for _, sig in sr.parse_exports(docs("docs", m))]
        if not sigs:
            raise SystemExit(f"no exports parsed for {m}: refusing to write an empty table")
        parts += ["", f"### {m}", "```text", *sigs, "```"]
    return "\n".join(parts) + "\n"


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--desc", default=sr.FT + "/data-p5/desc.jsonl")
    ap.add_argument("--compact", default=os.path.join(REPO, "prompts", "ft-compact-v1.md"))
    ap.add_argument("--out", default=os.path.join(REPO, "prompts", "ft-mid-v1.md"))
    ap.add_argument("--modules", type=int, default=8)
    ap.add_argument("--tokenizer", default="")
    ap.add_argument("--check", action="store_true")
    a = ap.parse_args(argv)
    recs = [json.loads(line) for line in open(a.desc)]
    progs, lines = module_counts(recs)
    ranked = [m for m, _ in sorted(progs.items(), key=lambda kv: (-kv[1], kv[0]))]
    print("training programs importing each module (programs / import lines):")
    for m in ranked[:12]:
        print(f"  {m}: {progs[m]} / {lines[m]}")
    compact = open(a.compact, encoding="utf-8").read()
    texts = {k: render(compact, ranked[:k]) for k in sorted({4, 6, 8, a.modules})}
    count = None
    if a.tokenizer:
        from transformers import AutoTokenizer
        tok = AutoTokenizer.from_pretrained(os.path.expanduser(a.tokenizer))
        count = lambda s: len(tok.encode(s, add_special_tokens=False))  # noqa: E731
    sizes = {"compact": {"chars": len(compact)}}
    if count:
        sizes["compact"]["tokens"] = count(compact)
    for k, t in texts.items():
        sizes[f"{k}_modules"] = {"chars": len(t), **({"tokens": count(t)} if count else {})}
    print("sizes:", json.dumps(sizes))
    text = texts[a.modules]
    if a.check:
        same = os.path.exists(a.out) and open(a.out, encoding="utf-8").read() == text
        print("up to date" if same else f"STALE: {a.out} differs from a fresh build")
        sys.exit(0 if same else 1)
    with open(a.out, "w", encoding="utf-8") as f:
        f.write(text)
    print(f"wrote {a.out}: modules {ranked[:a.modules]}")


if __name__ == "__main__":
    main()
