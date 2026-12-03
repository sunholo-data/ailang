"""Convert third-party benchmarks into AILANG eval-suite benchmarks (pilot).
PyLang (Codeforces subset, CC BY 4.0 problems) and EsoLang-Bench (MIT).
Usage: python3 -I gen.py <thirdparty_dir> <out_dir> <n_per_source>"""
import ast, json, os, random, re, sys
import yaml

src, out, n = sys.argv[1], sys.argv[2], int(sys.argv[3])
os.makedirs(out, exist_ok=True)

def yes_no_note(outputs):
    return any(re.search(r'\b(YES|NO)\b', o) for o in outputs)

def write(bid, desc, prompt, tests, tier_tags, exec_timeout):
    vis, hidden = tests[0], tests[1:]
    spec = {
        'id': bid, 'description': desc, 'languages': ['python', 'ailang'], 'entrypoint': 'main',
        'caps': ['IO'], 'difficulty': 'hard', 'expected_gain': 'low', 'timeout': 600,
        'exec_timeout': exec_timeout, 'tier': 'experimental', 'tags': tier_tags,
        'task_prompt': prompt, 'stdin': vis[0], 'expected_stdout': vis[1],
    }
    if hidden:
        d = f'hidden_tests/{bid}'
        os.makedirs(os.path.join(out, d), exist_ok=True)
        for i, (tin, tout) in enumerate(hidden, 1):
            open(os.path.join(out, d, f'{i:02d}.in'), 'w').write(tin)
            open(os.path.join(out, d, f'{i:02d}.ans'), 'w').write(tout)
        spec['hidden_tests_dir'] = d
    with open(os.path.join(out, bid + '.yml'), 'w') as f:
        yaml.safe_dump(spec, f, sort_keys=False, allow_unicode=True, width=10**6)

ids = {'pylang': [], 'esolang': []}

# --- PyLang: Codeforces problems, solve(stdin) convention -> a stdin program.
b = json.load(open(os.path.join(src, 'pylang/data/pylang_benchmark.json')))
cf = [x for x in b if x['source'] == 'codeforces']
for x in random.Random(42).sample(cf, n):
    tests = []
    for t in x['test_cases']:
        m = re.fullmatch(r'\s*solve\((.*)\)\s*', t[2], re.S)
        tin = ast.literal_eval(m.group(1))
        tests.append((tin, t[3].replace('\\n', '\n')))
    total = len(tests)
    note = ('\nPrint YES and NO in uppercase.' if yes_no_note([o for _, o in tests]) else '')
    prompt = (f"Solve the following competitive programming problem in <LANG>.\n"
              f"Write a complete program that reads the input from standard input and writes the answer to standard output.\n"
              f"It is judged against {total} test{'s' if total > 1 else ''}, each with a 30 second time limit.{note}\n\n"
              f"--- PROBLEM ---\n{x['problem_statement'].strip()}\n--- END PROBLEM ---\n\nOutput only the code, no explanations.\n")
    bid = f"tp_pylang_cf_{int(x['id']):03d}"
    write(bid, f"PyLang benchmark problem {x['id']} (Codeforces via open-r1/codeforces, CC BY 4.0; PyLang benchmark amazon-science/pylang, arXiv 2605.15607). Third-party pilot.",
          prompt, tests, ['algorithmic'], 30)
    ids['pylang'].append(bid)

# --- EsoLang-Bench: 80 problems x 4 difficulties, 6 withheld tests each.
e = json.load(open(os.path.join(src, 'EsolangBench/esolang_bench/data/esolang_benchmark.json')))['problems']
per = max(1, n // 4)
for diff in ['easy', 'medium', 'hard', 'extra_hard']:
    pool = [p for p in e if p['difficulty'] == diff]
    for p in random.Random(42).sample(pool, min(per, len(pool))):
        ex = p['input_output_examples']
        ex = ast.literal_eval(ex) if isinstance(ex, str) else ex
        tests = [(t['input'], t['output']) for t in ex]
        note = ('\nPrint YES and NO in uppercase.' if yes_no_note([o for _, o in tests]) else '')
        prompt = (f"Write a complete program in <LANG> that reads from standard input and writes to standard output.{note}\n\n"
                  f"Task: {p['title']}\n{p['description'].strip()}\n\nOutput only the code, no explanations.\n")
        bid = f"tp_esolang_{p['id'].lower()}"
        write(bid, f"EsoLang-Bench problem {p['id']} ({diff}: {p['title']}; Lossfunk/EsolangBench, MIT, arXiv 2603.09678). Tests withheld from the prompt, as in the original. Third-party pilot.",
              prompt, tests, ['algorithmic'], 10)
        ids['esolang'].append(bid)

json.dump(ids, open(os.path.join(out, 'pilot_ids.json'), 'w'), indent=1)
print({k: len(v) for k, v in ids.items()})
