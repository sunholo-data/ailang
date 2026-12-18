#!/usr/bin/env python3
"""Arm WA: the pilot's solo arm (pilot.sh arm A), run through AILANG World.

    world_pilot.py init                    task repo + preset, once (an allowance binds to the preset's bytes)
    world_pilot.py smoke                   one session: call each tool the agent needs, then revoke
    world_pilot.py run <run-id> [stages]   e.g. run w1 1,2,3,4,5

The agent is a headless claude with no native tools: only World's MCP tools, which act on a
worktree World adds from the task repo. Each stage is one World episode, minted with no prompt from
a standing allowance on the preset (ailang-worldd allowance grant --preset pkgpar-chess-solo, which
Mark runs). Rounds within a stage reuse the session. After the stage the driver, on the host:
grades with the oracle (hidden cases never enter the worktree), commits the worktree, fast-forwards
the repo's main so the next stage starts from this one, records a world/task-outcome/v1 and revokes.

Deviations from pilot.sh arm A, all forced by World today:
  * World's ailang-cli tool admits no `lock`, so the driver adds each new package to cli's
    dependencies and re-locks before the mint. (Every solo run so far added exactly those edges.)
  * Packages resolve by path, as in arm A.
  * The agent runs the CLI with World's ailang-run tool (stdin, caps IO), not a shell; World stops
    a run after 8 s (its policy timeout), which a shell did not.
Compare WA only with arms run in World (design doc, "Measurement caveat").

Env: AILANG_BIN (required): the ailang the oracle and the locks use; World's tools use World's own
pinned interpreter (health: interpreter_version). Subscription only: the agent gets an allowlisted
environment, never an API key.
"""
from __future__ import annotations

import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
TASK = HERE / "task-chess"
STATE = Path.home() / ".ailang/state/pkgpar-world"
REPO = STATE / "chess-repo"
PRESET = "pkgpar-chess-solo"
PRESETS_DIR = Path.home() / ".ailang-world/presets"
WORLD_DB = Path.home() / ".ailang/world/world.db"
WORLDD = "ailang-worldd"
NS, APP = "chess", "cli"
MODEL = os.environ.get("PILOT_SOLO_MODEL", "claude-opus-5-5")
ROUNDS = int(os.environ.get("PILOT_ROUNDS", "3"))
MAX_TURNS = os.environ.get("PILOT_MAX_TURNS", "150")
ATTEMPT_SECS = os.environ.get("PILOT_ATTEMPT_SECS", "3600")
TTL_S = 10800
BOT = ["-c", "user.name=Voight-Kampff (bot)", "-c", "user.email=151556158+sunholo-voight-kampff@users.noreply.github.com"]
GRANTS = [{"effect": e, "scope": "worktree", "budget": b} for e, b in (
    ("Workspace.Read", 5000), ("Workspace.Write", 5000), ("Workspace.Delete", 200), ("Ailang.Check", 5000),
    ("Ailang.CLI", 5000), ("Ailang.Run", 5000), ("Ailang.Discover", 1000))]


def die(why: str):
    sys.exit(f"world_pilot: {why}")


def ailang_bin() -> str:
    b = os.environ.get("AILANG_BIN") or die("set AILANG_BIN to the ailang the oracle and locks use (rc.5 or later)")
    b = str(Path(b).resolve())
    if b.startswith(str(HERE.parents[1])):
        die("AILANG_BIN must live outside the repo")
    return b


def sh(args, cwd=None, log=None, timeout=600, ok=(0,), stdin=None, env=None) -> str:
    r = subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=timeout, input=stdin, env=env, check=False)
    out = r.stdout + r.stderr
    if log:
        log.write(f"$ {' '.join(str(a) for a in args[:6])}{' …' if len(args) > 6 else ''} (rc {r.returncode})\n{out[-4000:]}\n")
        log.flush()
    if r.returncode not in ok:
        die(f"`{' '.join(str(a) for a in args[:4])}` failed (rc {r.returncode}): {out.strip()[-800:]}")
    return out


def git(*args, repo=REPO, log=None) -> str:
    return sh(["git", *BOT, "-C", str(repo), *args], log=log).strip()


def lock(pkg_dir: Path, b: str, log=None):
    sh([b, "lock"], cwd=pkg_dir, log=log)


def waves(repo: Path) -> list[str]:
    return sh([sys.executable, str(HERE / "pilotlib.py"), "waves", str(repo), APP]).split()


def preset_path() -> Path:
    return PRESETS_DIR / f"{PRESET}.json"


# ---------- init ----------
def init():
    b = ailang_bin()
    if REPO.exists():
        die(f"{REPO} exists; init runs once (the allowance binds to the preset, which names this repo)")
    shutil.copytree(TASK / "base", REPO)
    for t in REPO.glob("*/ailang.toml"):
        t.write_text(t.read_text().replace(', resolve = "checkpoint"', ""))
    for p in waves(REPO):
        lock(REPO / p, b)
    sh(["git", "init", "-q", "-b", "main", str(REPO)])
    (REPO / ".gitignore").write_text(".ailang/\n")  # ailang's compile cache, which the oracle's runs create
    git("add", "-A")
    git("commit", "-qm", "chess base (path resolution, locked)")
    git("tag", "base")
    git("remote", "add", "origin", str(REPO))  # a preset needs a remote; the repo is its own, as PLE's task repo is
    git("fetch", "-q", "origin")
    preset ={"schema": "world/preset/v1", "name": PRESET, "repo": str(REPO), "remote": "origin", "base": "main",
              "agent": "claude", "model": MODEL, "ttl_s": TTL_S, "grants": GRANTS, "daemon": "service"}
    PRESETS_DIR.mkdir(parents=True, exist_ok=True)
    preset_path().write_text(json.dumps(preset, indent=1) + "\n")
    preset_path().chmod(0o600)
    print(f"task repo {REPO} (tag base); preset {preset_path()} sha256 {hashlib.sha256(preset_path().read_bytes()).hexdigest()}")
    print(f"next, attended: {WORLDD} allowance grant --preset {PRESET} --max-per-day 10")


# ---------- World ----------
class Session:
    def __init__(self, ep: str, log):
        self.ep, self.log = ep, log
        out = sh([WORLDD, "episode", "start", ep, "--preset", PRESET, "--presets-dir", str(PRESETS_DIR),
                  "--model", MODEL, "--from-allowance"], log=log, timeout=180)
        wt = re.search(r"is ready: worktree (\S+) on branch (\S+)", out)
        sf = re.search(r"session file (\S+) \(0600\)", out)
        if not (wt and sf):
            die(f"the mint for {ep} did not report its worktree, branch and session file:\n{out[-1500:]}")
        self.worktree, self.branch, self.session = Path(wt.group(1)), wt.group(2).rstrip(".,;"), Path(sf.group(1))
        self.mcp = self.session.with_suffix(".mcp.json")
        for f in (self.worktree, self.session, self.mcp):
            if not f.exists():
                die(f"the mint for {ep} reported {f}, which does not exist")
        self.revoked = False

    def tools(self) -> list[str]:
        server = next(iter(json.loads(self.mcp.read_text())["mcpServers"]))
        d = json.loads(sh([WORLDD, "tools", "list", "--session", str(self.session), "--json"], log=self.log))
        items = d.get("tools", d) if isinstance(d, dict) else d
        names = [t["name"] if isinstance(t, dict) else t for t in items]
        if not names:
            die("World serves this session no tools")
        return [f"mcp__{server}__{n}" for n in names]

    def call(self, tool: str, args: dict) -> str:
        return sh([WORLDD, "call", tool, "--session", str(self.session), "--json", json.dumps(args), "--json-out"],
                  log=self.log, ok=(0, 1, 2), timeout=300)

    def entries(self):
        out = sh([WORLDD, "episode", "report", self.ep, "--json"], log=self.log, ok=(0, 1))
        try:
            rng = json.loads(out).get("entries") or []
        except json.JSONDecodeError:
            return None
        return {"from": int(rng[0]), "to": int(rng[-1])} if rng else None

    def record(self, obj: dict):
        r = subprocess.run([WORLDD, "outcome", "record", "--file", "-", "--session", str(self.session)],
                           input=json.dumps(obj), capture_output=True, text=True, timeout=60, check=False)
        self.log.write(f"$ outcome record (rc {r.returncode})\n{r.stdout}{r.stderr}\n")
        return r.returncode == 0

    def revoke(self):
        if not self.revoked:
            sh([WORLDD, "session", "revoke", "--db", str(WORLD_DB), "--episode", self.ep], log=self.log, ok=(0, 1))
            self.revoked = True


# ---------- the agent ----------
def agent_env() -> dict:
    keep = {k: os.environ[k] for k in ("HOME", "USER", "LOGNAME", "PATH") if k in os.environ}
    keep.update(SHELL="/bin/zsh", TERM="dumb", LANG="en_US.UTF-8")
    if os.environ.get("CLAUDE_CODE_OAUTH_TOKEN"):
        keep["CLAUDE_CODE_OAUTH_TOKEN"] = os.environ["CLAUDE_CODE_OAUTH_TOKEN"]
    return keep


def run_agent(out: Path, tag: str, s: Session, prompt: str, meta: dict) -> None:
    d = out / "agents"
    d.mkdir(exist_ok=True)
    cwd = d / f"{tag}.cwd"  # empty: the agent has no native tools, so it never reads it
    cwd.mkdir()
    (d / f"{tag}.prompt").write_text(prompt)
    t0 = int(time.time())
    argv = [sys.executable, str(HERE / "timeout.py"), ATTEMPT_SECS, "claude", "-p", prompt, "--model", MODEL,
            "--tools", "", "--strict-mcp-config", "--mcp-config", str(s.mcp), "--allowedTools", ",".join(s.tools()),
            "--setting-sources", "project,local", "--output-format", "json", "--max-turns", MAX_TURNS]
    with open(d / f"{tag}.raw", "w") as fo, open(d / f"{tag}.err", "w") as fe:
        rc = subprocess.run(argv, cwd=cwd, env=agent_env(), stdin=subprocess.DEVNULL, stdout=fo, stderr=fe, check=False).returncode
    meta = {"arm": "WA", "tag": tag, "model": MODEL, "rc": rc, "seconds": int(time.time()) - t0, "start": t0, "episode": s.ep, **meta}
    sh([sys.executable, str(HERE / "pilotlib.py"), "receipt", "claude", str(d / f"{tag}.raw"), str(d / f"{tag}.txt"),
        str(out / "receipts.jsonl"), json.dumps(meta)])


def prompt_for(k: int, s: Session, note: str) -> str:
    lay = sh([sys.executable, str(HERE / "pilotlib.py"), "layout", str(s.worktree), APP]).strip()
    return "\n".join([
        f"You are working alone on an AILANG monorepo. You act only through World's tools; every path is relative to "
        f"the repository root. {lay} You may edit any package.",
        "This is an AILANG project. AILANG is a programming language you probably do not know: before writing any "
        "code, call ailang-cli with op \"prompt\" and read its output, which teaches the syntax and the standard "
        "library. Check a file with ailang-check on its path, for example path \"game/game.ail\"; run a module's "
        "inline tests with ailang-cli, op \"test\" and the same path.",
        "The program is cli/cli.ail. It reads one command per line from standard input. Run it with the ailang-run "
        "tool: path \"cli/cli.ail\", caps [\"IO\"], and stdin the commands, one per line, ending with quit. "
        "World stops a run after 8 seconds.",
        "Implement the request below. Verify with the example in the request: feed its commands to the program and "
        "compare the answers with the expected ones, line by line.",
        *([f"\nYour previous attempt at this request is in the tree, but the example output was wrong:\n{note}"] if note else []),
        "", (TASK / "requests" / f"r{k}.md").read_text()])


# ---------- stages ----------
def oracle(*args, b: str) -> subprocess.CompletedProcess:
    env = {**os.environ, "AILANG_BIN": b, "AILANG_QUIET_WARNINGS": "1"}
    return subprocess.run([sys.executable, str(TASK / "oracle.py"), *args], capture_output=True, text=True, env=env, check=False)


def new_packages(k: int, b: str, log) -> list[str]:
    f = TASK / "requests" / f"r{k}.new"
    made = []
    for line in (f.read_text().splitlines() if f.exists() else []):
        if not line.strip():
            continue
        name, deps = line.split(":", 1)
        name, deps = name.strip(), deps.split()
        d = REPO / name
        if d.exists():
            continue
        d.mkdir()
        dl = "".join(f'"{NS}/{x}" = {{ path = "../{x}" }}\n' for x in deps)
        (d / "ailang.toml").write_text(f'[package]\nname = "{NS}/{name}"\nversion = "0.1.0"\nedition = "1"\n[exports]\n'
                                       f'modules = ["{NS}/{name}/{name}"]\n[dependencies]\n{dl}[effects]\nmax = []\n')
        (d / f"{name}.ail").write_text(f"module {NS}/{name}/{name}\n\n-- A new package for request {k}; see the request.\n")
        lock(d, b, log)
        cli = REPO / APP / "ailang.toml"
        cli.write_text(cli.read_text().replace("[dependencies]\n", f'[dependencies]\n"{NS}/{name}" = {{ path = "../{name}" }}\n', 1))
        made.append(name)
    if made:
        lock(REPO / APP, b, log)
        git("add", "-A", log=log)
        git("commit", "-qm", f"stage {k}: new packages {' '.join(made)} (cli depends on them)", log=log)
    return made


def tree_sha(wt: Path) -> str:
    return hashlib.sha256(subprocess.run(["git", "-C", str(wt), "archive", "HEAD"], capture_output=True, check=True).stdout).hexdigest()


def outcome(s: Session, k: int, run: str, graded: dict, receipts: list[dict], wt_sha: str, rounds: int) -> dict:
    tool = hashlib.sha256((TASK / "oracle.py").read_bytes()).hexdigest()
    ok = bool(graded.get("pass"))
    obj = {"agent": "claude", "arm": "world", "episodeId": s.ep, "run": 1, "label": f"pkgpar arm WA (solo) {run} stage {k}",
           "task": f"pkgpar-chess-r{k}", "entries": s.entries() or {},
           "outcome": {"class": "PASS" if ok else "FAIL", "errorCategory": "", "compileOk": True, "runtimeOk": True,
                       "stdoutOk": ok, "stdoutHead": json.dumps({"passed": graded.get("passed"), "total": graded.get("total"),
                                                                  "rounds": rounds})[:400],
                       "stderrHead": "", "solutionSha256": wt_sha, "solutionState": "present"},
           "grading": {"rule": f"oracle.py grade {k}: the hidden cases for request {k}, run on the host against the "
                               "worktree's cli; no agent can read them", "argv": ["oracle.py", "grade", str(k), "cli"],
                       "inputFiles": [], "expectedStdout": "", "graderVersion": f"pkgpar-oracle/{tool[:12]}", "toolSha256": tool}}
    if receipts:
        obj["cost"] = {"tokens_in": sum(r["fresh_input"] + r["cache_write"] for r in receipts),
                       "tokens_out": sum(r["output"] for r in receipts), "tokens_cached": sum(r["cache_read"] for r in receipts),
                       "model_calls": sum(r.get("turns") or 0 for r in receipts),
                       "list_price_usd": round(sum(r.get("reported_cost_usd") or 0 for r in receipts), 6),
                       "billed_usd": 0.0, "grading_cost_usd": 0.0, "billing_source": "flat-rate"}
    return obj


def stage(k: int, run: str, out: Path, b: str, log):
    sd = out / f"stage{k}"
    sd.mkdir()
    made = new_packages(k, b, log)
    if made:
        print(f"{time.strftime('%H:%M:%S')} stage {k}: new packages {' '.join(made)}", flush=True)
    t0 = time.time()
    s = Session(f"pkgpar-{run}-s{k}", log)
    try:
        note, vis, r = "", False, 0
        for r in range(1, ROUNDS + 1):
            print(f"{time.strftime('%H:%M:%S')} stage {k} round {r}: solo {MODEL} in World episode {s.ep}", flush=True)
            run_agent(out, f"s{k}-solo-r{r}", s, prompt_for(k, s, note), {"stage": k, "role": "solo", "round": r})
            v = oracle("visible", str(k), str(s.worktree / APP), b=b)
            (sd / f"visible-r{r}.txt").write_text(v.stdout + v.stderr)
            if v.returncode == 0:
                vis = True
                break
            note = (v.stdout + v.stderr)[:3000]
        g = oracle("grade", str(k), str(s.worktree / APP), b=b)
        (sd / "hidden.json").write_text(g.stdout + g.stderr)
        try:
            graded = json.loads(g.stdout)
        except json.JSONDecodeError:
            graded = {"pass": False}
        secs = int(time.time() - t0)
        git("add", "-A", repo=s.worktree, log=log)
        git("commit", "-qm", f"pkgpar {run} stage {k}: solo agent's work through World", "--allow-empty", repo=s.worktree, log=log)
        git("merge", "--ff-only", "-q", s.branch, log=log)
        recs = [json.loads(x) for x in open(out / "receipts.jsonl")] if (out / "receipts.jsonl").exists() else []
        recs = [x for x in recs if x.get("stage") == k]
        recorded = s.record(outcome(s, k, run, graded, recs, tree_sha(s.worktree), r))
        st = {"stage": k, "seconds": secs, "rounds": r, "visible_pass": vis, "hidden_pass": g.returncode == 0,
              "episode": s.ep, "outcome_recorded": recorded, "cost_usd": round(sum(x.get("reported_cost_usd") or 0 for x in recs), 2)}
        (sd / "stage.json").write_text(json.dumps(st))
        print(f"{time.strftime('%H:%M:%S')} stage {k}: hidden {'PASS' if st['hidden_pass'] else 'FAIL'} "
              f"({graded.get('passed')}/{graded.get('total')}), visible {vis}, {secs} s, {r} round(s), ${st['cost_usd']}"
              f"{'' if recorded else ', OUTCOME NOT RECORDED (see log)'}", flush=True)
    finally:
        s.revoke()


def run(run_id: str, stages: str):
    b = ailang_bin()
    if not preset_path().exists() or not REPO.exists():
        die("run init first")
    out = STATE / "runs" / f"{run_id}-WA"
    if out.exists():
        die(f"{out} exists; pick another run id")
    out.mkdir(parents=True)
    if git("status", "--porcelain"):
        die(f"{REPO} has uncommitted changes")
    git("checkout", "-q", "main")
    git("reset", "-q", "--hard", "base")  # the harness's own fixture repo: every run starts from the base
    with open(out / "log", "a") as log:
        print(f"{time.strftime('%H:%M:%S')} world pilot arm WA run {run_id} stages {stages}; oracle ailang {b}; out {out}", flush=True)
        for k in [int(x) for x in stages.split(",")]:
            stage(k, run_id, out, b, log)
    sh([sys.executable, str(HERE / "pilotlib.py"), "summary", str(out)])
    print((out / "summary.json").read_text()[:600])


def smoke():
    with open(STATE / "smoke.log", "a") as log:
        s = Session(f"pkgpar-smoke-{int(time.time())}", log)
        try:
            print("tools:", " ".join(t.split("__")[-1] for t in s.tools()))
            for tool, args in (("ailang-cli", {"op": "version"}), ("ailang-check", {"path": "cli/cli.ail"}),
                               ("ailang-cli", {"op": "check", "package": "cli"}), ("ailang-cli", {"op": "test", "path": "board/board.ail"}),
                               ("ailang-run", {"path": "cli/cli.ail", "caps": ["IO"], "stdin": "perft 2\nquit\n"})):
                r = s.call(tool, args)
                try:
                    d = json.loads(r)
                    d.pop("world", None)
                    r = json.dumps({k: d[k] for k in d if k in ("ok", "passed", "errors", "error_count", "stdout", "exit_code", "refused", "stderr")})
                except json.JSONDecodeError:
                    pass
                print(f"== {tool} {json.dumps(args)}\n{r[:700]}")
        finally:
            s.revoke()


if __name__ == "__main__":
    a = sys.argv[1:] or ["-h"]
    if a[0] == "init":
        init()
    elif a[0] == "smoke":
        smoke()
    elif a[0] == "run" and len(a) >= 2:
        run(a[1], a[2] if len(a) > 2 else "1,2,3,4,5")
    else:
        print(__doc__)
