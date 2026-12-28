# The fast Mac engine (oMLX)

An extra engine for Apple Silicon Macs. It is not a replacement: the normal engine (llama.cpp)
runs every model on every computer, and oMLX runs two extra copies of Qwen4 faster on a Mac.

## What you get

Measured on the Mac M4 (32 GB) on 20 December 2026, same Qwen4, same questions:

| | Normal engine (`qwen4`) | Fast engine (`qwen4-fast`) |
|---|---|---|
| Writing code | 32-34 tokens/s | 45-48 tokens/s |
| Writing plain text | 22-24 tokens/s | 33-34 tokens/s |
| Eight coding tasks | 8 of 8 | 8 of 8 |
| Library question through Claude Code | correct, 55 s | correct, 74 s |

So it writes about 40 percent faster. It reads long instructions a little slower, which is why
an agent task is not quicker. Use it for chat-style work and long answers; for long Claude Code
sessions the normal `qwen4` is at least as good.

## How to use it

Choose oMLX as the engine: on the **Models** page, or with `bin/pocketmind-mac engine omlx`. Then
start `qwen4` or `qwen4-uncensored`. On oMLX they run as:

| Name | What it is |
|---|---|
| `qwen4-fast` | Qwen4 35B, packed for oMLX by the mlx-community group, with its speed-up included |
| `qwen4-uncensored-fast` | An uncensored Qwen4 for oMLX (huihui-ai's edit, packed by mlx-community). This is a different edit than `qwen4-uncensored`, so it may answer differently |

oMLX can only be chosen on Apple Silicon Macs. The first time, Pocketmind installs the engine
(about a minute, 1.6 GB in `~/pocketmind/omlx`). It uses the files on the drive when they are
there, so no internet is needed then; otherwise it downloads them. After that Claude Code and Pi
work with it as with any other model.

Things that are different:

- **No pictures.** On oMLX the chat page cannot read pictures. Switch to another engine for that.
- **macOS 15 or newer** is needed.
- **Memory.** On a Mac with less than 48 GB the kit keeps Qwen4's large lookup table on the drive
  (as the normal engine does) and switches off oMLX's memory guard, which otherwise refuses to
  load Qwen4 on a 32 GB Mac. oMLX itself says the lookup table on the drive costs speed, so a
  Mac with 48 GB or more should be faster than the figures above. That was not measured.
- **`qwen4-fast` runs code that comes with the model.** It ships four small Python files for
  handling text, and oMLX has to be allowed to run them ("trust remote code"). They were compared
  with Alibaba's official files on 19 December 2026 and are byte-for-byte identical.
  `qwen4-uncensored-fast` ships no code at all.

## What was tested

On the Mac M4, in an empty user folder with the internet blocked: install from the drive, load
`qwen4-uncensored-fast`, measure its speed, answer a library question through Claude Code
(correct, 58 s), stop. Not tested: any other Mac, and Pi on this engine.

## Where it lives

| | Place |
|---|---|
| Models | `models/mlx/` on the drive (about 62 GB for the two) |
| Engine packages | `python/wheels-mac-omlx/` (oMLX 0.8.7 and what it needs, 107 packages) |
| Its own Python 3.12 | `software/omlx-python/`; the oMLX package itself is in `software/omlx/` |
| Installed copy | `~/pocketmind/omlx` on the Mac |

## A model tried and left out

Muse Glimmer 1.5 (Meta, December 2026) loads in oMLX but writes only 6.5 tokens/s on the M4,
because it uses all of its 30 billion parameters for every word. The normal engine on this drive
cannot load it yet. It should run well on the RTX 3090 once the kit's engine supports it.
