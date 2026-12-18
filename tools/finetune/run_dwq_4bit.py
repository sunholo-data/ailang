#!/usr/bin/env python3
"""Calibrated 4-bit Distilled Weight Quantization (DWQ) + speed/loop verifier for AILANG 12B.

Why (Field Note 34 follow-up):
  Naive 4-bit re-quantization (`mlx_lm.fuse` without `--dequantize`) snapped 37% of QLoRA updates
  back to base (`SNR = 0.5`) and caused long-context repetition loops, whereas 8-bit linear fusion
  (`11.41 GiB`) eliminated loops at `33.8 tok/s`.
  DWQ (`mlx_lm.quant.dwq.dwq_quantize`) optimizes the 4-bit `scales` and `biases` directly by
  minimizing KL divergence against the BF16 fused teacher's logits on our AILANG + Motoko/pi
  calibration sequences (`mix-pilot7-g2d`, zero held-out leakage), unlocking pure 4-bit (`~7.0 GiB`)
  bandwidth (`~55 tok/s` single-stream, `+72%` over 8-bit) without re-quantization loops.
"""
import argparse
import copy
import json
import os
import random
import sys
import time
from pathlib import Path

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import preserve_multimodal  # noqa: E402
import train2  # noqa: E402


def load_calibration_pairs(jsonl_path: str, tok, num_samples: int, max_seq_length: int, seed: int) -> list[tuple[list[int], int]]:
    rnd = random.Random(seed)
    rows = []
    with open(os.path.expanduser(jsonl_path), encoding="utf-8") as f:
        for ln in f:
            if ln.strip():
                rows.append(json.loads(ln))
    rnd.shuffle(rows)

    pairs: list[tuple[list[int], int]] = []
    for idx, item in enumerate(rows):
        if len(pairs) >= num_samples:
            break
        toks = train2._render(tok, item["messages"], item.get("tools"))
        if len(toks) < 64:
            continue
        if len(toks) <= max_seq_length:
            window = toks
        elif idx % 2 == 0:
            # Tail window: active <|channel>thought, <|tool_call>, and AILANG code tokens
            window = toks[-max_seq_length:]
        else:
            # Head window: system prompt + tool declarations + user task prefill
            window = toks[:max_seq_length]
        pairs.append((window, 0))
    return pairs


def has_repetition_loop(text: str, ngram_chars: int = 80, max_repeats: int = 4) -> bool:
    if len(text) < ngram_chars * max_repeats:
        return False
    for step in range(0, len(text) - ngram_chars, 40):
        chunk = text[step : step + ngram_chars]
        if chunk.strip() and text.count(chunk) >= max_repeats:
            return True
    return False


def benchmark_mlx_model(model_dir: str, prompt_file: str, max_tokens: int = 900) -> dict:
    import mlx.core as mx
    from mlx_lm import load, stream_generate
    from mlx_lm.sample_utils import make_sampler

    model, tok = load(os.path.expanduser(model_dir))
    train2.ensure_thinking_chat_template(tok)
    with open(os.path.expanduser(prompt_file), encoding="utf-8") as f:
        compact_p = f.read().strip()

    bst_task = (
        f"{compact_p}\n\n## Task\n\n"
        "Write a complete AILANG module `bst_ops` implementing a purely functional integer Binary Search Tree "
        "(`Empty | Node(Tree, int, Tree)`) with `insert`, `contains`, `inorder`, `treeHeight`, `treeSum`, "
        "and `export func main() -> () ! {IO}` printing tests for inserting `[50, 30, 70, 20, 40, 60, 80]`."
    )
    prompt_ids = tok.apply_chat_template(
        [{"role": "user", "content": bst_task}],
        tokenize=True,
        add_generation_prompt=True,
        enable_thinking=True,
    )

    out_pieces = []
    gen_tps = 0.0
    prompt_tps = 0.0
    gen_tokens = 0
    prompt_tokens = 0
    peak_mem_gb = 0.0
    t0 = time.perf_counter()
    sampler = make_sampler(temp=0.0)
    for resp in stream_generate(model, tok, prompt=prompt_ids, max_tokens=max_tokens, sampler=sampler):
        out_pieces.append(resp.text)
        gen_tps = float(resp.generation_tps)
        prompt_tps = float(resp.prompt_tps)
        gen_tokens = int(resp.generation_tokens)
        prompt_tokens = int(resp.prompt_tokens)
        peak_mem_gb = float(resp.peak_memory)
    wall_s = time.perf_counter() - t0
    full_text = "".join(out_pieces)
    looped = has_repetition_loop(full_text)
    hit_eos = gen_tokens < max_tokens
    mx.clear_cache()
    return {
        "model_dir": os.path.expanduser(model_dir),
        "prompt_tokens": prompt_tokens,
        "generation_tokens": gen_tokens,
        "prompt_tps": round(prompt_tps, 2),
        "generation_tps": round(gen_tps, 2),
        "wall_sec": round(wall_s, 2),
        "peak_memory_gb": round(peak_mem_gb, 2),
        "hit_eos": hit_eos,
        "has_repetition_loop": looped,
        "has_module_decl": "module bst_ops" in full_text,
        "output_preview_tail": full_text[-320:],
    }


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--bf16-model", required=True, help="Fused BF16 teacher checkpoint directory")
    ap.add_argument("--base-multimodal", required=True, help="Base unified checkpoint for multimodal splicing")
    ap.add_argument("--mix-dir", required=True, help="Directory with train.jsonl and valid.jsonl (0 held-out leakage)")
    ap.add_argument("--out-dir", required=True, help="Output directory for calibrated 4-bit MLX checkpoint")
    ap.add_argument("--prompt-file", default=os.path.expanduser("~/models/finetune/evalroot/prompts/ft-compact-v1.md"))
    ap.add_argument("--bits", type=int, default=4)
    ap.add_argument("--group-size", type=int, default=64)
    ap.add_argument("--num-samples", type=int, default=64)
    ap.add_argument("--num-valid", type=int, default=16)
    ap.add_argument("--max-seq-length", type=int, default=1025)
    ap.add_argument("--batch-size", type=int, default=4)
    ap.add_argument("--lr", type=float, default=1.0e-5)
    ap.add_argument("--seed", type=int, default=29)
    ap.add_argument("--bench-only", action="store_true")
    a = ap.parse_args(argv)

    out_dir = Path(os.path.expanduser(a.out_dir))
    if not a.bench_only:
        import subprocess
        import mlx.core as mx
        import mlx.optimizers as optimizers
        import numpy as np
        from mlx_lm.quant.dwq import dwq_quantize
        from mlx_lm.tuner.trainer import grad_checkpoint
        from mlx_lm.utils import load, load_tokenizer, maybe_set_recommended_wired_limit, quantize_model, save

        import shutil
        import urllib.request

        # Free ANY Ollama-resident LLM VRAM via leased POST /api/generate keep_alive=0
        # (bare `ollama stop` lacks X-Rig-Lease, so rig-gate 423s it while we hold rig.lock!)
        try:
            lease = os.environ.get("AILANG_RIG_LEASE", "").strip()
            hdrs = {"Content-Type": "application/json"}
            if lease and lease != "none":
                hdrs["X-Rig-Lease"] = lease
            with urllib.request.urlopen("http://127.0.0.1:11434/api/ps", timeout=5) as r_ps:
                ps_models = json.loads(r_ps.read().decode("utf-8")).get("models", [])
            for m_entry in ps_models:
                m_name = str(m_entry.get("name") or m_entry.get("model") or "")
                if m_name and "embed" not in m_name.lower():
                    req_u = urllib.request.Request(
                        "http://127.0.0.1:11434/api/generate",
                        data=json.dumps({"model": m_name, "keep_alive": 0}).encode("utf-8"),
                        headers=hdrs,
                    )
                    urllib.request.urlopen(req_u, timeout=15).read()
                    print(f"[dwq] unloaded resident Ollama model: {m_name}", flush=True)
        except Exception as exc:
            print(f"[dwq] note: ollama unload skipped ({exc})", flush=True)

        np.random.seed(a.seed)
        mx.random.seed(a.seed)
        maybe_set_recommended_wired_limit()

        bf16_dir = os.path.expanduser(a.bf16_model)
        tok = load_tokenizer(bf16_dir)
        train2.ensure_thinking_chat_template(tok)

        train_data = load_calibration_pairs(
            os.path.join(os.path.expanduser(a.mix_dir), "train.jsonl"),
            tok,
            num_samples=a.num_samples,
            max_seq_length=a.max_seq_length,
            seed=a.seed,
        )
        valid_data = load_calibration_pairs(
            os.path.join(os.path.expanduser(a.mix_dir), "valid.jsonl"),
            tok,
            num_samples=a.num_valid,
            max_seq_length=a.max_seq_length,
            seed=a.seed + 1,
        )
        print(f"[dwq] loaded {len(train_data)} train + {len(valid_data)} valid calibration windows (max_seq={a.max_seq_length})", flush=True)

        target_dir = out_dir.parent / f".dwq_targets_{out_dir.name}_bs{a.batch_size}_n{a.num_samples}"
        t0 = time.perf_counter()
        from mlx_lm.tuner.trainer import iterate_batches

        need_valid = not all((target_dir / "valid" / f"{i:010d}.safetensors").exists() for i in range(len(valid_data) // a.batch_size))
        need_train = not all((target_dir / "train" / f"{i:010d}.safetensors").exists() for i in range(len(train_data) // a.batch_size))
        if need_valid or need_train:
            teacher, _, _ = load(bf16_dir, return_config=True, lazy=False)
            teacher.freeze()
            teacher.eval()

            def dump_topk(data, split_name: str):
                split_p = target_dir / split_name
                split_p.mkdir(parents=True, exist_ok=True)
                n_done = 0
                for idx_b, (batch, _) in enumerate(iterate_batches(data, a.batch_size, a.max_seq_length, seed=a.seed)):
                    fp = split_p / f"{idx_b:010d}.safetensors"
                    if fp.exists():
                        n_done += 1
                        continue
                    x = batch[:, :-1]
                    logits = mx.stop_gradient(teacher(x), stream=mx.cpu)
                    mx.eval(logits)
                    top_idx = mx.argpartition(logits, kth=-1024, axis=-1)[..., -1024:]
                    top_logits = mx.take_along_axis(logits, top_idx, axis=-1)
                    mx.eval(top_logits, top_idx)
                    mx.save_safetensors(str(fp), {"logits": top_logits, "indices": top_idx})
                    del x, logits, top_idx, top_logits
                    n_done += 1
                    if n_done % 2 == 0:
                        mx.clear_cache()
                print(f"[dwq] saved {n_done} top-1024 target files for {split_name} -> {split_p}", flush=True)

            dump_topk(valid_data, "valid")
            dump_topk(train_data, "train")
            del teacher
            mx.clear_cache()

        student, _, s_cfg = load(bf16_dir, return_config=True, lazy=False)
        _, q_config = quantize_model(student, copy.deepcopy(s_cfg), group_size=a.group_size, bits=a.bits)
        student.freeze()
        for li, layer in enumerate(student.layers):
            if li % 2 == 0:
                grad_checkpoint(layer)

        def target_fn(_batch, idx, split="train"):
            t = mx.load(str(target_dir / split / f"{idx:010d}.safetensors"))
            return t["logits"], t["indices"]

        opt = optimizers.Adam(learning_rate=a.lr, bias_correction=True)
        dwq_quantize(
            student,
            target_fn,
            opt,
            train_data,
            valid_data,
            batch_size=a.batch_size,
            max_seq_length=a.max_seq_length,
            seed=a.seed,
            gradient_checkpoint=False,
        )
        dwq_sec = round(time.perf_counter() - t0, 1)
        out_dir.mkdir(parents=True, exist_ok=True)
        save(str(out_dir), bf16_dir, student, tok, q_config)
        shutil.rmtree(target_dir, ignore_errors=True)
        del student
        mx.clear_cache()

        mm_rep = preserve_multimodal.preserve_multimodal(a.base_multimodal, out_dir)
        print(json.dumps({"dwq_seconds": dwq_sec, "multimodal": mm_rep}), flush=True)

    bench = benchmark_mlx_model(str(out_dir), a.prompt_file)
    report_path = out_dir / "dwq_benchmark.json"
    with open(report_path, "w", encoding="utf-8") as f:
        json.dump(bench, f, indent=2)
    print(json.dumps(bench, indent=2), flush=True)
    if bench["has_repetition_loop"]:
        raise SystemExit("FATAL: DWQ 4-bit checkpoint exhibited repetition loop!")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
