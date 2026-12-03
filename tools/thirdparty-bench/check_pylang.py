import json, os, re, subprocess, sys, tempfile
src, bench = sys.argv[1], sys.argv[2]
b = {x['id']: x for x in json.load(open(os.path.join(src, 'pylang/data/pylang_benchmark.json')))}
ok = bad = 0
for f in sorted(os.listdir(bench)):
    m = re.match(r'tp_pylang_cf_(\d+)\.yml', f)
    if not m: continue
    pid = int(m.group(1)); sol = b[pid]['solution']
    import yaml; spec = yaml.safe_load(open(os.path.join(bench, f)))
    cases = [(spec['stdin'], spec['expected_stdout'])]
    hd = spec.get('hidden_tests_dir')
    if hd:
        d = os.path.join(bench, hd)
        for s in sorted({p[:-3] for p in os.listdir(d) if p.endswith('.in')}):
            cases.append((open(os.path.join(d, s + '.in')).read(), open(os.path.join(d, s + '.ans')).read()))
    # Rename the first function to solve, as the PyLang evaluator does.
    first = re.search(r'function\s+(\w+)\s*\(', sol).group(1)
    sol2 = re.sub(r'\b%s\b' % re.escape(first), 'solve', sol)
    for tin, tout in cases:
        prog = sol2 + '\nsolve(' + json.dumps(tin) + ');\n'
        with tempfile.NamedTemporaryFile('w', suffix='.pl', delete=False) as t: t.write(prog)
        r = subprocess.run([sys.executable, '-I', os.path.join(src, 'pylang/interpreter.py'), t.name], capture_output=True, text=True, timeout=60)
        if r.stdout.strip() == tout.strip(): ok += 1
        else: bad += 1; print('MISMATCH', f, repr(r.stdout[:80]), repr(tout[:80]), r.stderr[-200:])
print('cases ok', ok, 'mismatch', bad)
