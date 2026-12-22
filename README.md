<p align="center">
  <img src="docs/static/img/ailang-logo.svg" alt="AILANG Logo" width="128" height="128">
</p>

# AILANG: The Deterministic Language for AI Coders

<!-- EXAMPLES_STATUS_START -->
![Examples](https://img.shields.io/endpoint?url=https://ailang.sunholo.com/badges/examples.json)
![License](https://img.shields.io/badge/license-Apache%202.0-green.svg)

[Example status](https://ailang.sunholo.com/docs/examples)
<!-- EXAMPLES_STATUS_END -->

[![Reliability](https://sonarcloud.io/api/project_badges/measure?project=sunholo-data_ailang&metric=reliability_rating)](https://sonarcloud.io/component_measures?id=sunholo-data_ailang&metric=reliability_rating)
[![Security](https://sonarcloud.io/api/project_badges/measure?project=sunholo-data_ailang&metric=security_rating)](https://sonarcloud.io/component_measures?id=sunholo-data_ailang&metric=security_rating)
[![Maintainability](https://sonarcloud.io/api/project_badges/measure?project=sunholo-data_ailang&metric=sqale_rating)](https://sonarcloud.io/component_measures?id=sunholo-data_ailang&metric=sqale_rating)
[![CodeQL](https://github.com/sunholo-data/ailang/actions/workflows/codeql.yml/badge.svg)](https://github.com/sunholo-data/ailang/actions/workflows/codeql.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/sunholo-data/ailang/badge)](https://securityscorecards.dev/viewer/?uri=github.com/sunholo-data/ailang)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/12676/badge)](https://www.bestpractices.dev/projects/12676)

> **Third-party verification.** AILANG is written autonomously by AI agents via its own [coordinator](https://ailang.sunholo.com/docs/guides/coordinator). The badges above are independent static-analysis and supply-chain scores — not self-reported. The [benchmark dashboard](https://ailang.sunholo.com/docs/benchmarks/performance) publishes the live correctness signal across current benchmark and model cohorts.

AILANG is a purely functional, effect-typed language designed as a **deterministic execution substrate** for AI-generated code. Every construct has deterministic semantics that can be reflected, verified, and serialized.

**[Documentation](https://ailang.sunholo.com/)** | **[Examples](https://ailang.sunholo.com/docs/examples)** | **[Live Demos](https://www.sunholo.com/ailang-demos/)** | **[Vision](https://ailang.sunholo.com/docs/vision)** | **[Benchmarks](https://ailang.sunholo.com/docs/benchmarks/performance)** | **[Local Models](https://ailang.sunholo.com/docs/models)**

---

## Quick Start

AILANG is designed to be used by AI coding agents. The
[AILANG Bootstrap](https://github.com/sunholo-data/ailang_bootstrap) packages the
current language guidance, reusable skills, and local MCP tools for Claude Code
and OpenAI Codex.

Install the AILANG CLI first:

```bash
curl -fsSL https://ailang.sunholo.com/install.sh | bash
ailang --version
```

The agent integrations call the local `ailang` executable, so it must be
available on `PATH`.

### With Claude Code

```text
/plugin marketplace add sunholo-data/ailang_bootstrap
/plugin install ailang@sunholo-data/ailang_bootstrap
```

### With OpenAI Codex

AILANG Bootstrap also ships a Codex plugin manifest. Add its stable marketplace:

```bash
# Required by the plugin's local MCP server on first launch
node --version
npm --version

codex plugin marketplace add sunholo-data/ailang_bootstrap --ref stable
codex plugin add ailang@ailang-marketplace
codex plugin list
```

Start a new Codex session after installation. Alternatively, after adding the
marketplace, launch `codex`, enter `/plugins`, and install `ailang` from the
AILANG marketplace. The plugin can also be installed from the Plugins directory
in the Codex desktop app. Codex plugins are not currently available in the IDE
extension.

Codex reads this repository's [`AGENTS.md`](AGENTS.md) automatically, whether or
not the plugin is installed. The plugin adds the reusable AILANG skills and MCP
tools; `AGENTS.md` supplies repository-specific workflows and guardrails.

### With Local Open-Weight Models (AILANG 12B & Stock Qwen4 35B-A3B)

AILANG publishes Apache 2.0 open-weight models fine-tuned on compiler- and Z3-verified AILANG code — and only ships fine-tuned weights when they beat the untrained base on our zero-leak Held-Out 24 suite:

| Model | Status | Base | Hardware / VRAM | Local Speed | Zero-Leak Held-Out Score |
|---|---|---|---|---|---|
| **[AILANG 12B (`v1.1.0`)](https://ailang.sunholo.com/docs/models/ailang-12b)** | **Live Fine-Tune** | Gemma 4 12B *(dense, `2k` `ft-compact-v1`)* | `16–24 GB` laptop (MLX `7.3 GB` / `:nvfp4`) · `32 GB+` (`13 GB` Ollama) | `33.5` (`mxfp8`) / `48.9 tok/s` (`nvfp4`) | **`75.0%`** Held-Out Core (Motoko) · **`1,686`** Agent ELO (`pi`) |
| **[Qwen4 35B-A3B (Tier-2)](https://ailang.sunholo.com/docs/models/ailang-35b-a3b)** | **Stock Base Recommended** *(SFT parked)* | Qwen4 35B-A3B MoE *(`3B` active, `Ollama >= 0.40.21`)* | `32 GB+` Apple Silicon / `24 GB+` GPU (**`21–23 GB`** VRAM @ `4×128k`, NVMe) | **`84.6 tok/s`** 1-stream · **`104.1 tok/s`** `4×` | **`87.5%` (`21/24`)** Held-Out 24 · **`2,270`** Agent ELO ([3-round SFT field notes](https://ailang.sunholo.com/docs/finetuning/qwen4-35b-a3b)) |

*Gemma is a trademark of Google LLC.*

```bash
# AILANG 12B (v1.1.0) — 32 GB+ Mac / >=16 GB GPU via Ollama (16k context & compact prompt preloaded)
ollama run marked/ailang-gemma-4-12b "Write an AILANG module with a pure mergeSort(xs: [int]) -> [int] function and print mergeSort([38, 27, 43, 3, 9, 82, 10])."

# AILANG 12B (v1.1.0) — 4-bit nvfp4 tag (~48.9 tok/s on M4 Max, smaller memory footprint)
ollama run marked/ailang-gemma-4-12b:nvfp4

# AILANG 12B (v1.1.0) — 16–24 GB Apple Silicon laptop via mlx_lm.server (7.3 GiB 4-bit base + 525 MB BF16 LoRA; enable_thinking=true required)
HF_HUB_DISABLE_XET=1 hf download Sunholo/ailang-gemma-4-12b-mlx-4bit --include "lora/*" "ft-compact-v1.md" --local-dir ./ailang-12b-lora
mlx_lm.server --model mlx-community/gemma-4-12b-it-4bit --adapter-path ./ailang-12b-lora/lora --chat-template-args '{"enable_thinking": true}' --port 8080

# 64–128 GB Mac Studio: serve 4 parallel 16k-context streams for multi-package swarms (29 GB GPU)
OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 OLLAMA_KV_CACHE_TYPE=q8_0 ollama serve
```

- **Model Guides & Use Cases:** [Local Models Overview](https://ailang.sunholo.com/docs/models) · [AILANG 12B](https://ailang.sunholo.com/docs/models/ailang-12b) · [Tier-2 Qwen4 35B-A3B Study](https://ailang.sunholo.com/docs/finetuning/qwen4-35b-a3b)
- **Ollama Hub (`AILANG 12B v1.1.0`, `mxfp8` + `:nvfp4`):** [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b)
- **Hugging Face (`AILANG 12B v1.1.0`):** [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b) (BF16 + LoRA + `Modelfile`) · [`Sunholo/ailang-gemma-4-12b-mlx-4bit`](https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit) (Apple Silicon MLX)
- **Benchmarks & Engineering Log:** [Local Model Leaderboard](https://ailang.sunholo.com/docs/benchmarks/os-model-leaderboard) · [Parallel Throughput & Package Swarms](https://ailang.sunholo.com/docs/finetuning/parallel-swarms) · [Fine-Tuning Research Log](https://ailang.sunholo.com/docs/finetuning)

### What the Agent Package Provides

- **CLI integration** - Skills and tools use the separately installed `ailang` executable
- **MCP tools** - `ailang_prompt`, `ailang_check`, `ailang_run`, `ailang_builtins`, `ailang_eval`
- **Agent skills** - AILANG authoring, debugging, messaging, design-doc, and sprint workflows
- **Teaching guidance** - Current syntax rules via repository guidance, skills, and `ailang prompt`

The packaging is intentionally native to each host:

| Capability | Claude Code | Codex |
|---|---|---|
| Persistent guidance | `CLAUDE.md` | `AGENTS.md` |
| Reusable workflows | Plugin skills | Plugin skills |
| Local AILANG MCP tools | Yes | Yes |
| Host-native commands | Claude slash commands | Skills and MCP tools |
| AILANG Bootstrap hooks | Claude hooks | Not currently packaged |

Once installed, ask the agent to write AILANG code. All agents should run
`ailang prompt` before authoring `.ail` files; it is the installed CLI's source
for current syntax and idioms.

See [ailang_bootstrap](https://github.com/sunholo-data/ailang_bootstrap) for details.

The installer detects your OS and architecture automatically. To pin a release:

```bash
curl -fsSL https://ailang.sunholo.com/install.sh | VERSION=v1.0.0 bash
```

<details>
<summary>Click to expand manual installation instructions</summary>

```bash
# macOS (Apple Silicon)
curl -L https://github.com/sunholo-data/ailang/releases/latest/download/darwin.arm64.ailang.tar.gz | tar -xz
sudo mv ailang /usr/local/bin/

# macOS (Intel)
curl -L https://github.com/sunholo-data/ailang/releases/latest/download/darwin.x64.ailang.tar.gz | tar -xz
sudo mv ailang /usr/local/bin/

# Linux
curl -L https://github.com/sunholo-data/ailang/releases/latest/download/linux.x64.ailang.tar.gz | tar -xz
sudo mv ailang /usr/local/bin/

# From source
git clone https://github.com/sunholo-data/ailang.git
cd ailang && make install

# Verify
ailang --version
```

</details>

For complete setup instructions, see the [Getting Started Guide](https://ailang.sunholo.com/docs/guides/getting-started).

### Hello World

```ailang
module examples/hello_world

import std/io (println)

export func main() -> () ! {IO} {
  println("Hello, World!")
}
```

```bash
ailang run --caps IO examples/hello_world.ail
# Output: Hello, World!
```

### Interactive REPL

```bash
ailang repl

λ[Debug,IO]> 1 + 2
3 :: Int

λ[Debug,IO]> let double = \x. x * 2 in double(21)
42 :: Int

λ[Debug,IO]> :type \x. x + x
Int -> Int

λ[Debug,IO]> :quit
```

---

## Key Features

- **Pure functional** - Lambda calculus, closures, pattern matching, ADTs
- **Type inference** - Hindley-Milner with row polymorphism
- **Effect system** - Capability-based security (IO, FS, Net, Clock, AI)
- **Deterministic** - Replayable execution, structured traces
- **AI-first** - Designed for machine reasoning, not human convenience, with Z3-checked `requires`/`ensures` contracts, inline `tests [...]`, and shared-checkout multi-agent package isolation (`ailang pkg claim`, `ailang pkg quality`, `ailang pkg checkpoint`)
- **LSP** - `ailang lsp --stdio` ships in the binary: diagnostics, hover types, go-to-def, references, document symbols. One-command VS Code install: `ailang editor install vscode` ([guide](https://ailang.sunholo.com/docs/guides/lsp))

Learn more: [Why AILANG?](https://ailang.sunholo.com/docs/vision) | [No Loops Design](https://ailang.sunholo.com/docs/reference/no-loops) | [Go Interop](https://ailang.sunholo.com/docs/guides/go-interop) | [Stability Promise (1.x)](https://ailang.sunholo.com/docs/reference/stability)

---

## Development

```bash
make install    # Build and install
make test       # Run all tests
make repl       # Start REPL
make lint       # Run linter
```

**Guides:**
- [Development Guide](https://ailang.sunholo.com/docs/guides/development-workflow)
- [CONTRIBUTING.md](CONTRIBUTING.md)
- [AGENTS.md](AGENTS.md) - Cross-agent repository instructions (including Codex)
- [CLAUDE.md](CLAUDE.md) - Detailed AILANG operational workflows

---

## Project Structure

```
ailang/
├── cmd/ailang/     # CLI
├── internal/       # Compiler (lexer, parser, types, eval, effects)
├── std/            # Standard library (std/io, std/fs, std/json, std/zip, std/xml, etc.)
├── examples/       # Example and reference programs
├── docs/           # Documentation website source
└── design_docs/    # Design documents
```

---

## License

Apache 2.0 - See [LICENSE](LICENSE)

AILANG draws inspiration from Haskell, OCaml, Rust, and Idris/Agda.

---

*For AI agents: Deterministic functional language with Hindley-Milner type inference, algebraic effects, and explicit effect tracking. Start at [For AI Agents](https://ailang.sunholo.com/docs/start-here/for-ai-agents), run `ailang prompt` for current syntax, or fetch [`/llms.txt`](https://ailang.sunholo.com/llms.txt) / [`/llms-full.txt`](https://ailang.sunholo.com/llms-full.txt).*
