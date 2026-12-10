#!/usr/bin/env python3
"""Unit tests for tools/finetune/preserve_multimodal.py (pure Python stubbed mx, no GPU needed)."""
import json
import os
import sys
import tempfile
import unittest
from pathlib import Path

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import preserve_multimodal as pm  # noqa: E402


class _FakeArray:
    def __init__(self, shape, dtype="bfloat16", tag="raw"):
        self.shape = tuple(shape)
        self.dtype = dtype
        self.tag = tag

    def astype(self, dtype):
        return _FakeArray(self.shape, dtype=dtype, tag=self.tag)


class _FakeMX:
    bfloat16 = "bfloat16"
    float16 = "float16"
    float32 = "float32"
    uint32 = "uint32"

    def __init__(self, shards: dict[str, dict[str, _FakeArray]]):
        self._shards = shards
        self.saved: dict[str, dict[str, _FakeArray]] = {}

    def load(self, path: str):
        return self._shards[os.path.basename(path)]

    def dequantize(self, w, scales, biases, group_size=64, bits=4, mode="affine"):
        unpacked_cols = w.shape[-1] * (32 // bits)
        assert unpacked_cols // scales.shape[-1] == group_size
        return _FakeArray((w.shape[0], unpacked_cols), dtype=self.bfloat16, tag=f"dequant:{group_size}:{bits}:{mode}")

    def save_safetensors(self, path: str, tensors: dict):
        self.saved[path] = dict(tensors)
        with open(path, "wb") as f:
            f.write(b"SAFETENSORS_STUB_" * 10)


class TestPreserveMultimodal(unittest.TestCase):
    def test_splices_vision_and_audio_tensors_and_processor_config(self):
        with tempfile.TemporaryDirectory() as td:
            base = Path(td) / "base"
            fused = Path(td) / "fused"
            base.mkdir()
            fused.mkdir()

            with open(base / "config.json", "w", encoding="utf-8") as f:
                json.dump(
                    {
                        "architectures": ["Gemma4UnifiedForConditionalGeneration"],
                        "quantization": {"group_size": 64, "bits": 4, "mode": "affine"},
                        "vision_config": {"model_type": "gemma4_unified_vision"},
                        "audio_config": {"model_type": "gemma4_unified_audio"},
                        "image_token_id": 258880,
                        "audio_token_id": 258881,
                    },
                    f,
                )
            with open(base / "processor_config.json", "w", encoding="utf-8") as f:
                json.dump({"processor_class": "Gemma4UnifiedProcessor"}, f)

            weight_map = {
                "language_model.model.layers.0.self_attn.q_proj.weight": "model-00001-of-00002.safetensors",
                "embed_audio.embedding_projection.weight": "model-00002-of-00002.safetensors",
                "embed_audio.embedding_projection.scales": "model-00002-of-00002.safetensors",
                "embed_audio.embedding_projection.biases": "model-00002-of-00002.safetensors",
                "embed_vision.embedding_projection.weight": "model-00002-of-00002.safetensors",
                "embed_vision.embedding_projection.scales": "model-00002-of-00002.safetensors",
                "embed_vision.embedding_projection.biases": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_dense.weight": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_dense.scales": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_dense.biases": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_dense.bias": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_ln1.weight": "model-00002-of-00002.safetensors",
                "vision_embedder.patch_ln1.bias": "model-00002-of-00002.safetensors",
                "vision_embedder.pos_embedding": "model-00002-of-00002.safetensors",
            }
            with open(base / "model.safetensors.index.json", "w", encoding="utf-8") as f:
                json.dump({"metadata": {"total_size": 1000}, "weight_map": weight_map}, f)

            # Fused dir starts with only language_model.* and missing processor_config.json + audio_config
            with open(fused / "config.json", "w", encoding="utf-8") as f:
                json.dump({"architectures": ["Gemma4UnifiedForConditionalGeneration"], "vision_config": {"model_type": "gemma4_unified_vision"}}, f)
            with open(fused / "model.safetensors.index.json", "w", encoding="utf-8") as f:
                json.dump(
                    {
                        "metadata": {"total_size": 5000},
                        "weight_map": {"language_model.model.layers.0.self_attn.q_proj.weight": "model-00001-of-00001.safetensors"},
                    },
                    f,
                )

            fake_mx = _FakeMX(
                {
                    "model-00002-of-00002.safetensors": {
                        "embed_audio.embedding_projection.weight": _FakeArray((3840, 80), "uint32"),
                        "embed_audio.embedding_projection.scales": _FakeArray((3840, 10), "bfloat16"),
                        "embed_audio.embedding_projection.biases": _FakeArray((3840, 10), "bfloat16"),
                        "embed_vision.embedding_projection.weight": _FakeArray((3840, 480), "uint32"),
                        "embed_vision.embedding_projection.scales": _FakeArray((3840, 60), "bfloat16"),
                        "embed_vision.embedding_projection.biases": _FakeArray((3840, 60), "bfloat16"),
                        "vision_embedder.patch_dense.weight": _FakeArray((3840, 864), "uint32"),
                        "vision_embedder.patch_dense.scales": _FakeArray((3840, 108), "bfloat16"),
                        "vision_embedder.patch_dense.biases": _FakeArray((3840, 108), "bfloat16"),
                        "vision_embedder.patch_dense.bias": _FakeArray((3840,), "float32"),
                        "vision_embedder.patch_ln1.weight": _FakeArray((6912,), "bfloat16"),
                        "vision_embedder.patch_ln1.bias": _FakeArray((6912,), "bfloat16"),
                        "vision_embedder.pos_embedding": _FakeArray((1120, 2, 3840), "bfloat16"),
                    }
                }
            )

            summary = pm.preserve_multimodal(base, fused, mx_mod=fake_mx)
            self.assertEqual(summary["spliced_tensors"], 7)
            self.assertEqual(summary["copied_configs"], ["processor_config.json"])
            self.assertTrue((fused / "processor_config.json").exists())

            saved = fake_mx.saved[str(fused / pm.SHARD_NAME)]
            self.assertEqual(saved["embed_audio.embedding_projection.weight"].shape, (3840, 640))
            self.assertEqual(saved["embed_vision.embedding_projection.weight"].shape, (3840, 3840))
            self.assertEqual(saved["vision_embedder.patch_dense.weight"].shape, (3840, 6912))
            self.assertEqual(saved["vision_embedder.patch_dense.bias"].dtype, "bfloat16")
            self.assertNotIn("embed_vision.embedding_projection.scales", saved)

            with open(fused / "model.safetensors.index.json", encoding="utf-8") as f:
                idx = json.load(f)
            self.assertEqual(idx["weight_map"]["vision_embedder.patch_dense.weight"], pm.SHARD_NAME)
            self.assertEqual(idx["weight_map"]["language_model.model.layers.0.self_attn.q_proj.weight"], "model-00001-of-00001.safetensors")
            self.assertGreater(idx["metadata"]["total_size"], 5000)

            with open(fused / "config.json", encoding="utf-8") as f:
                fcfg = json.load(f)
            self.assertIn("audio_config", fcfg)
            self.assertEqual(fcfg["image_token_id"], 258880)

    def test_patches_chat_template_jinja_default_thinking_idempotently(self):
        stock = (
            "{%- if enable_thinking is defined and enable_thinking -%}<|think|>{%- endif -%}\n"
            "{%- if thinking_text and loop.index0 > ns_turn.last_user_idx and message.get('tool_calls') -%}"
            "<|channel>thought\n{{ thinking_text }}\n<channel|>{%- endif -%}\n"
            "{%- if not enable_thinking | default(false) -%}<|channel>thought\n<channel|>{%- endif -%}\n"
        )
        patched = pm.patch_chat_template_jinja(stock)
        self.assertTrue(patched.startswith("{%- if enable_thinking is not defined or enable_thinking is none -%}"))
        self.assertNotIn("and message.get('tool_calls')", patched)
        self.assertIn("not (enable_thinking | default(true))", patched)
        self.assertEqual(pm.patch_chat_template_jinja(patched), patched)


if __name__ == "__main__":
    unittest.main()
