#!/usr/bin/env python3
"""Helpers for pilot.sh (the swarm-escalation pilot).

  receipt <executor> <raw> <text-out> <receipts.jsonl> <meta-json>
      Parse one agent run's raw output (claude --output-format json, or codex --json events),
      write its final message to <text-out>, append a usage receipt. Prints the outcome word.
  leadjson <text-file> <out.json>    extract the lead's JSON object from its reply (exit 1 if none)
  get <json-file> <python-expr>      print an expression over the loaded object `d`
  class <dry-run.json> <package>     print the refresh class for one dependency ("" if none)
  summary <out-dir>                  write summary.json from receipts.jsonl + stage records
"""
import glob
import json
import os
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
    elif executor == "mock":
        text = data
        r["outcome"] = "success" if meta.get("rc") == 0 else "error"
    if meta.get("rc") == 124:
        r["outcome"] = "timeout"
    open(text_out, "w").write(text)
    with open(receipts, "a") as f:
        f.write(json.dumps(r) + "\n")
    print(r["outcome"])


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
    else:
        print(__doc__)
        sys.exit(2)
