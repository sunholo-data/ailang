#!/usr/bin/env python3
"""Splice frozen vision + audio tensors back into an mlx_lm.fuse output directory.

Why (Field Note 22, 2026-11-28):
  `mlx_lm.fuse` instantiates only `language_model.*` (`mlx_lm/models/gemma4.py` skips
  `vision_tower`, `multi_modal_projector`, `audio_tower`, `embed_audio`, `embed_vision`,
  and `vision_embedder`). On `Gemma4UnifiedForConditionalGeneration` (12B), both vision
  and audio are encoder-free projections (`vision_embedder.*`, `embed_vision.*`,
  `embed_audio.*`), untouched by text LoRA adapters. Splicing those dequantized bf16
  tensors + `processor_config.json` into `fused/` before `ollama create` preserves full
  `vision` and `audio` capabilities in Ollama with zero retraining.
"""
import argparse
import json
import os
import shutil
from pathlib import Path

MULTIMODAL_PREFIXES = (
    "vision_embedder.",
    "embed_vision.",
    "embed_audio.",
    "vision_tower.",
    "multi_modal_projector.",
    "audio_tower.",
    "model.vision_embedder.",
    "model.embed_vision.",
    "model.embed_audio.",
    "model.vision_tower.",
    "model.multi_modal_projector.",
    "model.audio_tower.",
)

MULTIMODAL_CONFIG_FILES = (
    "processor_config.json",
    "preprocessor_config.json",
)

SHARD_NAME = "model-multimodal.safetensors"


def _is_multimodal_key(key: str) -> bool:
    return key.startswith(MULTIMODAL_PREFIXES)


def extract_dequantized_multimodal_tensors(base_dir: Path, mx_mod=None) -> dict:
    """Load and dequantize (to bfloat16) all multimodal tensors from `base_dir`."""
    if mx_mod is None:
        import mlx.core as mx_mod

    with open(base_dir / "config.json", encoding="utf-8") as f:
        cfg = json.load(f)
    qcfg = cfg.get("quantization") or cfg.get("quantization_config") or {}
    default_group_size = int(qcfg.get("group_size", 64))
    default_bits = int(qcfg.get("bits", 4))
    default_mode = str(qcfg.get("mode", "affine"))

    index_path = base_dir / "model.safetensors.index.json"
    by_shard: dict[str, list[str]] = {}
    if index_path.exists():
        with open(index_path, encoding="utf-8") as f:
            wmap = json.load(f).get("weight_map", {})
        for k, shard in wmap.items():
            if _is_multimodal_key(k):
                by_shard.setdefault(shard, []).append(k)
    else:
        single = base_dir / "model.safetensors"
        if single.exists():
            by_shard["model.safetensors"] = []

    raw: dict = {}
    for shard, keys in sorted(by_shard.items()):
        loaded = mx_mod.load(str(base_dir / shard))
        if keys:
            for k in keys:
                if k in loaded:
                    raw[k] = loaded[k]
        else:
            for k, v in loaded.items():
                if _is_multimodal_key(k):
                    raw[k] = v

    out: dict = {}
    consumed: set[str] = set()
    for k in sorted(raw):
        if k in consumed or k.endswith((".scales", ".biases")):
            continue
        scales_key = k[: -len(".weight")] + ".scales" if k.endswith(".weight") else ""
        biases_key = k[: -len(".weight")] + ".biases" if k.endswith(".weight") else ""
        if scales_key and scales_key in raw:
            w = raw[k]
            scales = raw[scales_key]
            biases = raw.get(biases_key)
            consumed.add(scales_key)
            if biases_key:
                consumed.add(biases_key)
            # Infer group_size directly from packed uint32 shape if affine 4-bit
            packed_in = int(w.shape[-1]) * (32 // default_bits)
            group_size = packed_in // int(scales.shape[-1]) if int(scales.shape[-1]) > 0 else default_group_size
            dq = mx_mod.dequantize(
                w,
                scales,
                biases,
                group_size=group_size,
                bits=default_bits,
                mode=default_mode,
            )
            out[k] = dq.astype(mx_mod.bfloat16)
        else:
            arr = raw[k]
            if arr.dtype in (mx_mod.float32, mx_mod.float16):
                arr = arr.astype(mx_mod.bfloat16)
            out[k] = arr
        consumed.add(k)

    return out


def preserve_multimodal(base_dir: str | Path, fused_dir: str | Path, mx_mod=None) -> dict:
    """Write dequantized multimodal shard into `fused_dir` and update index + processor configs."""
    if mx_mod is None:
        import mlx.core as mx_mod

    base_path = Path(os.path.expanduser(str(base_dir)))
    fused_path = Path(os.path.expanduser(str(fused_dir)))

    mm_tensors = extract_dequantized_multimodal_tensors(base_path, mx_mod=mx_mod)
    if not mm_tensors:
        return {"spliced_tensors": 0, "copied_configs": []}

    shard_path = fused_path / SHARD_NAME
    mx_mod.save_safetensors(str(shard_path), mm_tensors)
    shard_bytes = shard_path.stat().st_size

    # Update or create model.safetensors.index.json in fused_dir
    index_path = fused_path / "model.safetensors.index.json"
    if index_path.exists():
        with open(index_path, encoding="utf-8") as f:
            index_data = json.load(f)
    else:
        single_path = fused_path / "model.safetensors"
        if not single_path.exists():
            raise FileNotFoundError(f"neither model.safetensors.index.json nor model.safetensors in {fused_path}")
        existing_keys = list(mx_mod.load(str(single_path)).keys())
        index_data = {
            "metadata": {"total_size": single_path.stat().st_size},
            "weight_map": {k: "model.safetensors" for k in existing_keys},
        }

    weight_map = index_data.setdefault("weight_map", {})
    for k in sorted(mm_tensors):
        weight_map[k] = SHARD_NAME
    meta = index_data.setdefault("metadata", {})
    meta["total_size"] = int(meta.get("total_size", 0)) + shard_bytes

    with open(index_path, "w", encoding="utf-8") as f:
        json.dump(index_data, f, indent=2, sort_keys=True)

    # Restore multimodal config keys in fused/config.json if mlx_lm dropped any
    base_cfg_path = base_path / "config.json"
    fused_cfg_path = fused_path / "config.json"
    if base_cfg_path.exists() and fused_cfg_path.exists():
        with open(base_cfg_path, encoding="utf-8") as f:
            base_cfg = json.load(f)
        with open(fused_cfg_path, encoding="utf-8") as f:
            fused_cfg = json.load(f)
        changed_cfg = False
        for k in (
            "architectures",
            "vision_config",
            "audio_config",
            "boi_token_id",
            "eoi_token_id",
            "image_token_id",
            "video_token_id",
            "boa_token_id",
            "eoa_token_id",
            "eoa_token_index",
            "audio_token_id",
        ):
            if k in base_cfg and k not in fused_cfg:
                fused_cfg[k] = base_cfg[k]
                changed_cfg = True
        if changed_cfg:
            with open(fused_cfg_path, "w", encoding="utf-8") as f:
                json.dump(fused_cfg, f, indent=2)

    copied = []
    for cfg_name in MULTIMODAL_CONFIG_FILES:
        src = base_path / cfg_name
        dst = fused_path / cfg_name
        if src.exists() and not dst.exists():
            shutil.copy2(src, dst)
            copied.append(cfg_name)

    return {
        "spliced_tensors": len(mm_tensors),
        "tensor_names": sorted(mm_tensors.keys()),
        "shard_bytes": shard_bytes,
        "copied_configs": copied,
    }


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--base", required=True, help="Base unified checkpoint directory")
    ap.add_argument("--fused", required=True, help="mlx_lm.fuse output directory to enrich in-place")
    args = ap.parse_args(argv)
    summary = preserve_multimodal(args.base, args.fused)
    print(json.dumps(summary, indent=2))
    if summary["spliced_tensors"] == 0:
        raise SystemExit("no multimodal tensors found in --base")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
