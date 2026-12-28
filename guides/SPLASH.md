# Splash: the fastest engine for newer Macs

Splash (Inco AI, Apache-2.0, https://github.com/incoai/splash) is a second extra engine for Apple
Silicon Macs, next to oMLX. On the Mac mini M4 (32 GB) it ran Qwen4 about twice as fast as the kit's
normal engine (llama.cpp).

## What you need

- An Apple M3 or newer, and macOS 26.4 or newer. On other computers these models are not shown.
- Nothing to set up: the engine is unpacked into `~/pocketmind/splash` the first time you start
  one of its models. It is taken from the drive (`software/splash/`); when it is not there,
  Pocketmind downloads it first. It runs with `--offline`.

## The models

| Name | What it is |
|---|---|
| `qwen4-turbo` | The normal Qwen4 (the same file as `qwen4-compact`) on Splash |
| `qwen4-uncensored-turbo` | The uncensored Qwen4 (the same file as `qwen4-uncensored`) on Splash |

On a Mac that can run Splash, Pocketmind picks it by itself: start `qwen4` or `qwen4-uncensored`
from the **Models** page, or with `bin/pocketmind-mac start qwen4`, and it runs as the Splash
version. Claude Code, Pi and the chat page work as with any other model. They read pictures.

No extra model files are needed: Splash reads the kit's existing Qwen4 files. It adds one small
draft model (`models/splash/Qwen4-35B-A3B-DFlash2`, 0.8 GB, from Inco AI) that makes it fast.

## Measured on the Mac mini M4, 32 GB (27 December 2026)

500-token answers, tokens per second.

| Engine | Code | Plain text | Coding tasks (of 8) | Library question through Claude Code |
|---|---|---|---|---|
| Normal engine, `qwen4-compact` | 30-32 | 24-25 | 7 | one term explained wrongly, 60 s |
| oMLX, `qwen4-fast` | 45-51 | 33-35 | 8 | one term explained wrongly, 41 s |
| Splash, `qwen4-turbo` | 67-77 | 45-49 | 8 | one term explained wrongly, 42 s |
| Splash, `qwen4-uncensored-turbo` | 69-71 | 41-43 | 7 | not tested |

Each coding score and library answer is one run. The wrongly explained term (PuPd) comes from the
smaller packing of the model, not from the engine: with Unsloth's larger UD-Q4_K_M file Splash
answered it correctly (51 s) but wrote slower on a 32 GB Mac (code 47-70, plain text 32-39).

## Good to know

- Splash uses the memory that is free: while it runs, little is left for other big apps. Stopping
  the model gives it back.
- Its own state (about 20 MB) is kept in `~/pocketmind/splash/home`, not in your home folder.
- Reading pictures needs a vision file in BF16, F16 or F32 form. The kit uses
  `qwen4-uncensored/mmproj-Qwen4-35B-A3B-BF16.gguf` for both models. Picture reading on Splash was
  switched on and loaded, but not tested with real pictures.
- "Measure context" skips these models; they run at the context in the model list (64K).
- Not tested: a Mac with less than 32 GB, any Mac other than the M4, and other models than Qwen4.
