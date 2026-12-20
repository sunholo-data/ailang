#!/usr/bin/env python3
"""Inject Qwen4 BPE merges + chat_template into a GGUF v3 file without re-quantizing.

Why: Qwen/Qwen4-35B-A3B stores its primary tokenizer as tiktoken.model and places its
HF BPE merges & Jinja chat template under tokenizer-compat/. When llama.cpp converts
merged_bf16/ via tiktoken, tokenizer.ggml.tokens (248,320) is populated identically to
tokenizer-compat/tokenizer.json (0 mismatches), but tokenizer.ggml.merges and
tokenizer.chat_template are omitted, causing llama-server / Ollama to fail with:
    error loading model vocabulary: cannot find tokenizer merges in model file

This tool reads the GGUF v3 header, asserts 0 token mismatches against tokenizer.json,
adds tokenizer.ggml.merges (string[]) and tokenizer.chat_template (string), preserves
exact GGUF alignment (default 32 bytes), and streams the tensor payload byte-for-byte.
"""
from __future__ import annotations

import argparse
import json
import os
import struct
import sys
import time
from typing import Any

GGUF_TYPE_UINT8 = 0
GGUF_TYPE_INT8 = 1
GGUF_TYPE_UINT16 = 2
GGUF_TYPE_INT16 = 3
GGUF_TYPE_UINT32 = 4
GGUF_TYPE_INT32 = 5
GGUF_TYPE_FLOAT32 = 6
GGUF_TYPE_BOOL = 7
GGUF_TYPE_STRING = 8
GGUF_TYPE_ARRAY = 9
GGUF_TYPE_UINT64 = 10
GGUF_TYPE_INT64 = 11
GGUF_TYPE_FLOAT64 = 12

_SCALAR_FMT = {
    GGUF_TYPE_UINT8: "<B",
    GGUF_TYPE_INT8: "<b",
    GGUF_TYPE_UINT16: "<H",
    GGUF_TYPE_INT16: "<h",
    GGUF_TYPE_UINT32: "<I",
    GGUF_TYPE_INT32: "<i",
    GGUF_TYPE_FLOAT32: "<f",
    GGUF_TYPE_BOOL: "<?",
    GGUF_TYPE_UINT64: "<Q",
    GGUF_TYPE_INT64: "<q",
    GGUF_TYPE_FLOAT64: "<d",
}


def _read_exact(fh: Any, n: int) -> bytes:
    buf = fh.read(n)
    if len(buf) != n:
        raise EOFError(f"unexpected EOF: wanted {n} bytes, got {len(buf)}")
    return buf


def _read_str_bytes(fh: Any) -> bytes:
    n = struct.unpack("<Q", _read_exact(fh, 8))[0]
    return _read_exact(fh, n)


def _skip_and_capture_val(fh: Any, vtype: int) -> tuple[bytes, Any]:
    start = fh.tell()
    if vtype in _SCALAR_FMT:
        fmt = _SCALAR_FMT[vtype]
        raw = _read_exact(fh, struct.calcsize(fmt))
        return raw, struct.unpack(fmt, raw)[0]
    if vtype == GGUF_TYPE_STRING:
        n_raw = _read_exact(fh, 8)
        n = struct.unpack("<Q", n_raw)[0]
        s_raw = _read_exact(fh, n)
        return n_raw + s_raw, s_raw.decode("utf-8", errors="replace")
    if vtype == GGUF_TYPE_ARRAY:
        hdr = _read_exact(fh, 12)
        et, count = struct.unpack("<IQ", hdr)
        if et in _SCALAR_FMT:
            sz = struct.calcsize(_SCALAR_FMT[et]) * count
            body = _read_exact(fh, sz)
            return hdr + body, None
        if et == GGUF_TYPE_STRING:
            parts = [hdr]
            vals: list[str] = []
            for _ in range(count):
                n_raw = _read_exact(fh, 8)
                n = struct.unpack("<Q", n_raw)[0]
                s_raw = _read_exact(fh, n)
                parts.append(n_raw)
                parts.append(s_raw)
                vals.append(s_raw.decode("utf-8", errors="replace"))
            return b"".join(parts), vals
        raise ValueError(f"unsupported nested array element type {et} at offset {start}")
    raise ValueError(f"unsupported GGUF value type {vtype} at offset {start}")


def _encode_str(s: str) -> bytes:
    b = s.encode("utf-8")
    return struct.pack("<Q", len(b)) + b


def _encode_kv_string(key: str, val: str) -> bytes:
    return _encode_str(key) + struct.pack("<I", GGUF_TYPE_STRING) + _encode_str(val)


def _encode_kv_str_array(key: str, items: list[str]) -> bytes:
    out = [_encode_str(key), struct.pack("<IIQ", GGUF_TYPE_ARRAY, GGUF_TYPE_STRING, len(items))]
    for it in items:
        out.append(_encode_str(it))
    return b"".join(out)


def patch_gguf(src_path: str, dst_path: str, tokenizer_json_path: str, chat_template_path: str | None) -> None:
    tok_json = json.load(open(tokenizer_json_path, encoding="utf-8"))
    raw_merges = tok_json["model"]["merges"]
    merges = [" ".join(m) if isinstance(m, (list, tuple)) else str(m) for m in raw_merges]
    inv_vocab = {v: k for k, v in tok_json["model"]["vocab"].items()}
    for at in tok_json.get("added_tokens", []):
        inv_vocab[at["id"]] = at["content"]
    chat_tpl = open(chat_template_path, encoding="utf-8").read() if chat_template_path else None

    src_size = os.path.getsize(src_path)
    t0 = time.perf_counter()
    with open(src_path, "rb") as fin:
        magic, ver, n_tensors, n_kv = struct.unpack("<4sIQQ", _read_exact(fin, 24))
        if magic != b"GGUF" or ver != 3:
            raise ValueError(f"expected GGUF v3, got magic={magic!r} ver={ver}")

        kv_entries: list[tuple[str, bytes]] = []
        alignment = 32
        gguf_tokens: list[str] | None = None
        for _ in range(n_kv):
            k_bytes = _read_str_bytes(fin)
            k = k_bytes.decode("utf-8")
            vt_raw = _read_exact(fin, 4)
            vt = struct.unpack("<I", vt_raw)[0]
            val_raw, parsed = _skip_and_capture_val(fin, vt)
            if k == "general.alignment" and isinstance(parsed, int):
                alignment = parsed
            if k == "tokenizer.ggml.tokens":
                gguf_tokens = parsed
            kv_entries.append((k, struct.pack("<Q", len(k_bytes)) + k_bytes + vt_raw + val_raw))

        if gguf_tokens is None:
            raise RuntimeError("missing tokenizer.ggml.tokens in source GGUF")
        mismatches = sum(1 for i, tok_s in inv_vocab.items() if i >= len(gguf_tokens) or gguf_tokens[i] != tok_s)
        if mismatches:
            raise RuntimeError(f"refusing to inject merges: {mismatches} token mismatches vs {tokenizer_json_path}")
        print(f"[verify] 0 mismatches across {len(inv_vocab):,} vocab entries; merges={len(merges):,} alignment={alignment}", flush=True)

        # Read raw tensor info table up to data start
        ti_start = fin.tell()
        for _ in range(n_tensors):
            _read_str_bytes(fin)  # name
            n_dims = struct.unpack("<I", _read_exact(fin, 4))[0]
            _read_exact(fin, 8 * n_dims)  # dims
            _read_exact(fin, 4 + 8)  # ggml_type + offset
        ti_end = fin.tell()
        fin.seek(ti_start)
        tensor_infos_raw = _read_exact(fin, ti_end - ti_start)

        src_data_offset = (ti_end + alignment - 1) // alignment * alignment
        payload_bytes = src_size - src_data_offset
        fin.seek(src_data_offset)

        # Replace or append merges and chat_template
        filtered_kv = [raw for k, raw in kv_entries if k not in ("tokenizer.ggml.merges", "tokenizer.chat_template")]
        filtered_kv.append(_encode_kv_str_array("tokenizer.ggml.merges", merges))
        if chat_tpl is not None:
            filtered_kv.append(_encode_kv_string("tokenizer.chat_template", chat_tpl))

        tmp_dst = dst_path + ".tmp"
        with open(tmp_dst, "wb") as fout:
            fout.write(struct.pack("<4sIQQ", b"GGUF", 3, n_tensors, len(filtered_kv)))
            for kv_raw in filtered_kv:
                fout.write(kv_raw)
            fout.write(tensor_infos_raw)
            pos = fout.tell()
            pad = ((pos + alignment - 1) // alignment * alignment) - pos
            if pad:
                fout.write(b"\x00" * pad)
            print(f"[write] header={fout.tell():,} bytes, streaming {payload_bytes / (1024**3):.2f} GiB tensor payload...", flush=True)
            copied = 0
            chunk_sz = 64 * 1024 * 1024
            while True:
                buf = fin.read(chunk_sz)
                if not buf:
                    break
                fout.write(buf)
                copied += len(buf)
                if copied % (4 * 1024**3) < chunk_sz:
                    dt = time.perf_counter() - t0
                    print(f"[write] {copied / (1024**3):.2f} / {payload_bytes / (1024**3):.2f} GiB ({copied / (1024**2 * max(0.1, dt)):.1f} MiB/s)", flush=True)
        if copied != payload_bytes:
            raise RuntimeError(f"short copy: copied={copied} expected={payload_bytes}")
        os.replace(tmp_dst, dst_path)
        dt = time.perf_counter() - t0
        print(f"[done] wrote {dst_path} ({os.path.getsize(dst_path) / (1024**3):.2f} GiB) in {dt:.1f}s", flush=True)


def main() -> int:
    ap = argparse.ArgumentParser(description="Inject Qwen4 BPE merges & chat_template into a GGUF v3 file")
    ap.add_argument("--src", required=True)
    ap.add_argument("--dst", required=True)
    ap.add_argument("--tokenizer-json", required=True)
    ap.add_argument("--chat-template", default=None)
    args = ap.parse_args()
    patch_gguf(args.src, args.dst, args.tokenizer_json, args.chat_template)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
