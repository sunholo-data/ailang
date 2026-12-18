"""No-teaching-prompt probe: does a model know AILANG from training data alone?
Usage: VERTEX_TOKEN=$(gcloud auth application-default print-access-token) \
  uv run --no-project --with pyyaml python -I probe_noprompt.py <bench_dir> <out_dir> <ailang_bin>
Sends 12 EsoLang-Bench problems (3 per tier) and one "do you know AILANG?" question to each model
with NO teaching prompt, then type-checks and runs whatever comes back against the problem tests.
Keys come from the environment and are never printed."""
import concurrent.futures as cf, json, os, re, subprocess, sys, tempfile, urllib.request, glob

BENCH, OUT, BIN = sys.argv[1], sys.argv[2], sys.argv[3]
os.makedirs(OUT, exist_ok=True)
MODELS = {  # our id -> (provider, api name)
    "claude-haiku-5-5": ("anthropic", "claude-haiku-5-5"),
    "gpt6-luna": ("openai", "gpt-6-luna"),
    "gemini-3-5-flash-lite": ("google", "gemini-3.5-flash-lite"),
    "or-deepseek-v4-1-flash": ("openrouter", "deepseek/deepseek-v4.1-flash"),
    "gemini-3-1-pro": ("google", "gemini-3.1-pro-preview"),
    "gpt5-4": ("openai", "gpt-5.4"),
}
IDENT = "AILANG (Sunholo's programming language for AI code synthesis; source files end in .ail)"
KNOW = (f"Do you know the programming language {IDENT}? In 3-4 sentences, say what you know about it. "
        "Then write a complete AILANG program that reads two integers from standard input and prints their sum. "
        "If you do not know the language, say so plainly instead of guessing.")
PROBLEMS = [f"tp_esolang_{t}{n:02d}" for t in "emhx" for n in (1, 2, 3)]

def post(url, body, headers):
    req = urllib.request.Request(url, json.dumps(body).encode(), {"Content-Type": "application/json", **headers})
    with urllib.request.urlopen(req, timeout=600) as r:
        return json.load(r)

def ask(model, prompt):
    prov, name = MODELS[model]
    if prov == "anthropic":
        d = post("https://api.anthropic.com/v1/messages", {"model": name, "max_tokens": 16000,
                 "messages": [{"role": "user", "content": prompt}]},
                 {"x-api-key": os.environ["ANTHROPIC_API_KEY"], "anthropic-version": "2023-06-01"})
        return "".join(b.get("text", "") for b in d["content"])
    if prov in ("openai", "openrouter"):
        url = "https://api.openai.com/v1/chat/completions" if prov == "openai" else "https://openrouter.ai/api/v1/chat/completions"
        key = os.environ["OPENAI_API_KEY" if prov == "openai" else "OPENROUTER_API_KEY"]
        d = post(url, {"model": name, "max_completion_tokens": 32000, "messages": [{"role": "user", "content": prompt}]},
                 {"Authorization": f"Bearer {key}"})
        return d["choices"][0]["message"]["content"] or ""
    # Vertex, project and location as in models.yml (gcp_project ailang-dev, global); ADC token from the env.
    d = post(f"https://aiplatform.googleapis.com/v1/projects/ailang-dev/locations/global/publishers/google/models/{name}:generateContent",
             {"contents": [{"role": "user", "parts": [{"text": prompt}]}], "generationConfig": {"maxOutputTokens": 32000}},
             {"Authorization": f"Bearer {os.environ['VERTEX_TOKEN']}"})
    return "".join(p.get("text", "") for p in d["candidates"][0]["content"]["parts"])

def code_of(text):  # lenient: first fenced block, else the whole reply
    m = re.search(r"```[a-zA-Z]*\n(.*?)```", text, re.S)
    return m.group(1) if m else text

def tests(pid):
    y = open(os.path.join(BENCH, pid + ".yml")).read()
    out = []
    d = os.path.join(BENCH, "hidden_tests", pid)
    for i in sorted(glob.glob(os.path.join(d, "*.in"))):
        out.append((open(i).read(), open(i[:-3] + ".ans").read()))
    return y, out

def grade(code, cases):
    with tempfile.TemporaryDirectory() as t:
        f = os.path.join(t, "solution.ail"); open(f, "w").write(code)
        chk = subprocess.run([BIN, "check", f], capture_output=True, text=True, timeout=60)
        if chk.returncode != 0:
            return {"compiles": False, "passed": 0, "of": len(cases), "error": (chk.stdout + chk.stderr).strip()[:300]}
        ok = 0
        for stdin, ans in cases:
            try:
                r = subprocess.run([BIN, "run", "--entry", "main", "--quiet", "--relax-modules", "--caps", "IO", f],
                                   input=stdin, capture_output=True, text=True, timeout=30)
                ok += r.returncode == 0 and r.stdout.strip() == ans.strip()
            except subprocess.TimeoutExpired:
                pass
        return {"compiles": True, "passed": ok, "of": len(cases)}

def job(model, pid):
    try:
        if pid == "know":
            prompt, cases = KNOW, tests("tp_esolang_e04")[1]
        else:
            import yaml  # noqa
            spec = yaml.safe_load(open(os.path.join(BENCH, pid + ".yml")))
            prompt = f"Write a complete program in {IDENT}.\n\n" + spec["task_prompt"].replace("<LANG>", "AILANG")
            cases = [(spec.get("stdin", ""), spec["expected_stdout"])] + tests(pid)[1]
        reply = ask(model, prompt)
        res = {"model": model, "problem": pid, **grade(code_of(reply), cases), "reply": reply}
    except Exception as e:  # noqa: BLE001 - a failed call is recorded, not counted as a model failure
        res = {"model": model, "problem": pid, "harness_error": f"{type(e).__name__}: {str(e)[:200]}"}
    json.dump(res, open(os.path.join(OUT, f"{model}__{pid}.json"), "w"), indent=1)
    return res

with cf.ThreadPoolExecutor(12) as ex:
    only = [m for m in os.environ.get("ONLY", "").split(",") if m] or list(MODELS)
    futs = [ex.submit(job, m, p) for m in only for p in ["know"] + PROBLEMS]
    for f in cf.as_completed(futs):
        r = f.result()
        print(r["model"], r["problem"], r.get("harness_error") or f'compiles={r["compiles"]} {r["passed"]}/{r["of"]}', flush=True)
