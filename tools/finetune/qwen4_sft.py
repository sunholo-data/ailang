#!/usr/bin/env python3
"""Qwen4-35B-A3B / Qwen3.8-27B ChatML token-mask verifier & cloud 1x80GB QLoRA trainer."""
from __future__ import annotations

import argparse, contextlib, inspect, json, math, os, re, sys
from typing import Any, Callable, Iterable, Sequence

IGNORE_INDEX, DEFAULT_BASE_MODEL = -100, "Qwen/Qwen4-35B-A3B"
IM_START, IM_END = "<|im_start|>", "<|im_end|>"
THINK_START, THINK_END = "<think>", "</think>"
TOOL_CALL_START, TOOL_CALL_END = "<tool_call>", "</tool_call>"
TOOL_RESP_START, TOOL_RESP_END = "<tool_response>", "</tool_response>"
QWEN4_ATTN_MODULES = ("q_proj", "k_proj", "v_proj", "o_proj")
QWEN4_DELTANET_MODULES = ("in_proj_qkv", "in_proj_qkvz", "in_proj_z", "in_proj_a", "in_proj_b", "in_proj_ba", "out_proj")
DENSE_MLP_MODULES = ("gate_proj", "up_proj", "down_proj")

_TOKEN_RE = re.compile(
    r"<\|im_start\|>|<\|im_end\|>|<think>|</think>|<tool_call>|</tool_call>"
    r"|<tool_response>|</tool_response>|<tools>|</tools>|\s+|[^\s<]+|<"
)
_HIST_THINK_RE = re.compile(r"loop\.index0\s*>=\s*ns\.last_\w+|loop\.index0\s*>\s*ns\.last_\w+")
_PLE_SEGMENT_RE = re.compile(r"(?:^|[._])(?:ple\w*|per_layer\w*|ngram\w*|engram\w*)(?:[._]|$)")


class Qwen4FallbackTokenizer:
    """Deterministic reversible ChatML tokenizer with exact character offsets (offline)."""

    def __init__(self, chat_template: str | None = None) -> None:
        self.chat_template, self.pad_token_id, self.eos_token_id = chat_template, 0, 1
        self._tok2id: dict[str, int] = {"<|pad|>": 0, IM_END: 1}
        self._id2tok: list[str] = ["<|pad|>", IM_END]

    def encode_with_offsets(self, text: str) -> tuple[list[int], list[tuple[int, int]]]:
        ids, offsets = [], []
        for m in _TOKEN_RE.finditer(text):
            piece = m.group(0)
            tid = self._tok2id.get(piece)
            if tid is None:
                tid = len(self._id2tok)
                self._tok2id[piece] = tid
                self._id2tok.append(piece)
            ids.append(tid); offsets.append((m.start(), m.end()))
        return ids, offsets

    def tokenize_segment(self, text: str, *, allow_special: bool = False) -> list[int]:
        del allow_special
        return self.encode_with_offsets(text)[0]

    def encode(self, text: str, add_special_tokens: bool = False) -> list[int]:
        del add_special_tokens
        return self.encode_with_offsets(text)[0]

    def decode(self, ids: Sequence[int], skip_special_tokens: bool = False) -> str:
        del skip_special_tokens
        return "".join(self._id2tok[i] for i in ids if 0 <= i < len(self._id2tok))


def ensure_qwen4_thinking_template(tok: Any) -> Any:
    """Patch Qwen Jinja chat_template guards in-place so historical turns retain <think>."""
    if tok is None or getattr(tok, "_qwen4_thinking_patched", False):
        return tok
    inner = getattr(tok, "_tokenizer", None)
    if inner is not None and inner is not tok:
        ensure_qwen4_thinking_template(inner)
    ct = getattr(tok, "chat_template", None)
    if isinstance(ct, str):
        patched = _HIST_THINK_RE.sub("true", ct)
        if patched != ct:
            tok.chat_template = patched
    try:
        tok._qwen4_thinking_patched = True
    except (AttributeError, TypeError):
        pass
    return tok


def _format_tool_call_json(tc: dict[str, Any]) -> str:
    fn = tc.get("function") if isinstance(tc.get("function"), dict) else tc
    raw_args = fn.get("arguments", {})
    if isinstance(raw_args, str):
        try: args_obj: Any = json.loads(raw_args)
        except json.JSONDecodeError: args_obj = raw_args
    else: args_obj = raw_args if raw_args is not None else {}
    return json.dumps({"name": str(fn.get("name", "")), "arguments": args_obj}, ensure_ascii=False)

def _extract_reasoning(msg: dict[str, Any]) -> str:
    v = msg.get("reasoning_content")
    if v is None: v = msg.get("reasoning")
    return "" if v is None else str(v)


def render_qwen4_chatml(
    messages: Sequence[dict[str, Any]], tools: Sequence[dict[str, Any]] | None = None,
    add_generation_prompt: bool = False, enable_thinking: bool = True, require_reasoning: bool = True,
) -> str:
    """Render canonical Corpus v2 messages into Qwen4/Qwen3.8 ChatML with <think> & <tool_call>."""
    tools_block = ""
    if tools:
        tlines = "\n".join(json.dumps(t, ensure_ascii=False) for t in tools)
        tools_block = ("\n\n# Tools\n\nYou may call one or more functions to assist with the user query.\n\n"
                       f"You are provided with function signatures within <tools></tools> XML tags:\n<tools>\n{tlines}\n</tools>")
    out, idx, n = [], 0, len(messages)
    if idx < n and messages[idx].get("role") in ("system", "developer"):
        out.append(f"{IM_START}system\n{messages[idx].get('content') or ''}{tools_block}{IM_END}\n"); idx += 1
    elif tools_block:
        out.append(f"{IM_START}system\n{tools_block.lstrip()}{IM_END}\n")
    while idx < n:
        msg = messages[idx]; role = msg.get("role")
        if role in ("system", "developer", "user"):
            out.append(f"{IM_START}{'system' if role == 'developer' else role}\n{msg.get('content') or ''}{IM_END}\n"); idx += 1
        elif role == "tool":
            parts = []
            while idx < n and messages[idx].get("role") == "tool":
                parts.append(f"{TOOL_RESP_START}\n{messages[idx].get('content') or ''}\n{TOOL_RESP_END}"); idx += 1
            out.append(f"{IM_START}user\n" + "\n".join(parts) + f"{IM_END}\n")
        elif role == "assistant":
            out.append(f"{IM_START}assistant\n")
            reasoning, weight = _extract_reasoning(msg), msg.get("weight", 1)
            if enable_thinking:
                if weight != 0 and require_reasoning is True and not reasoning.strip():
                    raise ValueError(f"assistant turn {idx} has empty reasoning_content while enable_thinking=True")
                if reasoning.strip():
                    out.append(f"{THINK_START}\n{reasoning}\n{THINK_END}\n")
                elif weight != 0:
                    out.append(f"{THINK_START}{THINK_END}\n")
            content, tcs = msg.get("content") or "", msg.get("tool_calls") or []
            if content:
                out.append(content + ("\n" if tcs else ""))
            if tcs:
                out.append("\n".join(f"{TOOL_CALL_START}\n{_format_tool_call_json(tc)}\n{TOOL_CALL_END}" for tc in tcs))
            out.append(f"{IM_END}\n"); idx += 1
        else:
            raise ValueError(f"unsupported message role {role!r} at index {idx}")
    if add_generation_prompt:
        out.append(f"{IM_START}assistant\n" + ("" if enable_thinking else f"{THINK_START}\n\n{THINK_END}\n\n"))
    return "".join(out)


def _render_text(tok: Any, msgs: Sequence[dict[str, Any]], tools: Sequence[dict[str, Any]] | None, gen: bool, req_r: bool) -> str:
    if tok is not None and hasattr(tok, "apply_chat_template") and getattr(tok, "chat_template", None) is not None:
        ensure_qwen4_thinking_template(tok)
        norm = [{**m, "reasoning_content": _extract_reasoning(m)} if m.get("role") == "assistant" and m.get("reasoning") is not None and m.get("reasoning_content") is None else dict(m) for m in msgs]
        try:
            res = tok.apply_chat_template(norm, tools=tools, tokenize=False, add_generation_prompt=gen, enable_thinking=True)
        except TypeError:
            res = tok.apply_chat_template(norm, tools=tools, tokenize=False, add_generation_prompt=gen)
        if isinstance(res, str):
            return res
    return render_qwen4_chatml(msgs, tools=tools, add_generation_prompt=gen, require_reasoning=req_r)


def _tokenize_opt_offsets(tok: Any, text: str) -> tuple[list[int], list[tuple[int, int]] | None]:
    if hasattr(tok, "encode_with_offsets"): return tok.encode_with_offsets(text)
    if callable(tok):
        try:
            enc = tok(text, add_special_tokens=False, return_offsets_mapping=True)
            if isinstance(enc, dict) and "input_ids" in enc and "offset_mapping" in enc:
                return list(enc["input_ids"]), [tuple(o) for o in enc["offset_mapping"]]
        except (TypeError, NotImplementedError): pass
    try: return list(tok.encode(text, add_special_tokens=False)), None
    except TypeError: return list(tok.encode(text)), None

def _decode_ids(tok: Any, ids: Sequence[int]) -> str:
    try: return tok.decode(list(ids), skip_special_tokens=False)
    except TypeError: return tok.decode(list(ids))


def assert_mask_parity(
    example: dict[str, Any], input_ids: Sequence[int], labels: Sequence[int], decode_fn: Callable[[Sequence[int]], str],
    prefilled_think: bool = False,
) -> None:
    """Field Note 18 parity check: verify 100% weight=1 think/action decode & 0 leaks."""
    if not input_ids or len(input_ids) != len(labels):
        raise ValueError(f"input_ids/labels length mismatch: {len(input_ids)} vs {len(labels)}")
    if any(lbl != IGNORE_INDEX and lbl != tid for tid, lbl in zip(input_ids, labels)):
        raise ValueError("labels contain token IDs differing from input_ids")
    if sum(1 for lbl in labels if lbl != IGNORE_INDEX) <= 0:
        raise ValueError("zero unmasked target tokens (sum(l != -100) == 0)")

    chunks, start = [], None
    for idx, lbl in enumerate(labels):
        if lbl != IGNORE_INDEX and start is None:
            start = idx
        elif lbl == IGNORE_INDEX and start is not None:
            chunks.append(decode_fn(input_ids[start:idx])); start = None
    if start is not None:
        chunks.append(decode_fn(input_ids[start:]))

    msgs = example.get("messages") or []
    w1_turns = [(i, m) for i, m in enumerate(msgs) if m.get("role") == "assistant" and m.get("weight", 1) != 0]
    if len(chunks) != len(w1_turns):
        raise ValueError(f"unmasked chunk count ({len(chunks)}) != weight=1 assistant turns ({len(w1_turns)})")

    w1_parts: list[str] = []
    for (turn_idx, msg), chunk in zip(w1_turns, chunks):
        if THINK_END not in chunk or (not prefilled_think and THINK_START not in chunk):
            raise ValueError(f"weight=1 assistant turn {turn_idx} missing {THINK_START}...{THINK_END} in decoded labels")
        if prefilled_think and chunk.lstrip().startswith(THINK_START):
            raise ValueError(f"weight=1 assistant turn {turn_idx} leaked prefilled {THINK_START} into unmasked labels")
        reasoning = _extract_reasoning(msg).strip()
        if reasoning and reasoning not in chunk:
            raise ValueError(f"weight=1 assistant turn {turn_idx} reasoning dropped from decoded labels")
        w1_parts.extend([_extract_reasoning(msg), msg.get("content") or ""])
        for tc in msg.get("tool_calls") or []:
            fn_obj = tc.get("function") if isinstance(tc.get("function"), dict) else tc
            fn_name = (fn_obj or {}).get("name", "")
            if TOOL_CALL_START not in chunk or TOOL_CALL_END not in chunk or (fn_name and fn_name not in chunk):
                raise ValueError(f"weight=1 turn {turn_idx} missing {TOOL_CALL_START} or tool name {fn_name!r}")
            raw_a = (fn_obj or {}).get("arguments", "")
            w1_parts.extend([_format_tool_call_json(tc), str(raw_a)])
            if isinstance(raw_a, str):
                try:
                    parsed_a = json.loads(raw_a)
                    if isinstance(parsed_a, dict):
                        w1_parts.extend(str(v) for v in parsed_a.values())
                except Exception:
                    pass
            elif isinstance(raw_a, dict):
                w1_parts.extend(str(v) for v in raw_a.values())

    unmasked_all, w1_corpus = "\n".join(chunks), "\n".join(w1_parts)
    for tag in (f"{IM_START}system", f"{IM_START}user", f"{IM_START}assistant", f"{IM_START}tool", TOOL_RESP_START, TOOL_RESP_END):
        if tag in unmasked_all:
            raise ValueError(f"forbidden prompt/tool tag leaked into unmasked labels: {tag!r}")

    for idx, m in enumerate(msgs):
        role, is_w0 = m.get("role"), m.get("role") == "assistant" and m.get("weight", 1) == 0
        if role in ("system", "developer", "user", "tool") or is_w0:
            content = (m.get("content") or "").strip()
            if len(content) >= (1 if (role == "tool" or is_w0) else 20) and content not in w1_corpus and content in unmasked_all:
                raise ValueError(f"{role} turn {idx} content leaked into unmasked labels")
        if is_w0:
            r0 = _extract_reasoning(m).strip()
            if r0 and r0 not in w1_corpus and r0 in unmasked_all:
                raise ValueError(f"weight=0 turn {idx} reasoning leaked into unmasked labels")
            for tc in m.get("tool_calls") or []:
                tc_json = _format_tool_call_json(tc)
                fn0 = tc.get("function") if isinstance(tc.get("function"), dict) else tc
                raw_args = str((fn0 or {}).get("arguments", "")).strip()
                leaked_val = False
                try:
                    pa = json.loads(raw_args) if isinstance((fn0 or {}).get("arguments"), str) else (fn0 or {}).get("arguments")
                    if isinstance(pa, dict):
                        leaked_val = any(len(str(v).strip()) >= 6 and str(v).strip() not in w1_corpus and str(v).strip() in unmasked_all for v in pa.values())
                except Exception:
                    pass
                if leaked_val or (tc_json not in w1_corpus and tc_json in unmasked_all) or (
                    len(raw_args) >= 6 and raw_args not in w1_corpus and raw_args in unmasked_all
                ):
                    raise ValueError(f"weight=0 turn {idx} tool_call leaked into unmasked labels")


def _resolve_qwen4_chat_encoder(tok: Any) -> Any:
    if tok is None or not hasattr(tok, "tokenize_segment"):
        return None
    cls = getattr(tok, "_qwen4_chat_encoder_cls", None)
    if cls is not None:
        return cls
    mod = sys.modules.get(tok.__class__.__module__)
    return getattr(mod, "Qwen4ChatEncoder", None) if mod is not None else None


def render_and_mask_episode(
    example: dict[str, Any], tokenizer: Any = None, max_seq_length: int | None = None,
    require_reasoning: bool | str = True, verify_parity: bool = True,
) -> dict[str, Any]:
    """Render an episode to Qwen4 native protocol (or ChatML fallback) & compute -100 masked labels.

    `require_reasoning=True` enforces non-empty reasoning on every weight=1 turn;
    `require_reasoning="episode"` matches Qwen4's native adaptive thinking (`encoding_qwen4.py`),
    requiring >=1 non-empty weight=1 thought per episode while allowing `<think></think>` on trivial tool turns.
    """
    tok = tokenizer if tokenizer is not None else Qwen4FallbackTokenizer()
    msgs, tools = example.get("messages") or [], example.get("tools")
    if require_reasoning == "episode":
        w1_msgs = [m for m in msgs if m.get("role") == "assistant" and m.get("weight", 1) != 0]
        if w1_msgs and not any(_extract_reasoning(m).strip() for m in w1_msgs):
            raise ValueError("episode has zero non-empty reasoning_content across all weight=1 assistant turns")

    qwen4_enc_cls = _resolve_qwen4_chat_encoder(tok)
    if qwen4_enc_cls is not None:
        for k, msg in enumerate(msgs):
            if msg.get("role") == "assistant" and msg.get("weight", 1) != 0 and (require_reasoning is True) and not _extract_reasoning(msg).strip():
                raise ValueError(f"assistant turn {k} has empty reasoning_content while enable_thinking=True")
        asst_weights = [m.get("weight", 1) for m in msgs if m.get("role") == "assistant"]
        enc = qwen4_enc_cls(tok)
        segs = enc.encode(list(msgs), tools=tools, add_generation_prompt=False, enable_thinking=True, preserve_thinking=True)
        asst_idx, cur_w = -1, 1
        for seg in segs:
            if getattr(seg, "tag", "") == "asst/role" and str(getattr(seg, "text", "")).startswith(f"{IM_START}assistant"):
                asst_idx += 1
                cur_w = asst_weights[asst_idx] if asst_idx < len(asst_weights) else 1
            if cur_w == 0:
                seg.trainable = False
        if asst_idx + 1 != len(asst_weights):
            raise ValueError(f"Qwen4ChatEncoder assistant turn count mismatch: {asst_idx + 1} vs {len(asst_weights)}")
        input_ids, labels = enc.to_tokens_and_labels(segs)
        full_text = "".join(s.text for s in segs)
        if verify_parity:
            assert_mask_parity(example, input_ids, labels, lambda ids: _decode_ids(tok, ids), prefilled_think=True)
        untruncated_len = len(input_ids)
        if max_seq_length is not None and len(input_ids) > max_seq_length:
            input_ids, labels = input_ids[:max_seq_length], labels[:max_seq_length]
        return {"input_ids": input_ids, "attention_mask": [1] * len(input_ids),
                "labels": labels, "untruncated_len": untruncated_len, "full_text": full_text}
    full_text = _render_text(tok, msgs, tools, False, require_reasoning)

    char_spans: list[tuple[int, int]] = []
    for k, msg in enumerate(msgs):
        if msg.get("role") != "assistant" or msg.get("weight", 1) == 0:
            continue
        if (require_reasoning is True) and not _extract_reasoning(msg).strip():
            raise ValueError(f"assistant turn {k} has empty reasoning_content while enable_thinking=True")
        prompt_text = _render_text(tok, msgs[:k], tools, True, require_reasoning)
        upto_text = _render_text(tok, msgs[: k + 1], tools, False, require_reasoning)
        for suffix in (f"{THINK_START}\n", THINK_START):
            if prompt_text.endswith(suffix) and upto_text.startswith(prompt_text[: -len(suffix)] + THINK_START):
                prompt_text = prompt_text[: -len(suffix)]; break
        if not full_text.startswith(upto_text) or not upto_text.startswith(prompt_text):
            raise ValueError(f"partial render at turn {k} misaligned with full render; check chat_template")
        target_slice = full_text[len(prompt_text) : len(upto_text)]
        if THINK_START not in target_slice or THINK_END not in target_slice:
            raise ValueError(f"assistant turn {k} target span missing {THINK_START}...{THINK_END}; check chat_template")
        char_spans.append((len(prompt_text), len(upto_text)))

    input_ids, offsets = _tokenize_opt_offsets(tok, full_text)
    labels = [IGNORE_INDEX] * len(input_ids)
    if offsets is not None:
        for s, e in char_spans:
            for i, (ts, te) in enumerate(offsets):
                if te > ts and ts >= s and te <= e:
                    labels[i] = input_ids[i]
                elif te > ts and ts < e and te > s:
                    raise ValueError(f"token {i} ({ts}:{te}) straddles target span ({s}:{e})")
    else:
        for s, e in char_spans:
            prefix_ids = _tokenize_opt_offsets(tok, full_text[:s])[0]
            upto_ids = _tokenize_opt_offsets(tok, full_text[:e])[0]
            if input_ids[: len(upto_ids)] != upto_ids:
                raise ValueError("tokenization prefix mismatch between full render and prefix slice")
            lcp = 0
            for x, y in zip(upto_ids, prefix_ids):
                if x != y:
                    break
                lcp += 1
            for i in range(lcp, len(upto_ids)):
                labels[i] = input_ids[i]

    if verify_parity:
        assert_mask_parity(example, input_ids, labels, lambda ids: _decode_ids(tok, ids))
    untruncated_len = len(input_ids)
    if max_seq_length is not None and len(input_ids) > max_seq_length:
        input_ids, labels = input_ids[:max_seq_length], labels[:max_seq_length]
    return {"input_ids": input_ids, "attention_mask": [1] * len(input_ids),
            "labels": labels, "untruncated_len": untruncated_len, "full_text": full_text}


def _iter_pairs(obj: Any) -> list[tuple[str, Any]]:
    return list(obj.items()) if isinstance(obj, dict) else list(obj)

def _param_numel(param: Any) -> int:
    if hasattr(param, "numel") and callable(param.numel): return int(param.numel())
    shape = getattr(param, "shape", None)
    return math.prod(int(d) for d in shape) if shape is not None else 1

def _is_router_gate_name(name: str) -> bool:
    low = name.lower()
    return ".gate." in low or low.startswith("gate.") or low.endswith(".gate") or ".shared_expert_gate." in low

def _is_frozen_param_name(name: str) -> bool:
    low = name.lower()
    is_visual = low.startswith("visual.") or ".visual." in low or low.startswith("model.visual.")
    return bool(_PLE_SEGMENT_RE.search(low)) or is_visual or "embed_tokens" in low or "lm_head" in low or _is_router_gate_name(name)

def freeze_qwen4_non_lora_params(named_parameters: Iterable[tuple[str, Any]] | dict[str, Any]) -> dict[str, Any]:
    """Explicitly freeze PLE/ngram/engram, embed_tokens, lm_head, and MoE router gate weights."""
    frozen_params, frozen_ple_params, frozen_router_params, frozen_ple_count, total_count, trainable_count = [], [], [], 0, 0, 0
    for name, param in _iter_pairs(named_parameters):
        n = _param_numel(param); total_count += n
        if _is_frozen_param_name(name):
            if hasattr(param, "requires_grad"): param.requires_grad = False
            frozen_params.append(name)
            if _is_router_gate_name(name): frozen_router_params.append(name)
            if _PLE_SEGMENT_RE.search(name.lower()): frozen_ple_params.append(name); frozen_ple_count += n
        elif getattr(param, "requires_grad", False):
            trainable_count += n
    return {"frozen_params": frozen_params, "frozen_ple_params": frozen_ple_params, "frozen_router_params": frozen_router_params,
            "frozen_ple_param_count": frozen_ple_count, "trainable_param_count": trainable_count, "total_param_count": total_count}

def configure_qwen_peft_targets(
    named_modules: Iterable[tuple[str, Any]] | dict[str, Any], named_parameters: Iterable[tuple[str, Any]] | dict[str, Any],
    include_routed_experts: bool = True,
) -> dict[str, Any]:
    """Detect Qwen4 MoE 3D experts / DeltaNet / dense MLP targets and freeze PLE + router."""
    params_list = _iter_pairs(named_parameters)
    freeze_info = freeze_qwen4_non_lora_params(params_list)
    seen_attn, seen_deltanet, seen_dense = [], [], []
    for mod_name, _ in _iter_pairs(named_modules):
        leaf = mod_name.rsplit(".", 1)[-1]
        if leaf in QWEN4_ATTN_MODULES and leaf not in seen_attn: seen_attn.append(leaf)
        elif leaf in QWEN4_DELTANET_MODULES and leaf not in seen_deltanet: seen_deltanet.append(leaf)
        elif leaf in DENSE_MLP_MODULES and leaf not in seen_dense: seen_dense.append(leaf)

    target_parameters: list[str] = []
    has_3d_experts = False
    for p_name, param in params_list:
        low = p_name.lower(); clean = low[:-7] if low.endswith(".weight") else low
        if "experts" in low and "lora_" not in low and (clean.endswith("gate_up_proj") or clean.endswith("down_proj")):
            ndim = getattr(param, "ndim", len(param.shape) if getattr(param, "shape", None) is not None else None)
            if ndim is None or ndim == 3:
                has_3d_experts = True
                if include_routed_experts:
                    raw = p_name[:-7] if p_name.endswith(".weight") else p_name
                    canon = ("mlp.experts." + raw.split(".mlp.experts.", 1)[1]) if ".mlp.experts." in raw else (
                        raw if raw.startswith("mlp.experts.") else ("experts." + raw.split(".experts.", 1)[1] if ".experts." in raw else raw))
                    if canon not in target_parameters: target_parameters.append(canon)

    is_moe = has_3d_experts
    target_modules = seen_attn + seen_deltanet + seen_dense
    if not target_modules:
        target_modules = list(QWEN4_ATTN_MODULES) + ([] if is_moe else list(DENSE_MLP_MODULES))
    return {"is_moe": is_moe, "has_deltanet": len(seen_deltanet) > 0, "target_modules": target_modules,
            "target_parameters": target_parameters, **freeze_info}

def _grad_l2_norm(grad: Any) -> float | None:
    if grad is None: return None
    if hasattr(grad, "detach"): return float(grad.detach().float().norm().item())
    if isinstance(grad, (int, float)): return abs(float(grad))
    if not isinstance(grad, (list, tuple)): raise TypeError(f"unsupported grad object type: {type(grad).__name__}")
    sq, stack = 0.0, [grad]
    while stack:
        cur = stack.pop()
        if isinstance(cur, (list, tuple)): stack.extend(cur)
        else:
            v = float(cur)
            if math.isnan(v) or math.isinf(v): return v
            sq += v * v
    return math.sqrt(sq)

def check_step1_gradients(
    named_parameters: Iterable[tuple[str, Any]] | dict[str, Any], require_experts: bool = True, require_deltanet: bool = False,
) -> dict[str, Any]:
    """Assert non-zero finite step-1 LoRA gradients (experts + attn) & 0 frozen PLE/gate grads."""
    sq_norms, counts, frozen_max = {"attn": 0.0, "experts": 0.0, "deltanet": 0.0, "shared_expert": 0.0}, {"attn": 0, "experts": 0, "deltanet": 0, "shared_expert": 0}, 0.0
    for name, param in _iter_pairs(named_parameters):
        low, gnorm = name.lower(), _grad_l2_norm(getattr(param, "grad", None))
        if _is_frozen_param_name(name):
            if getattr(param, "requires_grad", False): raise RuntimeError(f"frozen parameter {name!r} has requires_grad=True at step 1")
            if gnorm is not None:
                if math.isnan(gnorm) or math.isinf(gnorm) or gnorm > 0.0: raise RuntimeError(f"frozen parameter {name!r} received non-zero grad={gnorm}")
                frozen_max = max(frozen_max, gnorm)
            continue
        if "lora_" not in low or not getattr(param, "requires_grad", True) or gnorm is None: continue
        if math.isnan(gnorm) or math.isinf(gnorm): raise RuntimeError(f"step-1 LoRA gradient is non-finite ({gnorm}) on {name!r}")
        is_routed_expert = ("mlp.experts" in low or ("experts" in low and "shared_expert" not in low) or "gate_up_proj" in low)
        grp = ("experts" if is_routed_expert else
               "shared_expert" if ("shared_expert" in low or any(m in low for m in DENSE_MLP_MODULES)) else
               "attn" if ("self_attn" in low or any(m in low for m in QWEN4_ATTN_MODULES)) else
               "deltanet" if ("linear_attn" in low or any(m in low for m in QWEN4_DELTANET_MODULES)) else None)
        if grp and grp in counts: counts[grp] += 1; sq_norms[grp] += gnorm * gnorm
    norms = {k: math.sqrt(v) for k, v in sq_norms.items()}
    if counts["attn"] == 0 or norms["attn"] <= 0.0: raise RuntimeError(f"step-1 attention LoRA gradient check failed: count={counts['attn']} norm={norms['attn']}")
    if require_experts and (counts["experts"] == 0 or norms["experts"] <= 0.0): raise RuntimeError(f"step-1 3D expert LoRA gradient check failed: count={counts['experts']} norm={norms['experts']}")
    if require_deltanet and (counts["deltanet"] == 0 or norms["deltanet"] <= 0.0): raise RuntimeError(f"step-1 DeltaNet LoRA gradient check failed: count={counts['deltanet']} norm={norms['deltanet']}")
    return {"attn_grad_norm": norms["attn"], "expert_grad_norm": norms["experts"], "shared_expert_grad_norm": norms["shared_expert"],
            "deltanet_grad_norm": norms["deltanet"], "frozen_max_grad_norm": frozen_max, "attn_lora_tensors": counts["attn"],
            "expert_lora_tensors": counts["experts"], "shared_expert_lora_tensors": counts["shared_expert"], "deltanet_lora_tensors": counts["deltanet"]}

def _make_grad_check_callback(require_experts: bool, require_deltanet: bool, log_path: str | None):
    try: from transformers import TrainerCallback
    except ImportError: TrainerCallback = object
    class ExpertGradCheckCallback(TrainerCallback):
        def __init__(self) -> None:
            self.require_experts, self.require_deltanet, self.log_path, self.checked, self.last_report = require_experts, require_deltanet, log_path, False, None
        def on_train_begin(self, args, state, control, **kwargs):
            del control, kwargs
            if getattr(args, "save_steps", None) and getattr(state, "save_steps", None) != args.save_steps:
                print(f"[resume] overriding checkpoint save_steps {state.save_steps} -> {args.save_steps}", flush=True)
                state.save_steps = args.save_steps
        def on_pre_optimizer_step(self, args, state, control, model=None, **kwargs):
            del args, control, kwargs
            if not self.checked and model is not None:
                self.last_report = check_step1_gradients(model.named_parameters(), self.require_experts, self.require_deltanet)
                self.checked = True; print(f"[step-1 grad check PASS] {json.dumps(self.last_report)}", flush=True)
        def on_step_end(self, args, state, control, model=None, **kwargs):
            del args, control, kwargs
            if not self.checked and getattr(state, "global_step", 0) <= 1 and model is not None:
                self.last_report = check_step1_gradients(model.named_parameters(), self.require_experts, self.require_deltanet); self.checked = True
        def on_log(self, args, state, control, logs=None, **kwargs):
            del args, control, kwargs
            if self.log_path and logs:
                with open(self.log_path, "a", encoding="utf-8") as fh: fh.write(json.dumps({"step": getattr(state, "global_step", 0), **logs}) + "\n")
    return ExpertGradCheckCallback()

def _load_jsonl(path: str) -> list[dict[str, Any]]:
    with open(path, "r", encoding="utf-8") as fh: return [json.loads(raw) for raw in fh if raw.strip()]

def verify_dataset(dataset_dir: str, report_out: str | None = None, tokenizer: Any = None, max_seq_length: int = 32768) -> dict[str, Any]:
    """Run CPU-only mask parity + token budget audit across train.jsonl and valid.jsonl."""
    split_paths = ([("train", dataset_dir)] if os.path.isfile(dataset_dir) else
                   [(s, os.path.join(dataset_dir, f"{s}.jsonl")) for s in ("train", "valid") if os.path.exists(os.path.join(dataset_dir, f"{s}.jsonl"))])
    default_dir = os.path.dirname(os.path.abspath(dataset_dir)) if os.path.isfile(dataset_dir) else dataset_dir
    if not split_paths: raise FileNotFoundError(f"no train.jsonl or valid.jsonl found in {dataset_dir}")
    tok, report_splits, violations = (tokenizer if tokenizer is not None else Qwen4FallbackTokenizer()), {}, []
    for split, path in split_paths:
        rows = _load_jsonl(path)
        lengths, total_tok, unmasked_tok, over_max, w1_turns, w0_turns, passed, buckets = [], 0, 0, 0, 0, 0, 0, {}
        for idx, row in enumerate(rows):
            b = str(row.get("bucket", "unknown")); buckets[b] = buckets.get(b, 0) + 1
            for m in row.get("messages") or []:
                if m.get("role") == "assistant": w0_turns += int(m.get("weight", 1) == 0); w1_turns += int(m.get("weight", 1) != 0)
            try:
                enc = render_and_mask_episode(row, tokenizer=tok, max_seq_length=None, require_reasoning="episode", verify_parity=True)
                n_tok, n_act = len(enc["input_ids"]), sum(1 for lbl in enc["labels"] if lbl != IGNORE_INDEX)
                lengths.append(n_tok); total_tok += n_tok; unmasked_tok += n_act; over_max += int(n_tok > max_seq_length); passed += 1
            except Exception as exc:
                violations.append({"split": split, "row_index": idx, "id": row.get("id"), "error": str(exc)})
        lengths.sort()
        pct = lambda q: lengths[min(len(lengths) - 1, int(round((len(lengths) - 1) * q)))] if lengths else 0
        report_splits[split] = {
            "rows": len(rows), "passed_parity": passed, "total_tokens": total_tok, "unmasked_tokens": unmasked_tok,
            "masked_tokens": total_tok - unmasked_tok, "unmasked_ratio": round(unmasked_tok / max(1, total_tok), 4),
            "p50_tokens": pct(0.50), "p95_tokens": pct(0.95), "max_tokens": lengths[-1] if lengths else 0,
            "over_max_seq_count": over_max, "weight1_turns": w1_turns, "weight0_turns": w0_turns, "buckets": buckets}
    report = {"dataset": dataset_dir, "max_seq_length": max_seq_length, "status": "PASS" if not violations else "FAIL",
              "violation_count": len(violations), "violations": violations[:50], "splits": report_splits}
    out_path = report_out or os.path.join(default_dir, "mask_audit_report.json")
    os.makedirs(os.path.dirname(os.path.abspath(out_path)), exist_ok=True)
    with open(out_path, "w", encoding="utf-8") as fh: json.dump(report, fh, indent=2)
    return report

def compute_chunked_masked_ce_loss(hidden_states: Any, labels: Any, lm_head: Callable[[Any], Any], chunk_size: int = 256) -> Any:
    """Exact causal LM cross-entropy over active (label != -100) tokens in bounded-VRAM chunks."""
    import torch
    import torch.nn.functional as F
    from torch.utils.checkpoint import checkpoint

    shift_h = hidden_states[..., :-1, :].reshape(-1, hidden_states.size(-1))
    ctx = torch.cuda.device(shift_h.device) if getattr(shift_h, "is_cuda", False) else contextlib.nullcontext()
    with ctx:
        shift_y = labels[..., 1:].reshape(-1).to(shift_h.device)
        active = shift_y != IGNORE_INDEX
        n_act = int(active.sum().item())
        lm_dev = lm_head.weight.device if hasattr(lm_head, "weight") else shift_h.device
        if n_act == 0:
            z_logits = lm_head(shift_h[:1].to(lm_dev))
            return z_logits.sum() * 0.0
        act_h, act_y = shift_h[active], shift_y[active]

        def _chunk_sum(c_h: Any, c_y: Any) -> Any:
            c_logits = lm_head(c_h.to(lm_dev))
            return F.cross_entropy(c_logits.float(), c_y.to(c_logits.device), reduction="sum")

        total_loss = None
        use_ckpt = bool(torch.is_grad_enabled() and act_h.requires_grad)
        for start in range(0, n_act, chunk_size):
            c_h, c_y = act_h[start : start + chunk_size], act_y[start : start + chunk_size]
            part = checkpoint(_chunk_sum, c_h, c_y, use_reentrant=False) if use_ckpt else _chunk_sum(c_h, c_y)
            total_loss = part if total_loss is None else (total_loss + part.to(total_loss.device))
        assert total_loss is not None
        return total_loss / float(n_act)


def _install_chunked_masked_lm_loss(raw_model: Any, chunk_size: int = 256) -> None:
    """Avoid materializing [B, 26375, 248320] FP32 logits (48 GiB) during training/eval."""
    if not (hasattr(raw_model, "model") and hasattr(raw_model, "lm_head")) or hasattr(raw_model, "_orig_unpatched_forward"):
        return
    orig_forward = raw_model.forward
    raw_model._orig_unpatched_forward = orig_forward
    backbone_sig = set(inspect.signature(raw_model.model.forward).parameters.keys())
    has_var_kw = any(p.kind == inspect.Parameter.VAR_KEYWORD for p in inspect.signature(raw_model.model.forward).parameters.values())

    def _patched_forward(*args: Any, **kwargs: Any) -> Any:
        labels = kwargs.get("labels")
        if labels is None or args:
            return orig_forward(*args, **kwargs)
        call_kw = {k: v for k, v in kwargs.items() if k not in ("labels", "logits_to_keep", "num_items_in_batch") and (has_var_kw or k in backbone_sig)}
        outputs = raw_model.model(**call_kw)
        hidden_states = outputs[0] if isinstance(outputs, tuple) else getattr(outputs, "last_hidden_state", outputs[0])
        loss = compute_chunked_masked_ce_loss(hidden_states, labels, raw_model.lm_head, chunk_size=chunk_size)
        router_logits = getattr(outputs, "router_logits", None)
        if router_logits is not None:
            tcfg = getattr(raw_model.config, "text_config", raw_model.config)
            coef = float(getattr(tcfg, "router_aux_loss_coef", 0.0) or 0.0)
            if coef > 0.0:
                try:
                    from transformers.models.qwen4_moe.modeling_qwen4_moe import load_balancing_loss_func
                    aux = load_balancing_loss_func(router_logits, tcfg.num_experts, tcfg.num_experts_per_tok, kwargs.get("attention_mask"))
                    loss = loss + coef * aux.to(loss.device)
                except Exception:
                    pass
        if hasattr(labels, "device") and loss.device != labels.device:
            loss = loss.to(labels.device)
        if getattr(labels, "is_cuda", False) and getattr(labels.device, "index", None) is not None:
            import torch
            if torch.cuda.current_device() != labels.device.index:
                torch.cuda.set_device(labels.device.index)
        return {"loss": loss}

    raw_model.forward = _patched_forward


def _uninstall_chunked_masked_lm_loss(raw_model: Any) -> None:
    if hasattr(raw_model, "_orig_unpatched_forward"):
        raw_model.forward = raw_model._orig_unpatched_forward
        delattr(raw_model, "_orig_unpatched_forward")
    for sub in raw_model.modules():
        if hasattr(sub, "_orig_cpu_embed_forward"):
            sub.forward = sub._orig_cpu_embed_forward
            delattr(sub, "_orig_cpu_embed_forward")


def _copy_missing_repo_assets(base_model: str, dest_dir: str) -> None:
    """Copy custom Qwen4 tokenizer/processor assets (encoding_qwen4.py, tiktoken.model, tokenizer-compat/)."""
    import shutil
    src_dir = base_model if os.path.isdir(base_model) else None
    if src_dir is None:
        try:
            from huggingface_hub import snapshot_download
            src_dir = snapshot_download(base_model, local_files_only=True)
        except Exception:
            return
    if not src_dir or not os.path.isdir(src_dir):
        return
    for entry in os.listdir(src_dir):
        if entry.startswith(".") or entry.endswith(".safetensors") or entry == "model.safetensors.index.json":
            continue
        s_path, d_path = os.path.join(src_dir, entry), os.path.join(dest_dir, entry)
        if os.path.exists(d_path):
            continue
        if os.path.isdir(s_path):
            shutil.copytree(s_path, d_path)
        elif os.path.isfile(s_path):
            shutil.copy2(s_path, d_path)


def build_qwen4_gpu_device_map(skel: Any, n_gpus: int) -> dict[str, Any]:
    """Build balanced multi-GPU device_map keeping all 40 layers on CUDA and PLE ngram_embedding + unused visual on CPU."""
    dmap: dict[str, Any] = {}
    mod_dict = dict(skel.named_modules())

    if "model.visual" in mod_dict:
        dmap["model.visual"] = "cpu"
    lm_prefix = "model.language_model" if "model.language_model" in mod_dict else ("model" if "model" in mod_dict else "")
    lm_mod = mod_dict.get(lm_prefix)
    if lm_mod is not None:
        layers_mod = dict(lm_mod.named_children()).get("layers")
        num_layers = len(layers_mod) if layers_mod is not None and hasattr(layers_mod, "__len__") else 0
        # Balanced 20/20 split on 2 GPUs; both frozen vocab tables (embed_tokens & lm_head, ~0.97 GiB each) stay on CPU.
        split_0 = num_layers // 2
        for child_name, child_mod in lm_mod.named_children():
            full_child = f"{lm_prefix}.{child_name}" if lm_prefix else child_name
            if child_name != "layers":
                dev: Any = "cpu" if (n_gpus <= 2 and child_name == "embed_tokens") else (0 if child_name in ("embed_tokens", "rotary_emb") else max(0, n_gpus - 1))
                dmap[full_child] = dev
                continue
            for idx, layer_mod in enumerate(child_mod):
                dev = (0 if idx < split_0 else 1) if (n_gpus == 2 and num_layers >= 8) else ((idx * n_gpus) // max(1, num_layers))
                layer_path = f"{full_child}.{idx}"
                layer_children = dict(layer_mod.named_children())
                if "ple" not in layer_children:
                    dmap[layer_path] = dev
                    continue
                for l_cname, l_cmod in layer_children.items():
                    if l_cname != "ple":
                        dmap[f"{layer_path}.{l_cname}"] = dev
                        continue
                    for ple_cname, ple_cmod in l_cmod.named_children():
                        ple_cpath = f"{layer_path}.ple.{ple_cname}"
                        if ple_cname != "ple_embedding":
                            dmap[ple_cpath] = dev
                        else:
                            for emb_cname, _ in ple_cmod.named_children():
                                dmap[f"{ple_cpath}.{emb_cname}"] = "cpu" if emb_cname == "ngram_embedding" else dev
                            for buf_name, _ in ple_cmod.named_buffers(recurse=False):
                                dmap[f"{ple_cpath}.{buf_name}"] = dev
    for top_name, _ in skel.named_children():
        if top_name != "model" and top_name not in dmap:
            # On 2x40GB GPUs, keep frozen lm_head (0.95 GiB + FP32 logit workspace) in CPU RAM;
            # compute_chunked_masked_ce_loss only evaluates it on the ~14.5% active target tokens.
            dmap[top_name] = "cpu" if (n_gpus <= 2 and top_name == "lm_head") else max(0, n_gpus - 1)
    return dmap


def _materialize_offloaded_module_on_cpu(root_mod: Any) -> int:
    """Materialize any meta tensors from accelerate's cpu weights_map onto real CPU RAM and strip AlignDevicesHook."""
    import torch
    from accelerate.hooks import remove_hook_from_module

    count = 0
    for sub in root_mod.modules():
        hook = getattr(sub, "_hf_hook", None)
        w_map = getattr(hook, "weights_map", None) if hook is not None else None
        if w_map is not None:
            for p_key, p_val in list(sub._parameters.items()):
                if p_val is not None and p_val.device.type == "meta" and p_key in w_map:
                    sub._parameters[p_key] = torch.nn.Parameter(w_map[p_key].detach().to("cpu"), requires_grad=False)
            for b_key, b_val in list(sub._buffers.items()):
                if b_val is not None and b_val.device.type == "meta" and b_key in w_map:
                    sub._buffers[b_key] = w_map[b_key].detach().to("cpu")
        remove_hook_from_module(sub, recurse=False)
        for p_key, p_val in list(sub._parameters.items()):
            if p_val is not None:
                if p_val.device.type == "meta":
                    raise RuntimeError(f"offloaded parameter {p_key} remained on meta device")
                if p_val.device.type != "cpu":
                    sub._parameters[p_key] = torch.nn.Parameter(p_val.detach().to("cpu"), requires_grad=False)
                else:
                    p_val.requires_grad_(False)
                count += int(sub._parameters[p_key].numel())
        for b_key, b_val in list(sub._buffers.items()):
            if b_val is not None and b_val.device.type not in ("cpu", "meta"):
                sub._buffers[b_key] = b_val.detach().to("cpu")
    return count


def _pin_ple_embeddings_to_cpu_without_onload(raw_model: Any) -> int:
    """Materialize PLE ngram_embedding & frozen visual tower in CPU RAM & strip AlignDevicesHook."""
    import torch
    from accelerate.hooks import remove_hook_from_module

    pinned = 0
    mod_dict = dict(raw_model.named_modules())
    vis_mod = mod_dict.get("model.visual")
    if vis_mod is not None:
        pinned += _materialize_offloaded_module_on_cpu(vis_mod)
    dmap = getattr(raw_model, "hf_device_map", None) or {}
    if dmap.get("lm_head") == "cpu" and "lm_head" in mod_dict:
        pinned += _materialize_offloaded_module_on_cpu(mod_dict["lm_head"])
    for emb_key, emb_dev in dmap.items():
        if emb_dev == "cpu" and (emb_key == "embed_tokens" or emb_key.endswith(".embed_tokens")) and emb_key in mod_dict:
            emb_mod = mod_dict[emb_key]
            pinned += _materialize_offloaded_module_on_cpu(emb_mod)
            if not hasattr(emb_mod, "_orig_cpu_embed_forward"):
                orig_emb_forward = emb_mod.forward
                def _make_cpu_embed_forward(fn: Callable[..., Any]) -> Callable[..., Any]:
                    def _cpu_embed_forward(input_ids: Any, *args: Any, **kwargs: Any) -> Any:
                        out_dev = torch.device("cuda:0") if torch.cuda.is_available() else (input_ids.device if hasattr(input_ids, "device") else torch.device("cpu"))
                        ids_cpu = input_ids.to("cpu") if hasattr(input_ids, "to") else input_ids
                        out = fn(ids_cpu, *args, **kwargs)
                        return out.to(out_dev, non_blocking=True) if hasattr(out, "to") and out.device != out_dev else out
                    return _cpu_embed_forward
                emb_mod._orig_cpu_embed_forward = orig_emb_forward
                emb_mod.forward = _make_cpu_embed_forward(orig_emb_forward)

    for mod_name, mod in list(mod_dict.items()):
        if not mod_name.endswith(".ple_embedding"):
            continue
        parent_ple = mod_dict.get(mod_name.rsplit(".", 1)[0])
        layer_dev = None
        if parent_ple is not None:
            for p in parent_ple.parameters(recurse=True):
                if p.device.type == "cuda":
                    layer_dev = p.device
                    break
        if layer_dev is None and torch.cuda.is_available():
            layer_dev = torch.device("cuda:0")

        ngram_emb = getattr(mod, "ngram_embedding", None)
        if ngram_emb is not None:
            pinned += _materialize_offloaded_module_on_cpu(ngram_emb)

        remove_hook_from_module(mod, recurse=False)
        if layer_dev is not None:
            for b_key, b_val in list(mod._buffers.items()):
                if b_val is not None and b_val.device != layer_dev:
                    mod._buffers[b_key] = b_val.to(layer_dev)
    for p_name, p_val in raw_model.named_parameters():
        if p_val.device.type == "meta":
            raise RuntimeError(f"parameter {p_name} unexpectedly remained on meta device after load")
    return pinned


def _resolve_hf_model_cls(model_id: str) -> tuple[Any, Any]:
    import transformers
    from transformers import AutoConfig, AutoModelForCausalLM
    cfg = AutoConfig.from_pretrained(model_id, trust_remote_code=True)
    archs = getattr(cfg, "architectures", None) or []
    if any(str(a).endswith("ForConditionalGeneration") for a in archs) and hasattr(transformers, "AutoModelForImageTextToText"):
        return cfg, transformers.AutoModelForImageTextToText
    return cfg, AutoModelForCausalLM


def _load_hf_causal_or_vlm(model_id: str, **kwargs: Any) -> Any:
    from transformers import PreTrainedModel
    if "use_kernels" in inspect.signature(PreTrainedModel.from_pretrained).parameters:
        kwargs.setdefault("use_kernels", False)
    _, auto_cls = _resolve_hf_model_cls(model_id)
    return auto_cls.from_pretrained(model_id, **kwargs)


def _install_cuda_device_sync_hooks(raw_model: Any) -> int:
    """Keep torch.cuda.current_device() aligned with each layer's OWN target GPU (not previous layer's input)."""
    import torch
    if not torch.cuda.is_available() or torch.cuda.device_count() <= 1:
        return 0

    def _resolve_target_gpu(mod: Any) -> int | None:
        hook = getattr(mod, "_hf_hook", None)
        edev = getattr(hook, "execution_device", None) if hook is not None else None
        if isinstance(edev, int):
            return edev
        if isinstance(edev, torch.device) and edev.type == "cuda" and edev.index is not None:
            return edev.index
        for p in mod.parameters(recurse=True):
            if p.device.type == "cuda" and p.device.index is not None:
                return p.device.index
        return None

    hooked = 0
    for name, mod in raw_model.named_modules():
        if name == "lm_head" or (".layers." in name and name.rsplit(".", 1)[-1].isdigit()):
            target_gpu = _resolve_target_gpu(mod)
            if target_gpu is None:
                continue
            def _make_hook(dev_idx: int):
                def _sync_dev_hook(_m: Any, _inputs: tuple[Any, ...]) -> None:
                    if torch.cuda.current_device() != dev_idx:
                        torch.cuda.set_device(dev_idx)
                return _sync_dev_hook
            mod.register_forward_pre_hook(_make_hook(target_gpu))
            hooked += 1
    return hooked


def _apply_backend_overrides(raw_model: Any, experts_impl: str | None, attn_impl: str | None) -> None:
    for cfg in (getattr(raw_model, "config", None), getattr(getattr(raw_model, "config", None), "text_config", None)):
        if cfg is None:
            continue
        if experts_impl:
            cfg._experts_implementation = experts_impl
            cfg.experts_implementation = experts_impl
        if attn_impl:
            cfg._attn_implementation = attn_impl
    if experts_impl or attn_impl:
        for mod in raw_model.modules():
            mcfg = getattr(mod, "config", None)
            if mcfg is not None:
                if experts_impl:
                    mcfg._experts_implementation = experts_impl
                if attn_impl:
                    mcfg._attn_implementation = attn_impl


def _validate_encoded_token_bounds(splits: Sequence[tuple[str, Sequence[dict[str, Any]]]], vocab_limit: int) -> dict[str, int]:
    min_id, max_id, count = None, -1, 0
    for split_name, rows in splits:
        for idx, row in enumerate(rows):
            ids = row["input_ids"]
            if not ids:
                raise RuntimeError(f"empty input_ids at {split_name}[{idx}]")
            lo, hi = min(ids), max(ids)
            if lo < 0 or (vocab_limit > 0 and hi >= vocab_limit):
                raise RuntimeError(f"out-of-bounds token id in {split_name}[{idx}]: min={lo} max={hi} vocab_limit={vocab_limit}")
            min_id = lo if min_id is None else min(min_id, lo)
            max_id = max(max_id, hi)
            count += len(ids)
    return {"min_token_id": int(min_id or 0), "max_token_id": int(max_id), "checked_tokens": count}


def _patch_triton_autotuner_oom_guard() -> bool:
    """Skip Triton autotune candidates that trigger CUDA OOM (e.g. high-register FLA configs) instead of aborting."""
    try:
        import torch
        from triton.runtime.autotuner import Autotuner
    except Exception:
        return False
    if getattr(Autotuner._bench, "_ailang_oom_guarded", False):
        return True
    orig_bench = Autotuner._bench

    def _safe_bench(self: Any, *args: Any, **kwargs: Any) -> Any:
        try:
            return orig_bench(self, *args, **kwargs)
        except Exception as exc:
            if "out of memory" in str(exc).lower():
                if torch.cuda.is_available():
                    torch.cuda.empty_cache()
                return [float("inf"), float("inf"), float("inf")]
            raise

    _safe_bench._ailang_oom_guarded = True  # type: ignore[attr-defined]
    Autotuner._bench = _safe_bench  # type: ignore[method-assign]
    return True


def _load_peft_checkpoint_in_place(target_model: Any, resume_from_checkpoint: str, *, load_fn: Any = None, set_fn: Any = None) -> int:
    """Load PEFT LoRA weights directly into an already-dispatched multi-GPU model without calling accelerate.dispatch_model()."""
    if load_fn is None or set_fn is None:
        from peft import load_peft_weights, set_peft_model_state_dict
        load_fn = load_fn or load_peft_weights
        set_fn = set_fn or set_peft_model_state_dict
    adapter_weights = load_fn(resume_from_checkpoint, device="cpu")
    res = set_fn(target_model, adapter_weights)
    unexpected = getattr(res, "unexpected_keys", None) or []
    if unexpected:
        raise RuntimeError(f"unexpected keys loading PEFT checkpoint {resume_from_checkpoint}: {unexpected[:10]}")
    for p_name, p_val in target_model.named_parameters():
        if getattr(p_val, "device", None) is not None and getattr(p_val.device, "type", None) == "meta":
            raise RuntimeError(f"parameter {p_name} unexpectedly moved to meta device during checkpoint resume")
    print(f"[resume] loaded {len(adapter_weights)} LoRA tensors in-place from {resume_from_checkpoint} (no accelerate re-dispatch)", flush=True)
    return len(adapter_weights)


def _make_safe_resume_trainer_cls(base_trainer_cls: type) -> type:
    class _Qwen4SafeResumeTrainer(base_trainer_cls):
        def _load_from_checkpoint(self, resume_from_checkpoint: str, model: Any = None) -> None:
            target_model = self.model if model is None else model
            if os.path.isfile(os.path.join(resume_from_checkpoint, "adapter_config.json")):
                _load_peft_checkpoint_in_place(target_model, resume_from_checkpoint)
                return
            super()._load_from_checkpoint(resume_from_checkpoint, model=model)
    return _Qwen4SafeResumeTrainer


def _ensure_optional_tokenizer_deps() -> None:
    """Stub SGLang-only xgrammar hook if wheel absent so HF check_imports() never aborts."""
    import importlib.util, types
    if importlib.util.find_spec("xgrammar") is None and "xgrammar" not in sys.modules:
        mod = types.ModuleType("xgrammar")
        mod.TokenizerInfo = object  # type: ignore[attr-defined]
        sys.modules["xgrammar"] = mod


def run_training(args: argparse.Namespace) -> dict[str, Any]:
    """Run cloud QLoRA or multi-GPU BF16 LoRA training with 3D expert target_parameters & step-1 grad guard."""
    import torch
    from peft import LoraConfig, PeftModel, get_peft_model, prepare_model_for_kbit_training
    from transformers import AutoProcessor, AutoTokenizer, BitsAndBytesConfig, Trainer, TrainingArguments

    _ensure_optional_tokenizer_deps()
    _patch_triton_autotuner_oom_guard()
    tok = ensure_qwen4_thinking_template(AutoTokenizer.from_pretrained(args.base_model, trust_remote_code=True))
    tok.pad_token_id = tok.eos_token_id if tok.pad_token_id is None else tok.pad_token_id
    os.makedirs(args.output_dir, exist_ok=True)
    if verify_dataset(args.dataset, os.path.join(args.output_dir, "mask_audit_report.json"), tok, args.max_seq_length)["violation_count"]:
        raise RuntimeError("mask parity audit failed before GPU training")
    train_enc = [e for e in (render_and_mask_episode(r, tok, args.max_seq_length, require_reasoning="episode", verify_parity=False) for r in _load_jsonl(os.path.join(args.dataset, "train.jsonl"))) if any(l != IGNORE_INDEX for l in e["labels"])]
    valid_path = os.path.join(args.dataset, "valid.jsonl")
    valid_enc = [e for e in (render_and_mask_episode(r, tok, args.max_seq_length, require_reasoning="episode", verify_parity=False) for r in _load_jsonl(valid_path)) if any(l != IGNORE_INDEX for l in e["labels"])] if os.path.exists(valid_path) else []
    cfg_probe, _ = _resolve_hf_model_cls(args.base_model)
    tcfg_probe = getattr(cfg_probe, "text_config", cfg_probe)
    vocab_limit = int(getattr(tcfg_probe, "vocab_size", 0) or 0)
    tok_bounds = _validate_encoded_token_bounds([("train", train_enc), ("valid", valid_enc)], vocab_limit)
    print(f"[dataset] train_rows={len(train_enc)} valid_rows={len(valid_enc)} vocab_limit={vocab_limit} bounds={tok_bounds}", flush=True)

    raw_base_model = None
    if args.use_unsloth:
        from unsloth import FastLanguageModel
        kw: dict[str, Any] = {"model_name": args.base_model, "max_seq_length": args.max_seq_length, "dtype": torch.bfloat16, "load_in_4bit": not args.bf16_lora}
        if "gguf_packed" in inspect.signature(FastLanguageModel.from_pretrained).parameters: kw["gguf_packed"] = True
        model, tok = FastLanguageModel.from_pretrained(**kw); ensure_qwen4_thinking_template(tok)
    elif args.bf16_lora:
        from accelerate import init_empty_weights
        n_gpus = torch.cuda.device_count()
        dmap: Any = "auto"
        if n_gpus >= 1:
            cfg_obj, auto_cls = _resolve_hf_model_cls(args.base_model)
            with init_empty_weights():
                skel = auto_cls.from_config(cfg_obj, trust_remote_code=True)
            dmap = build_qwen4_gpu_device_map(skel, n_gpus)
            del skel
            print(f"[bf16-lora] explicit {n_gpus}-GPU device_map entries={len(dmap)} cpu_keys={[k for k, v in dmap.items() if v == 'cpu']}", flush=True)
        load_kw: dict[str, Any] = {"dtype": torch.bfloat16, "device_map": dmap, "trust_remote_code": True}
        if getattr(args, "attn_impl", None):
            load_kw["attn_implementation"] = args.attn_impl
        raw_base_model = _load_hf_causal_or_vlm(args.base_model, **load_kw)
        _apply_backend_overrides(raw_base_model, getattr(args, "experts_impl", None), getattr(args, "attn_impl", None))
        pinned_ple = _pin_ple_embeddings_to_cpu_without_onload(raw_base_model)
        hooked_devs = _install_cuda_device_sync_hooks(raw_base_model)
        print(f"[bf16-lora] pinned_cpu_ple_params={pinned_ple:,} cuda_sync_hooks={hooked_devs} experts_impl={getattr(args, 'experts_impl', None) or 'auto'} attn_impl={getattr(args, 'attn_impl', None) or 'default'} hf_device_map={getattr(raw_base_model, 'hf_device_map', None)}", flush=True)
        for p_name, p_obj in raw_base_model.named_parameters():
            if ".mlp.experts." in p_name and p_obj.device.type != "cuda":
                raise RuntimeError(f"MoE expert tensor {p_name} was placed on {p_obj.device} instead of CUDA")
        raw_base_model.gradient_checkpointing_enable(gradient_checkpointing_kwargs={"use_reentrant": False})
        if hasattr(raw_base_model, "enable_input_require_grads"):
            raw_base_model.enable_input_require_grads()
        _install_chunked_masked_lm_loss(raw_base_model, chunk_size=256)
        model = raw_base_model
    else:
        bnb = BitsAndBytesConfig(load_in_4bit=True, bnb_4bit_quant_type="nf4", bnb_4bit_compute_dtype=torch.bfloat16, bnb_4bit_use_double_quant=True)
        raw_base_model = _load_hf_causal_or_vlm(
            args.base_model, quantization_config=bnb, dtype=torch.bfloat16, device_map="auto", trust_remote_code=True
        )
        model = prepare_model_for_kbit_training(raw_base_model, use_gradient_checkpointing=True)
        _install_chunked_masked_lm_loss(raw_base_model, chunk_size=256)

    peft_cfg = configure_qwen_peft_targets(
        model.named_modules(), model.named_parameters(),
        include_routed_experts=not getattr(args, "no_routed_expert_lora", False),
    )
    print(f"[arch] is_moe={peft_cfg['is_moe']} frozen_ple_params={peft_cfg['frozen_ple_param_count']:,} total_params={peft_cfg['total_param_count']:,} "
          f"targets={peft_cfg['target_modules']} target_parameters={peft_cfg['target_parameters']}", flush=True)
    lora_kw: dict[str, Any] = {"r": args.lora_rank, "lora_alpha": args.lora_alpha, "lora_dropout": args.lora_dropout,
                              "bias": "none", "task_type": "CAUSAL_LM", "target_modules": peft_cfg["target_modules"]}
    if peft_cfg["target_parameters"]:
        if "target_parameters" not in inspect.signature(LoraConfig.__init__).parameters:
            raise RuntimeError("Installed peft lacks LoraConfig(target_parameters=...) for 3D MoE experts; upgrade peft>=0.14")
        lora_kw["target_parameters"] = peft_cfg["target_parameters"]
    if args.use_unsloth:
        from unsloth import FastLanguageModel
        model = FastLanguageModel.get_peft_model(model, use_gradient_checkpointing="unsloth", **{k: v for k, v in lora_kw.items() if k != "task_type"})
    else:
        model = get_peft_model(model, LoraConfig(**lora_kw))

    if getattr(model, "hf_device_map", None) or (raw_base_model is not None and getattr(raw_base_model, "hf_device_map", None)):
        model.is_parallelizable = True
        model.model_parallel = True

    post_freeze = freeze_qwen4_non_lora_params(model.named_parameters())
    print(f"[peft] trainable_params={post_freeze['trainable_param_count']:,} frozen_ple_params={post_freeze['frozen_ple_param_count']:,}", flush=True)
    pad_id = int(tok.pad_token_id if tok.pad_token_id is not None else 0)
    def collate_fn(features: list[dict[str, Any]]) -> dict[str, torch.Tensor]:
        ml = max(len(f["input_ids"]) for f in features)
        return {"input_ids": torch.tensor([f["input_ids"] + [pad_id] * (ml - len(f["input_ids"])) for f in features], dtype=torch.long),
                "attention_mask": torch.tensor([f["attention_mask"] + [0] * (ml - len(f["input_ids"])) for f in features], dtype=torch.long),
                "labels": torch.tensor([f["labels"] + [IGNORE_INDEX] * (ml - len(f["input_ids"])) for f in features], dtype=torch.long)}

    is_preflight = getattr(args, "mode", "train") == "preflight"
    grad_log_path = None if is_preflight else os.path.join(args.output_dir, "loss_log.jsonl")
    grad_cb = _make_grad_check_callback(bool(peft_cfg["target_parameters"]), peft_cfg["has_deltanet"], grad_log_path)
    effective_max_steps = 2 if is_preflight else (-1 if args.num_train_epochs and args.num_train_epochs > 0 else args.max_steps)
    effective_save_steps = args.save_steps if args.save_steps and args.save_steps > 0 else max(25, args.max_steps if args.max_steps > 0 else 100)
    import importlib.util
    optim_name = "paged_adamw_8bit" if importlib.util.find_spec("bitsandbytes") is not None else "adamw_torch"
    print(f"[optim] selected optimizer={optim_name} mode={args.mode}", flush=True)
    est_steps_per_ep = max(1, math.ceil(len(train_enc) / max(1, args.per_device_train_batch_size * args.gradient_accumulation_steps)))
    est_total_steps = effective_max_steps if effective_max_steps > 0 else max(1, int(math.ceil(est_steps_per_ep * float(args.num_train_epochs or 1.0))))
    warmup_n = 1 if is_preflight else min(25, max(2, est_total_steps // 10))
    t_args = TrainingArguments(
        output_dir=args.output_dir, max_steps=effective_max_steps,
        num_train_epochs=args.num_train_epochs if (not is_preflight and args.num_train_epochs and args.num_train_epochs > 0) else 1.0,
        per_device_train_batch_size=args.per_device_train_batch_size,
        per_device_eval_batch_size=1,
        gradient_accumulation_steps=args.gradient_accumulation_steps, learning_rate=args.learning_rate,
        optim=optim_name, lr_scheduler_type="cosine", warmup_steps=warmup_n, max_grad_norm=1.0, bf16=True,
        gradient_checkpointing=True, gradient_checkpointing_kwargs={"use_reentrant": False},
        prediction_loss_only=True, logging_steps=1,
        save_strategy="no" if is_preflight else "steps",
        save_steps=effective_save_steps, save_total_limit=3,
        eval_strategy="steps" if (valid_enc and not is_preflight) else "no",
        eval_steps=min(max(25, effective_save_steps), max(100, effective_save_steps * 2)) if (valid_enc and not is_preflight and est_total_steps <= 200) else (max(100, effective_save_steps * 2) if (valid_enc and not is_preflight) else None),
        remove_unused_columns=False, ddp_find_unused_parameters=False, report_to=[])
    resume_ckpt = None
    if not is_preflight and args.resume_if_exists and os.path.isdir(args.output_dir):
        ckpts = sorted([d for d in os.listdir(args.output_dir) if d.startswith("checkpoint-")], key=lambda s: int(s.split("-")[-1]) if s.split("-")[-1].isdigit() else 0)
        if ckpts:
            resume_ckpt = os.path.join(args.output_dir, ckpts[-1])
    trainer_cls = _make_safe_resume_trainer_cls(Trainer)
    res = trainer_cls(model=model, args=t_args, train_dataset=train_enc, eval_dataset=(valid_enc if not is_preflight else None) or None, data_collator=collate_fn, callbacks=[grad_cb]).train(resume_from_checkpoint=resume_ckpt)
    if is_preflight:
        torch.cuda.synchronize()
        pf_summary = {"status": "PREFLIGHT_PASS", "experts_impl": getattr(args, "experts_impl", None) or "auto",
                      "attn_impl": getattr(args, "attn_impl", None) or "default", "train_loss": float(res.training_loss),
                      "step1_gradients": grad_cb.last_report}
        print(f"[preflight PASS] {json.dumps(pf_summary)}", flush=True)
        return pf_summary
    adapter_dir = os.path.join(args.output_dir, "adapter"); model.save_pretrained(adapter_dir); tok.save_pretrained(adapter_dir)
    _copy_missing_repo_assets(args.base_model, adapter_dir)
    if args.export_merged_dir:
        os.makedirs(args.export_merged_dir, exist_ok=True)
        if raw_base_model is not None:
            _uninstall_chunked_masked_lm_loss(raw_base_model)
        if args.use_unsloth and hasattr(model, "save_pretrained_merged"):
            model.save_pretrained_merged(args.export_merged_dir, tok, save_method="merged_16bit")
        elif args.bf16_lora:
            merged = model.merge_and_unload(safe_merge=True)
            merged.save_pretrained(args.export_merged_dir, safe_serialization=True, max_shard_size="5GB")
            tok.save_pretrained(args.export_merged_dir)
        else:
            base_bf16 = _load_hf_causal_or_vlm(args.base_model, dtype=torch.bfloat16, device_map="cpu", trust_remote_code=True)
            PeftModel.from_pretrained(base_bf16, adapter_dir).merge_and_unload().save_pretrained(args.export_merged_dir, safe_serialization=True, max_shard_size="5GB")
            tok.save_pretrained(args.export_merged_dir)
        try:
            AutoProcessor.from_pretrained(args.base_model, trust_remote_code=True).save_pretrained(args.export_merged_dir)
        except Exception:
            pass
        _copy_missing_repo_assets(args.base_model, args.export_merged_dir)
    summary = {"base_model": args.base_model, "adapter_dir": adapter_dir, "export_merged_dir": args.export_merged_dir,
               "train_loss": float(res.training_loss), "step1_gradients": grad_cb.last_report,
               "trainable_params": post_freeze["trainable_param_count"], "frozen_ple_params": post_freeze["frozen_ple_param_count"]}
    with open(os.path.join(args.output_dir, "train_summary.json"), "w", encoding="utf-8") as fh: json.dump(summary, fh, indent=2)
    return summary

def build_parser() -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(description="Qwen4-35B-A3B / Qwen3.8-27B ChatML masker & QLoRA trainer")
    for flag, kw in [
        ("--mode", dict(choices=("verify-only", "preflight", "train"), default="verify-only")), ("--dataset", dict(required=True)),
        ("--base-model", dict(default=DEFAULT_BASE_MODEL)), ("--output-dir", dict(default="./qwen4_sft_out")),
        ("--report-out", dict(default=None)), ("--max-steps", dict(type=int, default=100)),
        ("--num-train-epochs", dict(type=float, default=0.0)), ("--save-steps", dict(type=int, default=0)),
        ("--resume-if-exists", dict(action="store_true")),
        ("--max-seq-length", dict(type=int, default=16384)), ("--lora-rank", dict(type=int, default=32)),
        ("--lora-alpha", dict(type=int, default=64)), ("--lora-dropout", dict(type=float, default=0.0)),
        ("--learning-rate", dict(type=float, default=2e-5)), ("--per-device-train-batch-size", dict(type=int, default=1)),
        ("--gradient-accumulation-steps", dict(type=int, default=8)), ("--use-unsloth", dict(action="store_true")),
        ("--bf16-lora", dict(action="store_true")),
        ("--no-routed-expert-lora", dict(action="store_true")),
        ("--experts-impl", dict(default=None)),
        ("--attn-impl", dict(default=None)),
        ("--export-merged-dir", dict(default=None))]:
        ap.add_argument(flag, **kw)
    return ap

def main(argv: Sequence[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    if args.mode == "verify-only":
        tok = None
        if os.path.isdir(args.base_model):
            from transformers import AutoTokenizer
            tok = AutoTokenizer.from_pretrained(args.base_model, trust_remote_code=True)
        rep = verify_dataset(args.dataset, args.report_out, tok, args.max_seq_length)
        print(json.dumps(rep, indent=2))
        return 0 if rep["violation_count"] == 0 else 1
    print(json.dumps(run_training(args), indent=2))
    return 0

if __name__ == "__main__":
    sys.exit(main())
