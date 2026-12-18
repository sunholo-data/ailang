#!/usr/bin/env python3
"""Helpers for pilot.sh (the swarm-escalation pilot).

  receipt <executor> <raw> <text-out> <receipts.jsonl> <meta-json>
      Parse one agent run's raw output (claude --output-format json, codex --json or pi --mode json events),
      write its final message to <text-out>, append a usage receipt. Prints the outcome word.
  leadjson <text-file> <out.json>    extract the lead's JSON object from its reply (exit 1 if none)
  get <json-file> <python-expr>      print an expression over the loaded object `d`
  class <dry-run.json> <package>     print the refresh class for one dependency ("" if none)
  summary <out-dir>                  write summary.json from receipts.jsonl + stage records
  waves <repo> <app>                 the packages in dependency layers, one layer per line (app last, alone)
  layout <repo> <app>                one sentence naming every package and its path dependencies
  dependent <repo> <package-dir>     a package directory that depends directly on it ("" if none)
  stale <dry-run.json>               "current" or "stale" (a dependency's HEAD differs from the lock);
                                     exit 2 if the report is unreadable or says the refresh is refused
  pi-models <out.json> <context> <max-tokens> <ollama-url> <model>...   a private pi models.json for local 12B lanes
  lean-prompt <lean.go>              print the lean pi lane's system prompt from its Go definition
"""
import glob
import json
import os
import re
import sys

FRONTIER = ("claude-opus", "gpt-6-1-sol", "gpt-6.1-sol")


def receipt(executor, raw, text_out, receipts, meta_json):
    meta = json.loads(meta_json)
    r = dict(meta, executor=executor, fresh_input=0, cache_read=0, cache_write=0, output=0,
             reported_cost_usd=None, turns=None, outcome="no_output")
    text = ""
    data = open(raw, errors="replace").read() if os.path.exists(raw) else ""
    if executor == "claude":
        try:
            d = json.loads(data)
            u = d.get("usage") or {}
            r.update(fresh_input=u.get("input_tokens", 0), cache_read=u.get("cache_read_input_tokens", 0),
                     cache_write=u.get("cache_creation_input_tokens", 0), output=u.get("output_tokens", 0),
                     reported_cost_usd=d.get("total_cost_usd"), turns=d.get("num_turns"),
                     outcome=d.get("subtype") or ("error" if d.get("is_error") else "success"))
            text = d.get("result") or ""
        except ValueError:
            r["outcome"] = "unparsed"
    elif executor == "codex":
        last = ""
        for line in data.splitlines():
            try:
                e = json.loads(line)
            except ValueError:
                continue
            u = e.get("usage") if isinstance(e, dict) else None
            if e.get("type") == "turn.completed" and u:
                cached = u.get("cached_input_tokens", 0)
                r["fresh_input"] += u.get("input_tokens", 0) - cached
                r["cache_read"] += cached
                r["output"] += u.get("output_tokens", 0)
                r["turns"] = (r["turns"] or 0) + 1
            item = e.get("item") or {}
            if e.get("type") == "item.completed" and item.get("type") == "agent_message":
                last = item.get("text", "")
            if e.get("type") in ("error", "turn.failed"):
                r["outcome"] = "error"
        if r["outcome"] != "error":
            r["outcome"] = "success" if r["turns"] else "no_output"
        text = last
    elif executor == "pi":
        # pi --mode json: one event per line. Every assistant message_end carries that call's
        # usage and the provider/model that actually served it; the run's last assistant
        # message is the reply. A served model other than the lane's makes the run invalid
        # (the receipt audit), so it is recorded, never assumed.
        served, last_stop = set(), None
        for line in data.splitlines():
            try:
                e = json.loads(line)
            except ValueError:
                continue
            if not isinstance(e, dict) or e.get("type") != "message_end":
                continue
            m = e.get("message") or {}
            if m.get("role") != "assistant":
                continue
            u = m.get("usage") or {}
            r["fresh_input"] += u.get("input", 0)
            r["cache_read"] += u.get("cacheRead", 0)
            r["cache_write"] += u.get("cacheWrite", 0)
            r["output"] += u.get("output", 0)
            r["turns"] = (r["turns"] or 0) + 1
            served.add("%s/%s" % (m.get("provider"), m.get("model")))
            last_stop = m.get("stopReason")
            parts = m.get("content") or []
            said = "\n".join(p.get("text", "") for p in parts if isinstance(p, dict) and p.get("type") == "text")
            if said.strip():
                text = said
        r["served"] = sorted(served)
        if last_stop in ("error", "aborted"):
            r["outcome"] = "error"
        elif r["turns"]:
            r["outcome"] = "success"
    elif executor == "motoko":
        # motoko's session JSONL (copied to <raw>): a `thinking` event per model call with its usage
        # and text, and a terminal run_summary whose finish_reason is the run's outcome.
        served, summary = set(), None
        for line in data.splitlines():
            try:
                e = json.loads(line)
            except ValueError:
                continue
            if not isinstance(e, dict):
                continue
            if e.get("type") == "thinking":
                r["fresh_input"] += max(0, (e.get("input_tokens") or 0) - (e.get("cache_read_input_tokens") or 0))
                r["cache_read"] += e.get("cache_read_input_tokens") or 0
                r["output"] += e.get("output_tokens") or 0
                r["turns"] = (r["turns"] or 0) + 1
                if e.get("model"):
                    served.add(e["model"])
                if (e.get("text") or "").strip():
                    text = e["text"]
            elif e.get("type") == "run_summary":
                summary = e
                if e.get("model"):
                    served.add(e["model"])
        r["served"] = sorted(served)
        if summary is not None:
            r["finish_reason"] = summary.get("finish_reason")
            r["outcome"] = "success" if summary.get("finish_reason") == "stop" else "error"
        elif r["turns"]:
            r["outcome"] = "no_summary"
    elif executor == "mock":
        text = data
        r["outcome"] = "success" if meta.get("rc") == 0 else "error"
    if meta.get("rc") == 124:
        r["outcome"] = "timeout"
    open(text_out, "w").write(text)
    with open(receipts, "a") as f:
        f.write(json.dumps(r) + "\n")
    print(r["outcome"])


def pi_models(path, context, max_tokens, url, *models):
    """A private pi models.json for the run's local lanes (pi reads it via PI_CODING_AGENT_DIR),
    so the pilot never edits ~/.pi. The provider mirrors the rig's `ollama` entry: the rig gate on
    127.0.0.1:11434, with the rig lock's lease in X-Rig-Lease."""
    off = {k: None for k in ("minimal", "low", "medium", "high", "xhigh", "off")}
    cfg = {"providers": {"ollama": {
        "api": "openai-completions", "apiKey": "ollama", "baseUrl": url.rstrip("/") + "/v1",
        "headers": {"X-Rig-Lease": '!printf %s "${AILANG_RIG_LEASE:-none}"'},
        "models": [{"id": m, "contextWindow": int(context), "maxTokens": int(max_tokens),
                    "reasoning": True, "thinkingLevelMap": off} for m in models]}}}
    with open(path, "w") as f:
        json.dump(cfg, f, indent=2)


def lean_prompt(go_file):
    """The lean lane's system prompt, read from its one Go definition (LeanSystemPrompt in
    internal/executor/pi/lean.go): the fine-tune was trained on exactly this text."""
    src = open(go_file).read()
    m = re.search(r"const LeanSystemPrompt = (.*?)\n\n", src + "\n\n", re.S)
    if not m:
        raise SystemExit("LeanSystemPrompt not found in %s" % go_file)
    parts = re.findall(r'"((?:[^"\\]|\\.)*)"', m.group(1))
    if not parts:
        raise SystemExit("LeanSystemPrompt has no string parts in %s" % go_file)
    return "".join(json.loads('"%s"' % p) for p in parts)


def leadjson(text_file, out):
    t = open(text_file).read()
    start, end = t.find("{"), t.rfind("}")
    if start < 0 or end <= start:
        return 1
    try:
        d = json.loads(t[start:end + 1])
    except ValueError:
        return 1
    json.dump(d, open(out, "w"), indent=2)
    return 0


def klass(dry, package):
    try:
        d = json.load(open(dry))
    except (OSError, ValueError):
        print("class report unreadable: " + dry, file=sys.stderr)
        sys.exit(2)
    for e in d.get("dependencies", []):
        if e["name"] == package:
            return e.get("class", "")
    return ""


def graph(repo):
    """{dir: (package name, [dependency dirs])} from every <dir>/ailang.toml's path dependencies."""
    g = {}
    for d in sorted(os.listdir(repo)):
        f = os.path.join(repo, d, "ailang.toml")
        if not os.path.isfile(f):
            continue
        text = open(f).read()
        m = re.search(r'^name\s*=\s*"([^"]+)"', text, re.M)
        deps = re.findall(r'path\s*=\s*"\.\./([^"]+)"', text)
        g[d] = (m.group(1) if m else d, sorted(deps))
    return g


def levels(repo, app):
    g = graph(repo)
    memo = {}

    def lv(d, seen=()):
        if d not in memo:
            if d in seen:
                raise SystemExit("dependency cycle at " + d)
            memo[d] = 1 + max((lv(x, seen + (d,)) for x in g[d][1] if x in g), default=-1)
        return memo[d]
    out = {}
    for d in g:
        if d != app:
            out.setdefault(lv(d), []).append(d)
    rows = [sorted(out[k]) for k in sorted(out)]
    return rows + ([[app]] if app in g else [])


def layout(repo, app):
    g = graph(repo)
    parts = []
    for row in levels(repo, app):
        for d in row:
            name, deps = g[d]
            role = ", the program" if d == app else ""
            dep = "no dependencies" if not deps else "depends on " + ", ".join(deps)
            parts.append(f"{d} ({name}{role}; {dep})")
    return f"The repository has {len(parts)} AILANG packages, one per directory: " + "; ".join(parts) + "."


def stale(dry):
    try:
        d = json.load(open(dry))
    except (OSError, ValueError):
        print("unreadable report")
        sys.exit(2)
    if d.get("refresh_error"):
        print("refused: " + d["refresh_error"])
        sys.exit(2)
    return "stale" if any(e.get("status") != "current" for e in d.get("dependencies", [])) else "current"


def dependent(repo, pkg_dir):
    for d, (_, deps) in graph(repo).items():
        if pkg_dir in deps:
            return d
    return ""


def summary(out_dir):
    rec = [json.loads(l) for l in open(os.path.join(out_dir, "receipts.jsonl"))] \
        if os.path.exists(os.path.join(out_dir, "receipts.jsonl")) else []
    stages = []
    for f in sorted(glob.glob(os.path.join(out_dir, "stage*", "stage.json"))):
        stages.append(json.load(open(f)))

    def tok(rs):
        return {"fresh_input": sum(r["fresh_input"] + r["cache_write"] for r in rs),
                "cache_read": sum(r["cache_read"] for r in rs), "output": sum(r["output"] for r in rs),
                "agents": len(rs)}

    by_model = {}
    for r in rec:
        by_model.setdefault(r["model"], []).append(r)
    frontier = [r for r in rec if r["model"].startswith(FRONTIER)]
    s = {"stages": stages,
         "passed_stages": sum(1 for x in stages if x.get("hidden_pass")),
         "wall_seconds": sum(x.get("seconds", 0) for x in stages),
         "tokens_total": tok(rec), "tokens_frontier": tok(frontier),
         "tokens_by_model": {m: tok(rs) for m, rs in by_model.items()},
         "outcomes": sorted({r["outcome"] for r in rec})}
    json.dump(s, open(os.path.join(out_dir, "summary.json"), "w"), indent=2)
    print(json.dumps({k: s[k] for k in ("passed_stages", "wall_seconds", "tokens_total", "tokens_frontier")}))


if __name__ == "__main__":
    a = sys.argv[1:]
    if a[0] == "receipt":
        receipt(*a[1:6])
    elif a[0] == "leadjson":
        sys.exit(leadjson(a[1], a[2]))
    elif a[0] == "get":
        d = json.load(open(a[1]))
        v = eval(a[2], {"d": d})  # harness-written expressions only
        print(v if not isinstance(v, (list, dict)) else json.dumps(v))
    elif a[0] == "class":
        print(klass(a[1], a[2]))
    elif a[0] == "summary":
        summary(a[1])
    elif a[0] == "waves":
        for row in levels(a[1], a[2]):
            print(" ".join(row))
    elif a[0] == "layout":
        print(layout(a[1], a[2]))
    elif a[0] == "stale":
        print(stale(a[1]))
    elif a[0] == "dependent":
        print(dependent(a[1], a[2]))
    elif a[0] == "pi-models":
        pi_models(*a[1:])
    elif a[0] == "lean-prompt":
        print(lean_prompt(a[1]))
    else:
        print(__doc__)
        sys.exit(2)
