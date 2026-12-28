# The fast Mac engine (oMLX)

An extra engine for Apple Silicon Macs. It does not replace the normal engine (llama.cpp), which
runs every model on every computer. oMLX runs two extra packings of Qwen4 faster on a Mac.

All figures in this guide were measured on a Mac mini M4 with 32 GB.

## What you get

Measured on 20 December 2026, same Qwen4, same questions. The normal engine ran the larger Q4_K_M
packing of Qwen4, which is no longer in the model list:

| | Normal engine | oMLX (`qwen4-fast`) |
|---|---|---|
| Writing code | 32-34 tokens/s | 45-48 tokens/s |
| Writing plain text | 22-24 tokens/s | 33-34 tokens/s |
| Eight coding tasks | 8 of 8 | 8 of 8 |
| Library question through Claude Code | correct, 55 s | correct, 74 s |

It writes about 40 percent faster. It reads long instructions a little slower, which is why
an agent task is not quicker. Use it for chat-style work and long answers; for long Claude Code
sessions the normal engine is at least as good.

## How to use it

Choose oMLX as the engine: on the **Models** page, or with `bin/pocketmind-mac engine omlx`. Then
start `qwen4` or `qwen4-uncensored`. On oMLX they run as:

| Name | What it is |
|---|---|
| `qwen4-fast` | Qwen4 35B, packed for oMLX by the mlx-community group, with its speed-up included |
| `qwen4-uncensored-fast` | An uncensored Qwen4 for oMLX (huihui-ai's edit, packed by mlx-community). This is a different edit than `qwen4-uncensored`, so it may answer differently |

oMLX can only be chosen on Apple Silicon Macs. The first time, Pocketmind installs the engine
(about a minute, 1.6 GB in `~/pocketmind/omlx`). After that Claude Code and Pi work with it as
with any other model.

Where the engine comes from:

- Its own Python and the oMLX package are downloaded from the addresses in `catalog/software.tsv`
  and checked against the SHA-256 there.
- The other Python packages oMLX needs are fetched by pip from PyPI during the install. They are
  not checked against the catalog. This step needs internet.
- The exception: when a folder `python/wheels-mac-omlx` with those packages exists on the drive,
  pip uses only that folder and nothing is fetched from PyPI.

Things that are different:

- **No pictures.** On oMLX the chat page cannot read pictures. Switch to another engine for that.
- **macOS 15 or newer** is needed.
- **Memory.** On a Mac with less than 48 GB Pocketmind keeps Qwen4's large lookup table on the
  drive (as the normal engine does). On a Mac with 36 GB or less it also switches off oMLX's
  memory guard, which otherwise refuses to load Qwen4 on a 32 GB Mac. oMLX itself says the lookup
  table on the drive costs speed, so a Mac with 48 GB or more should be faster than the figures
  above. That was not measured.
- **`qwen4-fast` runs code that comes with the model.** It ships four small Python files for
  handling text, and oMLX has to be allowed to run them ("trust remote code"). They were compared
  with Alibaba's official files on 19 December 2026 and are byte-for-byte identical.
  `qwen4-uncensored-fast` ships no code at all.

## What was tested

In an empty user folder with the internet blocked: install from a package folder on the drive,
load `qwen4-uncensored-fast`, measure its speed, answer a library question through Claude Code
(correct, 58 s), stop. Not tested: any other Mac, and Pi on this engine.

## Where it lives

| | Place |
|---|---|
| Models | `models/mlx/` on the drive (about 66 GB for the two) |
| Its own Python 3.12 | `software/omlx-python/` on the drive |
| The oMLX package (0.8.7) | `software/omlx/` on the drive |
| Installed copy | `~/pocketmind/omlx` on the Mac |

## A model tried and left out

Muse Glimmer 1.5 (Meta, December 2026) loads in oMLX but writes only 6.5 tokens/s on the test
Mac, because it uses all of its 30 billion parameters for every word. The normal engine could not
load it when this was tried.
