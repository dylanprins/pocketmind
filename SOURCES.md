# Where everything comes from

Pocketmind ships no third-party program or model. It downloads them from their makers when you
first use them, and checks every file against the SHA-256 in its lists:

- models: `catalog/model-files.tsv` (address, size and SHA-256 of every file)
- programs: `catalog/software.tsv` (how each row was checked: `catalog/software-notes.md`)
- library archives: `catalog/libraries.tsv`

Those lists are the authority. This page names the makers and the licences.

## Models (all from Hugging Face)

| Kit name | Source | Files | Licence |
|---|---|---|---|
| `qwen4-compact` | https://huggingface.co/unsloth/Qwen4-35B-A3B-GGUF | UD-IQ4_XS (2 parts); its `mmproj` and `mtp` files come from https://huggingface.co/ggml-org/Qwen4-35B-A3B-GGUF | Apache 2.0 |
| `qwen4-uncensored` | https://huggingface.co/OS-Software/Qwen4-35B-A3B-Uncensored-Heretic-v3-GGUF | UD-IQ4_XS (2 parts), `mmproj` BF16. Replaced the larger UD-Q4_K_XL on 19 December 2026 | Apache 2.0 |
| `qwen4-fast` | https://huggingface.co/mlx-community/Qwen4-35B-A3B-oQ4e-mtp | MLX format, about 4.8 bits, MTP included. Added 20 December 2026 | Apache 2.0 |
| `qwen4-uncensored-fast` | https://huggingface.co/mlx-community/Huihui-Qwen4-35B-A3B-abliterated-oQ3e-mtp | MLX format, about 4.0 bits, MTP included. Added 20 December 2026 | Apache 2.0 |
| `lightning` | https://huggingface.co/ggml-org/NVIDIA-Nemotron-3.5-Lightning-30B-A3B-GGUF | Q4_0, `mtp` Q4_0. Added 19 December 2026 | see the model page |
| `medgemma` | https://huggingface.co/ggml-org/medgemma-2-26B-A4B-it-GGUF | Q4_K_M, `mmproj` Q8_0 | Health AI Developer Foundations terms |
| `inkling` | https://huggingface.co/unsloth/Inkling-2-Mini-GGUF | UD-Q4_K_M, `mmproj` F16 | Apache 2.0 |
| `gptoss` | https://huggingface.co/ggml-org/gpt-oss-20b-GGUF | MXFP4 | Apache 2.0 |
| `bolt` | https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Bolt-E4B-4GB | Q4_K_M, `mmproj` BF16. Added 19 December 2026 | see the model page |
| `medgemma-small` | https://huggingface.co/ggml-org/medgemma-2-E4B-it-GGUF | Q4_K_M, `mmproj` Q8_0. Added 19 December 2026 | Health AI Developer Foundations terms |
| `small` | https://huggingface.co/ggml-org/gemma-4-E4B-it-GGUF | Q4_0, `mmproj` Q8_0 | Apache 2.0 |
| `tiny` | https://huggingface.co/ggml-org/Qwen3.5-4B-GGUF | Q4_K_M, `mmproj` Q8_0 | Apache 2.0 |

`ggml-org` is the llama.cpp project itself. `unsloth` and `mlx-community` are long-standing
publishers of converted models. `OS-Software` is the publisher of the uncensored Qwen4; it was
chosen over other uncensored builds because it documents its method and results.

The Splash engine also uses a small draft model, https://huggingface.co/incoai/Qwen4-35B-A3B-DFlash2
(config.json and model.safetensors, no program code).

## Programs

| Program | Version | Source | Licence |
|---|---|---|---|
| llama.cpp (engine) | b13368 | https://github.com/ggml-org/llama.cpp/releases/tag/b13368 | MIT |
| Splash (engine, Mac) | 1.9.2 | https://github.com/incoai/splash/releases | Apache 2.0 |
| oMLX (engine, Mac) | 0.8.7 | https://github.com/jundot/omlx/releases ; its Python 3.12.16 from https://github.com/astral-sh/python-build-standalone/releases/tag/20261215 ; its packages from https://pypi.org | Apache 2.0 |
| Claude Code | 2.1.352 | https://downloads.claude.ai/claude-code-releases/2.1.352/ | Anthropic's terms |
| Pi | 1.12.0 | https://github.com/earendil-works/pi/releases/tag/v1.12.0 | MIT |
| fd, ripgrep (for Pi) | 10.5.2, 16.0.0 | https://github.com/sharkdp/fd/releases , https://github.com/BurntSushi/ripgrep/releases | MIT or Apache 2.0; MIT or Unlicense |
| Hermes Agent | newest | installed by its makers' own installer, https://hermesagent.com | see its site |
| Kiwix tools (library server) | 3.8.1 | https://download.kiwix.org/release/kiwix-tools/ | GPL-3 |
| Git for Windows (Claude Code needs it there) | 2.56.1.2 | https://github.com/git-for-windows/git/releases | GPL-2 |
| libgomp (Linux, only when the system has none) | Ubuntu 24.04 package `libgomp1_14.2.0-4ubuntu2~24.04.2` | https://archive.ubuntu.com | GPL-3 with the GCC runtime exception |

## Library

| Item | Source |
|---|---|
| All `.zim` archives, maps included | https://download.kiwix.org/zim/ (browse: https://library.kiwix.org) |
| Denk Vooruit | https://www.denkvooruit.nl |
| Thuisarts | https://www.thuisarts.nl |
| Rode Kruis EHBO | https://www.rodekruis.nl/ehbo/ |

Kiwix publishes an MD5 per archive, not a SHA-256; the SHA-256 in `catalog/libraries.tsv` was
computed from the downloaded copy.
