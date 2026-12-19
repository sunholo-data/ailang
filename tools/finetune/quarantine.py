#!/usr/bin/env python3
"""Shared hard-fail quarantine library for AILANG Corpus v2 extractors and verifiers.

Enforces tools/finetune/quarantine.json (plus optional tools/finetune/heldout.json)
across file paths, benchmark IDs (including _vN successor variants), module/import
prefixes, PLE task slugs, truncation markers, and comment/whitespace-normalized
SHA-256 code digests (norm_sha256).

Stdlib-only so it runs cleanly under `python3 -I`. All path checks normalize `\\` -> `/`
for Windows compatibility.
"""
from __future__ import annotations

from dataclasses import dataclass
import hashlib
import json
import os
import re
from typing import Iterable

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_QUARANTINE_PATH = os.path.join(HERE, "quarantine.json")

_COMMENT_RE = re.compile(r"--[^\n]*|//[^\n]*")
_WS_RE = re.compile(r"\s+")
_VN_RE = re.compile(r"_v\d+$")
AILANG_EVAL_SEG_RE = re.compile(r"(?:^|/)ailang_eval/([^/\s\"']+)")
_EVAL_RUN_PREFIX_RE = re.compile(
    r"^(.+?)_(?:pi|motoko|claude|codex|opencode|gemini|agent|ailang|python|\d{8})(?:$|[_-])"
)

# Directories containing broken/cache fixtures whose paths are banned from training
# but whose tiny/invalid syntax snippets should not pollute code-hash matching.
_HASH_SKIP_PATH_FRAGMENTS = (
    "/testdata/",
    "/archive/broken/",
    "/.ailang/cache/",
    "/.ailang-scratch/",
)
_WALK_PRUNE_DIRS = frozenset(
    {".git", "node_modules", "target", "dist", "__pycache__", ".venv", "hidden_tests", "testdata"}
)


def strip_comments_and_ws(code: str) -> str:
    """Remove `--` and `//` line comments and all whitespace."""
    no_comments = _COMMENT_RE.sub("", code)
    return _WS_RE.sub("", no_comments)


def norm_sha256(code: str) -> str:
    """Return 64-char SHA-256 hex digest of comment- and whitespace-stripped code."""
    return hashlib.sha256(strip_comments_and_ws(code).encode("utf-8")).hexdigest()


def _normalize_path(path: str) -> str:
    return path.replace("\\", "/")


def _glob_to_regex(glob_pat: str) -> re.Pattern[str]:
    """Compile a `/` path glob supporting leading, middle, and trailing `**`."""
    pat = _normalize_path(glob_pat).strip()
    out = ["^"]
    i = 0
    n = len(pat)
    while i < n:
        if pat[i : i + 3] == "**/":
            out.append("(?:.+/)?")
            i += 3
        elif pat[i : i + 3] == "/**" and i + 3 == n:
            out.append("(?:/.*)?")
            i += 3
        elif pat[i : i + 2] == "**":
            out.append(".*")
            i += 2
        elif pat[i] == "*":
            out.append("[^/]*")
            i += 1
        elif pat[i] == "?":
            out.append("[^/]")
            i += 1
        else:
            out.append(re.escape(pat[i]))
            i += 1
    out.append("$")
    return re.compile("".join(out))


def _load_heldout_ids(heldout_path: str) -> list[str]:
    with open(heldout_path, encoding="utf-8") as f:
        data = json.load(f)
    out: list[str] = []
    for key in ("core", "stretch", "retired_excluded"):
        vals = data.get(key) or []
        if isinstance(vals, list):
            out.extend(str(v) for v in vals if v)
    return out


@dataclass(frozen=True)
class QuarantineSpec:
    schema_version: int
    eval_benchmark_ids: tuple[str, ...]
    eval_benchmark_stems: frozenset[str]
    banned_path_globs: tuple[str, ...]
    banned_module_prefixes: tuple[str, ...]
    ple_task_ids: tuple[str, ...]
    banned_truncation_markers: tuple[str, ...]
    banned_repo_markers: tuple[str, ...]
    _eval_id_set: frozenset[str]
    _glob_patterns: tuple[tuple[str, re.Pattern[str]], ...]
    _ple_id_set: frozenset[str]
    _ple_patterns: tuple[tuple[str, re.Pattern[str]], ...]
    _module_patterns: tuple[tuple[str, re.Pattern[str]], ...]

    @classmethod
    def load(
        cls,
        path: str | None = None,
        heldout_path: str | None = None,
    ) -> "QuarantineSpec":
        """Load quarantine manifest and optionally merge IDs from a heldout.json file."""
        q_path = path if path is not None else DEFAULT_QUARANTINE_PATH
        with open(q_path, encoding="utf-8") as f:
            raw = json.load(f)

        ids: set[str] = {str(v) for v in (raw.get("eval_benchmark_ids") or []) if v}
        if heldout_path is not None:
            ids.update(_load_heldout_ids(heldout_path))
        else:
            sibling_heldout = os.path.join(
                os.path.dirname(os.path.abspath(q_path)), "heldout.json"
            )
            if os.path.exists(sibling_heldout):
                ids.update(_load_heldout_ids(sibling_heldout))

        sorted_ids = tuple(sorted(ids))
        stems = frozenset(_VN_RE.sub("", bid) for bid in sorted_ids)
        globs = tuple(str(g) for g in (raw.get("banned_path_globs") or []) if g)
        mod_prefixes = tuple(
            str(m) for m in (raw.get("banned_module_prefixes") or []) if m
        )
        ple_ids = tuple(str(p) for p in (raw.get("ple_task_ids") or []) if p)
        trunc_markers = tuple(
            str(t) for t in (raw.get("banned_truncation_markers") or []) if t
        )
        repo_markers = tuple(
            str(r)
            for r in (
                raw.get("banned_repo_markers")
                or ["google/physical-engineerings-last-exam"]
            )
            if r
        )

        glob_patterns = tuple((g, _glob_to_regex(g)) for g in globs)
        ple_patterns = tuple(
            (
                slug,
                re.compile(
                    rf"(?<![A-Za-z0-9_-]){re.escape(slug)}(?![A-Za-z0-9_-])",
                    re.IGNORECASE,
                ),
            )
            for slug in ple_ids
        )
        mod_patterns = tuple(
            (
                pref,
                re.compile(
                    rf"(?:^|[\r\n]|\\n)[ \t]*(?:module|import)[ \t]+{re.escape(pref.rstrip('/'))}(?:/|$|[\s(])"
                ),
            )
            for pref in mod_prefixes
        )

        return cls(
            schema_version=int(raw.get("schema_version", 0)),
            eval_benchmark_ids=sorted_ids,
            eval_benchmark_stems=stems,
            banned_path_globs=globs,
            banned_module_prefixes=mod_prefixes,
            ple_task_ids=ple_ids,
            banned_truncation_markers=trunc_markers,
            banned_repo_markers=repo_markers,
            _eval_id_set=frozenset(sorted_ids),
            _glob_patterns=glob_patterns,
            _ple_id_set=frozenset(s.lower() for s in ple_ids),
            _ple_patterns=ple_patterns,
            _module_patterns=mod_patterns,
        )

    def is_banned_benchmark_id(self, bench_id: str) -> tuple[bool, str]:
        """Check exact ID and `_vN`-stripped stem against quarantined benchmark IDs."""
        raw = str(bench_id or "").strip()
        if not raw:
            return False, ""
        cands = [raw]
        if ":" in raw:
            prefix, tail = raw.split(":", 1)
            if prefix in ("bench", "benchmark", "eval") or "/" not in raw:
                cands.append(tail.strip())
        for cand in cands:
            if not cand:
                continue
            stem = _VN_RE.sub("", cand)
            if cand in self._eval_id_set or stem in self.eval_benchmark_stems:
                return True, f"banned_benchmark_id:{cand}"
        return False, ""

    def is_banned_path(self, path: str) -> tuple[bool, str]:
        """Check normalized `/` path against banned globs, PLE task segments, and eval workspaces."""
        if not path:
            return False, ""
        norm = _normalize_path(str(path)).strip()
        if not norm:
            return False, ""
        trimmed = norm.rstrip("/") or norm
        for glob_pat, regex in self._glob_patterns:
            if regex.match(trimmed):
                return True, f"banned_path_glob:{glob_pat}"

        parts = [seg for seg in trimmed.split("/") if seg]
        for seg in parts:
            seg_l = seg.lower()
            stem_l = os.path.splitext(seg_l)[0]
            base_l = _VN_RE.sub("", stem_l)
            for cand in (seg_l, stem_l, base_l):
                if cand in self._ple_id_set:
                    return True, f"ple_task_path:{cand}"

        for m in AILANG_EVAL_SEG_RE.finditer(trimmed):
            ws_seg = m.group(1)
            banned, reason = self.is_banned_benchmark_id(ws_seg)
            if banned:
                return True, f"eval_workspace:{reason}"
            pm = _EVAL_RUN_PREFIX_RE.match(ws_seg)
            if pm:
                banned, reason = self.is_banned_benchmark_id(pm.group(1))
                if banned:
                    return True, f"eval_workspace:{reason}"

        return False, ""

    def is_banned_text(self, text: str) -> tuple[bool, str]:
        """Check text for banned module/import prefixes, PLE slugs, truncation markers, and repo markers."""
        if not text:
            return False, ""
        for pref, pat in self._module_patterns:
            if pat.search(text):
                return True, f"banned_module_prefix:{pref}"
        for slug, pat in self._ple_patterns:
            if pat.search(text):
                return True, f"ple_task_id:{slug}"
        for marker in self.banned_repo_markers:
            if marker in text:
                return True, f"banned_repo_marker:{marker}"
        for marker in self.banned_truncation_markers:
            if marker in text:
                return True, f"banned_truncation_marker:{marker}"
        return False, ""

    def is_banned_code(
        self,
        code: str,
        banned_hashes: dict[str, str] | set[str] | frozenset[str] | None = None,
    ) -> tuple[bool, str]:
        """Check code text for banned markers/prefixes and optional norm_sha256 match."""
        if not code or not code.strip():
            return False, ""
        banned_txt, reason = self.is_banned_text(code)
        if banned_txt:
            return True, reason
        if banned_hashes:
            digest = norm_sha256(code)
            if digest in banned_hashes:
                src = (
                    banned_hashes[digest]
                    if isinstance(banned_hashes, dict)
                    else digest[:12]
                )
                return True, f"quarantined_code_hash:{src}"
        return False, ""

    def collect_quarantined_code_hashes(
        self,
        repo_roots: Iterable[str],
        eval_results_dir: str | None = None,
    ) -> dict[str, str]:
        """Collect {norm_sha256: source_label} for banned .ail files and heldout eval solutions."""
        hashes: dict[str, str] = {}
        seen_eval_dirs: set[str] = set()

        def _scan_eval_dir(ed: str) -> None:
            if not ed or not os.path.isdir(ed):
                return
            real_ed = os.path.realpath(ed)
            if real_ed in seen_eval_dirs:
                return
            seen_eval_dirs.add(real_ed)
            for dp, dirnames, fns in os.walk(ed):
                dirnames[:] = sorted(d for d in dirnames if d not in _WALK_PRUNE_DIRS)
                for fn in sorted(fns):
                    if not fn.endswith(".json") or fn == "summary.json":
                        continue
                    jp = os.path.join(dp, fn)
                    try:
                        with open(jp, encoding="utf-8") as f:
                            row = json.load(f)
                    except (OSError, ValueError):
                        continue
                    if not isinstance(row, dict) or row.get("lang") != "ailang":
                        continue
                    code = row.get("code")
                    if not isinstance(code, str) or not code.strip():
                        continue
                    bid = str(row.get("id") or "")
                    if not self.is_banned_benchmark_id(bid)[0]:
                        continue
                    stripped = strip_comments_and_ws(code)
                    if len(stripped) < 32 or re.fullmatch(r"module[A-Za-z0-9_./-]+", stripped):
                        continue
                    digest = hashlib.sha256(stripped.encode("utf-8")).hexdigest()
                    hashes.setdefault(digest, f"eval_results:{bid}:{_normalize_path(jp)}")

        for root in repo_roots:
            root_exp = os.path.expanduser(str(root))
            if not os.path.exists(root_exp):
                continue
            for dp, dirnames, fns in os.walk(root_exp):
                norm_dp = _normalize_path(dp)
                dirnames[:] = sorted(
                    d
                    for d in dirnames
                    if d not in _WALK_PRUNE_DIRS
                    and not any(
                        frag in f"{norm_dp}/{d}/"
                        for frag in _HASH_SKIP_PATH_FRAGMENTS
                    )
                )
                for fn in sorted(fns):
                    if not fn.endswith(".ail"):
                        continue
                    ap = os.path.join(dp, fn)
                    norm_ap = _normalize_path(ap)
                    rel_ap = _normalize_path(os.path.relpath(ap, root_exp))
                    if any(frag in f"/{rel_ap}/" or frag in norm_ap for frag in _HASH_SKIP_PATH_FRAGMENTS):
                        continue
                    if not (self.is_banned_path(ap)[0] or self.is_banned_path(rel_ap)[0]):
                        continue
                    try:
                        with open(ap, encoding="utf-8") as f:
                            code = f.read()
                    except (OSError, UnicodeDecodeError):
                        continue
                    stripped = strip_comments_and_ws(code)
                    if len(stripped) < 32 or re.fullmatch(r"module[A-Za-z0-9_./-]+", stripped):
                        continue
                    digest = hashlib.sha256(stripped.encode("utf-8")).hexdigest()
                    hashes.setdefault(digest, norm_ap)
            if eval_results_dir is None:
                _scan_eval_dir(os.path.join(root_exp, "eval_results"))

        if eval_results_dir is not None:
            _scan_eval_dir(os.path.expanduser(eval_results_dir))

        return hashes
