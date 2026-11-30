#!/usr/bin/env python3
"""Round 6 f3: lean-pi agent episodes that end on a REAL comparison of the printed output with
the expected output (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md).

Why (pilot-5 log, 2026-11-29): run e ended 9 of 9 finished agent runs on one of the two fixed
closing sentences in thoughts.py, and in 6 of 9 the output did not match; it learned "the program
exited cleanly, so say it matches". Run c, trained on single-turn examples only, never called a
tool. This builds the agent slice of f3 = f2 (unchanged) + these episodes:

  clean   read -> [ailang docs std/<m>] -> write -> [check] -> run -> compare: every line matches
  wrong   read -> [docs] -> write a program that compiles and runs but prints the WRONG output (a
          verified mutant of a passing program; that write carries no loss) -> run -> name the
          first differing line, expected vs got, and the line of code it comes from -> edit
          (exact text replacement) -> run -> compare again: now every line matches
  wrong2  two mutants: the first fix leaves a second mismatch, found on the re-run
  import  a name dropped from an import list (no loss) -> the real compiler error -> [docs] ->
          edit -> run -> compare

Every tool result is produced by running the step for real in a scratch workspace with the pinned
toolchain (--ailang, --stdlib), and replay() re-runs each episode from an empty workspace and
compares every recorded result. Thoughts are built from the episode's facts (the compared lines,
the edited line, the docs signature); none is a fixed closing sentence.

Serving shape (eval trace, pi --tool-policy lean): developer = pi's lean system prompt with the
workspace cwd; user = <prompt file> + the harness's agent-mode delivery block + the task prompt the
harness renders (tools/finetune/agenttask run from --task-root, the eval's cwd, so the default task
template and the benchmark's own timeout apply); tools = read, bash, edit, write.

  ~/models/finetune/.venv/bin/python -I tools/finetune/synth_compare.py \\
      --base ~/models/finetune/mix-pilot6-f2-compact --out ~/models/finetune/mix-pilot6-f3-compact \\
      --tokenizer ~/models/gemma-4-12B-it-4bit
"""
import argparse
import collections
import concurrent.futures as cf
import hashlib
import json
import os
import random
import re
import shutil
import string
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix2  # noqa: E402
import thoughts  # noqa: E402

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
FT = os.path.expanduser("~/models/finetune")
TEMPLATE = ("module benchmark/solution\n// DO NOT CHANGE THE MODULE DECLARATION ABOVE!\n"
            "// TODO: Add your solution code below\n\n")
REL = "benchmark/solution.ail"
# Verbatim: agentModeOutputDelivery in internal/eval_harness/agent_prompt.go, appended to the
# teaching prompt in agent mode; the harness then joins prompt and task with a blank line.
DELIVERY = """

---

## Output delivery (AGENT MODE)

You are an autonomous coding agent with file-editing tools. Deliver your solution
by **writing it to the solution file using your file-write tool** (e.g. write /
WriteFile / edit), then running it to verify it works.

Any instruction above to "output raw code only / no prose / no markdown fences"
describes the **contents of the solution file** — it does NOT mean reply with the
code in chat. Do not paste the solution in your message; you MUST call the
file-write tool to create the file. You are done only once the file is written and
runs correctly."""
WARN = re.compile(r"^Warning: stdlib version mismatch")
UNVERIFIABLE = ("stdin", "input_files", "hidden_tests_dir", "cli_args", "source_constraints", "solution_files", "grading")
BANNED = tuple(thoughts.DONE)  # run e's two closing lines: never in this set


def agent_prefix(prompt_text):
    """The user-message prefix the harness sends in agent mode: the prompt file as loaded, the
    delivery block, a blank line. (ft-slim-v1 + this == the captured arm_slim prefix.)"""
    if "{{" in prompt_text:
        raise ValueError("prompt has an unsubstituted {{placeholder}}")
    return prompt_text + DELIVERY + "\n\n"


def pi_bash_result(out, rc):
    """pi's bash tool result: stdout+stderr as produced, plus the exit line when it is non-zero."""
    if rc:
        return out + f"\n\nCommand exited with code {rc}"
    return out if out else "(no output)"


def program_lines(text):
    t = text.rstrip("\n")
    return t.split("\n") if t else []


def compare(got, expected):
    """Line-by-line comparison of the program's stdout with the expected output."""
    g, e = program_lines(got), program_lines(expected)
    first = next((i for i in range(max(len(g), len(e))) if i >= len(g) or i >= len(e) or g[i] != e[i]), None)
    ndiff = sum(1 for i in range(min(len(g), len(e))) if g[i] != e[i]) + abs(len(g) - len(e))
    return {"match": first is None, "n_got": len(g), "n_exp": len(e), "first": first, "ndiff": ndiff,
            "got": g, "exp": e}


# ---------------------------------------------------------------- mutations (wrong-output states)

def char_classes(line):
    """Per-character class: 'c' code, 's' string text, 'i' an interpolation's `${`/`}`, 'x' comment;
    None if the line is unsafe
    to mutate (unbalanced quote, nested string in an interpolation, block comment)."""
    if "/*" in line or "*/" in line or "{-" in line or "-}" in line:
        return None
    cls, i, state, depth = [], 0, "c", 0
    while i < len(line):
        ch = line[i]
        if state == "c":
            if line.startswith("--", i) or line.startswith("//", i):
                cls += ["x"] * (len(line) - i)
                break
            if ch == '"':
                state = "s"
            cls.append("c")
        elif state == "s":
            if ch == "\\":
                cls += ["s", "s"]
                i += 2
                continue
            if line.startswith("${", i):
                state, depth = "i", 1
                cls += ["i", "i"]
                i += 2
                continue
            if ch == '"':
                state = "c"
                cls.append("c")
            else:
                cls.append("s")
        else:  # inside ${ ... }: code, but a nested string is too hard to track
            if ch == '"':
                return None
            if ch == "{":
                depth += 1
            elif ch == "}":
                depth -= 1
                if depth == 0:
                    state = "s"
                    cls.append("i")
                    i += 1
                    continue
            cls.append("c")
        i += 1
    if state != "c":
        return None
    return cls[:len(line)]


CODE_OPS = [  # (kind, regex on the line, replacement for the match) -- only where every char is code
    ("int", re.compile(r"(?<![\w.-])(\d+)(?![\w.])"), None),
    ("cmp", re.compile(r"(?<![-=<>!|:])<=(?![=>])"), "<"),
    ("cmp", re.compile(r"(?<![-=<>!|:])<(?![-=<>|])"), "<="),
    ("cmp", re.compile(r"(?<![-=<>!|:])>=(?![=>])"), ">"),
    ("cmp", re.compile(r"(?<![-=<>!|:])>(?![-=<>|])"), ">="),
    ("cmp", re.compile(r"=="), "!="),
    ("cmp", re.compile(r"!="), "=="),
    ("bool", re.compile(r"\btrue\b"), "false"),
    ("bool", re.compile(r"\bfalse\b"), "true"),
    ("logic", re.compile(r"&&"), "||"),
    ("logic", re.compile(r"\|\|"), "&&"),
    ("arith", re.compile(r"(?<=\w|\)) \+ (?=[\w(])"), " - "),
    ("arith", re.compile(r"(?<=\w|\)) - (?=[\w(])"), " + "),
]


def _string_ops(s):
    """Small, visible edits of a string literal's text."""
    out = []
    for a, b in ((": ", ":"), (", ", ","), (" = ", "="), ("-", "_"), (" ", "  ")):
        if a in s:
            out.append(s.replace(a, b, 1))
    m = re.search(r"[A-Za-z]", s)
    if m:
        c = s[m.start()]
        out.append(s[:m.start()] + (c.lower() if c.isupper() else c.upper()) + s[m.start() + 1:])
    if s and s[-1] in ".:!?":
        out.append(s[:-1])
    return [x for x in out if x != s]


def mutants(code):
    """Every single-line mutation candidate: (kind, line_no (1-based), old_line, new_line, old_tok, new_tok).
    Never on module/import lines, comments or contract clauses; never inside an interpolation's string."""
    out = []
    lines = code.split("\n")
    for k, line in enumerate(lines):
        st = line.strip()
        if not st or st.startswith(("module ", "import ", "--", "//", "requires", "ensures", "type ")):
            continue
        cls = char_classes(line)
        if cls is None:
            continue
        for kind, rx, rep in CODE_OPS:
            for m in rx.finditer(line):
                if any(cls[j] != "c" for j in range(m.start(), m.end())):
                    continue
                old = m.group(0)
                news = ([str(int(old) + 1)] + ([str(int(old) - 1)] if int(old) > 0 else [])) if kind == "int" else [rep]
                for new in news:
                    out.append((kind, k + 1, line, line[:m.start()] + new + line[m.end():], old, new))
        j = 0
        while j < len(line):  # runs of string text
            if cls[j] != "s":
                j += 1
                continue
            a = j
            while j < len(line) and cls[j] == "s":
                j += 1
            seg = line[a:j]
            if "${" in seg or "\\" in seg or len(seg) < 2:
                continue
            for new in _string_ops(seg):
                out.append(("str", k + 1, line, line[:a] + new + line[j:], seg, new))
    return out


def import_drops(code):
    """Drop one plainly imported name that the code uses: (line_no, old_line, new_line, module, name)."""
    out = []
    lines = code.split("\n")
    for k, line in enumerate(lines):
        m = re.match(r"^(import\s+(std/[\w/]+)\s*\()([^)]*)(\).*)$", line)
        if not m:
            continue
        names = [n.strip() for n in m.group(3).split(",")]
        if len(names) < 2:
            continue
        body = "\n".join(l for i, l in enumerate(lines) if i != k)
        for i, n in enumerate(names):
            if not re.fullmatch(r"[a-z]\w*", n) or not re.search(rf"\b{n}\b", body):
                continue
            rest = names[:i] + names[i + 1:]
            out.append((k + 1, line, m.group(1) + ", ".join(rest) + m.group(4), m.group(2), n))
    return out


def unique_edit(cur, line_no, new_line):
    """An `edit` that turns CUR into CUR-with-line-replaced: the changed line, widened by neighbours
    until its text is unique in the file (pi refuses a non-unique oldText)."""
    lines = cur.split("\n")
    lo = hi = line_no - 1
    while True:
        old = "\n".join(lines[lo:hi + 1])
        if cur.count(old) == 1:
            new = "\n".join(lines[lo:line_no - 1] + [new_line] + lines[line_no:hi + 1])
            return old, new
        if lo == 0 and hi == len(lines) - 1:
            return None
        lo, hi = max(0, lo - 1), min(len(lines) - 1, hi + 1)


def enclosing_func(code, line_no):
    for line in reversed(code.split("\n")[:line_no]):
        m = re.match(r"^(?:export\s+)?(?:pure\s+)?func\s+(\w+)", line)
        if m:
            return m.group(1)
    return None


def doc_signature(docs, name):
    for ln in docs.splitlines():
        if re.match(rf"^\s+{re.escape(name)}(\[[^\]]*\])?\(", ln):
            return ln.strip()
    return None


def sig_params(sig):
    """Top-level parameter types of a docs signature line: `nth[a](list[a], int) -> Option[a]`."""
    m = re.match(r"^\w+(\[[^\]]*\])?\(", sig)
    if not m:
        return None
    depth, cur, out = 0, "", []
    for ch in sig[m.end():]:
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            if depth == 0:
                out.append(cur.strip())
                return [x for x in out if x]
            depth -= 1
        if ch == "," and depth == 0:
            out.append(cur.strip())
            cur = ""
            continue
        cur += ch
    return None


PRINT_ONLY = {"print", "println"}


def docs_modules(code):
    """[(module, names)] in import order for every std module the program imports, except std/io
    when it imports only print functions: those are the modules an agent looks up first (D-FT-4)."""
    out = []
    for line in code.split("\n"):
        m = re.match(r"^import\s+(std/[\w/]+)\s*(?:\(([^)]*)\)|as\s+(\w+))?\s*$", line)
        if not m:
            continue
        mod = m.group(1)
        if m.group(2) is not None:
            names = [x.strip().split(" as ")[0].strip() for x in m.group(2).split(",")]
            names = [x for x in names if re.fullmatch(r"[a-z]\w*", x)]
            if mod == "std/io" and set(names) <= PRINT_ONLY:
                continue
        elif m.group(3):
            names = list(dict.fromkeys(re.findall(rf"\b{m.group(3)}\.([a-z]\w*)", code)))
        else:
            names = []
        if mod not in [x[0] for x in out]:
            out.append((mod, names))
    return out


def uses(code, name):
    """Lines (1-based) where NAME occurs as code (not in strings/comments, not after a dot), excluding imports."""
    out = []
    for k, line in enumerate(code.split("\n")):
        if line.lstrip().startswith(("import ", "module ")):
            continue
        cls = char_classes(line)
        for m in re.finditer(rf"(?<![\w.]){re.escape(name)}\b", line):
            if cls is None or any(cls[j] != "c" for j in range(m.start(), m.end())):
                return None  # an occurrence we cannot classify: do not touch this name
            out.append(k + 1)
    return out


WRONG_NAMES = {"length": ["len", "size"], "split": ["splitOn", "splitString"], "join": ["intercalate", "joinWith"],
               "foldl": ["fold", "reduce"], "foldr": ["reduceRight"], "contains": ["includes", "hasSubstring"],
               "substring": ["substr", "slice"], "toUpper": ["upper", "toUpperCase"], "toLower": ["lower", "toLowerCase"],
               "trim": ["strip"], "filter": ["select"], "map": ["fmap"], "nth": ["get", "at"], "reverse": ["rev"],
               "sortBy": ["sortWith"], "sort": ["sorted"], "stringToInt": ["parseInt", "toInt"],
               "getOrElse": ["withDefault", "fromMaybe"], "startsWith": ["hasPrefix"], "endsWith": ["hasSuffix"],
               "head": ["first"], "last": ["lastElem"], "take": ["takeN"], "drop": ["skip"], "sum": ["total"],
               "range": ["rangeList"], "insert": ["put"], "keys": ["keySet"], "chars": ["toChars", "explode"],
               "repeat": ["replicate"], "readFile": ["readText", "loadFile"], "writeFile": ["writeText", "saveFile"],
               "getString": ["getStr"], "getInt": ["getInteger"], "decode": ["parse", "parseJson"],
               "encode": ["stringify", "toJson"], "concat": ["concatAll"], "isSome": ["isDefined"],
               "unwrapOr": ["orElse"], "zip": ["zipLists"], "any": ["exists"], "all": ["forall"]}


def wrong_names(x):
    return WRONG_NAMES.get(x, []) + ["get" + cap1(x), x + "Of"]


def lib_faults(code, docs_of):
    """Library-call faults that stop the program compiling: ("name", mod, x, w, broken) -- an
    invented name for an imported function, in the import and at every call -- and ("order", mod,
    x, (a, b), broken) -- a two-argument call with its arguments swapped where the types differ.
    DOCS_OF(mod) gives the module's real docs text (to keep W a name the module does not export)."""
    out = []
    lines = code.split("\n")
    for k, line in enumerate(lines):
        m = re.match(r"^(import\s+(std/[\w/]+)\s*\()([^)]*)(\).*)$", line)
        if not m:
            continue
        mod = m.group(2)
        docs = docs_of(mod) or ""
        entries = [e.strip() for e in m.group(3).split(",")]
        for i, x in enumerate(entries):
            if not re.fullmatch(r"[a-z]\w*", x) or not doc_signature(docs, x):
                continue
            at = uses(code, x)
            if not at or len(set(at)) > 3:
                continue
            for w in wrong_names(x):
                if doc_signature(docs, w) or re.search(rf"\b{w}\b", code):
                    continue
                new_imp = m.group(1) + ", ".join(entries[:i] + [w] + entries[i + 1:]) + m.group(4)
                bl = list(lines)
                bl[k] = new_imp
                for ln in set(at):
                    bl[ln - 1] = re.sub(rf"(?<![\w.]){x}\b", w, bl[ln - 1])
                out.append(("name", mod, x, w, "\n".join(bl)))
                break
            params = sig_params(doc_signature(docs, x).split(" ! ")[0])
            if not params or len(params) != 2 or params[0] == params[1]:
                continue
            for ln in sorted(set(at)):
                cm = re.search(rf"(?<![\w.]){x}\(([^(),]+?), ([^(),]+?)\)", lines[ln - 1])
                cls = char_classes(lines[ln - 1])
                if cm and cls and all(c == "c" for c in cls[cm.start():cm.end()]):
                    bl = list(lines)
                    a1, a2 = cm.group(1), cm.group(2)
                    bl[ln - 1] = lines[ln - 1][:cm.start()] + f"{x}({a2}, {a1})" + lines[ln - 1][cm.end():]
                    out.append(("order", mod, x, (a1, a2), "\n".join(bl)))
                    break
    return out


def multi_edit(cur, target):
    """pi `edit` hunks that turn CUR into TARGET (same line count): each changed run of lines,
    widened until unique, overlapping hunks merged. None if that is not possible."""
    a, b = cur.split("\n"), target.split("\n")
    if len(a) != len(b):
        return None
    changed = [i for i in range(len(a)) if a[i] != b[i]]
    if not changed:
        return None
    groups = []
    for i in changed:
        if groups and i == groups[-1][1] + 1:
            groups[-1][1] = i
        else:
            groups.append([i, i])
    for _ in range(len(a)):
        spans = []
        for lo, hi in groups:
            while cur.count("\n".join(a[lo:hi + 1])) != 1:
                if lo == 0 and hi == len(a) - 1:
                    return None
                lo, hi = max(0, lo - 1), min(len(a) - 1, hi + 1)
            spans.append([lo, hi])
        merged = []
        for sp in spans:
            if merged and sp[0] <= merged[-1][1] + 1:
                merged[-1][1] = max(merged[-1][1], sp[1])
            else:
                merged.append(sp)
        if merged == groups:
            break
        groups = merged
    edits = [{"oldText": "\n".join(a[lo:hi + 1]), "newText": "\n".join(b[lo:hi + 1])} for lo, hi in groups]
    new = cur
    for e in edits:
        if new.count(e["oldText"]) != 1:
            return None
        new = new.replace(e["oldText"], e["newText"], 1)
    return edits if new == target else None


# ---------------------------------------------------------------- toolchain and workspace

class Toolchain:
    def __init__(self, ailang, stdlib):
        self.bindir = tempfile.mkdtemp(prefix="ft-pinned-bin-")
        os.symlink(os.path.expanduser(ailang), os.path.join(self.bindir, "ailang"))
        self.env = dict(os.environ, PATH=self.bindir + os.pathsep + os.environ.get("PATH", ""),
                        AILANG_STDLIB_PATH=os.path.expanduser(stdlib))
        self.env.pop("AILANG_TRACE", None)
        self._docs = {}

    def close(self):
        shutil.rmtree(self.bindir, ignore_errors=True)


class Workspace:
    """A real eval-shaped workspace: benchmark/solution.ail holds the template; bash runs in it."""

    def __init__(self, tc):
        self.tc = tc
        self.dir = tempfile.mkdtemp(prefix="ft-ws-")
        os.makedirs(os.path.join(self.dir, "benchmark"))
        self._put(TEMPLATE)

    def _file(self, path):
        if not path.endswith(REL):
            raise ValueError(f"unexpected path {path}")
        return os.path.join(self.dir, REL)

    def _put(self, text):
        with open(os.path.join(self.dir, REL), "w") as f:
            f.write(text)

    def text(self):
        return open(os.path.join(self.dir, REL)).read()

    def read(self, path):
        return open(self._file(path)).read()

    def write(self, path, content):
        with open(self._file(path), "w") as f:
            f.write(content)
        return f"Successfully wrote to {path}"

    def edit(self, path, edits):
        cur = open(self._file(path)).read()
        for e in edits:
            if cur.count(e["oldText"]) != 1:
                raise ValueError("edit oldText is not unique")
        new = cur
        for e in edits:
            new = new.replace(e["oldText"], e["newText"], 1)
        with open(self._file(path), "w") as f:
            f.write(new)
        return f"Successfully replaced {len(edits)} block(s) in {path}."

    def bash(self, cmd, timeout=60):
        """(tool result, stdout alone, rc). Run merged (the order pi sees) and split (to compare stdout)."""
        try:
            m = subprocess.run(["/bin/bash", "-c", cmd], cwd=self.dir, env=self.tc.env, stdout=subprocess.PIPE,
                               stderr=subprocess.STDOUT, text=True, timeout=timeout)
            s = subprocess.run(["/bin/bash", "-c", cmd], cwd=self.dir, env=self.tc.env, capture_output=True,
                               text=True, timeout=timeout)
        except subprocess.TimeoutExpired:
            return None, None, None
        if m.returncode != s.returncode:
            return None, None, None  # not deterministic
        if m.returncode == 0 and "".join(l for l in m.stdout.splitlines(True) if not WARN.match(l)) != s.stdout:
            return None, None, None  # a clean run must print only the toolchain warning on stderr
        if "ft-ws-" in m.stdout:
            return None, None, None  # the scratch path leaked into the output
        return pi_bash_result(m.stdout, m.returncode), s.stdout, m.returncode

    def close(self):
        shutil.rmtree(self.dir, ignore_errors=True)


def run_program(tc, code, caps):
    ws = Workspace(tc)
    try:
        ws.write(REL, code)
        return ws.bash(run_cmd(caps))
    finally:
        ws.close()


def run_cmd(caps):
    return f"ailang run --entry main --caps {caps} {REL}"


def docs_text(tc, mod):
    if mod not in tc._docs:
        ws = Workspace(tc)
        try:
            tc._docs[mod] = ws.bash(f"ailang docs {mod}")
        finally:
            ws.close()
    return tc._docs[mod]


def replay(ep, tc):
    """Re-run every step of an episode from an empty workspace; True iff every recorded tool result
    is reproduced exactly."""
    ws = Workspace(tc)
    try:
        for s in ep["steps"]:
            c, a = s["call"]["name"], s["call"]["args"]
            if c == "read":
                got = ws.read(a["path"])
            elif c == "write":
                got = ws.write(a["path"], a["content"])
            elif c == "edit":
                got = ws.edit(a["path"], a["edits"])
            else:
                got = ws.bash(a["command"])[0]
            if got != s["result"]:
                return False
        return True
    except (ValueError, OSError):
        return False
    finally:
        ws.close()


# ---------------------------------------------------------------- thoughts from facts

def q(s, n=70):
    s = s if len(s) <= n else s[:n - 3] + "..."
    return "an empty line" if s == "" else f"`{s}`" if "`" not in s else f'"{s}"'


def nlines(n):
    return "1 line" if n == 1 else f"{n} lines"


def ordinal_line(i):
    return f"line {i + 1}"


READ_FACT = ["The task wants {nl} printed and runs with `--caps {caps}`.",
             "Expected output is {nl}, starting with {first}.",
             "The run command is `ailang run --entry main --caps {caps} benchmark/solution.ail`.",
             "Output has to be exactly {nl}."]
READ_ACT = ["First read the solution file to see the template.",
            "Read the file at the path the task gives before writing anything.",
            "I'll look at the current solution file first so I keep its module line.",
            "Start with the template: read it.",
            "Check what the solution file already holds.",
            "Open the solution file first; the module line has to stay `module benchmark/solution`."]
DOCS_BEFORE = ["I'll probably need {names} from `{mod}`. Check the declarations with `ailang docs {mod}` instead of guessing.",
               "Before writing, read the `{mod}` API: I plan to use {names}.",
               "{Names} come from `{mod}`; print its docs so the argument order is right.",
               "Rather than guess the signatures of {names}, look them up: `ailang docs {mod}`.",
               "The program needs {names} from `{mod}`. Read that module's exports first."]
DOCS_BEFORE_ANY = ["The program uses `{mod}`; read its exports before writing any call.",
                   "Check which functions `{mod}` actually provides: `ailang docs {mod}`.",
                   "Look up `{mod}` before using it, so the names and argument order come from the docs."]
PICK = ["From `{mod}` I'll use {sigs}.", "`{mod}` gives me {sigs}.", "The `{mod}` docs show {sigs}; those are the ones I need.",
        "In `{mod}`: {sigs}.", "So from `{mod}`: {sigs}."]
PICK_TYPES = ["From `{mod}` I only need its types.", "`{mod}` is only needed for its types."]
PICK_LATER = ["`{mod}` has the rest of what I need.", "That covers `{mod}`."]
LIB_ERR_NAME = ["{err} `{w}` was a guess; read the `{mod}` docs again instead of guessing another name.",
                "The compiler rejects `{w}`: {err} Look the function up in `ailang docs {mod}` rather than trying names.",
                "{err} So `{mod}` has no `{w}`. Check its exports for the right name.",
                "Compile error: {err} No more guessing: list what `{mod}` exports."]
LIB_FIX_NAME = ["The docs list `{sig}`: the function is `{x}`, not `{w}`. Fix the import and {ncalls} with one edit.",
                "There it is: `{sig}`. Replace `{w}` with `{x}` in the import and at {ncalls}.",
                "`{x}` is the real name (`{sig}`); edit `{w}` to `{x}` everywhere it appears."]
LIB_ERR_ORDER = ["{err} The `{x}` call on line {ln} does not type-check; read its signature in `ailang docs {mod}` instead of guessing the order.",
                 "Type error in the `{x}` call: {err} Check the `{mod}` docs for the argument order.",
                 "{err} The arguments to `{x}` may be the wrong way round; confirm with `ailang docs {mod}`."]
LIB_FIX_ORDER = ["`{sig}`: the `{p1}` comes first, then the `{p2}`. Line {ln} passes them the other way round, so swap them.",
                 "The docs say `{sig}`, so `{x}` takes the `{p1}` first. Swap the two arguments on line {ln}.",
                 "Signature: `{sig}`. My call has `{a2}` first; it must be `{x}({a1}, {a2})`."]
LIB_END = ["With `{x}` used as documented it compiles, and all {n} lines of output match the expected output.",
           "It compiles now, and the output is exactly the expected {nl}, ending with {last}.",
           "Compiles and runs; comparing line by line, the {nl} match the expected output with no difference.",
           "The docs fix worked: no compile error, and the output equals the expected {nl}, {first} first."]
REPLY_LIB = ["Done: {rel} uses `{x}` from `{mod}` as documented and prints exactly the expected output.",
             "{rel} compiles and prints the expected {nl}; the `{x}` call now matches its documented signature.",
             "Fixed the `{x}` call after checking `ailang docs {mod}`; {rel} now prints the expected {nl}."]
SIG_SEEN = ["The docs give `{sig}`.", "`{sig}` is the signature I need.", "From the docs: `{sig}`.",
            "So `{sig}`.", "The module lists `{sig}`."]
PLAN_LEAD = ["Now write the program to the solution file:", "Writing it:", "Now the solution itself:",
             "Write the full program, keeping `module benchmark/solution`:", "Next, the whole file:"]
CHECK_T = ["Type-check it before running: `ailang check`.", "Check that it compiles first.",
           "Run `ailang check` on it; the compiler will name anything wrong.", "Type-check first, then run."]
RUN_T = ["Run it and compare with the {nl} expected.", "Now run it; the output must match the expected output line for line.",
         "Run it with `--caps {caps}` and check every line against the expected output.",
         "Execute it and compare the printed lines with the task's expected output.",
         "Run it. I'll compare the lines, not just check that it exits cleanly.",
         "Time to run it and compare the output with the {nl} the task lists."]
AFTER_CHECK = ["No type errors.", "It type-checks.", "The checker is happy.", "Compiles cleanly."]
OBS_SAME = ["{At} differs: expected {e}, got {g}.",
            "Not right yet. Expected {at} is {e}, but the program printed {g}.",
            "Comparing with the expected output, {at} is wrong: {g} where it should be {e}.",
            "It exits cleanly, but the output is wrong at {at}: expected {e}, got {g}.",
            "{At} of the output does not match: {g} instead of {e}.",
            "Exit code 0 is not enough: {at} should read {e}, and it reads {g}."]
OBS_COUNT = ["It printed {ng} where {ne} are expected. {Agree}, then expected {e} {gotpart}.",
             "Wrong line count: {ng} printed against {ne} expected; the first difference is {at} (expected {e}, {gotpart2}).",
             "The output has {moreless} lines than expected ({ng} against {ne}). {Agree}; {at} is where they part: expected {e}, {gotpart2}."]
ONE_DIFF = ["The other {rest} match.", "Everything else matches.", "Only that line differs.", "The rest of the output is right."]
MANY_DIFF = ["{k} lines differ in all; the first is {at}.", "{k} lines are off; I'll start from the first one, {at}."]
CAUSE = ["That comes from line {ln} of the file, `{line}`: {expl}.",
         "In `{fn}`, line {ln} reads `{line}`; {expl}.",
         "The code behind it is line {ln}: `{line}`. {Expl}.",
         "Tracing it back, line {ln} (`{line}`) is the cause: {expl}.",
         "Line {ln} of the program, `{line}`, produces it, and {expl}."]
FIX_PLAN = ["One targeted edit on that line, not a rewrite.", "I'll replace just that line with `edit`.",
            "Fix it with an exact-text edit and run again.", "Edit that line only; the rest of the program is fine.",
            "A one-line edit is enough; then re-run and compare again.", "Change only that text with `edit`."]
EXPL = {"int": ["the constant should be `{old}`, not `{new}`", "`{new}` is off; it must be `{old}`",
                "the number `{new}` there should be `{old}`"],
        "cmp": ["the comparison should be `{old}`, not `{new}`", "`{new}` is the wrong test; it needs `{old}`",
                "the operator `{new}` should be `{old}`"],
        "str": ["the literal text `{new}` should be `{old}`", "the string has `{new}` where the output needs `{old}`",
                "that string should read `{old}`, not `{new}`"],
        "bool": ["`{new}` should be `{old}`", "the flag is `{new}` where it must be `{old}`"],
        "logic": ["`{new}` should be `{old}`; the condition combines its tests the wrong way",
                  "the tests are joined with `{new}` but need `{old}`"],
        "arith": ["the operator should be `{old}`, not `{new}`", "`{new}` should be `{old}` in that expression"]}
RERUN = ["Run it again and compare {at} and the rest.", "Re-run to confirm {at} now reads {e}.",
         "Check the output again against all {n} expected lines.",
         "Run again; the whole output has to match, not just {at}.", "Re-run and compare from the first line."]
CLEAN_END = ["Comparing line by line: {nl} expected, {nl} printed, and none differ; it starts with {first} and ends with {last}.",
             "Every printed line matches, {n} of {n}, from {first} down to {last}, with nothing extra after it.",
             "The output is {nl} long, the same as expected, and each one is identical; {atk} is {linek}, as the task wants.",
             "First differing line: none. All {n} lines agree with the expected output, the last one ({last}) included.",
             "Checked against the expected block: the same {n} lines in the same order, {first} first and {last} last.",
             "{First} through {last}: all {n} lines are exactly what the task lists, none missing and none extra.",
             "The run printed {nl}, and they match the expected output one for one ({atk}: {linek}).",
             "No mismatch anywhere: the {n} printed lines equal the {n} expected lines.",
             "Line count {n} against {n}, and a line-by-line check finds no difference; the last line reads {last} as required.",
             "Expected {nl}, got {nl}, all identical, {atk} ({linek}) included.",
             "Going down the expected output: {first} matches, {atk} ({linek}) matches, and so does the final {last}.",
             "{n} printed lines, {n} expected, zero differences; the program does what the task asks.",
             "Same length ({n}), same content: {first} opens both, {last} closes both, and nothing in between differs.",
             "Each of the {n} lines is identical to its expected line, so there is nothing left to fix."]
CLEAN_END1 = ["The program prints one line, {first}, which is exactly the expected output.",
              "Expected a single line, {first}; that is what it printed, with nothing extra.",
              "One line expected, one printed, and they are identical: {first}.",
              "The output {first} equals the expected line character for character."]
FIXED_END = ["{At} now reads {e} instead of {g}, and the other {rest} still match: the whole output is correct.",
             "After the edit all {n} lines match; the line that was wrong ({g}) is now {e}.",
             "{At} is {e} as expected now, and a full line-by-line check finds no other difference.",
             "The re-run prints {nl}, identical to the expected output; {e} is where {g} was.",
             "Now {n} of {n} lines match, {at} ({e}) included, which was the one that differed.",
             "This time the output is exactly the expected block, {first} to {last}; the mismatch on {at} is gone.",
             "Compared again, no differing line is left: {at} was {g} before the edit and is {e} now.",
             "The output now lines up with the expected block line for line; {at} changed from {g} to {e}, and nothing else moved.",
             "{E} on {at} at last, and the remaining lines are unchanged and correct, {last} still last.",
             "That edit was the whole fix: a line-by-line comparison finds no difference anywhere, {at} included.",
             "Expected and printed output are identical now ({nl}); {g} no longer appears."]
FIXED_END_COUNT = ["Now it prints {nl}, not {before}, and each line matches the expected output.",
                   "The line count is right this time ({n}), and a line-by-line check finds no difference.",
                   "Before the edit there were {before} lines; now there are {n}, all identical to the expected ones, ending with {last}.",
                   "{nl} printed, {nl} expected, no line differs; {at} is {e} as it should be.",
                   "The missing or extra lines are gone: {n} lines now, the same {n} the task expects, ending with {last}."]
DOUBLE_END = ["Both fixes are in: {at} and {at2} now match, as does every other line, {nl} in all.",
              "No differing line left after the second edit; the output equals the expected {nl}, from {first} to {last}.",
              "The second mismatch ({at2}) is fixed too, and the full comparison is clean: {n} of {n} lines identical.",
              "Two edits, two fixed lines ({at}, then {at2}); the output is now exactly the expected {nl}."]
STILL = ["{At} is right now, but {at2} still differs: expected {e}, got {g}.",
         "Progress: {at} matches. Another difference remains at {at2}: {g} where {e} is expected.",
         "That fixed {at}; comparing the rest, {at2} is still wrong (expected {e}, got {g})."]
IMPORT_ERR = ["The compiler says: {err} I call `{name}` but it is missing from the `{mod}` import list; add it back with an edit.",
              "{err} `{name}` is used without being imported. Add `{name}` to the `import {mod} (...)` line.",
              "Compile error: {err} The fix is to import `{name}` from `{mod}`.",
              "It does not compile: {err} So `{name}` has to be imported from `{mod}`."]
IMPORT_DOCS = ["{err} Before adding an import, confirm `{name}` is exported by `{mod}`: `ailang docs {mod}`.",
               "The compiler says: {err} Check the `{mod}` docs to be sure `{name}` lives there.",
               "{err} I think `{name}` is in `{mod}`; read its docs rather than guess."]
IMPORT_FIX = ["The docs list `{sig}`, so add `{name}` to the `{mod}` import line.",
              "`{sig}` is in `{mod}`. Add `{name}` to that import.",
              "Confirmed: `{sig}`. Edit the import line to include `{name}`."]
IMPORT_END = ["With `{name}` imported it compiles and runs; all {n} lines match the expected output, {first} first.",
              "The import fix worked: the program runs and its {nl} equal the expected output exactly.",
              "No compile error now, and the output matches line for line ({nl}, last {last}).",
              "Restoring `{name}` in the import list was the whole problem: the run prints exactly the expected {nl}."]
WARN_NOTE = ["The `Warning: stdlib version mismatch` line is the toolchain on stderr, not program output.",
             "(The stdlib version warning comes from `ailang` itself, not from my program.)",
             "Ignoring the toolchain's stdlib warning, which is not part of the program's output.",
             "The warning above the output is stderr from the toolchain, so it is not compared."]
REPLY = ["Done: {rel} prints exactly the expected output ({nl}).",
         "The solution is in {rel}; its `ailang run` output matches the expected {nl} exactly.",
         "{rel} is written and verified: all {n} output lines match.",
         "Finished. The program in {rel} produces the expected output, {nl}, with no differences.",
         "Verified by running it: {rel} prints the expected {nl}.",
         "Solution written to {rel}; its {nl} equal the expected output line for line.",
         "{rel} is done: the run prints {first} through {last}, matching the task.",
         "The program is in {rel} and its output ({nl}, last {last}) is exactly what the task expects.",
         "Complete. `ailang run` on {rel} gives the expected output, {first} first.",
         "All set: {rel} compiles, runs and prints the {nl} the task asks for."]
REPLY_FIX = ["Done. Fixed {what} on line {ln} of {rel}; the output now matches all {n} expected lines.",
             "{rel} is complete. The first run printed {g} on {at}; after a one-line edit it prints exactly the expected output.",
             "The solution in {rel} now matches the expected output exactly, after fixing {what}.",
             "Fixed and verified: {rel} prints the expected {nl}, ending with {last}.",
             "The first version printed {g} on {at}; with {what} corrected, {rel} now prints exactly the expected output.",
             "Done after one fix ({what}, line {ln}): the output of {rel} matches the expected {nl}.",
             "{rel} now produces the expected {nl}; the wrong {at} came from {what}, which is fixed."]
REPLY_IMPORT = ["Done: {rel} imports `{name}` from `{mod}` and prints exactly the expected output.",
                "The missing `{name}` import is added; {rel} compiles and its {nl} match the expected output.",
                "{rel} compiles and runs; the output matches the expected {nl}."]
WHAT = {"int": "a wrong constant (`{new}` to `{old}`)", "cmp": "a comparison (`{new}` to `{old}`)",
        "str": "a string literal", "bool": "a wrong boolean (`{new}` to `{old}`)",
        "logic": "the condition's `{new}` (now `{old}`)", "arith": "an operator (`{new}` to `{old}`)"}


def cap1(s):
    return s[:1].upper() + s[1:]


def fmt(rnd, pool, **kw):
    """A random template from POOL among those whose fields are all given; {Key} = capitalised value."""
    kw.update({cap1(k): cap1(str(v)) for k, v in list(kw.items()) if cap1(k) != k})
    ok = [t for t in pool if all(f is None or f in kw for _, f, _, _ in string.Formatter().parse(t))]
    return singular(rnd.choice(ok).format(**kw))


def singular(t):
    """Grammar for a one-line output: "all 1 lines match" -> "the one line matches"."""
    t = re.sub(r"\b(?:all 1 lines|1 of 1 lines)\b", "the one line", t)
    t = re.sub(r"\b1 lines\b", "1 line", t)
    t = re.sub(r"\b((?:the|its|one) (?:1|one) line(?: of output)?) (match|equal)\b", r"\1 \2es", t)
    return t.replace("equales", "equals")


def plan_text(rnd, code, n):
    imports = re.findall(r"^import\s+(std/[\w/]+)\s*\(([^)]*)\)", code, re.M)
    funcs = [f for f in re.findall(r"^(?:export\s+)?(?:pure\s+)?func\s+(\w+)", code, re.M) if f != "main"]
    types = re.findall(r"^(?:export\s+)?type\s+(\w+)", code, re.M)
    parts = []
    if imports:
        mods = ", ".join(f"`{m}`" for m, _ in imports[:3])
        parts.append(rnd.choice([f"imports from {mods}", f"{mods} for the library calls"]))
    if types:
        parts.append(rnd.choice(["a type ", "the type "]) + ", ".join(f"`{t}`" for t in types[:2]))
    if funcs:
        parts.append(rnd.choice(["helpers ", "functions ", ""]) + ", ".join(f"`{f}`" for f in funcs[:4]))
    if not parts:
        return rnd.choice([f"a single `main` that prints the {nlines(n)}.", f"just `main`, printing {nlines(n)}.",
                           f"only `main` is needed, and it prints {nlines(n)}."])
    parts.append(rnd.choice([f"and `main` printing the {nlines(n)}", f"then `main`, which prints {nlines(n)}",
                             f"with `main` producing the {nlines(n)} of output"]))
    return "; ".join(parts[:-1]) + "; " + parts[-1] + "."


def mismatch_text(rnd, cmp_):
    i = cmp_["first"]
    L = ordinal_line(i)
    e = q(cmp_["exp"][i]) if i < cmp_["n_exp"] else "nothing more"
    g = q(cmp_["got"][i]) if i < cmp_["n_got"] else None
    if cmp_["n_got"] == cmp_["n_exp"]:
        t = fmt(rnd, OBS_SAME, at=L, e=e, g=g)
        if cmp_["ndiff"] == 1 and cmp_["n_exp"] > 1:
            t += " " + (fmt(rnd, ONE_DIFF, rest=nlines(cmp_["n_exp"] - 1)) if cmp_["n_exp"] > 2 else fmt(rnd, ONE_DIFF))
        elif cmp_["ndiff"] > 1:
            t += " " + fmt(rnd, MANY_DIFF, k=cmp_["ndiff"], at=L)
        return t
    agree = "the first line matches" if i == 1 else f"the first {i} lines match" if i else "the very first line already differs"
    gotpart = f"and got {g}" if g else "but the output ends there"
    gotpart2 = f"got {g}" if g else "the output stops"
    return fmt(rnd, OBS_COUNT, ng=nlines(cmp_["n_got"]), ne=cmp_["n_exp"], agree=agree, e=e, gotpart=gotpart,
               gotpart2=gotpart2, at=L, moreless="more" if cmp_["n_got"] > cmp_["n_exp"] else "fewer")


def cause_text(rnd, mut, code):
    kind, ln, _, new_line, old, new = mut
    expl = rnd.choice(EXPL[kind]).format(old=old, new=new)
    fn = enclosing_func(code, ln) or "main"
    line = new_line.strip()
    line = line if len(line) <= 90 else line[:87] + "..."
    return fmt(rnd, CAUSE, ln=ln, line=line, expl=expl, fn=fn)


def end_text(rnd, cmp_, warn):
    assert cmp_["match"]
    n, e = cmp_["n_exp"], cmp_["exp"]
    if n == 1:
        t = fmt(rnd, CLEAN_END1, first=q(e[0]))
    else:
        k = rnd.randrange(n)
        t = fmt(rnd, CLEAN_END, n=n, nl=nlines(n), first=q(e[0]), last=q(e[-1]), atk=ordinal_line(k), linek=q(e[k]))
    return add_warn(rnd, t, warn)


def add_warn(rnd, t, warn, suffix_ok=False):
    """Sometimes say that the stdlib warning on stderr is not program output. In a closing thought
    it goes first, so the thought still ends on the comparison."""
    if warn and rnd.random() < 0.35:
        w = rnd.choice(WARN_NOTE)
        return (t + " " + w) if suffix_ok and rnd.random() < 0.6 else (w + " " + t)
    return t


# ---------------------------------------------------------------- episodes

def err_line(result, n=220):
    """The compiler's specific error line from a tool result, cut at a word boundary."""
    full = result.split("\n\nCommand exited")[0]
    line = next((ln for ln in full.splitlines() if thoughts.SPECIFIC.search(ln) and "module loading error" not in ln), None)
    e = re.sub(r"\s+", " ", line.strip()) if line else thoughts.first_error(full)
    return e if len(e) <= n else e[:n].rsplit(" ", 1)[0] + " ..."


class Drop(Exception):
    pass


class Builder:
    """Builds one episode step by step, running each step for real."""

    def __init__(self, tc, rnd, task, ws_path):
        self.tc, self.rnd, self.task = tc, rnd, task
        self.ws = Workspace(tc)
        self.path = rnd.choice([ws_path + "/" + REL, REL])
        self.steps = []

    def step(self, name, args, thought, **extra):
        if name == "read":
            res = self.ws.read(args["path"])
        elif name == "write":
            res = self.ws.write(args["path"], args["content"])
        elif name == "edit":
            res = self.ws.edit(args["path"], args["edits"])
        else:
            res, out, rc = self.ws.bash(args["command"])
            if res is None:
                raise Drop("bash not reproducible")
            extra["_stdout"], extra["_rc"] = out, rc
        st = {"call": {"name": name, "args": args}, "result": res, "thought": thought}
        st.update({k: v for k, v in extra.items() if not k.startswith("_")})
        self.steps.append(st)
        return st, extra.get("_stdout"), extra.get("_rc")

    def close(self):
        self.ws.close()


def build_episode(tc, rnd, task, code, mut_plan, ws_path, want_check, want_read):
    """mut_plan: None (clean), ("wrong", [mut]) / ("wrong", [mutA, mutB]) / ("import", drop) /
    ("lib", lib_fault)."""
    caps = ",".join(task["caps"] or ["IO"])
    exp = task["expected"]
    n = len(program_lines(exp))
    b = Builder(tc, rnd, task, ws_path)
    meta = {"kind": "clean", "docs": False, "edit": 0, "wrong_runs": 0}
    try:
        facts = dict(nl=nlines(n), caps=caps, first=q(program_lines(exp)[0]) if n else "nothing")
        if want_read:
            t = (fmt(rnd, READ_FACT, **facts) + " " if rnd.random() < 0.5 else "") + rnd.choice(READ_ACT)
            b.step("read", {"path": ws_path + "/" + REL}, t)
        start = code
        if mut_plan and mut_plan[0] == "wrong":
            for m in mut_plan[1]:
                start = start.replace(m[2], m[3], 1) if start.count(m[2]) == 1 else None
                if start is None:
                    raise Drop("mutant line not unique")
        elif mut_plan and mut_plan[0] == "import":
            ln, old, new, mod, name = mut_plan[1]
            if start.count(old) != 1:
                raise Drop("import line not unique")
            start = start.replace(old, new, 1)
        elif mut_plan and mut_plan[0] == "lib":
            start = mut_plan[1][4]
        # D-FT-4: every std module the program imports (std/io print functions aside) is looked up
        # with `ailang docs` before the write that uses it; the next thought picks from that output.
        skip = {mut_plan[1][4]} if mut_plan and mut_plan[0] == "import" else \
            {mut_plan[1][2]} if mut_plan and mut_plan[0] == "lib" else set()
        pick = ""
        for mod, names in docs_modules(code):
            docs, _, drc = docs_text(tc, mod)
            if not docs or drc != 0:
                raise Drop(f"no docs for {mod}")
            usable = [x for x in names if x not in skip]
            usable.sort(key=lambda x: -len(uses(code, x) or []))
            sigs = [sg for sg in (doc_signature(docs, x) for x in usable) if sg][:2]
            if names and not sigs and not (skip & set(names)):
                raise Drop(f"no signature in the {mod} docs")
            if rnd.random() < 0.6 or not names:
                t = fmt(rnd, DOCS_BEFORE_ANY, mod=mod)
            else:
                t = fmt(rnd, DOCS_BEFORE, names=", ".join(f"`{x}`" for x in (usable or names)[:3]), mod=mod)
            b.step("bash", {"command": f"ailang docs {mod}"}, (pick + " " + t).strip(), habit="docs")
            meta["docs"] = True
            meta["docs_modules"] = meta.get("docs_modules", 0) + 1
            if sigs:
                pick = fmt(rnd, PICK, mod=mod, sigs=" and ".join(f"`{sg}`" for sg in sigs))
            else:
                pick = fmt(rnd, PICK_TYPES if not names else PICK_LATER, mod=mod)
        lead = rnd.choice(PLAN_LEAD).format(path=b.path)
        wt = (pick + " " if pick else "") + lead + " " + plan_text(rnd, code, n)
        b.step("write", {"path": b.path, "content": start}, wt, **({"no_loss": True} if mut_plan else {}))
        cur = start
        pre = ""
        compile_fault = bool(mut_plan) and mut_plan[0] in ("import", "lib")
        if want_check or (compile_fault and rnd.random() < 0.5):
            st, _, rc = b.step("bash", {"command": f"ailang check {REL}"}, rnd.choice(CHECK_T))
            if rc == 0:
                pre = rnd.choice(AFTER_CHECK) + " "
            elif not compile_fault:
                raise Drop("check failed on a program that runs")
        if compile_fault and b.steps[-1]["call"]["args"].get("command", "").startswith("ailang check"):
            err_text = b.steps[-1]["result"]
        else:
            st, out, rc = b.step("bash", {"command": run_cmd(caps)}, pre + fmt(rnd, RUN_T, **facts))
            err_text = st["result"]
        if mut_plan and mut_plan[0] == "import":
            ln, old, new, mod, name = mut_plan[1]
            if f"{name}" not in err_text or "exited with code 0" in err_text or "Command exited with code" not in err_text:
                raise Drop("import drop did not produce an error naming the name")
            err = err_line(err_text)
            sig = doc_signature((docs_text(tc, mod)[0] or ""), name) if rnd.random() < 0.4 else None
            if sig:
                b.step("bash", {"command": f"ailang docs {mod}"}, fmt(rnd, IMPORT_DOCS, err=err, name=name, mod=mod),
                       habit="docs")
                t = fmt(rnd, IMPORT_FIX, sig=sig, name=name, mod=mod)
                meta["docs"] = True
            else:
                t = fmt(rnd, IMPORT_ERR, err=err, name=name, mod=mod)
            ed = unique_edit(cur, cur.split("\n").index(new) + 1, old)
            if not ed:
                raise Drop("no unique edit")
            b.step("edit", {"path": b.path, "edits": [{"oldText": ed[0], "newText": ed[1]}]}, t)
            meta["edit"] += 1
            cur = b.ws.text()
            if cur != code:
                raise Drop("edit did not restore the program")
            st, out, rc = b.step("bash", {"command": run_cmd(caps)}, rnd.choice(["Run it again.", "Now run it and compare the output.",
                                                                                 f"It should compile now; run it and compare the {nlines(n)}.",
                                                                                 "Re-run and check the output line by line."]))
            c = compare(out or "", exp)
            if rc != 0 or not c["match"]:
                raise Drop("fixed program does not match")
            final_thought = add_warn(rnd, fmt(rnd, IMPORT_END, name=name, n=n, nl=nlines(n), first=q(c["exp"][0]), last=q(c["exp"][-1]))
                                     if rnd.random() < 0.6 else end_text(rnd, c, False), True)
            final = fmt(rnd, REPLY_IMPORT, rel=REL, name=name, mod=mod, nl=nlines(n))
            meta["kind"] = "import"
            return finish(b, task, final, final_thought, meta)
        if mut_plan and mut_plan[0] == "lib":
            kind, mod, x, extra, broken = mut_plan[1]
            if "Command exited with code" not in err_text or (kind == "name" and extra not in err_text):
                raise Drop("library fault did not stop the compile")
            err = err_line(err_text)
            sig = doc_signature(docs_text(tc, mod)[0] or "", x)
            changed = [i + 1 for i, (p_, q_) in enumerate(zip(cur.split("\n"), code.split("\n"))) if p_ != q_]
            if kind == "name":
                t1 = fmt(rnd, LIB_ERR_NAME, err=err, w=extra, mod=mod)
                ncalls = len(changed) - 1
                t2 = fmt(rnd, LIB_FIX_NAME, sig=sig, x=x, w=extra,
                         ncalls="the call" if ncalls == 1 else "both calls" if ncalls == 2 else f"all {ncalls} calls")
            else:
                ln_ = changed[0]
                ps = sig_params(sig.split(" ! ")[0])
                t1 = fmt(rnd, LIB_ERR_ORDER, err=err, x=x, ln=ln_, mod=mod)
                t2 = fmt(rnd, LIB_FIX_ORDER, sig=sig, p1=ps[0], p2=ps[1], ln=ln_, x=x, a1=extra[0], a2=extra[1])
            b.step("bash", {"command": f"ailang docs {mod}"}, t1, habit="docs_repair")
            eds = multi_edit(cur, code)
            if not eds:
                raise Drop("no edit for the library fix")
            b.step("edit", {"path": b.path, "edits": eds}, t2)
            meta["edit"] += 1
            meta["lib_repair"] = kind
            cur = b.ws.text()
            if cur != code:
                raise Drop("edit did not restore the program")
            st, out, rc = b.step("bash", {"command": run_cmd(caps)}, rnd.choice(
                ["Run it again.", "Now run it and compare the output.", f"It should compile now; run it and compare the {nlines(n)}.",
                 "Re-run and check the output line by line."]))
            c = compare(out or "", exp)
            if rc != 0 or not c["match"]:
                raise Drop("fixed program does not match")
            final_thought = add_warn(rnd, fmt(rnd, LIB_END, x=x, n=n, nl=nlines(n), first=q(c["exp"][0]), last=q(c["exp"][-1]))
                                     if rnd.random() < 0.6 else end_text(rnd, c, False), True)
            final = fmt(rnd, REPLY_LIB, rel=REL, x=x, mod=mod, nl=nlines(n))
            meta["kind"] = "lib-" + kind
            return finish(b, task, final, final_thought, meta)
        c = compare(out or "", exp)
        if rc != 0:
            raise Drop("run failed")
        if not mut_plan:
            if not c["match"]:
                raise Drop("clean program does not match")
            final_thought = end_text(rnd, c, True)
            final = fmt(rnd, REPLY, rel=REL, nl=nlines(n), n=n, first=q(c["exp"][0]), last=q(c["exp"][-1]))
            return finish(b, task, final, final_thought, meta)
        # wrong output: fix one mutant per round, in the order the mismatches show up
        muts = list(mut_plan[1])
        rounds = []
        first_c = c
        while muts:
            if c["match"]:
                raise Drop("mutant output matched")
            meta["wrong_runs"] += 1
            if rounds and c["first"] <= rounds[-1]["first"]:
                raise Drop("second mismatch is not after the first")
            m = pick_culprit(tc, code, muts, c, caps, exp)
            if m is None:
                raise Drop("cannot attribute the mismatch")
            muts.remove(m)
            if rounds:
                prev = rounds[-1]
                t = fmt(rnd, STILL, at=ordinal_line(prev["first"]), at2=ordinal_line(c["first"]),
                        e=q(c["exp"][c["first"]]) if c["first"] < c["n_exp"] else "nothing more",
                        g=q(c["got"][c["first"]]) if c["first"] < c["n_got"] else "nothing")
            else:
                t = mismatch_text(rnd, c)
            t = add_warn(rnd, t, True, suffix_ok=True) if rnd.random() < 0.3 else t
            t += " " + cause_text(rnd, m, cur) + " " + rnd.choice(FIX_PLAN)
            if cur.split("\n").count(m[3]) != 1:
                raise Drop("mutated line is not unique")
            ln = cur.split("\n").index(m[3]) + 1
            ed = unique_edit(cur, ln, m[2])
            if not ed:
                raise Drop("no unique edit")
            b.step("edit", {"path": b.path, "edits": [{"oldText": ed[0], "newText": ed[1]}]}, t)
            meta["edit"] += 1
            cur = b.ws.text()
            rounds.append({"first": c["first"], "mut": m, "cmp": c, "ln": ln})
            i = c["first"]
            st, out, rc = b.step("bash", {"command": run_cmd(caps)},
                                 fmt(rnd, RERUN, at=ordinal_line(i), e=q(c["exp"][i]) if i < c["n_exp"] else "the end", n=n))
            if rc != 0:
                raise Drop("fixed state does not run")
            c = compare(out or "", exp)
        if not c["match"] or cur != code:
            raise Drop("not back to the verified program")
        r0 = rounds[0]
        i = r0["first"]
        e_i = q(c["exp"][i]) if i < n else "the end"
        g_i = q(first_c["got"][i]) if i < first_c["n_got"] else "nothing"
        if len(rounds) == 2:
            final_thought = fmt(rnd, DOUBLE_END, at=ordinal_line(i), at2=ordinal_line(rounds[1]["first"]), nl=nlines(n), n=n,
                                first=q(c["exp"][0]), last=q(c["exp"][-1]))
            meta["kind"] = "wrong2"
        elif first_c["n_got"] != n:
            final_thought = fmt(rnd, FIXED_END_COUNT, nl=nlines(n), n=n, before=first_c["n_got"], last=q(c["exp"][-1]),
                                at=ordinal_line(i), e=e_i)
            meta["kind"] = "wrong"
        else:
            more = {"rest": nlines(n - 1)} if n > 2 else {}
            final_thought = fmt(rnd, FIXED_END, at=ordinal_line(i), e=e_i, g=g_i, n=n, nl=nlines(n),
                                first=q(c["exp"][0]), last=q(c["exp"][-1]), **more)
            meta["kind"] = "wrong"
        final_thought = add_warn(rnd, final_thought, True)
        m0 = r0["mut"]
        final = fmt(rnd, REPLY_FIX, rel=REL, what=WHAT[m0[0]].format(old=m0[4], new=m0[5]), ln=r0["ln"], n=n,
                    nl=nlines(n), g=g_i, at=ordinal_line(i), last=q(c["exp"][-1]))
        return finish(b, task, final, final_thought, meta)
    finally:
        b.close()


def pick_culprit(tc, code, muts, c, caps, exp):
    """The mutant that alone produces the CURRENT first differing line (verified by running it)."""
    if len(muts) == 1:
        return muts[0]
    for m in muts:
        got = run_program(tc, code.replace(m[2], m[3], 1), caps)
        if got[1] is None:
            continue
        cm = compare(got[1], exp)
        if cm["first"] == c["first"] and not cm["match"]:
            return m
    return None


def finish(b, task, final, final_thought, meta):
    for bad in BANNED:
        if bad in final or bad in final_thought or any(bad in s["thought"] for s in b.steps):
            raise Drop("banned sentence")
    return {"kind": meta["kind"], "benchmark": task["id"], "task_prompt": task["task_prompt"], "steps": b.steps,
            "final": final, "final_thought": final_thought, "meta": meta}


def find_wrong(tc, code, caps, exp, rnd, tries, max_diff=3):
    """Verified wrong-output mutants: compile, exit 0, print something different but close."""
    cands = mutants(code)
    rnd.shuffle(cands)
    seen_lines, ok = set(), []
    for m in cands[:tries]:
        if m[1] in seen_lines or code.count(m[2]) != 1 or code.replace(m[2], m[3], 1).split("\n").count(m[3]) != 1:
            continue
        res, out, rc = run_program(tc, code.replace(m[2], m[3], 1), caps)
        if res is None or rc != 0 or out is None:
            continue
        c = compare(out, exp)
        if c["match"] or not c["got"] or c["ndiff"] > max_diff:
            continue
        again = run_program(tc, code.replace(m[2], m[3], 1), caps)
        if again[1] != out:
            continue
        ok.append(m)
        seen_lines.add(m[1])
        if len(ok) >= 2:
            break
    return ok


def find_import_drop(tc, code, caps, rnd):
    cands = import_drops(code)
    rnd.shuffle(cands)
    for d in cands[:3]:
        res, out, rc = run_program(tc, code.replace(d[1], d[2], 1), caps)
        if res is not None and rc and d[4] in res:
            return d
    return None


def find_lib_fault(tc, code, caps, rnd):
    """A verified library fault (lib_faults) that really stops the program compiling."""
    cands = lib_faults(code, lambda m: docs_text(tc, m)[0])
    rnd.shuffle(cands)
    for f in cands[:4]:
        res, out, rc = run_program(tc, f[4], caps)
        if res is not None and rc and (f[0] != "name" or f[3] in res):
            return f
    return None


# ---------------------------------------------------------------- assembly

def render_tasks(bench_ids, task_root, ws_token="/__WS__"):
    """Agent task prompts exactly as the eval renders them: agenttask run from the eval's cwd (no
    task template file there, so the harness's default template applies) with each benchmark's
    own timeout (spec timeout, else 60)."""
    import yaml
    exe = os.path.join(tempfile.mkdtemp(prefix="agenttask-"), "agenttask")
    subprocess.run(["go", "build", "-o", exe, "./tools/finetune/agenttask"], cwd=REPO, check=True)
    by_t = collections.defaultdict(list)
    for b in bench_ids:
        spec = yaml.safe_load(open(os.path.join(REPO, "benchmarks", f"{b}.yml")))
        by_t[int(spec.get("timeout") or 60)].append(os.path.join(REPO, "benchmarks", f"{b}.yml"))
    out = {}
    for t, files in by_t.items():
        r = subprocess.run([exe, "-timeout", str(t), "-solution", f"{ws_token}/{REL}", *files], cwd=os.path.expanduser(task_root),
                           capture_output=True, text=True, check=True)
        for ln in r.stdout.splitlines():
            d = json.loads(ln)
            if "## Constraints" not in d["task_prompt"] or "Run your solution with:" not in d["task_prompt"]:
                raise ValueError(f"{d['id']}: not the eval's default task template (run from the eval cwd)")
            out[d["id"]] = d
    shutil.rmtree(os.path.dirname(exe), ignore_errors=True)
    return out


def norm_hash(code):
    code = re.sub(r"--[^\n]*|//[^\n]*", "", code)
    return hashlib.sha1(re.sub(r"\s+", "", code).encode()).hexdigest()


def closing_sentence(t):
    parts = [p for p in re.split(r"(?<=[.!?)])\s+(?=[A-Z0-9(`])", t.strip()) if p]
    return parts[-1] if parts else ""


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--base", required=True, help="existing mix (train.jsonl/valid.jsonl) copied unchanged")
    ap.add_argument("--out", required=True)
    ap.add_argument("--eval", default=FT + "/data-v1/eval.jsonl", help="training-split passing programs (extract_lang.py)")
    ap.add_argument("--prompt", default=os.path.join(REPO, "prompts", "ft-compact-v1.md"))
    ap.add_argument("--format", default=FT + "/traces/pi_format_lean.json")
    ap.add_argument("--trace", default=os.path.join(REPO, "eval_results/finetune-pilot5/agent/gemma4_12b-mxfp8-ft4.trace.jsonl"),
                    help="a real lean-pi request: developer text and tools are checked against it")
    ap.add_argument("--task-root", default=FT + "/evalroot", help="the eval's cwd, where agenttask renders the task")
    ap.add_argument("--ailang", default=FT + "/bin/pinned/ailang")
    ap.add_argument("--stdlib", default=FT + "/std-ft3/std")
    ap.add_argument("--heldout", default=os.path.join(HERE, "heldout.json"))
    ap.add_argument("--per-bench", type=int, default=9)
    ap.add_argument("--mix", default="clean:0.28,wrong:0.40,wrong2:0.10,import:0.22",
                    help="shares of the episodes that are not library repairs")
    ap.add_argument("--lib-frac", type=float, default=0.24,
                    help="share of ALL episodes planned as library-call repairs (invented name / argument order); "
                         "drawn from programs that import a std module")
    ap.add_argument("--p-check", type=float, default=0.3)
    ap.add_argument("--p-read", type=float, default=0.75)
    ap.add_argument("--mutant-tries", type=int, default=14)
    ap.add_argument("--valid-benchmarks", default="", help="comma list; default = benchmarks whose bench examples are in --base valid")
    ap.add_argument("--tokenizer", default="")
    ap.add_argument("--max-tokens", type=int, default=12288)
    ap.add_argument("--workers", type=int, default=8)
    ap.add_argument("--seed", type=int, default=61)
    a = ap.parse_args(argv)
    import yaml
    from stdlib_reference import heldout_path

    hj = json.load(open(a.heldout))
    held = set(hj["core"] + hj["stretch"] + hj.get("retired_excluded", []))
    out_dir = os.path.expanduser(a.out)
    os.makedirs(out_dir, exist_ok=True)
    rep = collections.Counter()

    # -- the serving shape
    head, tail, tools = build_mix2.lean_format(a.format)
    if a.trace and os.path.exists(a.trace):
        with open(a.trace) as fh:
            for line in fh:
                d = json.loads(line)
                req = d.get("request") or {}
                if req.get("messages"):
                    dev = req["messages"][0]["content"]
                    if not (dev.startswith(head + build_mix2.CWD_LINE) and dev.endswith(tail)) or req["tools"] != tools:
                        raise SystemExit("lean format differs from the eval trace's request")
                    rep["trace_shape_checked"] = 1
                    break
    prefix = agent_prefix(open(a.prompt).read())

    # -- the source pool (training-split benchmarks only)
    evals = [json.loads(l) for l in open(os.path.expanduser(a.eval))]
    def usable(bid):
        p = os.path.join(REPO, "benchmarks", f"{bid}.yml")
        if bid in held or not os.path.exists(p):
            return False
        spec = yaml.safe_load(open(p)) or {}
        return not any(k in spec for k in UNVERIFIABLE)
    bids = sorted(b for b in {e["benchmark"] for e in evals} if usable(b))
    tasks = render_tasks(bids, a.task_root)
    tc = Toolchain(a.ailang, a.stdlib)
    per = collections.defaultdict(list)
    seen = set()
    for e in evals:
        if e["benchmark"] in tasks and not heldout_path(e.get("source", ""), held):
            h = norm_hash(e["code"])
            if (e["benchmark"], h) not in seen:
                seen.add((e["benchmark"], h))
                per[e["benchmark"]].append(e)
    rnd = random.Random(a.seed)
    jobs = []
    for bid in sorted(per):
        items = per[bid]
        rnd.shuffle(items)
        by_model, order = collections.OrderedDict(), []
        for e in items:
            by_model.setdefault(e["model"], []).append(e)
        while any(by_model.values()):
            for k in list(by_model):
                if by_model[k]:
                    order.append(by_model[k].pop(0))
        jobs += [(bid, e) for e in order[: a.per_bench * 3]]

    def verify(j):
        bid, e = j
        t = tasks[bid]
        res, out, rc = run_program(tc, e["code"], ",".join(t["caps"] or ["IO"]))
        if res is None or rc != 0 or not compare(out, t["expected"] or "")["match"]:
            return None
        return j
    with cf.ThreadPoolExecutor(a.workers) as ex:
        good = [j for j in ex.map(verify, jobs) if j]
    rep["programs_tried"] = len(jobs)
    rep["programs_pass_pinned"] = len(good)
    pool = collections.defaultdict(list)
    for bid, e in good:
        if len(pool[bid]) < a.per_bench:
            pool[bid].append(e)

    shapes = []
    for kv in a.mix.split(","):
        k, v = kv.split(":")
        shapes.append((k, float(v)))
    work = []
    for bid in sorted(pool):
        for idx, e in enumerate(pool[bid]):
            work.append((bid, idx, e))
    srnd = random.Random(a.seed + 1)
    srnd.shuffle(work)
    total = len(work)
    plan_shapes = []
    for k, v in shapes:
        plan_shapes += [k] * int(round(v * total))
    plan_shapes = (plan_shapes + ["clean"] * total)[:total]
    srnd.shuffle(plan_shapes)
    with_mods = [k for k, (bid, idx, e) in enumerate(work) if docs_modules(e["code"])]
    srnd.shuffle(with_mods)
    for k in with_mods[:int(round(a.lib_frac * total))]:
        plan_shapes[k] = "lib"

    def make(args):
        (bid, idx, e), shape = args
        r = random.Random(f"{a.seed}:{bid}:{idx}")
        t = dict(tasks[bid])
        ws = fake_ws(r, bid)
        t["task_prompt"] = t["task_prompt"].replace("/__WS__", ws)
        caps = ",".join(t["caps"] or ["IO"])
        plans = []  # tried in order; the clean episode is the last resort
        if shape in ("wrong", "wrong2"):
            ms = find_wrong(tc, e["code"], caps, t["expected"], r, a.mutant_tries)
            if shape == "wrong2" and len(ms) >= 2:
                plans.append(("wrong2", ("wrong", ms[:2])))
            if ms:
                plans.append(("wrong", ("wrong", ms[:1])))
        elif shape == "import":
            d = find_import_drop(tc, e["code"], caps, r)
            if d:
                plans.append(("import", ("import", d)))
        elif shape == "lib":
            f = find_lib_fault(tc, e["code"], caps, r)
            if f:
                plans.append(("lib", ("lib", f)))
            ms = find_wrong(tc, e["code"], caps, t["expected"], r, a.mutant_tries)
            if ms:
                plans.append(("wrong(fallback:lib)", ("wrong", ms[:1])))
        plans.append(("clean" if shape == "clean" else f"clean(fallback:{shape})", None))
        opts = (r.random() < a.p_check, r.random() < a.p_read)
        why = []
        for label, mp in plans:
            try:
                ep = build_episode(tc, r, t, e["code"], mp, ws, *opts)
            except Drop as d:
                why.append(str(d))
                continue
            ep["source_model"] = e.get("model")
            ep["meta"]["modules"] = [m for m, _ in docs_modules(e["code"])]
            return ep, label if label == shape or not why else f"{label}(after:{why[0]})"
        return None, f"drop:{why[-1]}"

    with cf.ThreadPoolExecutor(a.workers) as ex:
        results = list(ex.map(make, zip(work, plan_shapes)))
    eps = []
    for ep, why in results:
        rep["shape:" + why] += 1
        if ep:
            eps.append(ep)

    # -- replay: every tool result reproduced from an empty workspace
    with cf.ThreadPoolExecutor(a.workers) as ex:
        ok = list(ex.map(lambda ep: replay(ep, tc), eps))
    rep["replay_ok"] = sum(ok)
    eps = [ep for ep, k in zip(eps, ok) if k]
    rep["replay_failed_dropped"] = len(ok) - sum(ok)
    tc.close()

    # -- render, length check, split
    if a.valid_benchmarks:
        valid_b = set(a.valid_benchmarks.split(","))
    else:
        valid_b = base_valid_benchmarks(os.path.expanduser(a.base), evals)
    ntok = proc = None
    if a.tokenizer:
        for m in ("mlx", "mlx_lm"):
            sys.modules.setdefault(m, None)
        from transformers import AutoTokenizer
        from train2 import _episode_process_tokens
        tok = AutoTokenizer.from_pretrained(os.path.expanduser(a.tokenizer))
        proc = lambda r: _episode_process_tokens(tok, r["messages"], r.get("tools"))  # noqa: E731
    rendered = []
    with open(os.path.join(out_dir, "episodes.jsonl"), "w") as fe:
        for ep in eps:
            r = build_mix2.render(ep, head, tail, tools, prefix)
            if r is None:
                rep["no_workspace"] += 1
                continue
            if proc is not None:
                full, mask = proc(r)
                if len(full) > a.max_tokens:
                    rep["over_max_tokens"] += 1
                    continue
                ep["tokens"] = len(full)
                ep["loss_tokens"] = sum(mask)
            split = "valid" if ep["benchmark"] in valid_b else "train"
            ep["split"] = split
            fe.write(json.dumps(ep) + "\n")
            rendered.append((split, r, ep))

    # -- write: the base mix unchanged, then the episodes
    tok_total = collections.Counter()
    longest = (0, None)
    base_counts = collections.Counter()
    for split in ("train", "valid"):
        with open(os.path.join(out_dir, f"{split}.jsonl"), "w") as fo:
            for line in open(os.path.join(os.path.expanduser(a.base), f"{split}.jsonl")):
                fo.write(line if line.endswith("\n") else line + "\n")
                base_counts[split] += 1
                if proc is not None:
                    d = json.loads(line)
                    full, _ = proc(d)
                    if len(full) > a.max_tokens:
                        raise SystemExit(f"base example over {a.max_tokens} tokens")
                    tok_total[split] += len(full)
                    if len(full) > longest[0]:
                        longest = (len(full), f"base:{split}")
            for sp, r, ep in rendered:
                if sp == split:
                    fo.write(json.dumps(r) + "\n")
                    if "tokens" in ep:
                        tok_total[split] += ep["tokens"]
                        if ep["tokens"] > longest[0]:
                            longest = (ep["tokens"], f"episode:{ep['kind']}:{ep['benchmark']}")

    report = summarize(rendered, base_counts, rep, tok_total, longest, valid_b, held)
    json.dump(report, open(os.path.join(out_dir, "mix_report.json"), "w"), indent=1)
    print(json.dumps(report, indent=1))


def fake_ws(rnd, bid):
    bid = re.sub(r"[^\w]+", "_", bid)
    a = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(2))
    b = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(30))
    pid, ts = rnd.randint(1000, 99999), f"2026{rnd.randint(1, 12):02d}{rnd.randint(1, 28):02d}_{rnd.randint(0, 235959):06d}"
    return f"/var/folders/{a}/{b}/T/ailang_eval/{bid}_pi-gemma4-12b-ft_{ts}_{pid}_t1_{rnd.randint(10**8, 10**9)}/{bid}_ailang_pi_{pid}"


def base_valid_benchmarks(base, evals):
    """Benchmarks whose single-turn examples sit in the base mix's valid split: their episodes go
    to valid too, so no benchmark straddles train and valid."""
    task2b = collections.defaultdict(set)
    for e in evals:
        task2b[(e.get("task") or "").strip()].add(e["benchmark"])
    out = set()
    for line in open(os.path.join(base, "valid.jsonl")):
        u = json.loads(line)["messages"][0]["content"]
        if "\n\n## Task\n\n" in u:
            out |= task2b.get(u.split("\n\n## Task\n\n", 1)[1].strip(), set())
    return out


def docs_before_write(ep):
    """(modules the program imports that need a lookup, modules looked up before the first write,
    lookups of modules the program does not need)."""
    need = set(ep["meta"].get("modules", []))
    seen = set()
    for st in ep["steps"]:
        if st["call"]["name"] == "write":
            break
        cmd = st["call"]["args"].get("command", "")
        m = re.match(r"^ailang docs (std/[\w/]+)$", cmd)
        if m:
            seen.add(m.group(1))
    return need, seen, seen - need


def summarize(rendered, base_counts, rep, tok_total, longest, valid_b, held):
    eps = [ep for _, _, ep in rendered]
    kinds = collections.Counter(ep["kind"] for ep in eps)
    closing = collections.Counter(closing_sentence(ep["final_thought"]) for ep in eps)
    finals = collections.Counter(ep["final_thought"] for ep in eps)
    text = "\n".join(json.dumps(r) for _, r, _ in rendered)
    n = len(eps) or 1
    top = closing.most_common(1)[0] if closing else ("", 0)
    return {
        "base": dict(base_counts),
        "episodes": {"total": len(eps), "train": sum(1 for s, _, _ in rendered if s == "train"),
                     "valid": sum(1 for s, _, _ in rendered if s == "valid"), "kinds": dict(kinds),
                     "wrong_output_then_fix": sum(1 for ep in eps if ep["meta"]["wrong_runs"] > 0),
                     "uses_docs": sum(1 for ep in eps if ep["meta"]["docs"]),
                     "uses_edit": sum(1 for ep in eps if ep["meta"]["edit"] > 0),
                     "lib_repair_with_docs": dict(collections.Counter(ep["meta"]["lib_repair"] for ep in eps
                                                                      if ep["meta"].get("lib_repair"))),
                     "import_std_module": sum(1 for ep in eps if ep["meta"].get("modules")),
                     "every_module_looked_up_before_write": sum(1 for ep in eps if ep["meta"].get("modules") and
                                                                docs_before_write(ep)[0] <= docs_before_write(ep)[1]),
                     "lookups_not_needed": sum(1 for ep in eps if docs_before_write(ep)[2]),
                     "benchmarks": len({ep["benchmark"] for ep in eps})},
        "valid_benchmarks": sorted(valid_b),
        "tokens": {"train": tok_total["train"], "valid": tok_total["valid"],
                   "total": tok_total["train"] + tok_total["valid"], "longest": longest[0], "longest_is": longest[1]},
        "checks": {"done_sentences": {s: text.count(s) for s in BANNED},
                   "top_closing_sentence": top[0], "top_closing_share": round(top[1] / n, 4),
                   "top_final_thought_share": round(finals.most_common(1)[0][1] / n, 4) if finals else 0,
                   "heldout_benchmarks_in_episodes": sorted({ep["benchmark"] for ep in eps} & held)},
        "build": dict(rep),
    }


if __name__ == "__main__":
    main()
