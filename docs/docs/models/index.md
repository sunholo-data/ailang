---
title: Local Open-Weight Models
description: Choose between the AILANG 12B fine-tune and stock Qwen4 35B-A3B and select a teaching prompt for local coding.
reviewed: 2026-12-31
reviewBy: 2027-03-31
---

# Local Open-Weight Models

## Choosing Between Models

| Hardware | Model and setup |
|---|---|
| 16–24 GB Apple Silicon Mac | [AILANG 12B](./ailang-12b.md), a Gemma 4 fine-tune. Use MLX 4-bit or the Ollama `:nvfp4` build. |
| Mac with 32 GB or more | Run the default AILANG 12B build in Ollama, or try [stock Qwen4 35B-A3B](./ailang-35b-a3b.md) for multi-file tasks. Keep Qwen’s weights on the internal SSD. |

Use `qwen4:35b-a3b` in Ollama. On the [24 held-out tasks](../finetuning/qwen4-35b-a3b.md), the stock model solved 21 and the best AILANG fine-tune of Qwen solved 16. The project hasn’t published those fine-tuned weights.

## Teaching prompts

The AILANG 12B Ollama image already includes its compact prompt. When configuring your own agent, use the same prompt with either model or try the full [teaching prompt](../prompts/index.md) with Qwen.

```bash
ailang prompt --version ft-compact-v1 > compact.md
ailang prompt > full.md
```

The `--compact` flag selects the compiler’s compact syntax sheet. Use the explicit version above to reproduce the fine-tuning prompt.

## Further Reading

- [Size parallel workers and route tasks](../finetuning/parallel-swarms.md)
- [Compare local model benchmarks](../benchmarks/os-model-leaderboard.md)
- [Explore the fine-tuning experiments](../finetuning/index.md)
