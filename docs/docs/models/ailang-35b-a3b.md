---
displayed_sidebar: tutorialSidebar
title: Run Qwen4 35B-A3B locally
sidebar_label: Qwen4 35B-A3B
description: Serve stock Qwen4 with Ollama on Apple Silicon and choose an AILANG teaching prompt for your agent.
reviewed: 2026-12-31
reviewBy: 2027-03-31
---

# Run Qwen4 35B-A3B locally

Use the stock Ollama model on a Mac with at least 32 GB of memory. The AILANG team hasn't published its Qwen fine-tunes. The stock model solved more held-out tasks than any of the three fine-tunes.

## Start Ollama

Use Ollama 0.40.21 or later. Keep the model files on the internal SSD because Qwen reads part of its embedding table from disk during generation.

If Ollama is already running, quit it before starting a server with the study's four parallel workers.

```bash
OLLAMA_NUM_PARALLEL=4 \
OLLAMA_CONTEXT_LENGTH=131072 \
OLLAMA_FLASH_ATTENTION=1 \
OLLAMA_KV_CACHE_TYPE=q8_0 \
ollama serve
```

In another terminal, download the model and select `qwen4:35b-a3b` in your agent.

```bash
ollama pull qwen4:35b-a3b
```

## Choose a teaching prompt

Start with the full prompt. In the [local study](../finetuning/qwen4-35b-a3b.md), stock Qwen solved 21 of 24 tasks with either prompt. The full prompt (`v0.16.21`) took 35.8 minutes for the suite, compared with 47.7 minutes for `ft-compact-v1`.

Use the [prompt export commands](./index.md#teaching-prompts) to configure your agent. With the compact prompt, give the agent access to `ailang docs` so it can look up standard library signatures.

## Performance on an M4 Max

The study used the Q4_K_M model on a Mac Studio with 128 GB of memory. It measured 84.6 tokens per second with one stream and 104.1 tokens per second **in total** across four streams. The four streams used 23 GB of GPU memory with a 131,072-token context per stream.
