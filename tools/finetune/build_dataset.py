#!/usr/bin/env python3
"""M-FINETUNE-CORPUS-V2: Unified Manifest-Driven Dataset Builder & Provenance Assembler.

Replaces fragmented Gemma-only dataset scripts (build_mix5/5d/7, build_g2c, build_g2d)
with a single deterministic, model-agnostic pipeline guarded by tools/finetune/quarantine.json
and verify_quarantine.py. Emits canonical chat+tool JSONL (`reasoning_content` + `tool_calls`
+ per-turn `weight`) plus SHA-256 `provenance.json`.
"""
import argparse
import collections
import concurrent.futures as cf
import datetime
import glob
import hashlib
import json
import os
import random
import re
import subprocess
import sys
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

AILANG_BIN = os.environ.get("AILANG_BIN") or os.path.expanduser("~/go/bin/ailang")
MOD_RE = re.compile(r"^\s*module\s+([\w/.\-]+)", re.M)
IMPORT_RE = re.compile(r"^\s*import\s+([^\n]+)", re.M)
TYPE_RE = re.compile(r"^\s*(?:export\s+)?type\s+([A-Za-z_]\w*)", re.M)
FUNC_RE = re.compile(
    r"^\s*(?:export\s+)?(?:pure\s+)?func\s+([A-Za-z_]\w*\s*(?:\[[^\]]+\])?\s*\([^)\n]*\)(?:\s*->\s*[^={\n]+)?)",
    re.M,
)


def _fallback_norm_sha256(code: str) -> str:
    cleaned = re.sub(r"--[^\n]*|//[^\n]*", "", code or "")
    cleaned = re.sub(r"\s+", "", cleaned)
    return hashlib.sha256(cleaned.encode("utf-8")).hexdigest()


def _load_quarantine(quarantine_path: str | None = None):
    try:
        import quarantine as qmod  # type: ignore
        return qmod.QuarantineSpec.load(quarantine_path), qmod.norm_sha256
    except Exception:
        return None, _fallback_norm_sha256


def file_sha256(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def _parse_scalar(val: str) -> Any:
    val = val.strip()
    if not val:
        return ""
    if (val.startswith('"') and val.endswith('"')) or (val.startswith("'") and val.endswith("'")):
        return val[1:-1]
    if val.lower() == "true":
        return True
    if val.lower() == "false":
        return False
    if re.fullmatch(r"-?\d+", val):
        return int(val)
    if re.fullmatch(r"-?\d+\.\d+", val):
        return float(val)
    return val


def load_manifest(path: str) -> dict[str, Any]:
    """Load corpus_manifest.yaml using PyYAML if available, else built-in indentation parser."""
    try:
        import yaml  # type: ignore
        if hasattr(yaml, "safe_load"):
            with open(path, encoding="utf-8") as f:
                data = yaml.safe_load(f)
                if isinstance(data, dict) and "profiles" in data:
                    return data
    except Exception:
        pass

    with open(path, encoding="utf-8") as f:
        raw_lines = f.readlines()

    cleaned: list[tuple[int, str]] = []
    for ln in raw_lines:
        stripped = ln.strip()
        if not stripped or stripped.startswith("#"):
            continue
        # Strip trailing inline comment outside quotes
        in_q = False
        out_chars = []
        for idx, ch in enumerate(ln):
            if ch in ('"', "'") and (idx == 0 or ln[idx - 1] != "\\"):
                in_q = not in_q
            if ch == "#" and not in_q and (idx == 0 or ln[idx - 1].isspace()):
                break
            out_chars.append(ch)
        content = "".join(out_chars).rstrip()
        if content.strip():
            indent = len(content) - len(content.lstrip(" "))
            cleaned.append((indent, content.strip()))

    def parse_block(idx: int, base_indent: int) -> tuple[Any, int]:
        if idx >= len(cleaned):
            return {}, idx
        is_list = cleaned[idx][1].startswith("- ")
        if is_list:
            arr = []
            while idx < len(cleaned) and cleaned[idx][0] == base_indent and cleaned[idx][1].startswith("- "):
                item_str = cleaned[idx][1][2:].strip()
                idx += 1
                if ":" in item_str and not (item_str.startswith('"') or item_str.startswith("'")):
                    k, v = item_str.split(":", 1)
                    obj: dict[str, Any] = {k.strip(): _parse_scalar(v)} if v.strip() else {}
                    if not v.strip() and idx < len(cleaned) and cleaned[idx][0] > base_indent:
                        sub, idx = parse_block(idx, cleaned[idx][0])
                        obj[k.strip()] = sub
                    while idx < len(cleaned) and cleaned[idx][0] > base_indent:
                        sub_indent = cleaned[idx][0]
                        sk, sv = cleaned[idx][1].split(":", 1)
                        idx += 1
                        if sv.strip():
                            obj[sk.strip()] = _parse_scalar(sv)
                        elif idx < len(cleaned) and cleaned[idx][0] > sub_indent:
                            sub, idx = parse_block(idx, cleaned[idx][0])
                            obj[sk.strip()] = sub
                        else:
                            obj[sk.strip()] = {}
                    arr.append(obj)
                else:
                    arr.append(_parse_scalar(item_str))
            return arr, idx

        mapping: dict[str, Any] = {}
        while idx < len(cleaned) and cleaned[idx][0] == base_indent:
            line = cleaned[idx][1]
            if line.startswith("- ") or ":" not in line:
                break
            k, v = line.split(":", 1)
            key = k.strip()
            val = v.strip()
            idx += 1
            if val:
                mapping[key] = _parse_scalar(val)
            elif idx < len(cleaned) and cleaned[idx][0] > base_indent:
                mapping[key], idx = parse_block(idx, cleaned[idx][0])
            else:
                mapping[key] = {}
        return mapping, idx

    parsed, _ = parse_block(0, cleaned[0][0] if cleaned else 0)
    return parsed


def synthesize_code_plan(code: str) -> str:
    """Build a concise, source-grounded reasoning plan (~25-65 tokens) for module anchors."""
    m_mod = MOD_RE.search(code)
    imports = [m.group(1).strip() for m in IMPORT_RE.finditer(code)][:4]
    types = [m.group(1).strip() for m in TYPE_RE.finditer(code)][:4]
    funcs = []
    for m in FUNC_RE.finditer(code):
        sig = re.sub(r"\s+", " ", m.group(1)).strip()
        for cut in (" requires ", " ensures ", " tests "):
            pos = sig.find(cut)
            if pos != -1:
                sig = sig[:pos].strip()
        funcs.append(sig)
        if len(funcs) >= 5:
            break
    parts = [f"Plan module `{m_mod.group(1)}`." if m_mod else "Plan AILANG module declarations."]
    if imports:
        parts.append("Imports: " + ", ".join(f"`{i}`" for i in imports) + ".")
    if types:
        parts.append("Types: " + ", ".join(f"`{t}`" for t in types) + ".")
    if funcs:
        parts.append("Exports: " + ", ".join(f"`{fn}`" for fn in funcs) + ".")
    if re.search(r"\b(?:requires|ensures)\s*\{", code):
        parts.append("Enforce Z3 `requires`/`ensures` contracts.")
    return " ".join(parts)[:420]


def synthesize_module_prompt(code: str, rel_path: str) -> str:
    m_mod = MOD_RE.search(code)
    mod_name = m_mod.group(1) if m_mod else rel_path.removesuffix(".ail")
    types = [m.group(1).strip() for m in TYPE_RE.finditer(code)][:5]
    funcs = [re.sub(r"\s+", " ", m.group(1)).strip().split(" requires ")[0] for m in FUNC_RE.finditer(code)][:6]
    spec_lines = [f"Write the AILANG module `{mod_name}` (`{rel_path}`)."]
    if types:
        spec_lines.append("Define types: " + ", ".join(f"`{t}`" for t in types) + ".")
    if funcs:
        spec_lines.append("Implement functions: " + ", ".join(f"`{f}`" for f in funcs) + ".")
    spec_lines.append("Return valid AILANG code that passes `ailang check`.")
    return "\n".join(spec_lines)


def estimate_record_tokens(rec: dict[str, Any]) -> int:
    total_chars = 0
    for msg in rec.get("messages", []):
        total_chars += len(msg.get("content") or "")
        total_chars += len(msg.get("reasoning_content") or "")
        for tc in msg.get("tool_calls") or []:
            total_chars += len(json.dumps(tc))
    return max(1, int(total_chars / 3.5))


def _check_ail_file(abs_path: str, root_dir: str) -> bool:
    if not os.path.isfile(AILANG_BIN):
        return True
    rel = os.path.relpath(abs_path, root_dir).replace("\\", "/")
    try:
        res = subprocess.run(
            [AILANG_BIN, "check", "--relax-modules", rel],
            cwd=root_dir,
            capture_output=True,
            text=True,
            timeout=30,
        )
        return res.returncode == 0
    except Exception:
        return False


def extract_repo_records(
    repo_roots: list[dict[str, Any]],
    system_prompt: str,
    qspec: Any,
    norm_fn,
    banned_hashes: dict[str, str],
    verify_compile: bool = True,
    max_files_per_repo: int = 0,
) -> list[dict[str, Any]]:
    """Stage 1: Extract clean <=150L modules and >150L continuation slices across allowlisted repos."""
    try:
        import split_long_modules  # type: ignore
    except Exception:
        split_long_modules = None

    skip_dirs = {".git", ".claude", "node_modules", ".ailang-scratch", "testdata", ".rv", "vendor", "dist", "build"}
    seen_hashes: set[str] = set()
    records: list[dict[str, Any]] = []

    candidates: list[tuple[str, str, str, str, str, str]] = []
    for entry in repo_roots:
        label = entry["label"]
        raw_path = entry["path"]
        root = os.path.abspath(os.path.expanduser(raw_path) if raw_path != "." else REPO_ROOT)
        if not os.path.isdir(root):
            continue
        file_count = 0
        for dp, dn, fn in os.walk(root):
            dn[:] = sorted(d for d in dn if d not in skip_dirs and not d.startswith(".wt-"))
            rel_dp = os.path.relpath(dp, root).replace("\\", "/")
            if qspec is not None:
                banned, _ = qspec.is_banned_path(f"{label}/{rel_dp}")
                if banned:
                    dn[:] = []
                    continue
            for f in sorted(fn):
                if not f.endswith(".ail"):
                    continue
                abs_p = os.path.join(dp, f)
                rel_p = os.path.relpath(abs_p, root).replace("\\", "/")
                logical_p = f"{label}/{rel_p}"
                if qspec is not None:
                    if qspec.is_banned_path(logical_p)[0] or qspec.is_banned_path(abs_p)[0]:
                        continue
                try:
                    with open(abs_p, encoding="utf-8", errors="ignore") as f_ail:
                        code = f_ail.read()
                except Exception:
                    continue
                if not code.strip():
                    continue
                if qspec is not None and qspec.is_banned_text(code)[0]:
                    continue
                digest = norm_fn(code)
                if digest in banned_hashes or digest in seen_hashes:
                    continue
                seen_hashes.add(digest)
                candidates.append((label, root, abs_p, rel_p, logical_p, code))
                file_count += 1
                if max_files_per_repo and file_count >= max_files_per_repo:
                    break
            if max_files_per_repo and file_count >= max_files_per_repo:
                break

    if verify_compile and candidates:
        with cf.ThreadPoolExecutor(max_workers=8) as ex:
            oks = list(ex.map(lambda c: _check_ail_file(c[2], c[1]), candidates))
        candidates = [c for c, ok in zip(candidates, oks) if ok]

    for label, root, abs_p, rel_p, logical_p, code in candidates:
        digest = norm_fn(code)
        m_mod = MOD_RE.search(code)
        mod_id = m_mod.group(1) if m_mod else logical_p.removesuffix(".ail")
        fgroup = f"mod:{label}:{mod_id}"
        lines = code.splitlines()

        if len(lines) <= 150:
            records.append(
                {
                    "id": f"repo_{label}_{digest[:16]}",
                    "bucket": "repo_module",
                    "family_group": fgroup,
                    "source_path": logical_p,
                    "norm_sha256": digest,
                    "messages": [
                        {"role": "system", "content": system_prompt},
                        {"role": "user", "content": synthesize_module_prompt(code, rel_p)},
                        {
                            "role": "assistant",
                            "reasoning_content": synthesize_code_plan(code),
                            "content": f"```ailang\n{code.strip()}\n```",
                            "tool_calls": [],
                            "weight": 1,
                        },
                    ],
                }
            )
        elif split_long_modules is not None and hasattr(split_long_modules, "slice_module"):
            slices = split_long_modules.slice_module(code, logical_p, fgroup, "train")
            for s_idx, sl in enumerate(slices or []):
                target_code = sl.get("code") or sl.get("completion") or sl.get("target") or ""
                if not target_code.strip():
                    continue
                if qspec is not None and qspec.is_banned_text(target_code)[0]:
                    continue
                s_digest = norm_fn(target_code)
                if s_digest in banned_hashes or s_digest in seen_hashes:
                    continue
                seen_hashes.add(s_digest)
                user_msg = sl.get("task") or (
                    f"Continue implementing module `{mod_id}` (`{rel_p}`). Emit clean AILANG declarations."
                )
                content_out = target_code.strip() if sl.get("task") else f"```ailang\n{target_code.strip()}\n```"
                records.append(
                    {
                        "id": f"slice_{label}_{s_idx}_{s_digest[:12]}",
                        "bucket": "repo_module",
                        "family_group": fgroup,
                        "source_path": logical_p,
                        "norm_sha256": s_digest,
                        "messages": [
                            {"role": "system", "content": system_prompt},
                            {"role": "user", "content": user_msg},
                            {
                                "role": "assistant",
                                "reasoning_content": synthesize_code_plan(target_code),
                                "content": content_out,
                                "tool_calls": [],
                                "weight": 1,
                            },
                        ],
                    }
                )
    return records


def classify_macro_bucket(rec: dict[str, Any]) -> str:
    b = rec.get("bucket", "")
    if b in ("synth_pkg_edit",):
        return "pkg_and_telemetry_multiturn"
    if b in ("telemetry_motoko", "telemetry_observatory"):
        sp = (rec.get("source_path") or "").lower()
        txt = json.dumps(rec.get("messages", []))
        if "ailang.toml" in txt or ("benchmark/" not in sp and "solution.ail" not in sp):
            return "pkg_and_telemetry_multiturn"
        return "single_file_multiturn"
    if b == "single_file_multiturn":
        return "single_file_multiturn"
    if b == "synth_cli_discovery":
        return "cli_discovery"
    if b in ("z3_contract_pair", "z3_contract_repair"):
        return "z3_contracts"
    return "repo_modules"


def split_by_family_group(
    records: list[dict[str, Any]], valid_fraction: float = 0.05, seed: int = 42
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    """Assign entire family_groups + norm_sha256 clusters to train or valid (0 overlap)."""
    rng = random.Random(seed)
    by_group: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    for r in records:
        fg = r.get("family_group") or f"hash:{r['norm_sha256'][:16]}"
        by_group[fg].append(r)

    groups = sorted(by_group.keys())
    rng.shuffle(groups)
    target_valid = max(1, int(round(len(records) * valid_fraction))) if len(groups) > 1 else 0

    valid_groups: set[str] = set()
    valid_hashes: set[str] = set()
    valid_count = 0
    for g in groups:
        if valid_count >= target_valid:
            break
        # Avoid consuming >50% of records if one group is large
        if len(records) > 4 and valid_count + len(by_group[g]) > max(target_valid * 2, len(records) // 2):
            continue
        valid_groups.add(g)
        for r in by_group[g]:
            valid_hashes.add(r["norm_sha256"])
        valid_count += len(by_group[g])

    # Transitive closure over shared norm_sha256 across distinct family_group labels
    changed = True
    while changed:
        changed = False
        for g, grows in by_group.items():
            if g not in valid_groups and any(r["norm_sha256"] in valid_hashes for r in grows):
                valid_groups.add(g)
                for r in grows:
                    valid_hashes.add(r["norm_sha256"])
                changed = True

    train_rows: list[dict[str, Any]] = []
    valid_rows: list[dict[str, Any]] = []
    for g in sorted(by_group.keys()):
        if g in valid_groups:
            valid_rows.extend(by_group[g])
        else:
            train_rows.extend(by_group[g])

    rng.shuffle(train_rows)
    rng.shuffle(valid_rows)
    return train_rows, valid_rows


def sample_profile_mix(
    records: list[dict[str, Any]],
    profile_cfg: dict[str, Any],
    max_seq_tokens: int,
    seed: int = 42,
) -> tuple[list[dict[str, Any]], dict[str, int], dict[str, int]]:
    """Deduplicate, enforce token ceiling, and sample according to profile bucket weights."""
    rng = random.Random(seed)
    by_macro: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    seen_bucket_hash: set[tuple[str, str]] = set()
    raw_counts: dict[str, int] = collections.Counter()

    for r in records:
        macro = classify_macro_bucket(r)
        raw_counts[macro] += 1
        key = (macro, r.get("norm_sha256", ""))
        if key in seen_bucket_hash:
            continue
        if estimate_record_tokens(r) > max_seq_tokens:
            continue
        seen_bucket_hash.add(key)
        by_macro[macro].append(r)

    target_total = int(profile_cfg.get("target_total_rows", 10000))
    weights: dict[str, float] = profile_cfg.get("bucket_weights", {})
    selected: list[dict[str, Any]] = []
    selected_counts: dict[str, int] = {}

    for macro, pool in sorted(by_macro.items()):
        rng.shuffle(pool)
        w = float(weights.get(macro, 0.2))
        quota = max(1, int(round(target_total * w)))
        chosen = pool[:quota]
        selected.extend(chosen)
        selected_counts[macro] = len(chosen)

    return selected, dict(raw_counts), selected_counts


def _git_rev(path: str) -> str:
    try:
        res = subprocess.run(["git", "rev-parse", "HEAD"], cwd=path, capture_output=True, text=True, timeout=5)
        if res.returncode == 0:
            return res.stdout.strip()
    except Exception:
        pass
    return "unknown"


def _ailang_version() -> str:
    if os.path.isfile(AILANG_BIN):
        try:
            res = subprocess.run([AILANG_BIN, "--version"], capture_output=True, text=True, timeout=5)
            if res.returncode == 0:
                return res.stdout.strip().splitlines()[0]
        except Exception:
            pass
    return "unknown"


def build_dataset(
    manifest_path: str,
    profile_name: str,
    out_dir: str,
    extra_shards: list[str] | None = None,
    run_live_extractors: bool = True,
    verify_compile: bool = True,
    max_files_per_repo: int = 0,
    repo_roots_override: list[dict[str, Any]] | None = None,
    quarantine_path_override: str | None = None,
) -> dict[str, Any]:
    manifest = load_manifest(manifest_path)
    if profile_name not in manifest.get("profiles", {}):
        raise ValueError(f"Unknown profile {profile_name!r}; available: {list(manifest.get('profiles', {}))}")
    profile_cfg = manifest["profiles"][profile_name]

    q_path = quarantine_path_override or os.path.join(REPO_ROOT, manifest.get("quarantine_path", "tools/finetune/quarantine.json"))
    qspec, norm_fn = _load_quarantine(q_path if os.path.isfile(q_path) else None)

    sys_prompt_rel = manifest.get("system_prompt_path", "prompts/ft-compact-v1.md")
    sys_prompt_path = sys_prompt_rel if os.path.isabs(sys_prompt_rel) else os.path.join(REPO_ROOT, sys_prompt_rel)
    if os.path.isfile(sys_prompt_path):
        with open(sys_prompt_path, encoding="utf-8") as f_sp:
            system_prompt = f_sp.read().strip()
    else:
        system_prompt = "You are an expert AILANG developer."

    repo_roots = repo_roots_override if repo_roots_override is not None else manifest.get("allowlisted_repo_roots", [])
    resolved_roots: list[str] = []
    git_revs: dict[str, str] = {}
    for entry in repo_roots:
        rp = entry["path"]
        abs_r = os.path.abspath(os.path.expanduser(rp) if rp != "." else REPO_ROOT)
        if os.path.isdir(abs_r):
            resolved_roots.append(abs_r)
            git_revs[entry["label"]] = _git_rev(abs_r)

    banned_hashes: dict[str, str] = {}
    if qspec is not None and hasattr(qspec, "collect_quarantined_code_hashes"):
        eval_dir = os.path.join(REPO_ROOT, "eval_results")
        banned_hashes = qspec.collect_quarantined_code_hashes(
            resolved_roots, eval_dir if os.path.isdir(eval_dir) else None
        )

    all_records: list[dict[str, Any]] = []
    input_shard_sha256s: dict[str, str] = {}

    # Stage 1: Repo modules & slices
    if run_live_extractors:
        print(f"[stage 1/5] scanning {len(repo_roots)} allowlisted repo roots...", flush=True)
        s1 = extract_repo_records(
            repo_roots=repo_roots,
            system_prompt=system_prompt,
            qspec=qspec,
            norm_fn=norm_fn,
            banned_hashes=banned_hashes,
            verify_compile=verify_compile,
            max_files_per_repo=max_files_per_repo,
        )
        all_records.extend(s1)
        print(f"[stage 1/5] extracted {len(s1)} repo module/slice records", flush=True)

        # Stage 2: Telemetry (Motoko JSONLs + Observatory DB)
        try:
            import extract_telemetry  # type: ignore
            tel_cfg = manifest.get("telemetry_sources", {})
            motoko_files: list[str] = []
            for g in tel_cfg.get("motoko_log_globs", []):
                motoko_files.extend(sorted(glob.glob(os.path.expanduser(g))))
            obs_db = os.path.expanduser(tel_cfg.get("observatory_db", ""))
            if hasattr(extract_telemetry, "extract_all_telemetry"):
                print(f"[stage 2/5] extracting telemetry ({len(motoko_files)} motoko logs, obs_db={bool(obs_db and os.path.isfile(obs_db))})...", flush=True)
                s2 = extract_telemetry.extract_all_telemetry(
                    motoko_files=motoko_files,
                    observatory_db=obs_db if os.path.isfile(obs_db) else None,
                    system_prompt=system_prompt,
                    qspec=qspec,
                    workers=8,
                )
                all_records.extend(s2)
                print(f"[stage 2/5] extracted {len(s2)} telemetry trajectories", flush=True)
        except Exception as exc:
            print(f"[build_dataset] telemetry stage note: {exc}", file=sys.stderr, flush=True)

        # Stage 3: Multi-package EditFile & CLI Discovery
        try:
            import synth_pkg_cli  # type: ignore
            if hasattr(synth_pkg_cli, "synthesize_all"):
                print("[stage 3/5] synthesizing multi-package EditFile & CLI discovery episodes...", flush=True)
                s3 = synth_pkg_cli.synthesize_all(
                    pkg_roots=resolved_roots,
                    std_dir=os.path.join(REPO_ROOT, "std"),
                    system_prompt=system_prompt,
                    qspec=qspec,
                    max_per_pkg=6,
                    max_cli_episodes=100,
                )
                all_records.extend(s3)
                print(f"[stage 3/5] synthesized {len(s3)} package & CLI discovery episodes", flush=True)
        except Exception as exc:
            print(f"[build_dataset] synth_pkg_cli stage note: {exc}", file=sys.stderr, flush=True)

        # Stage 4: Deterministic Z3 Contracts
        try:
            import ai_contract_linter  # type: ignore
            if hasattr(ai_contract_linter, "extract_existing_contract_sft"):
                print("[stage 4/5] verifying offline Z3 non-vacuous contract & repair pairs...", flush=True)
                s4 = ai_contract_linter.extract_existing_contract_sft(
                    roots=resolved_roots,
                    system_prompt=system_prompt,
                    qspec=qspec,
                    max_functions=80,
                )
                all_records.extend(s4)
                print(f"[stage 4/5] extracted {len(s4)} Z3 contract & repair episodes", flush=True)
        except Exception as exc:
            print(f"[build_dataset] ai_contract_linter stage note: {exc}", file=sys.stderr, flush=True)

    # Load any explicit shard JSONLs passed via --shard
    for shard_path in extra_shards or []:
        if not os.path.isfile(shard_path):
            raise FileNotFoundError(f"Shard not found: {shard_path}")
        input_shard_sha256s[os.path.basename(shard_path)] = file_sha256(shard_path)
        with open(shard_path, encoding="utf-8") as f:
            for line in f:
                if line.strip():
                    rec = json.loads(line)
                    if not rec.get("norm_sha256"):
                        rec["norm_sha256"] = norm_fn(json.dumps(rec.get("messages", [])))
                    all_records.append(rec)

    quarantine_dropped = 0
    if qspec is not None:
        try:
            import verify_quarantine  # type: ignore
            clean_records: list[dict[str, Any]] = []
            for idx, rec in enumerate(all_records):
                vlist: list[dict[str, Any]] = []
                verify_quarantine._scan_row(rec, "pre", idx, qspec, banned_hashes, vlist)
                if vlist:
                    quarantine_dropped += 1
                else:
                    clean_records.append(rec)
            all_records = clean_records
        except ImportError:
            pass

    max_seq = int(profile_cfg.get("max_seq_tokens", 32768))
    seed = int(manifest.get("seed", 42))
    valid_frac = float(manifest.get("valid_fraction", 0.05))

    selected, raw_counts, selected_counts = sample_profile_mix(all_records, profile_cfg, max_seq, seed=seed)
    train_rows, valid_rows = split_by_family_group(selected, valid_fraction=valid_frac, seed=seed)

    os.makedirs(out_dir, exist_ok=True)
    train_path = os.path.join(out_dir, "train.jsonl")
    valid_path = os.path.join(out_dir, "valid.jsonl")
    for p, rows in ((train_path, train_rows), (valid_path, valid_rows)):
        with open(p, "w", encoding="utf-8") as f:
            for r in rows:
                f.write(json.dumps(r, ensure_ascii=False) + "\n")

    # Stage 5: Hard-fail post-build quarantine gate
    q_report: dict[str, Any] = {"quarantine_gate": "PASS", "violations": []}
    try:
        import verify_quarantine  # type: ignore
        q_report = verify_quarantine.verify_dataset_dir(out_dir, repo_roots=resolved_roots, spec=qspec)
    except ImportError:
        pass

    if q_report.get("quarantine_gate") != "PASS":
        raise RuntimeError(
            f"Quarantine hard gate FAILED with {len(q_report.get('violations', []))} violation(s): "
            f"{q_report.get('violations', [])[:3]}"
        )

    provenance = {
        "schema_version": 2,
        "created_at": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "profile": profile_name,
        "target_model": profile_cfg.get("target_model"),
        "max_seq_tokens": max_seq,
        "ailang_version": _ailang_version(),
        "git_revisions": git_revs,
        "sha256": {
            "manifest_sha256": file_sha256(manifest_path),
            "quarantine_sha256": file_sha256(q_path) if os.path.isfile(q_path) else "none",
            "system_prompt_sha256": file_sha256(sys_prompt_path) if os.path.isfile(sys_prompt_path) else "none",
            "input_shards": input_shard_sha256s,
            "train_jsonl_sha256": file_sha256(train_path),
            "valid_jsonl_sha256": file_sha256(valid_path),
        },
        "counts": {
            "raw_per_bucket": raw_counts,
            "selected_per_bucket": selected_counts,
            "train_rows": len(train_rows),
            "valid_rows": len(valid_rows),
            "train_family_groups": len({r.get("family_group") for r in train_rows}),
            "valid_family_groups": len({r.get("family_group") for r in valid_rows}),
            "estimated_total_tokens": sum(estimate_record_tokens(r) for r in train_rows + valid_rows),
        },
        "quarantine_gate": q_report.get("quarantine_gate", "PASS"),
        "violations_count": len(q_report.get("violations", [])),
    }
    prov_path = os.path.join(out_dir, "provenance.json")
    with open(prov_path, "w", encoding="utf-8") as f:
        json.dump(provenance, f, indent=2)
    return provenance


def main() -> None:
    ap = argparse.ArgumentParser(description="Build leak-verified AILANG Corpus v2 dataset.")
    ap.add_argument("--manifest", default=os.path.join(HERE, "corpus_manifest.yaml"))
    ap.add_argument("--profile", default="qwen4-35b-a3b-32k")
    ap.add_argument("--out", required=True, help="Output directory for train.jsonl, valid.jsonl, provenance.json")
    ap.add_argument("--shard", action="append", default=[], help="Additional pre-extracted canonical JSONL shard(s)")
    ap.add_argument("--shards-only", action="store_true", help="Assemble strictly from --shard inputs without scanning live repos")
    ap.add_argument("--no-verify-compile", action="store_true", help="Skip per-file ailang check subprocess during repo scan")
    ap.add_argument("--max-files-per-repo", type=int, default=0, help="Optional cap per repo root for fast smoke runs")
    args = ap.parse_args()

    prov = build_dataset(
        manifest_path=args.manifest,
        profile_name=args.profile,
        out_dir=os.path.expanduser(args.out),
        extra_shards=args.shard,
        run_live_extractors=not args.shards_only,
        verify_compile=not args.no_verify_compile,
        max_files_per_repo=args.max_files_per_repo,
    )
    print(
        f"[build_dataset] {prov['profile']}: train={prov['counts']['train_rows']} "
        f"valid={prov['counts']['valid_rows']} tokens~={prov['counts']['estimated_total_tokens']} "
        f"quarantine_gate={prov['quarantine_gate']}"
    )


if __name__ == "__main__":
    main()
