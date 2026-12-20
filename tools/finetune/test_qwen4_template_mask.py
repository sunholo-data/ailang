#!/usr/bin/env python3
"""Unit tests for Qwen4-35B-A3B ChatML template masking & 3D MoE safeguards (TST-CORPUS-07)."""
# TST-CORPUS-07
from __future__ import annotations

import contextlib
import io
import json
import os
import sys
import tempfile
import types
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import qwen4_sft  # noqa: E402


class _FakeQwen4JinjaTokenizer:
    """Offline mock mimicking HF Qwen4 apply_chat_template (slow-tokenizer path, no offsets)."""

    def __init__(self, chat_template: str, prefill_think: bool = False) -> None:
        self.chat_template = chat_template
        self.prefill_think = prefill_think
        self.pad_token_id = 0
        self.eos_token_id = 1
        self._inner = qwen4_sft.Qwen4FallbackTokenizer()

    def apply_chat_template(
        self, messages, tools=None, tokenize=False, add_generation_prompt=False, enable_thinking=True
    ):
        assert not tokenize
        del tools
        require_after_last_user = "loop.index0 > ns.last_query_index" in (self.chat_template or "")
        last_user = max((i for i, m in enumerate(messages) if m.get("role") == "user"), default=-1)
        out = []
        for i, m in enumerate(messages):
            role = m.get("role")
            if role == "system":
                out.append(f"<|im_start|>system\n{m.get('content') or ''}<|im_end|>\n")
            elif role == "user":
                out.append(f"<|im_start|>user\n{m.get('content') or ''}<|im_end|>\n")
            elif role == "tool":
                out.append(f"<|im_start|>user\n<tool_response>\n{m.get('content') or ''}\n</tool_response><|im_end|>\n")
            elif role == "assistant":
                out.append("<|im_start|>assistant\n")
                r = m.get("reasoning_content") or m.get("reasoning") or ""
                if enable_thinking and r and (not require_after_last_user or i > last_user):
                    out.append(f"<think>\n{r}\n</think>\n")
                if m.get("content"):
                    out.append(m["content"] + ("\n" if m.get("tool_calls") else ""))
                for tc in m.get("tool_calls") or []:
                    out.append(f"<tool_call>\n{qwen4_sft._format_tool_call_json(tc)}\n</tool_call>")
                out.append("<|im_end|>\n")
        if add_generation_prompt:
            out.append("<|im_start|>assistant\n" + ("<think>\n" if (enable_thinking and self.prefill_think) else ""))
        return "".join(out)

    def encode(self, text: str, add_special_tokens: bool = False) -> list[int]:
        return self._inner.encode(text, add_special_tokens=add_special_tokens)

    def decode(self, ids, skip_special_tokens: bool = False) -> str:
        return self._inner.decode(ids, skip_special_tokens=skip_special_tokens)


class _BrokenDropThinkTokenizer(_FakeQwen4JinjaTokenizer):
    """Broken template that omits <think>...</think> even with enable_thinking=True."""

    def apply_chat_template(self, messages, tools=None, tokenize=False, add_generation_prompt=False, enable_thinking=True):
        del enable_thinking
        return super().apply_chat_template(
            messages, tools=tools, tokenize=tokenize, add_generation_prompt=add_generation_prompt, enable_thinking=False
        )


class _MockParam:
    def __init__(self, shape, requires_grad=True, grad=None) -> None:
        self.shape = tuple(shape)
        self.ndim = len(self.shape)
        self.requires_grad = requires_grad
        self.grad = grad


def _sample_episode() -> dict:
    return {
        "id": "rec-1",
        "bucket": "synth_pkg_edit",
        "family_group": "pkg:sunholo/json_schema",
        "source_path": "packages/json_schema/validator.ail",
        "norm_sha256": "deadbeef",
        "messages": [
            {"role": "system", "content": "You are an AILANG coding assistant with strict types."},
            {"role": "user", "content": "Fix type error in packages/json_schema/validator.ail"},
            {
                "role": "assistant",
                "reasoning_content": "Read validator.ail before editing anything.",
                "content": "",
                "tool_calls": [
                    {"id": "call_1", "type": "function", "function": {"name": "ReadFile", "arguments": '{"path":"packages/json_schema/validator.ail"}'}}
                ],
                "weight": 1,
            },
            {"role": "tool", "tool_call_id": "call_1", "name": "ReadFile", "content": "module sunholo/json_schema/validator\nfunc validate() -> int = 0"},
            {
                "role": "assistant",
                "reasoning_content": "Try faulty edit first to reproduce TC001.",
                "content": "",
                "tool_calls": [
                    {"id": "call_2", "type": "function", "function": {"name": "EditFile", "arguments": '{"path":"bad.ail","old":"a","new":"WRONG_INT_VAL"}'}}
                ],
                "weight": 0,
            },
            {"role": "tool", "tool_call_id": "call_2", "name": "EditFile", "content": "Error: TC001 type mismatch expected Result[Json, string]"},
            {
                "role": "assistant",
                "reasoning_content": "Fix return type to Result[Json, string] and retry EditFile.",
                "content": "",
                "tool_calls": [
                    {"id": "call_3", "type": "function", "function": {"name": "EditFile", "arguments": '{"path":"packages/json_schema/validator.ail","old":"int","new":"Result[Json, string]"}'}}
                ],
                "weight": 1,
            },
            {"role": "tool", "tool_call_id": "call_3", "name": "EditFile", "content": "OK: file updated"},
            {
                "role": "assistant",
                "reasoning_content": "All edits verified; summarize the fix clearly.",
                "content": "Updated validator.ail return type to Result[Json, string].",
                "weight": 1,
            },
        ],
    }


class TestQwen4TemplateMask(unittest.TestCase):
    # TST-CORPUS-07
    def test_canonical_multiturn_episode_exact_masking(self):
        tok = qwen4_sft.Qwen4FallbackTokenizer()
        ep = _sample_episode()
        ep["tools"] = [{"type": "function", "function": {"name": "ReadFile", "parameters": {"type": "object"}}}]
        enc = qwen4_sft.render_and_mask_episode(ep, tokenizer=tok, verify_parity=True)
        ids, lbls = enc["input_ids"], enc["labels"]
        self.assertEqual(len(ids), len(lbls))

        masked_text = tok.decode([tid for tid, lbl in zip(ids, lbls) if lbl == qwen4_sft.IGNORE_INDEX])
        unmasked_text = tok.decode([tid for tid, lbl in zip(ids, lbls) if lbl != qwen4_sft.IGNORE_INDEX])

        # 100% of system, tools schema, user, tool, headers, and weight=0 turns are masked (-100)
        self.assertIn("<|im_start|>system\nYou are an AILANG coding assistant", masked_text)
        self.assertIn("<tools>", masked_text)
        self.assertIn("Error: TC001 type mismatch", masked_text)
        self.assertIn("Try faulty edit first to reproduce TC001.", masked_text)
        self.assertIn("WRONG_INT_VAL", masked_text)

        self.assertNotIn("<tools>", unmasked_text)

        self.assertNotIn("<|im_start|>system", unmasked_text)
        self.assertNotIn("<|im_start|>user", unmasked_text)
        self.assertNotIn("<|im_start|>assistant", unmasked_text)
        self.assertNotIn("<tool_response>", unmasked_text)
        self.assertNotIn("Try faulty edit first", unmasked_text)
        self.assertNotIn("WRONG_INT_VAL", unmasked_text)
        self.assertNotIn("Error: TC001 type mismatch", unmasked_text)

        # 100% of weight=1 turns (<think>, <tool_call>, content, <|im_end|>) are unmasked
        self.assertIn("<think>\nRead validator.ail before editing anything.\n</think>\n", unmasked_text)
        self.assertIn('"name": "ReadFile"', unmasked_text)
        self.assertIn('"packages/json_schema/validator.ail"', unmasked_text)
        self.assertIn("<think>\nFix return type to Result[Json, string] and retry EditFile.\n</think>\n", unmasked_text)
        self.assertIn("<think>\nAll edits verified; summarize the fix clearly.\n</think>\nUpdated validator.ail return type to Result[Json, string].<|im_end|>\n", unmasked_text)

    def test_hf_template_patching_and_prefix_diff_masker(self):
        buggy_tpl = "{%- if loop.index0 > ns.last_query_index %}<think>{{ message.reasoning_content }}</think>{%- endif %}"
        tok = _FakeQwen4JinjaTokenizer(chat_template=buggy_tpl, prefill_think=True)
        ep = _sample_episode()
        enc = qwen4_sft.render_and_mask_episode(ep, tokenizer=tok, verify_parity=True)
        self.assertTrue(getattr(tok, "_qwen4_thinking_patched", False))
        self.assertNotIn("loop.index0 > ns.last_query_index", tok.chat_template)
        unmasked_text = tok.decode([tid for tid, lbl in zip(enc["input_ids"], enc["labels"]) if lbl != qwen4_sft.IGNORE_INDEX])
        self.assertTrue(unmasked_text.startswith("<think>\nRead validator.ail"))
        self.assertIn("<think>\nFix return type to Result[Json, string]", unmasked_text)

    def test_broken_tokenizer_and_empty_reasoning_fail_loudly(self):
        broken = _BrokenDropThinkTokenizer(chat_template="no-think-template")
        ep = _sample_episode()
        with self.assertRaisesRegex(ValueError, "<think>...</think>"):
            qwen4_sft.render_and_mask_episode(ep, tokenizer=broken)

        bad_ep = {
            "id": "empty-r",
            "messages": [
                {"role": "user", "content": "Write foo"},
                {"role": "assistant", "reasoning_content": "   ", "content": "module foo", "weight": 1},
            ],
        }
        with self.assertRaisesRegex(ValueError, "empty reasoning_content"):
            qwen4_sft.render_and_mask_episode(bad_ep)

    def test_assert_mask_parity_catches_leaks_and_zero_targets(self):
        tok = qwen4_sft.Qwen4FallbackTokenizer()
        ep = _sample_episode()
        enc = qwen4_sft.render_and_mask_episode(ep, tokenizer=tok, verify_parity=True)
        ids, lbls = list(enc["input_ids"]), list(enc["labels"])

        with self.assertRaisesRegex(ValueError, "zero unmasked"):
            qwen4_sft.assert_mask_parity(ep, ids, [qwen4_sft.IGNORE_INDEX] * len(ids), tok.decode)

        # Unmask the whole sequence -> leaks system/user/tool/weight=0
        with self.assertRaisesRegex(ValueError, "chunk count|forbidden"):
            qwen4_sft.assert_mask_parity(ep, ids, ids, tok.decode)

        # Corrupt a single label to drop </think>
        corrupted = list(lbls)
        close_id = tok.encode("</think>")[0]
        idx = next(i for i, (tid, l) in enumerate(zip(ids, corrupted)) if l != -100 and tid == close_id)
        corrupted[idx] = -100
        with self.assertRaisesRegex(ValueError, "chunk count|missing <think>...</think>"):
            qwen4_sft.assert_mask_parity(ep, ids, corrupted, tok.decode)

    def test_configure_qwen_peft_targets_moe_and_dense(self):
        modules = [
            ("model.layers.0.self_attn.q_proj", object()),
            ("model.layers.0.self_attn.k_proj", object()),
            ("model.layers.0.self_attn.v_proj", object()),
            ("model.layers.0.self_attn.o_proj", object()),
            ("model.layers.0.linear_attn.in_proj_qkv", object()),
            ("model.layers.0.linear_attn.out_proj", object()),
            ("model.layers.0.mlp.gate", object()),
            ("model.layers.0.mlp.experts", object()),
        ]
        params = [
            ("model.embed_tokens.weight", _MockParam((151936, 2048), requires_grad=True)),
            ("model.ple_embed.weight", _MockParam((1000000, 20480), requires_grad=True)),
            ("model.layers.0.engram.weight", _MockParam((65536, 2048), requires_grad=True)),
            ("model.layers.0.self_attn.q_proj.weight", _MockParam((2048, 2048), requires_grad=False)),
            ("model.layers.0.linear_attn.in_proj_qkv.weight", _MockParam((6144, 2048), requires_grad=False)),
            ("model.layers.0.mlp.gate.weight", _MockParam((128, 2048), requires_grad=True)),
            ("model.layers.0.mlp.experts.gate_up_proj", _MockParam((128, 4096, 2048), requires_grad=False)),
            ("model.layers.0.mlp.experts.down_proj", _MockParam((128, 2048, 4096), requires_grad=False)),
            ("lm_head.weight", _MockParam((151936, 2048), requires_grad=True)),
        ]
        cfg = qwen4_sft.configure_qwen_peft_targets(modules, params)
        self.assertTrue(cfg["is_moe"])
        self.assertTrue(cfg["has_deltanet"])
        self.assertEqual(cfg["target_parameters"], ["mlp.experts.gate_up_proj", "mlp.experts.down_proj"])
        self.assertEqual(cfg["target_modules"], ["q_proj", "k_proj", "v_proj", "o_proj", "in_proj_qkv", "out_proj"])
        self.assertNotIn("gate", cfg["target_modules"])
        pdict = dict(params)
        for frozen_name in ("model.ple_embed.weight", "model.layers.0.engram.weight", "model.layers.0.mlp.gate.weight", "model.embed_tokens.weight", "lm_head.weight"):
            self.assertFalse(pdict[frozen_name].requires_grad, f"{frozen_name} must stay frozen")
        self.assertGreater(cfg["frozen_ple_param_count"], 0)

        # Dense Qwen3.8-27B fallback (no 3D experts)
        dense_mods = [
            ("model.layers.0.self_attn.q_proj", object()),
            ("model.layers.0.self_attn.o_proj", object()),
            ("model.layers.0.mlp.gate_proj", object()),
            ("model.layers.0.mlp.up_proj", object()),
            ("model.layers.0.mlp.down_proj", object()),
        ]
        dense_params = [("model.layers.0.self_attn.q_proj.weight", _MockParam((5120, 5120), requires_grad=False))]
        dense_cfg = qwen4_sft.configure_qwen_peft_targets(dense_mods, dense_params)
        self.assertFalse(dense_cfg["is_moe"])
        self.assertEqual(dense_cfg["target_parameters"], [])
        self.assertEqual(dense_cfg["target_modules"], ["q_proj", "o_proj", "gate_proj", "up_proj", "down_proj"])

    def test_check_step1_gradients_passes_and_fails_loudly(self):
        good_params = [
            ("model.ple_embed.weight", _MockParam((10, 10), requires_grad=False, grad=None)),
            ("model.layers.0.mlp.gate.weight", _MockParam((128, 10), requires_grad=False, grad=None)),
            ("model.layers.0.self_attn.q_proj.lora_A.default.weight", _MockParam((32, 2048), requires_grad=True, grad=[0.3, 0.4])),
            ("model.layers.0.linear_attn.in_proj_qkv.lora_B.default.weight", _MockParam((2048, 32), requires_grad=True, grad=[0.1, 0.2])),
            ("model.layers.0.mlp.experts.gate_up_proj.lora_A.default", _MockParam((128, 32, 2048), requires_grad=True, grad=[0.6, 0.8])),
        ]
        rep = qwen4_sft.check_step1_gradients(good_params, require_experts=True, require_deltanet=True)
        self.assertAlmostEqual(rep["attn_grad_norm"], 0.5)
        self.assertAlmostEqual(rep["expert_grad_norm"], 1.0)
        self.assertGreater(rep["deltanet_grad_norm"], 0.0)

        # Silent PEFT 3D-expert skip -> zero or missing expert grad raises RuntimeError
        zero_exp = [
            ("model.layers.0.self_attn.q_proj.lora_A.default.weight", _MockParam((32, 2048), requires_grad=True, grad=0.5)),
            ("model.layers.0.mlp.experts.gate_up_proj.lora_A.default", _MockParam((128, 32, 2048), requires_grad=True, grad=0.0)),
        ]
        with self.assertRaisesRegex(RuntimeError, "3D expert LoRA gradient"):
            qwen4_sft.check_step1_gradients(zero_exp, require_experts=True)

        # NaN grad raises RuntimeError
        nan_exp = [
            ("model.layers.0.self_attn.q_proj.lora_A.default.weight", _MockParam((32, 2048), requires_grad=True, grad=0.5)),
            ("model.layers.0.mlp.experts.gate_up_proj.lora_A.default", _MockParam((128, 32, 2048), requires_grad=True, grad=float("nan"))),
        ]
        with self.assertRaisesRegex(RuntimeError, "non-finite"):
            qwen4_sft.check_step1_gradients(nan_exp, require_experts=True)

        # Non-zero frozen PLE grad raises RuntimeError
        leaked_ple = [
            ("model.ple_embed.weight", _MockParam((10, 10), requires_grad=False, grad=0.01)),
            ("model.layers.0.self_attn.q_proj.lora_A.default.weight", _MockParam((32, 2048), requires_grad=True, grad=0.5)),
            ("model.layers.0.mlp.experts.gate_up_proj.lora_A.default", _MockParam((128, 32, 2048), requires_grad=True, grad=0.5)),
        ]
        with self.assertRaisesRegex(RuntimeError, "frozen parameter"):
            qwen4_sft.check_step1_gradients(leaked_ple, require_experts=True)

        # ExpertGradCheckCallback hook fires on_pre_optimizer_step
        cb = qwen4_sft._make_grad_check_callback(require_experts=True, require_deltanet=True, log_path=None)
        fake_model = types.SimpleNamespace(named_parameters=lambda: good_params)
        with contextlib.redirect_stdout(io.StringIO()):
            cb.on_pre_optimizer_step(None, types.SimpleNamespace(global_step=0), None, model=fake_model)
        self.assertTrue(cb.checked)
        self.assertAlmostEqual(cb.last_report["expert_grad_norm"], 1.0)

    def test_verify_only_cli_writes_mask_audit_report(self):
        with tempfile.TemporaryDirectory() as td:
            ep = _sample_episode()
            for split in ("train", "valid"):
                with open(os.path.join(td, f"{split}.jsonl"), "w", encoding="utf-8") as fh:
                    fh.write(json.dumps(ep) + "\n")

            with contextlib.redirect_stdout(io.StringIO()):
                rc = qwen4_sft.main(["--mode", "verify-only", "--dataset", td, "--max-seq-length", "4096"])
            self.assertEqual(rc, 0)
            rep_path = os.path.join(td, "mask_audit_report.json")
            self.assertTrue(os.path.exists(rep_path))
            with open(rep_path, "r", encoding="utf-8") as fh:
                rep = json.load(fh)
            self.assertEqual(rep["status"], "PASS")
            self.assertEqual(rep["violation_count"], 0)
            self.assertEqual(rep["splits"]["train"]["weight1_turns"], 3)
            self.assertEqual(rep["splits"]["train"]["weight0_turns"], 1)

            # Inject bad row -> verify-only returns exit 1
            with open(os.path.join(td, "train.jsonl"), "a", encoding="utf-8") as fh:
                fh.write(json.dumps({"id": "bad", "messages": [{"role": "user", "content": "hi"}, {"role": "assistant", "content": "ok"}]}) + "\n")
            with contextlib.redirect_stdout(io.StringIO()):
                rc_bad = qwen4_sft.main(["--mode", "verify-only", "--dataset", td])
            self.assertEqual(rc_bad, 1)

    def test_qwen4_vlm_shared_expert_and_visual_freeze(self):
        modules = [
            ("model.language_model.layers.0.self_attn.q_proj", object()),
            ("model.language_model.layers.0.linear_attn.in_proj_qkv", object()),
            ("model.language_model.layers.0.mlp.shared_expert.gate_proj", object()),
            ("model.language_model.layers.0.mlp.shared_expert.up_proj", object()),
            ("model.language_model.layers.0.mlp.shared_expert.down_proj", object()),
            ("model.visual.blocks.0.attn.qkv", object()),
        ]
        params = [
            ("model.visual.blocks.0.attn.qkv.weight", _MockParam((3456, 1152), requires_grad=True)),
            ("model.language_model.layers.2.ple.ple_embedding.ngram_embedding.weight", _MockParam((1000, 128), requires_grad=True)),
            ("model.language_model.layers.0.mlp.shared_expert_gate.weight", _MockParam((1, 2048), requires_grad=True)),
            ("model.language_model.layers.0.mlp.experts.gate_up_proj", _MockParam((256, 1024, 2048), requires_grad=False)),
            ("model.language_model.layers.0.mlp.experts.down_proj", _MockParam((256, 2048, 512), requires_grad=False)),
        ]
        cfg = qwen4_sft.configure_qwen_peft_targets(modules, params)
        self.assertTrue(cfg["is_moe"])
        self.assertIn("gate_proj", cfg["target_modules"])
        self.assertIn("up_proj", cfg["target_modules"])
        self.assertIn("down_proj", cfg["target_modules"])
        pdict = dict(params)
        self.assertFalse(pdict["model.visual.blocks.0.attn.qkv.weight"].requires_grad)
        self.assertFalse(pdict["model.language_model.layers.0.mlp.shared_expert_gate.weight"].requires_grad)

        # Shared expert grad alone must NOT mask a broken 3D routed expert
        only_shared = [
            ("model.language_model.layers.0.self_attn.q_proj.lora_A.default.weight", _MockParam((16, 2048), requires_grad=True, grad=0.4)),
            ("model.language_model.layers.0.mlp.shared_expert.gate_proj.lora_A.default.weight", _MockParam((16, 2048), requires_grad=True, grad=0.5)),
            ("model.language_model.layers.0.mlp.experts.lora_A.default.weight", _MockParam((4096, 2048), requires_grad=True, grad=0.0)),
        ]
        with self.assertRaisesRegex(RuntimeError, "3D expert LoRA gradient"):
            qwen4_sft.check_step1_gradients(only_shared, require_experts=True)

    def test_build_qwen4_gpu_device_map_pins_only_ngram_embedding_to_cpu(self):
        class _FakeMod:
            def __init__(self, children=None, buffers=None):
                self._c = children or {}
                self._b = buffers or {}

            def named_children(self):
                return list(self._c.items())

            def named_buffers(self, recurse=False):
                del recurse
                return list(self._b.items())

            def __iter__(self):
                return iter(self._c.values())

            def __len__(self):
                return len(self._c)

            def named_modules(self, prefix=""):
                yield prefix, self
                for k, v in self._c.items():
                    sub = f"{prefix}.{k}" if prefix else k
                    yield from v.named_modules(sub)

        ple_emb = _FakeMod({"ngram_embedding": _FakeMod()}, buffers={"layer_multipliers": 1, "ngram_heads_vocab_sizes": 1, "ngram_heads_offsets": 1})
        ple = _FakeMod({"ple_embedding": ple_emb, "key_proj": _FakeMod(), "value_proj": _FakeMod(), "conv1d": _FakeMod()})
        l0 = _FakeMod({"linear_attn": _FakeMod(), "mlp": _FakeMod()})
        l1 = _FakeMod({"linear_attn": _FakeMod(), "mlp": _FakeMod(), "ple": ple})
        l2 = _FakeMod({"linear_attn": _FakeMod(), "mlp": _FakeMod()})
        l3 = _FakeMod({"self_attn": _FakeMod(), "mlp": _FakeMod()})
        layers = _FakeMod({"0": l0, "1": l1, "2": l2, "3": l3})
        lm = _FakeMod({"embed_tokens": _FakeMod(), "layers": layers, "rotary_emb": _FakeMod(), "hyper_connection_mixer": _FakeMod()})
        skel = _FakeMod({"model": _FakeMod({"visual": _FakeMod(), "language_model": lm}), "lm_head": _FakeMod()})

        dmap = qwen4_sft.build_qwen4_gpu_device_map(skel, n_gpus=2)
        self.assertEqual(dmap["model.visual"], "cpu")
        self.assertEqual(dmap["model.language_model.layers.0"], 0)
        self.assertEqual(dmap["model.language_model.layers.1.mlp"], 0)
        self.assertEqual(dmap["model.language_model.layers.1.ple.key_proj"], 0)
        self.assertEqual(dmap["model.language_model.layers.1.ple.ple_embedding.layer_multipliers"], 0)
        self.assertEqual(dmap["model.language_model.layers.1.ple.ple_embedding.ngram_embedding"], "cpu")
        self.assertEqual(dmap["model.language_model.layers.2"], 1)
        self.assertEqual(dmap["model.language_model.layers.3"], 1)
        self.assertEqual(dmap["model.language_model.embed_tokens"], "cpu")
        self.assertEqual(dmap["lm_head"], "cpu")
        self.assertEqual(
            sorted([k for k, v in dmap.items() if v == "cpu"]),
            ["lm_head", "model.language_model.embed_tokens", "model.language_model.layers.1.ple.ple_embedding.ngram_embedding", "model.visual"],
        )
        dmap4 = qwen4_sft.build_qwen4_gpu_device_map(skel, n_gpus=4)
        self.assertEqual(dmap4["model.language_model.embed_tokens"], 0)
        self.assertEqual(dmap4["lm_head"], 3)

    def test_token_bounds_and_backend_overrides(self) -> None:
        stats = qwen4_sft._validate_encoded_token_bounds(
            [("train", [{"input_ids": [0, 42, 248319]}]), ("valid", [{"input_ids": [1, 100]}])],
            vocab_limit=248320,
        )
        self.assertEqual(stats["min_token_id"], 0)
        self.assertEqual(stats["max_token_id"], 248319)
        self.assertEqual(stats["checked_tokens"], 5)
        with self.assertRaises(RuntimeError):
            qwen4_sft._validate_encoded_token_bounds([("train", [{"input_ids": [0, 248320]}])], vocab_limit=248320)

        class _DummyCfg:
            _experts_implementation = "auto"
            _attn_implementation = "sdpa"

        class _DummySub:
            def __init__(self, cfg):
                self.config = cfg

        class _DummyRoot:
            def __init__(self):
                self.config = _DummyCfg()
                self.config.text_config = _DummyCfg()
                self.sub = _DummySub(_DummyCfg())

            def modules(self):
                return [self, self.sub]

        root = _DummyRoot()
        qwen4_sft._apply_backend_overrides(root, experts_impl="eager", attn_impl="eager")
        self.assertEqual(root.config.text_config._experts_implementation, "eager")
        self.assertEqual(root.sub.config._experts_implementation, "eager")
        self.assertEqual(root.sub.config._attn_implementation, "eager")

    def test_in_place_peft_resume_and_save_steps_override(self) -> None:
        class _Dev:
            def __init__(self, t: str) -> None:
                self.type = t

        class _P:
            def __init__(self, t: str) -> None:
                self.device = _Dev(t)

        class _M:
            def named_parameters(self):
                return [("model.embed_tokens.weight", _P("cpu")), ("model.layers.0.lora_A.weight", _P("cuda"))]

        loaded = {}
        def _fake_load(path, device="cpu"):
            loaded["path"], loaded["device"] = path, device
            return {"lora_A": 1, "lora_B": 2}
        def _fake_set(model, weights):
            loaded["model"], loaded["weights"] = model, weights
            return type("R", (), {"unexpected_keys": []})()

        n = qwen4_sft._load_peft_checkpoint_in_place(_M(), "/tmp/checkpoint-50", load_fn=_fake_load, set_fn=_fake_set)
        self.assertEqual(n, 2)
        self.assertEqual(loaded["device"], "cpu")

        cb = qwen4_sft._make_grad_check_callback(False, True, None)
        args = type("A", (), {"save_steps": 25})()
        state = type("S", (), {"save_steps": 50})()
        cb.on_train_begin(args, state, None)
        self.assertEqual(state.save_steps, 25)


if __name__ == "__main__":
    unittest.main()
