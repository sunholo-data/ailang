#!/usr/bin/env python3
"""Where does agent mode change the answer standard mode gives, for the SAME model?

Reads one baseline directory with standard/ and agent/ subdirectories of per-run JSON
(e.g. eval_results/baselines/v1.0.0) and, per model family and language, prints standard
first-try and final pass, agent pass and cost per run on the benchmarks both modes ran,
then every benchmark whose outcome differs between the modes, with the failing side's
error_category. Compare modes only within one baseline: rows from different versions
differ in prompt, stdlib and harness, which is how stale agent rows mis-rank models.

  agent_vs_standard.py eval_results/baselines/v1.0.0
"""
import json,glob,collections,sys,os
if len(sys.argv)!=2: sys.exit(__doc__)
base=sys.argv[1]
rows=[]
for mode in ('standard','agent'):
    for f in glob.glob(f'{base}/{mode}/*.json'):
        try: d=json.load(open(f))
        except Exception: continue
        if isinstance(d,dict) and 'id' in d: d['_mode']=mode; rows.append(d)
ok=lambda r: bool(r.get('compile_ok') and r.get('runtime_ok') and r.get('stdout_ok'))
# family key: strip harness prefix
def fam(m): 
    for p in ('agy-','pi-','opencode-','motoko-local-','motoko-or-','motoko-lane-or-','motoko-','oc-','or-'): 
        if m.startswith(p): return m[len(p):]
    return m
by=collections.defaultdict(list)
for r in rows: by[(fam(r['model']),r['lang'],r['_mode'])].append(r)
print("models/modes:", sorted({(r['model'],r['_mode']) for r in rows}))
for (m,lang) in sorted({(k[0],k[1]) for k in by}):
    S=by.get((m,lang,'standard'),[]); A=by.get((m,lang,'agent'),[])
    if not S or not A: continue
    sb={};ab={}
    for r in S: sb.setdefault(r['id'],[]).append(r)
    for r in A: ab.setdefault(r['id'],[]).append(r)
    shared=sorted(set(sb)&set(ab))
    sp=sum(any(ok(x) for x in sb[b]) for b in shared)/len(shared)
    s1=sum(any(x.get('first_attempt_ok') for x in sb[b]) for b in shared)/len(shared)
    ap=sum(any(ok(x) for x in ab[b]) for b in shared)/len(shared)
    sc=sum(x.get('cost_usd',0) for b in shared for x in sb[b])/sum(len(sb[b]) for b in shared)
    ac=sum(x.get('cost_usd',0) for b in shared for x in ab[b])/sum(len(ab[b]) for b in shared)
    print(f"\n== {m} [{lang}] shared={len(shared)}  standard first-try={s1:.2f} final={sp:.2f} | agent={ap:.2f} | $/run std={sc:.4f} agent={ac:.4f} ({ac/max(sc,1e-9):.0f}x)")
    for b in shared:
        so=any(ok(x) for x in sb[b]); ao=any(ok(x) for x in ab[b])
        if so!=ao:
            bad = sb[b] if not so else ab[b]
            cats=collections.Counter(x.get('error_category') for x in bad)
            print(f"   {'AGENT-ONLY pass' if ao else 'STANDARD-ONLY pass':18s} {b:34s} failing-mode cats={dict(cats)} dur={max(x.get('duration_ms',0) for x in bad)//1000}s")
