#!/usr/bin/env python3
"""Fine-tune round 6: build prompts/ft-mid-v1.md, the compact prompt plus signature tables for the
standard-library modules most often imported by TRAINING-split repository programs
(design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md, Phase 0 arm 0e / Phase 1).

Module ranking: the number of split == "train" programs in desc.jsonl with at least one
`import std/<module>` line (programs, not lines; both are printed). Signatures come from the
PINNED compiler's module pages (`ailang docs std/<module>`, "## Exports"), one line per exported
function, no doc text, with ONE rewrite (annotation_form): the page prints a function type of
two or more parameters as `(b, a -> b)`, which in source is a TUPLE whose last element is a
function, and the pinned compiler rejects it as an annotation. The prompt shows `((b, a) -> b)`:
the source form `(b, a) -> b` (as the standard library's own declarations write it) kept inside
the page's one pair of parentheses per function type, exactly as one-parameter types are printed
(`(a -> b)`, valid source, unchanged). Keeping that pair makes the rewrite idempotent and leaves no
top-level `->` inside a parameter list.

Note that --verify is weaker on type VARIABLES than on concrete types: annotation variables are
flexible, so a line with two variables swapped can still check. Concrete types and effects are
checked exactly (negative controls: a wrong parameter type and a missing `! {FS}` both fail).

  python3 -I tools/finetune/build_mid_prompt.py [--modules 8] [--out prompts/ft-mid-v1.md]
  ~/models/finetune/.venv/bin/python -I tools/finetune/build_mid_prompt.py --tokenizer ~/models/gemma-4-12B-it-4bit
  python3 -I tools/finetune/build_mid_prompt.py --check --verify

With --tokenizer (transformers, CPU only; no MLX) it also prints exact token counts of the
prompt text at 4, 6 and 8 modules. --check compares the existing --out file instead of writing.
--verify type-checks every emitted signature line with the pinned compiler: a throwaway module
declares `probe` with exactly that line's type parameters, parameter types, return type and
effects, and its body calls the real function with its parameters, so a line passes only if it is
valid annotation syntax AND agrees with the function's real type. Exits 1 if any line fails.
"""
import argparse
import collections
import concurrent.futures as cf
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


OPEN, CLOSE = "([{", ")]}"


def _top(s, token):
    """Indices of TOKEN in S outside any (), [] or {} nesting."""
    out, depth, i = [], 0, 0
    while i < len(s):
        c = s[i]
        if c in OPEN:
            depth += 1
        elif c in CLOSE:
            depth -= 1
        elif depth == 0 and s.startswith(token, i):
            out.append(i)
            i += len(token)
            continue
        i += 1
    return out


def _match(s, i):
    """Index of the bracket closing the one at S[i]."""
    depth = 0
    for j in range(i, len(s)):
        depth += s[j] in OPEN
        depth -= s[j] in CLOSE
        if depth == 0:
            return j
    raise ValueError(f"unbalanced brackets in {s!r}")


def annotation_form(sig):
    """Rewrite every printed multi-parameter function type `(A, B -> C)` as `((A, B) -> C)`.
    The decision is taken on the group's ORIGINAL text, so a parameter list that merely contains
    a function type (`(string, (a, string -> a))`) is never mistaken for one."""
    out, i = [], 0
    while i < len(sig):
        if sig[i] != "(":
            out.append(sig[i])
            i += 1
            continue
        j = _match(sig, i)
        inner = sig[i + 1:j]
        arrows = _top(inner, "->")
        if arrows and _top(inner[:arrows[0]], ","):
            out.append(f"(({annotation_form(inner[:arrows[0]]).strip()}) -> {annotation_form(inner[arrows[0] + 2:]).strip()})")
        else:
            out.append(f"({annotation_form(inner)})")
        i = j + 1
    return "".join(out)


def split_signature(sig):
    """name, type params (text inside [...] or ""), parameter types, rest (`-> ret ! {eff}`)."""
    m = re.match(r"([A-Za-z_]\w*)(\[[^\]]*\])?\(", sig)
    start = m.end() - 1
    end = _match(sig, start)
    inner = sig[start + 1:end]
    cuts = [-1] + _top(inner, ",") + [len(inner)]
    params = [inner[a + 1:b].strip() for a, b in zip(cuts, cuts[1:])] if inner.strip() else []
    return m.group(1), (m.group(2) or "")[1:-1], params, sig[end + 1:].strip()


def type_exports(std_dir=sr.STD):
    """{TypeName: module} for every `export type` in the pinned stdlib."""
    out = {}
    for mod in sr.list_modules(std_dir):
        src = open(os.path.join(std_dir, mod[4:] + ".ail"), encoding="utf-8").read()
        for t in re.findall(r"^\s*export\s+type\s+([A-Za-z_]\w*)", src, re.M):
            out.setdefault(t, mod)
    return out


def probe_module(module, sig, types):
    """A module whose `probe` has SIG's type and calls the real function (see --verify)."""
    name, tparams, params, rest = split_signature(sig)
    imports = [f"import {module} ({name} as target)"]
    by_mod = collections.defaultdict(set)
    for t in set(re.findall(r"\b([A-Z]\w*)\b", sig)):
        if t in types:
            by_mod[types[t]].add(t)
    imports += [f"import {m} ({', '.join(sorted(ts))})" for m, ts in sorted(by_mod.items())]
    decl = ", ".join(f"p{k}: {t}" for k, t in enumerate(params))
    args = ", ".join(f"p{k}" for k in range(len(params)))
    tp = f"[{tparams}]" if tparams else ""
    return f"module probe/sig\n\n" + "\n".join(imports) + f"\n\nexport func probe{tp}({decl}) {rest} = target({args})\n"


def verify(modules, docs=sr.pinned, check=None, workers=4):
    """[(module, line, ok, error)] for every line the prompt shows."""
    if check is None:
        from indist_test import check
    types = type_exports()
    jobs = [(m, annotation_form(sig)) for m in modules for _, sig in sr.parse_exports(docs("docs", m))]
    with cf.ThreadPoolExecutor(workers) as ex:
        res = list(ex.map(lambda j: check(probe_module(j[0], j[1], types)), jobs))
    return [(m, line, ok, err) for (m, line), (ok, err) in zip(jobs, res)]


def render(compact, modules, docs=sr.pinned):
    parts = [compact.rstrip("\n"), "", HEADING]
    for m in modules:
        sigs = [annotation_form(sig) for _, sig in sr.parse_exports(docs("docs", m))]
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
    ap.add_argument("--verify", action="store_true", help="type-check every emitted signature line (pinned compiler)")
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
    verify_failed = False
    if a.verify:
        res = verify(ranked[:a.modules])
        bad = [r for r in res if not r[2]]
        print(f"verify: {len(res) - len(bad)} of {len(res)} signature lines type-check as annotations")
        for m, line, _, err in bad:
            print(f"  FAIL {m}: {line}\n       {err}")
        verify_failed = bool(bad)
    if a.check:
        same = os.path.exists(a.out) and open(a.out, encoding="utf-8").read() == text
        print("up to date" if same else f"STALE: {a.out} differs from a fresh build")
        sys.exit(0 if same and not verify_failed else 1)
    if verify_failed:
        sys.exit(1)
    with open(a.out, "w", encoding="utf-8") as f:
        f.write(text)
    print(f"wrote {a.out}: modules {ranked[:a.modules]}")


if __name__ == "__main__":
    main()
