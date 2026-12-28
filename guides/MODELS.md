# The models: which one for what

Thirteen models are on the drive, in `models/`. Start one from the **Models** page or with
`pocketmind start <name>`. The Models page shows which ones fit the computer you are on, their
test results, and how fast each is here compared with the Mac M4. `pocketmind models` prints the
list in a terminal.

In this guide `pocketmind` stands for the program in `bin/`: `bin/pocketmind-mac` on a Mac,
`bin/pocketmind-linux` on Linux, `bin\pocketmind.exe` on Windows.

## Which one do I need?

| I want to... | Use | Why |
|---|---|---|
| Code, run an agent, ask anything | `qwen4` | Best all-round model here, and the most accurate of the Qwen4 versions in testing. Reads images. |
| The same, written faster, on a Mac | `qwen4-fast` | Qwen4 on the fast Mac engine: about 40 percent faster at writing. Apple Silicon Macs only. See `guides/OMLX.md`. |
| The fastest on a newer Mac | `qwen4-turbo` | Qwen4 on the Splash engine: about twice the normal speed. M3 or newer, macOS 26.4 or newer. See `guides/SPLASH.md`. |
| Qwen4 on the RTX 3090 PC | `qwen4-compact` | Packed smaller, so the part the graphics card needs fits fully in its 24 GB. Pocketmind recommends it on such a card. |
| Get an answer the model refuses to give | `qwen4-uncensored` (any computer) or `qwen4-uncensored-fast` (Mac) | Qwen4 with the refusals removed. |
| A fast second opinion from another maker | `lightning` | NVIDIA's model, the fastest big one on the Mac. Text only. |
| Ask a medical question, show a wound or rash | `medgemma` | Google's medical model. Reads photos. |
| A second opinion on code or reasoning | `inkling` | Another maker again. Slow on the Mac. |
| A quick answer, or a computer with 16 GB | `gptoss` | Fastest mid-size model. Text only. |
| A 16 GB laptop | `bolt`, or `medgemma-small` for medical questions | The best small all-rounder, and a small medical model. Both read images. |
| Save battery, or a small computer | `small` | Runs almost anywhere. Reads photos. Clearly better than `tiny` in testing. |
| The 8 GB MacBook Neo | `small` or `tiny` | The only two that fit in 8 GB, and only just. |

If in doubt: `qwen4` on the M4, `qwen4-compact` on the PC, `small` on the Neo. For facts that
matter (medical, vet, safety) use `qwen4` or `medgemma`, not an uncensored or small model.

## All models, tested

Measured on the Mac M4 (32 GB) on 19 and 20 December 2026. The Models page shows the same figures.

- **Speed** is tokens per second for plain text (a token is about three quarters of a word).
  Anything over 20 is comfortable for chat.
- **Coding**: eight small programming tasks, checked by running hidden tests.
- **Reasoning**: 22 calculation and logic problems with one right answer.
- **Library question**: one veterinary question answered through Claude Code by searching WikiVet.
  The time is how long it took. "One term wrong" means the answer was right but the model explained
  an abbreviation from the article incorrectly.
- **Memory** is what the model used while running.

| Name | Model | Maker | Speed | Coding | Reasoning | Library question | Images | Memory |
|---|---|---|---|---|---|---|---|---|
| (removed) | Qwen4 35B, larger packing | Alibaba | 23 | 8/8 | 22/22 | correct, 55 s | yes | 23 GB |
| `qwen4-compact` | Qwen4 35B, smaller packing | Alibaba (packed by Unsloth) | 24 | 7/8 | 22/22 | one term wrong, 60 s | yes | 23 GB |
| `qwen4-uncensored` | Qwen4 35B Heretic v3 | community (OS-Software) | 28 | 8/8 | 22/22 | one term wrong, 61 s | yes | 23 GB |
| `qwen4-fast` | Qwen4 35B on oMLX | Alibaba (packed by mlx-community) | 34 | 8/8 | 22/22 | one term wrong, 41 s | not tested | 22 GB |
| `qwen4-uncensored-fast` | Qwen4 35B abliterated on oMLX | community (huihui-ai, packed by mlx-community) | 39 | 8/8 | 22/22 | correct, 42 s | not tested | 18 GB |
| `qwen4-turbo` | Qwen4 35B on Splash (the `qwen4-compact` file) | Alibaba (packed by Unsloth) | 47 | 8/8 | not tested | one term wrong, 42 s | not tested | 25 GB |
| `qwen4-uncensored-turbo` | Qwen4 35B uncensored on Splash (the `qwen4-uncensored` file) | community (OS-Software) | 42 | 7/8 | not tested | not tested | not tested | 25 GB |
| `lightning` | Nemotron 3.5 Lightning 30B | NVIDIA | 35 | 6/8 | 22/22 | correct, 54 s | no | 20 GB |
| `medgemma` | MedGemma 2 26B | Google | 26 | 6/8 | 20/22 | correct, 75 s | yes | 20 GB |
| `inkling` | Inkling 2 Mini | Thinking Machines | 16 | 7/8 | 21/22 | correct, 229 s | yes | 18 GB |
| `gptoss` | gpt-oss 20B | OpenAI | 36 | 8/8 | 22/22 | one term wrong, 133 s | no | 13 GB |
| `bolt` | Nemotron 3.5 Bolt E4B | NVIDIA | 26 | 8/8 | 20/22 | correct, 49 s | yes | 7.8 GB |
| `medgemma-small` | MedGemma 2 E4B | Google | 26 | 6/8 | 18/22 | correct, 60 s | yes | 6.9 GB |
| `small` | Gemma 4 E4B | Google | 30 | 8/8 | 22/22 | one term wrong, 49 s | yes | 5.7 GB |
| `tiny` | Qwen3.5 4B | Alibaba | 30 | 4/8 | 19/22 | correct, 64 s | yes | 4.8 GB |

Also tested, the same for all: 40 general-knowledge questions (every model scored 38 to 40),
five questions in Dutch (4 or 5 right) and three pictures (3 of 3 for every model that reads
images). Those were too easy to tell the models apart.

How to read this:
- These are small tests, run once or twice. They show clear differences (`tiny` is weak at coding,
  `inkling` is slow here) but not fine ones. The abbreviation slip in the library question came and
  went between runs of the same model; `qwen4` was the only Qwen4 version that never made it.
- Speeds are for this Mac. Pocketmind measures each model once on the computer it runs on and shows
  the result next to these figures.
- On the RTX 3090 everything should be several times faster. That was not measured.

## How they differ

- **Why Qwen4 is fast for its size.** It is a "mixture of experts" model: 35 billion parameters,
  but only about 3 billion are used for each word. It also has a 20-billion-entry lookup table that
  is read from the drive when needed, not held in memory. `medgemma`, `inkling`, `gptoss` and `lightning` are
  built the same way.
- **Uncensored.** `qwen4-uncensored` and `qwen4-uncensored-fast` had their refusal behaviour
  removed by editing a small part of the model (two different edits, by different people). In a test, `qwen4` refused to explain hot-wiring your own car during an
  evacuation, and `qwen4-uncensored` answered. The uploader reports 2 refusals in 208 test prompts
  (original: 206) and unchanged quiz scores; those numbers are theirs, measured on a larger
  packing of the same model, not measured here.
- **Different makers on purpose.** Alibaba, Google, OpenAI, NVIDIA and Thinking Machines models make
  different mistakes. If an answer matters, ask a second model.
- **Thinking.** Most of these models can "think" before answering. It gives better answers on hard
  problems and is three to four times slower.

## Tips

- For facts, let the AI search the library. In Claude Code it is told to do that and to name the
  article it used.
- Dutch works, but answers in English are cleaner. Qwen4 produced a few garbled Dutch words in testing.
- **Context** is how much text a model keeps in mind at once: the conversation, files it read,
  library articles. When it fills up, Claude Code offers to compact. The kit starts big models with
  64K tokens and small ones with 32K. **Measure** on the Models page (or `pocketmind context <name>`)
  finds the most the computer you are on allows for one model and uses that from then on.
  On the Mac M4: `qwen4` 64K (limited by memory; its own maximum is 1M), `bolt` 64K and `small`
  128K (their own maximums). `pocketmind context` lists every model's current size.
- A model marked "tight" is started with half its context to save memory. Claude Code may then say
  the prompt is too long: use the browser chat instead.
- If the Mac gets slow while a big model runs, close other apps: `qwen4` leaves only about 4 GB free
  on a 32 GB Mac.

## Other ways to run the same files

Most model files are in the GGUF format (the two `-fast` models are in Apple's MLX format, in
`models/mlx/`). Other programs can load the GGUF files too:

- **llama.cpp** is what Pocketmind uses.
- **LM Studio** is a desktop app that looks like ChatGPT. It is not on the drive; get it from its
  maker. Use its "import model" option to load the `.gguf` files from `models/`.
- **Ollama** (also not on the drive) can import a GGUF: write a file called `Modelfile`
  containing `FROM /path/to/model.gguf`, then run `ollama create mymodel -f Modelfile`. On the
  32 GB Mac, llama.cpp handles Qwen4's memory better than Ollama.

Adding a model later: put the `.gguf` in `models/` and add a line to `catalog/models.tsv`.
Pocketmind picks it up on every system.

## One name per model, engines, downloading and removing (added 27 December 2026)

- Pocketmind shows one name per model: `qwen4` and `qwen4-uncensored` each stand for the same model
  packed for several engines. It runs the packing that suits this computer: Splash on a newer
  Mac, otherwise oMLX or llama.cpp. `pocketmind models` shows which one.
- Choose the engine yourself on the Models page or with
  `pocketmind engine auto|llama|splash|omlx`. `auto` is the default.
- A model that is not on the drive is downloaded when you start it (Pocketmind asks first), or
  with its Download button on the Models page, or with `pocketmind download NAME`. Every file
  comes from the address in `catalog/model-files.tsv` (Hugging Face, pinned to one version) and its
  fingerprint is checked.
- Remove a model from the drive on the Models page or with `pocketmind remove NAME`.
  All packings of that model go; files that another model on the drive still uses are kept.
- In the text menu (`pocketmind menu`), **Models on the drive** lists every set of model files once, with the engines that use it (for example `qwen4` for llama.cpp and Splash, and `qwen4` for oMLX), its size, and whether it is on the drive. Enter downloads or removes it. Commands: `pocketmind download qwen4 omlx`, `pocketmind remove qwen4 omlx`; without an engine, remove takes every set of that model.
- Windows has the same page, text menu and commands. The Windows program is built from the same code but has not been run on Windows yet.
- The larger Q4_K_M packing of Qwen4 (the former `qwen4` row, 33 GB) was removed on 27 December 2026 at the user's request. `qwen4` is now the name of the family; on llama.cpp it runs as `qwen4-compact`. Older lines above that describe a separate, more accurate `qwen4` refer to that removed packing.
