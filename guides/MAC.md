# Apple Silicon Mac

The figures in this guide were measured on a Mac mini M4 with 32 GB on 18 December 2026, with the
internet blocked and with an earlier, script-based version of the kit. On another Mac they will
differ.

## Start

Double-click **Pocketmind** (the app with the logo) on the drive. A page opens in your browser;
that page is Pocketmind. If you prefer a text menu with the same options, type this in Terminal
(with the name of your drive):

```
/Volumes/YOUR-DRIVE/Pocketmind/bin/pocketmind-mac menu
```

Go to **Models** and start `qwen4` (on a Mac with 32 GB; see "Memory" below for smaller Macs). The
first time, Pocketmind unpacks the engine onto the Mac; what is not on the drive is downloaded
first. The model loads in about 90 seconds the first time and faster after that. The drive must
stay plugged in: the models are read from it.

If macOS says a program "cannot be verified", run this once:
`xattr -dr com.apple.quarantine ~/pocketmind/bin`

## What was measured

- A clean install with no internet (with the earlier setup script): 20 seconds.
- `qwen4`: 27 tokens per second (18 with thinking on).
- Claude Code on `qwen4`, on its own, wrote a command-line tool with 23 unit tests and ran them
  until all passed, in two and a half minutes.
- Claude Code on `qwen4` answered a question about a cat by searching WikiVet, and named the
  article, in 70 seconds.
- `qwen4` read a photo of a Dutch checklist and described it correctly.

## Memory

`qwen4` uses about 26 GB. On a Mac with 32 GB that leaves around 4 GB for macOS and your apps.
Before starting it, close browsers with many tabs, Docker and other heavy apps.

The **Models** page shows for each model whether it fits this Mac. With less memory, use a lighter
model: `medgemma` (20 GB), `gptoss` (14 GB), `small` (5 GB). For a Mac with 8 GB see
`MACBOOK-NEO.md`.

If the Mac becomes slow:
- **Settings**, then **Context size**: pick 32K. Then start the model again.
- Or use a lighter model.

Stopping the model frees the memory: use **Stop** at the top of the page, or
`bin/pocketmind-mac stop`. **Quit** asks whether to stop the model too.

## Claude Code

In the page: **Agents**, then **Claude Code**. It opens in a terminal window, in the work folder on
the drive (`home/workspace`).

To work in a folder of your own, start it from the command line:
`bin/pocketmind-mac agent claude ~/code/myproject`

| Mode | What it may do |
|---|---|
| Normal (the default) | Asks before it changes files, runs commands or opens a web page. Searching the web does not ask |
| `CLAUDE_MODE=edit` | Edits files in the folder without asking; asks before running commands |
| `CLAUDE_MODE=auto` | Runs everything without asking. Use only in a folder you have a copy of, or that is in git |

Example: `CLAUDE_MODE=edit bin/pocketmind-mac agent claude ~/code/myproject`. Inside Claude Code,
Shift+Tab switches between the modes.

- The first time in a folder, Claude Code asks whether you trust it. Choose "Yes".
- It is the real Claude Code program, pointed at the local model. It needs no account. Its
  settings, memory and sessions are kept on the drive in `home/claude-config`, so they travel with
  the drive and your normal Claude Code is untouched.
- To keep it fast, Pocketmind gives it only its six core tools (read, write, edit, search, run
  commands). In normal mode it can also search the web; in offline mode it searches the library.
- The first answer takes 30 to 60 seconds: the model first reads Claude Code's instructions.
- A local model is much weaker than the Claude models. Give it small, clear tasks, let it run the
  tests, and check its work. Good models for this on a Mac with 32 GB: `qwen4`, `gptoss`,
  `medgemma`.
- **Pi** (also under **Agents**) is a second agent (pi.dev): much shorter instructions than Claude
  Code, so it answers sooner and suits small models. It does not ask before running commands.

## Photos

In the chat page (**Chat**), use the attach button next to the message box and add a photo. In
Claude Code, mention the path of an image file. Use `medgemma` for medical photos.

The same button takes documents: text and code files, PDF, Word, Excel, PowerPoint and more.

## If something goes wrong

| Problem | Do this |
|---|---|
| The model stops while loading | Not enough memory. Close apps, lower the context size, or pick a smaller model. The engine's log is `~/pocketmind/logs/llama-server.log` |
| "Prompt is too long" in Claude Code | The context is too small or full. Type `/clear`, or set Settings, Context size to 64K and restart the model |
| The text menu looks garbled | Use Terminal or iTerm, and make the window at least 80 columns wide |
| Something is stuck | `bin/pocketmind-mac stop`, then start again |
