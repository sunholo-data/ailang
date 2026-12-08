#!/usr/bin/env python3
"""How well do published benchmarks predict our AILANG standard-mode ELO?

Reads our ratings from docs/static/benchmarks/latest.json (byLang.ailang, standard mode)
and published scores from resources/external_scores.json, then prints, per source:
models in common, Spearman rank correlation with a 90% bootstrap interval, a one-sided
permutation p-value, and the leave-one-out error of a straight-line fit in ELO.

  external_proxy.py                         # the correlation table
  external_proxy.py --residuals aa_frontiercode
  external_proxy.py --predict aa_frontiercode=38.5 --predict aa_intelligence=47
  external_proxy.py --min-benchmarks 20     # ignore thinly-measured ratings (default 20)

Standard library only. Background and caveats: resources/external_benchmarks.md.
"""
import argparse, json, math, os, random, statistics as st, subprocess

HERE = os.path.dirname(os.path.abspath(__file__))


def repo_root():
    try:
        return subprocess.check_output(["git", "rev-parse", "--show-toplevel"], cwd=HERE, text=True).strip()
    except Exception:
        return os.path.abspath(os.path.join(HERE, "../../../.."))


def ranks(v):
    order = sorted(range(len(v)), key=lambda i: v[i])
    r, i = [0.0] * len(v), 0
    while i < len(v):
        j = i
        while j + 1 < len(v) and v[order[j + 1]] == v[order[i]]:
            j += 1
        for k in range(i, j + 1):
            r[order[k]] = (i + j) / 2 + 1
        i = j + 1
    return r


def pearson(x, y):
    mx, my = st.mean(x), st.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy) if sx and sy else float("nan")


def spearman(x, y):
    return pearson(ranks(x), ranks(y))


def line(x, y):
    mx, my = st.mean(x), st.mean(y)
    b = sum((a - mx) * (c - my) for a, c in zip(x, y)) / sum((a - mx) ** 2 for a in x)
    return my - b * mx, b


def perm_p(x, y, n=20000):
    obs, yy, hit = spearman(x, y), list(y), 0
    random.seed(1)
    for _ in range(n):
        random.shuffle(yy)
        hit += spearman(x, yy) >= obs - 1e-12
    return hit / n


def boot90(x, y, n=4000):
    random.seed(2)
    out = []
    for _ in range(n):
        idx = [random.randrange(len(x)) for _ in x]
        xs, ys = [x[i] for i in idx], [y[i] for i in idx]
        if len(set(xs)) > 2 and len(set(ys)) > 2:
            out.append(spearman(xs, ys))
    out.sort()
    return out[int(0.05 * len(out))], out[int(0.95 * len(out))]


def loo(x, y, keys):
    rows = []
    for i, k in enumerate(keys):
        xs = [v for j, v in enumerate(x) if j != i]
        ys = [v for j, v in enumerate(y) if j != i]
        a, b = line(xs, ys)
        rows.append((k, x[i], y[i], a + b * x[i]))
    return rows


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--latest", default=os.path.join(repo_root(), "docs/static/benchmarks/latest.json"))
    ap.add_argument("--external", default=os.path.join(HERE, "../resources/external_scores.json"))
    ap.add_argument("--min-benchmarks", type=int, default=20)
    ap.add_argument("--residuals", metavar="SOURCE")
    ap.add_argument("--predict", action="append", default=[], metavar="SOURCE=SCORE")
    a = ap.parse_args()

    latest = json.load(open(a.latest))
    models = latest["ratings"]["standard"]["byLang"]["ailang"]["models"]
    ours = {m["id"]: m["elo"] for m in models if m["benchmarks"] >= a.min_benchmarks}
    ext = json.load(open(a.external))
    print(f"our ratings: {a.latest} ({latest.get('version')}, {latest.get('timestamp', '')[:10]}), "
          f"{len(ours)} models with >= {a.min_benchmarks} benchmarks")
    print(f"published:   {a.external} (collected {ext.get('collected')})\n")

    def pairs(src):
        d = ext["scores"][src]
        keys = sorted(k for k in d if k in ours)
        return keys, [d[k] for k in keys], [ours[k] for k in keys]

    if a.predict:
        for spec in a.predict:
            src, score = spec.split("=")
            keys, x, y = pairs(src)
            a0, b = line(x, y)
            mae = st.mean(abs(yy - p) for _, _, yy, p in loo(x, y, keys))
            print(f"{ext['sources'][src]['name']}: score {score} -> predicted AILANG ELO "
                  f"{a0 + b * float(score):.0f} (+/- {mae:.0f} typical, fit on {len(keys)} models)")
        return

    if a.residuals:
        keys, x, y = pairs(a.residuals)
        rows = loo(x, y, keys)
        print(f"{ext['sources'][a.residuals]['name']}: leave-one-out, sorted by how much better "
              f"the model does on AILANG than predicted")
        for k, xv, yv, p in sorted(rows, key=lambda r: r[3] - r[2]):
            print(f"  {k:26s} published={xv:7.1f} ours={yv:6.0f} predicted={p:6.0f} diff={yv - p:+5.0f}")
        return

    print(f"{'source':44s} {'n':>2s} {'Spearman':>8s} {'90% CI':>14s} {'p':>6s} {'LOO err':>8s}")
    for src, meta in ext["sources"].items():
        if src not in ext["scores"]:
            continue
        keys, x, y = pairs(src)
        if len(keys) < 5:
            print(f"{meta['name']:44s} {len(keys):2d}   (fewer than 5 models in common)")
            continue
        lo, hi = boot90(x, y)
        mae = st.mean(abs(yy - p) for _, _, yy, p in loo(x, y, keys))
        print(f"{meta['name']:44s} {len(keys):2d} {spearman(x, y):8.2f} [{lo:5.2f},{hi:5.2f}] "
              f"{perm_p(x, y):6.3f} {mae:6.0f}")


if __name__ == "__main__":
    main()
