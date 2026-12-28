# Pocketmind app: design (written 2026-12-27)

One program per system, written in Go, replacing `kit.sh` and `kit.ps1`. It manages local AI models,
the engines that run them, the agents (Claude Code, Pi, Hermes), an optional offline library, and all
downloads. It shows its screen in the browser (a page it serves on 127.0.0.1) and also works from the
command line. `kit.sh` is the working reference for behaviour; read it when in doubt.

## Rules that must hold

- Nothing third-party is shipped in this repository or copied into it. Engines, agents, library tools
  and models are downloaded from their makers on demand, from addresses listed in catalog files, and
  every download is checked against a SHA-256 in the catalog. Hermes is installed by Hermes's own
  official installer.
- Normal mode is the default: agents are general assistants with web search. Offline mode is a switch:
  no web, the agents get the offline library, the library server runs.
- It behaves like any other AI tool with only the model swapped for a local one.
- Privacy: the server listens on 127.0.0.1 only; requests need the session token; no telemetry.
- Every feature exists on macOS (arm64), Linux (x86-64) and Windows (x86-64) in the same commit.
- Plain wording in everything the user reads.

## Folders

- KIT: the folder the program lives in (on the USB stick or SSD). Holds `bin/` (the three programs),
  launchers, `catalog/` and, by default, the downloaded data.
- DATA: where big downloads go. Default = KIT. Per computer it can be another folder
  (`<HOME>/pocketmind/data-dir` holds the path). Layout: `DATA/models/...`, `DATA/knowledge/zim/...`,
  `DATA/software/...` (downloaded third-party archives, a cache).
- AI: per-computer install folder `<HOME>/pocketmind` (Windows: `%USERPROFILE%\pocketmind`):
  `bin/` (unpacked engine and agent programs), `run/` (pid and state files), `logs/`, `speed/`,
  `ctx-measured/`, `claude-config/`, `pi-agent/`, `workspace/`, `hermes/`, `splash/`, `omlx/`.
  Files: `online` ("off" = offline mode), `engine` (auto|llama|splash|omlx), `ctx`, `data-dir`.

## Catalog files (in KIT/catalog, plain text, `|`-separated, `#` comments)

- `models.tsv`: name|model file|vision file or -|speed-up (-, builtin, file, `dflash:file`,
  `splash:dir`)|context|memory GB|title|blurb|family. Rows with the same family are one choice; the
  engine decides which row runs. `mlx/` file = oMLX row; `splash:` speed-up = Splash row.
- `model-stats.tsv`: name|M4 speed|coding|knowledge|reasoning|Dutch|images|library question.
- `model-files.tsv`: path under models/|address|bytes|sha256.
- `libraries.tsv`: path under knowledge/ (zim/<file>)|address|bytes|sha256.
- `software.tsv`: id|os (mac, linux, windows, any)|variant (cpu, cuda, vulkan, - )|path under
  software/|address|bytes|sha256|how to unpack (tar.gz, zip, file, dmg-skip)|note.
  ids: llama, llama-cudart, kiwix, claude, pi, splash, splash-draft is a model file, omlx-python,
  git-windows.
- `templates/<model>.jinja`: chat template overrides.

## Engines

- llama.cpp `llama-server` (all systems; build chosen by GPU: mac arm64; linux/windows cuda when an
  NVIDIA driver is present, else vulkan when available, else cpu). Port 8080. Flags as in kit.sh
  `start_llama`. On Linux copy `libgomp.so.1` when the system lacks it.
- Splash (mac, M3 or newer, macOS 26.4+). Port 8013. Command as in kit.sh `start_splash`.
- oMLX (mac arm64, macOS 15+), backup engine. Port 8012. As in kit.sh `start_omlx`; installed with a
  standalone Python and pip (from wheels in DATA/software when present, else PyPI).
- Engine preference: auto (Splash > oMLX > llama.cpp, what is on the drive first), or forced.
- State files in AI/run: llama.pid, llama.model, llama.ctx, llama.port, engine, omlx.ready, chatpage.

## Agents

- Claude Code: environment exactly as kit.sh `run_claude` (own config folder, local base URL, limits,
  telemetry switches, `--tools Bash,Read,Edit,Write,Glob,Grep`, `--allow-dangerously-skip-permissions`).
- Pi: as kit.sh `run_pi` (PI_CODING_AGENT_DIR, models.json provider `kit`, PI_OFFLINE=1).
- Hermes: as kit.sh `install_hermes`, `hermes_ready`, `open_hermes_chat`, `stop_hermes`.
- Web search for agents: `pocketmind web search|read|check` (built into the program; replaces
  tools/web.py), put on PATH as `web` through a tiny wrapper in AI/web-bin.
- Offline library for agents: `pocketmind mcp-library` = an MCP server over stdio with one tool that
  searches and reads the Kiwix library through the local kiwix-serve (replaces openzim-mcp and Python).
- Agents are terminal programs. From the browser screen, "open" starts a terminal window running
  `pocketmind agent claude|pi|hermes [folder]`.

## Program interface

Command line: `pocketmind` (no arguments: start the server and open the browser), `serve [--no-open]`,
`status`, `models`, `start [model]`, `stop`, `engine [auto|llama|splash|omlx]`, `offline [on|off]`,
`download MODEL [engine]`, `remove MODEL [engine]`, `libraries`, `download-library N`,
`remove-library N`, `location [pick|FOLDER|default]`, `agent claude|pi|hermes [folder]`,
`hermes install|chat|stop|remove`, `web ...`, `mcp-library`, `verify`, `version`.

HTTP API (all JSON; prefix `/api`; every request needs header `X-PM-Token` or cookie `pm_token`):

- `GET /api/state` -> { version, machine: {os, chip, ramGB, gpu, vramGB, budgetGB},
  mode: "normal"|"offline", engine: {pref, running}, model: {state: "off"|"loading"|"ready", name,
  family, port, ctx}, library: {state, count, port}, hermes: {installed, running},
  dataDir, kitDir, freeGB, recommended }
- `GET /api/models` -> [ { family, runsAs, engine, title, blurb, memGB, fit: "fits"|"tight"|"big"|
  "missing", onDrive, missingGB, speedHere, speedM4, stats, running, recommended,
  packs: [ { id, engines: [..], onDrive, sizeGB, missingGB } ] } ]
- `POST /api/models/start` {family, engine?} ; `POST /api/stop`
- `POST /api/models/download` {pack} ; `POST /api/models/remove` {pack}
- `GET /api/libraries` -> [ { id, name, sizeGB, onDrive } ] ; `POST /api/libraries/download` {id} ;
  `POST /api/libraries/remove` {id}
- `GET /api/engines` -> [ { id, title, supported, running, chosen, note } ] ; `POST /api/engine` {pref}
- `POST /api/mode` {mode}
- `GET /api/software` -> [ { id, title, needed, installed, onDrive, sizeMB } ] ;
  `POST /api/software/install` {id}
- `POST /api/agents/open` {agent: "claude"|"pi"|"hermes"|"hermes-chat", folder?}
- `POST /api/location` {path|"default"} ; `POST /api/location/pick` (opens the system folder window)
- `GET /api/jobs` -> [ { id, kind, label, state: "running"|"done"|"failed", doneBytes, totalBytes,
  message } ] ; `POST /api/jobs/cancel` {id}. Long work (downloads, installs, model start) runs as a
  job; the page polls `/api/jobs` and `/api/state` once a second.
- `POST /api/chat` {messages:[{role,content}], stream:true} -> passes through to the running engine's
  `/v1/chat/completions` (server-sent events), so the page has one simple chat for every engine.
- `GET /api/guides` -> list; `GET /api/guides/<name>` -> markdown text.

## The page (web/, embedded in the program)

One page, no build step, no external resources (works offline): the Pocketmind mark and name at the
top with the status beside it, then sections: Chat (simple chat on the running model), Models,
Engines, Agents (Claude Code, Pi, Hermes chat, Hermes terminal), Library and offline mode, Downloads
(running jobs with progress), Settings (download location, context size), Guides.

## Source layout (app/)

`go.mod` (module pocketmind, no third-party dependencies), `main.go` (command line), and packages in
one flat `package main` split by file: `paths.go`, `machine.go`, `catalog.go`, `download.go`,
`software.go`, `engines.go`, `models.go`, `libraries.go`, `agents.go`, `hermes.go`, `web.go`
(web search tool), `mcp.go` (library MCP server), `server.go` (HTTP API), `jobs.go`, `term.go`
(open a terminal, folder window, browser, per system), `*_windows.go` / `*_unix.go` for what differs,
`web/` (index.html, app.js, style.css, mark.svg) with `//go:embed`.

Build: `go build -trimpath -ldflags "-s -w"` for darwin/arm64, linux/amd64, windows/amd64 into
`KIT/bin/pocketmind-mac`, `pocketmind-linux`, `pocketmind.exe`. Launchers: `Pocketmind.command`,
`Pocketmind.cmd`, `pocketmind.sh`.

## Addendum 2026-12-28: a chat that can use tools, files, and chats kept on the drive

`POST /api/chat` is no longer a plain pass-through. The program runs the conversation itself: it
sends it to the engine with a list of tools, runs the tools the model asks for, and goes on until
the model gives its answer (at most 8 rounds).

Request: `{ "chat": "<id or empty>", "messages": [...], "tools": true, "folders": ["/abs/path", ...] }`
- `messages`: OpenAI chat format. `content` is a string, or a list of parts
  `{"type":"text","text":"..."}` and `{"type":"image_url","image_url":{"url":"data:image/png;base64,..."}}`.
  The page sends only user and assistant text turns of the conversation (no tool messages; the
  program keeps tool results to itself within one answer).
- `tools`: false = plain chat without tools. Default true.
- `folders`: folders the user linked to this chat; the model may list and read files in them.

Response: server-sent events, one `data: <json>` per line, ending with a single `data: [DONE]`.
- Model text: the engine's own chunks, unchanged: `choices[0].delta.content` and
  `choices[0].delta.reasoning_content`.
- Tool activity (lines the page shows as a quiet step):
  `{"pm":{"type":"tool_start","id":"t1","name":"web_search","label":"Searching the web for \"llama.cpp release\""}}`
  `{"pm":{"type":"tool_end","id":"t1","ok":true,"summary":"8 results"}}` (ok false: `summary` is the reason)
- An error at any point: `{"error":{"message":"plain text"}}`, then `[DONE]`.

Tools the model gets: normal mode `web_search(query)`, `web_read(address, start)`; offline mode
`library_list()`, `library_search(query, archive)`, `library_read(archive, article, start)`; and when
folders are linked `list_files(folder)`, `read_file(path, start)` (only inside linked folders, read only,
text files; 20,000 characters per call).

`GET /api/state` adds `model.vision` (true when the running model can read pictures).

Chats are kept on the drive (KIT/chats/<id>.json), so they travel with it:
- `GET /api/chats` -> `[ { "id", "title", "updated" } ]` newest first
- `GET /api/chats/<id>` -> `{ "id", "title", "updated", "messages": [...], "folders": [...] }`
  (messages as the page wants to show them; the page owns this shape, the program stores it as is)
- `PUT /api/chats/<id>` with that object as body (creates or replaces; ids: letters, digits, `-`, `_`)
- `DELETE /api/chats/<id>`

`POST /api/folders/pick` -> opens the system folder window, answers `{ "path": "/abs/path" }` or
`{ "path": "" }` when none was chosen.

Files attached in the page are read by the page itself: text files (up to 200 KB each) become a text
part `Attached file <name>:` followed by the content in a code block; images (png, jpg, webp, gif, up
to 8 MB) become an `image_url` part and are only offered when `model.vision` is true. PDFs (up to 40 MB)
are sent as raw bytes to `POST /api/files/text` (header `X-File-Name`), which answers
`{name, text, pages, truncated}`; the text then becomes a text part like a text file. Other kinds
(Office files) are refused with a plain sentence for now.

## Addendum 2026-12-28: terminal menu

`pocketmind menu` opens a full-screen text menu in the terminal with the same things the page offers
(the mark and status on top; start or switch model, chat page, agents, library, offline mode, models
and libraries on the drive, measure context, engine, download location, quit). Arrow keys and Enter,
or the number of a line. Works in the Mac and Linux terminals and in the Windows console.

## Addendum 2026-12-27 (evening): version 0.2.0

- **The old scripts are gone** (`kit.sh`, `kit.ps1`, `Kit.cmd`, `Kit.command`, `setup*`, `start-ai.*`)
  and so are the folders only they used. Where this document says "as kit.sh ...", the Go code is now
  the reference.
- **OWN: `KIT/home/`** holds what the user builds up, so it travels with the drive:
  `home/claude-config` (Claude Code's settings, memory, sessions), `home/pi-agent` (Pi's settings and
  sessions), `home/workspace` (the default work folder). `own(...)` in `paths.go`. When the drive
  cannot be written, these stay in AI. Folders from 0.1 in AI are moved over once at start.
  Still per computer (AI): unpacked programs, Hermes (its install and its memory are one folder),
  `run/`, `logs/`, and the files `online`, `engine`, `ctx`, `data-dir`.
  Sessions of Claude Code and Pi are filed under the path of the folder they were started in, and a
  drive has another path on each system (`/Volumes/NAME`, `E:\`, `/media/...`): a session started on
  one system is not offered by `--continue` on another. Memory files and settings are shared.
- Claude Code may not edit anything in KIT except `home/`: one deny rule per top-level entry.
- **Documents** (`docs.go`): `fileText(name, bytes)` reads PDF, docx, doc, xlsx, xls, pptx, ppt,
  odt/ods/odp, RTF, EPUB, Apple Pages/Numbers/Keynote (through the preview PDF inside), HTML and
  plain text in UTF-8, UTF-16 or Windows-1252. `POST /api/files/text` and the chat tool `read_file`
  use it; `pocketmind text FILE` prints it. The page reads small plain text itself (up to 200 KB) and
  sends every other file there (up to 40 MB); audio, video and unreadable files get a plain sentence.
  Not read: scanned pages (no text recognition), password-protected files, dates in Excel (shown as
  their day number), Pages files without a preview.
- **fd and ripgrep for Pi**: catalog ids `fd` and `ripgrep`; unpacked into AI/`tools`, which Pi gets
  on its PATH (Pi would otherwise fetch them itself, which `PI_OFFLINE=1` forbids).

## Addendum 2026-12-27 (late): an icon in the menu bar / system tray

Menu everywhere: Open Pocketmind, Quit (the model keeps running), Quit and stop the model.
`pocketmind quit [--stop]` ends the running program from outside (the icons use it).
- **Mac**: `Pocketmind.app` is a small Objective-C program (`app/mac/tray.m`, `LSUIElement`, no Dock
  icon) that shows the mark in the menu bar, runs `bin/pocketmind-mac app`, and ends itself when the
  page stops answering (quit from the page). Opening the app again opens the page. (Swift was not
  used: the Swift compiler of the build Mac's command line tools was broken.)
- **Windows**: `tray_windows.go`, in the program itself (Shell_NotifyIcon through user32/shell32);
  icon from `assets/pocketmind.ico`; click = open the page, right click = the menu.
- **Linux**: `tray_linux.go` starts the system's python3 with a short script of our own that shows
  an app indicator (Ayatana or AppIndicator through GTK 3). No python3, no such library or no
  desktop: no icon, and nothing else changes.
`startTray` is called by `serve` when it opens the browser (not for `serve --no-open`).

## Addendum 2026-12-27 (night): live figures

`GET /api/stats` (stats.go; cached for one second) ->
`{ model: {state, name, title, engine, engineTitle, ctx, memoryGB}, context: {used, size, percent},
speed: {tokensPerSecond, tokensWritten}, busy, memory: {usedGB, totalGB, percent}, cpu: {percent},
gpu: {name, percent (-1 = unknown), vramUsedGB?, vramTotalGB?}, mode,
history: {everySeconds: 3, cpu: [], gpu: [], memory: [], context: []} }` (history: up to 40 values,
oldest first). `context` and `speed` come from the page's chat only (the program asks the engine
for token counts with `stream_options.include_usage`); agents talk to the engine directly and are
not counted. Sources: Mac `vm_stat`, `ps`, `ioreg` (graphics); Linux `/proc`; Windows
GlobalMemoryStatusEx and GetSystemTimes; `nvidia-smi` for NVIDIA cards; Splash's own `/status` for
the model's memory. `pocketmind stats [--json]` prints them.
Shown in: the page (a panel at the foot of the side bar, the Activity page `#activity`, a context
ring beside the message box; chats now store `context: {used, model}`), the Mac menu bar panel
(`app/mac/tray.m`, custom view; `--render OUT.png [light|dark] [off|loading|ready|busy]` draws it to
a file for checking), and as text lines in the Windows and Linux tray menus.
Mac note: started by double-click, `Pocketmind.app` needs macOS's permission for files on a
removable volume. The app is ad-hoc signed, so every rebuild counts as a new app and macOS asks
again; until it is answered the program hangs in `open()` of its own file. Never copy a new
program over `bin/pocketmind-mac` in place: build beside it and rename.
