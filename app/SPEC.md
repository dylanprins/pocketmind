# Pocketmind app: design

One program per system, written in Go. It manages local AI models, the engines that run them, the
agents (Claude Code, Pi, Hermes), an optional offline library, and all downloads. It shows its
screen in the browser (a page it serves on 127.0.0.1) and also works from the command line and as a
text menu. This document describes version 0.2.0. The Go code is the reference.

## Rules that must hold

- Nothing third-party is shipped in this repository. Engines, agents, library tools and models are
  downloaded from their makers on demand, from addresses listed in the catalog files.
- Every catalog download is checked against the SHA-256 in the catalog before it gets its final
  name. A row without a SHA-256 is refused. Two things are not checked against a catalog SHA-256:
  Hermes's installer script (and what that installer fetches), and the Python packages oMLX needs,
  which pip takes from PyPI.
- Normal mode is the default: agents are general assistants with web search. Offline mode is a
  switch: no web, the agents and the chat get the offline library, the library server runs.
- It behaves like any other AI tool with only the model swapped for a local one.
- Privacy: the server listens on 127.0.0.1 only; requests need the session key; no telemetry.
- Every feature exists on macOS (arm64), Linux (x86-64) and Windows (x86-64) in the same commit.
- Plain wording in everything the user reads.

## Folders (`paths.go`)

- KIT: the folder the program lives in (on a USB stick or SSD). Holds `bin/` (the three programs),
  the launchers, `catalog/`, `guides/`, `chats/` and `home/`. Found from the program's own place;
  `POCKETMIND_KIT` overrides it.
- DATA: where big downloads go. Default = KIT. Per computer it can be another folder (the file
  `AI/data-dir` holds the path). Layout: `DATA/models/...`, `DATA/knowledge/zim/...`,
  `DATA/software/...` (the downloaded third-party archives, kept as a cache).
- OWN: `KIT/home/`, what the user builds up, so it travels with the drive (`own(...)`):
  `claude-config` (Claude Code's settings, memory, sessions), `pi-agent` (Pi's settings and
  sessions), `workspace` (the default work folder). When the drive cannot be written, OWN = AI.
  Folders of these names found in AI are moved to OWN once at start.
- AI: the per-computer folder `<HOME>/pocketmind` (Windows: `%USERPROFILE%\pocketmind`);
  `POCKETMIND_HOME` overrides it. Folders: `bin/` (unpacked engine, library and Claude Code
  programs), `pi/`, `tools/` (fd and ripgrep for Pi), `web-bin/` (the `web` command for agents),
  `run/` and `logs/` (this user only, 0700), `speed/`, `ctx-measured/`, `hermes/`, `splash/`,
  `omlx/`. Files: `online` ("off" = offline mode), `engine` (auto|llama|splash|omlx), `ctx` (a
  fixed context size), `data-dir`, `mcp.json`, `kiwix-library.xml`.
- Chats are kept in `KIT/chats/<id>.json` (0600).

Claude Code and Pi file sessions under the full path of the folder they were started in, and a drive
has another path on each system (`/Volumes/NAME`, `E:\`, `/media/...`). For a work folder on the
drive, Pocketmind gives both one fixed name instead, `drive-<the folder's place on the drive>`
(`driveName` in `agents.go`), so there is one copy that every system finds:
- Pi: `--session-dir OWN/pi-agent/sessions/<name>`.
- Claude Code: the environment value `CLAUDE_CODE_PROJECT_DIR_NAME=<name>`; sessions and memory then
  go to `OWN/claude-config/projects/<name>`. This value is not in Claude Code's documentation; it
  was read from the program and tried with the version in the catalog (2.1.352). Check it again
  when the catalog moves to a newer Claude Code. What an earlier version filed under the full path
  is moved to the new name once.
Work folders outside the drive stay per computer. Tested on a Mac, also by continuing a session
from a different folder path; not yet tried on Windows or Linux.

Hermes cannot keep its data on the drive itself: its installed parts live in the same folder and need
a normal disk (tried: it installs its runtime into the data folder and hangs on exFAT). So what a
person builds up in Hermes travels as a copy (`hermes.go`): `hermesGive` puts the set (`state.db`,
`memories`, `sessions`, `skills`, `SOUL.md`, `kanban.db`, `projects.db`, `cron`) into `OWN/hermes`
when Hermes stops or Pocketmind quits, with the time in `given`; `hermesTake` brings a newer set
from the drive before Hermes is used here, after putting this computer's own set aside in
`backups/before-drive-set`. Whole sets, never a mix, so nothing shows twice. Settings stay per
computer. Tested with a made-up pair of computers (`TestHermesSetTravels`) and by giving the real
set to the drive on a Mac; taking it on a second real computer was not tried.

## Catalog files (KIT/catalog; plain text, `|`-separated, `#` comments; `catalog.go`)

- `models.tsv`: name|model file|vision file or -|speed-up|context|memory GB|title|blurb|family.
  Speed-up is `-`, `builtin` (inside the model file), a file, or `splash:dir` (a draft model
  folder). Rows with the same family are one choice; the engine decides which row runs. A model
  file under `mlx/` makes an oMLX row; a `splash:` speed-up makes a Splash row; the rest are
  llama.cpp rows. Rows for an engine this computer cannot run are left out.
- `model-stats.tsv`: name|speed|coding|knowledge|reasoning|Dutch|images|library question.
- `model-files.tsv`: path under models/|address|bytes|sha256. A row needs all parts of a split
  model file, every file of an `mlx/` or draft folder, its vision file and its speed-up file
  (`modelNeeds`).
- `libraries.tsv`: path under knowledge/ (`zim/<file>`)|address|bytes|sha256.
- `software.tsv`: id|os (mac, linux, windows)|variant (cpu, cuda, vulkan or -)|path under
  software/|address|bytes|sha256|unpack kind|note. Ids: llama, llama-cudart, kiwix, claude, pi, fd,
  ripgrep, splash, omlx-python, omlx, git-windows, libgomp. Columns 8 and 9 are for people only:
  the program goes by the file name.
- `templates/<model>.jinja`: chat template overrides for llama.cpp.
- `ONLINE.md`, `OFFLINE.md`: the instructions the agents get in normal and in offline mode.

A pack is one set of model files: rows that read the same main file share a pack. Downloading and
removing go per pack; removing keeps files another complete model needs (`models.go`).

## Engines (`engines.go`, `machine.go`)

- llama.cpp `llama-server`, on every system, port 8080. Build by graphics: Mac arm64; on Linux and
  Windows cuda when `nvidia-smi` reports a card (plus the `llama-cudart` libraries), else vulkan
  when available, else cpu. Started by `startLlama` with `--alias`, `--host 127.0.0.1`, `-c`,
  `-np 1`, `--jinja`, the vision file, the speed-up (`--spec-type draft-mtp`), a template when the
  catalog has one, and the words in `LLAMA_ARGS`. On a Linux without `libgomp.so.1` the library is
  taken from the catalog's Ubuntu package (needs the system's `dpkg-deb`).
- Splash (Mac, M3 or newer, macOS 26.4 or newer), port 8013. Unpacked into `AI/splash`, started
  by `startSplash` with `--offline`, the model file, the draft model and its own home folder.
- oMLX (Mac arm64, macOS 15 or newer), port 8012. `installOMLX` unpacks the catalog's Python,
  makes a venv in `AI/omlx` and installs the catalog's oMLX wheel with pip. Its dependencies come
  from PyPI, unless `KIT/python/wheels-mac-omlx` holds them: then pip uses only that folder.
- Engine preference: `auto` (a row that is on the drive first, then Splash, oMLX, llama.cpp) or a
  forced engine (`resolve`).
- Memory a model may use (the budget): on a Mac the RAM; with an NVIDIA card VRAM + RAM - 6 GB;
  otherwise the RAM. A row fits when it needs 4 GB less than the budget, is tight below the budget
  (started with half its context), and is too big otherwise.
- Context of a row: the fixed setting (`AI/ctx`), else the size measured here, else the catalog's.
  `measureContext` (`measure.go`, llama.cpp only) starts the model at 32K, reads the engine's
  memory plan from its log, computes the largest size that fits, and starts once more to prove it.
- One start or stop of an engine at a time. A model's writing speed is measured once per computer.
- Run files in `AI/run`: `llama.pid`, `llama.model`, `llama.ctx`, `llama.port` (used for every
  engine), `engine` (the model's name on Splash and oMLX), `engine.kind`, `omlx.ready`,
  `llama.variant`, `kiwix.pid`, `kiwix.count`, `kiwix.sig`, `ui.url`, and `llama.stamp`,
  `kiwix.stamp`. A stamp holds when the process with that number was started (`procStamp`). A process
  counts as Pocketmind's own only when number and start time both match (`ourPid`): after a restart
  of the computer the same number can belong to another program, which is never touched.

## Downloads (`download.go`, `software.go`, `jobs.go`)

`fetchFile` continues a `.part` file, retries, checks the SHA-256 and then renames. One download
per file at a time, also across programs: a `.lock` file beside the file names the process that is
fetching it, and a second one waits. `fetchAll` first checks that the drive has room. Third-party
programs are fetched into `DATA/software` and unpacked into AI.

Long work runs as a job with a label, a start time, progress and a message; it can be cancelled.

| kind | target | label | made by |
|---|---|---|---|
| `model` | pack id | `Downloading <pack>` | `POST /api/models/download` |
| `library` | archive path | `Downloading <name>` | `POST /api/libraries/download` |
| `start` | model family | `Starting <family>` | `POST /api/models/start`, `/api/engine` |
| `agent` | `hermes-chat` | `Opening Hermes chat` | `POST /api/agents/open` with `agent: hermes-chat` |
| `service` | `library` | `Starting the library` | `POST /api/mode` with `mode: offline` while a model runs |
| `measure` | model family | `Measuring the context for <family>` | `POST /api/models/measure` |

When a job first has to fetch an engine or a program, that download counts in the job's bytes. Only
one Hermes chat job runs at a time: a second click gets the job that is already running
(`runningJob`). Cancelling it stops the model only when that job started it. A start that is
cancelled before its engine runs leaves the running model alone. Switching offline mode off stops
the `service` job; switching it on again uses the one that runs. Within one program only one
`startKiwix` runs at a time. Quitting first cancels the `agent` jobs and waits for them, at most 12
seconds, so no installer goes on without Pocketmind.

`runLive` (`run.go`) runs an installer and hands on each line it prints while it works; the output
also goes to a log file. Hermes's job shows those lines as its message, made plain by `plainLine`
(no escape codes, at most 160 characters). Cancelling ends the installer and what it started. On
Mac and Linux a program that can be cancelled leads its own process group; one that cannot stays in
the terminal's group, so Ctrl+C ends it. Windows needs no group: it ends children by their parent.
In a terminal, `pocketmind agent` prints the install progress of Claude Code, Git for Windows, Pi and
Hermes on one line (`followed` in `main.go`).

## Agents (`agents.go`, `hermes.go`, `web.go`, `mcp.go`)

- Claude Code (`runClaude`): its own config folder (`OWN/claude-config`), the local engine as base
  address, every model name set to the local model, context and output limits, telemetry and
  update switches off, `--tools Bash,Read,Edit,Write,Glob,Grep`, `--mcp-config AI/mcp.json`,
  `--append-system-prompt` with the mode's instructions. `CLAUDE_MODE` picks the permission mode:
  ask (default), edit (`acceptEdits`), auto (`bypassPermissions`). On Windows it needs Git for
  Windows; the catalog's installer is run when it is missing.
- Pi (`runPi`): `PI_CODING_AGENT_DIR=OWN/pi-agent`, `models.json` with provider `kit`,
  `PI_OFFLINE=1`, fd and ripgrep from the catalog on its PATH. Pi does not ask before it acts.
- Hermes (`hermes.go`): installed on first use by Hermes's own installer script, fetched from
  hermesagent.com, into `AI/hermes` with its home folder redirected there; no service at login.
  Pointed at the running model with `hermes config set`. Needs a context of at least 64,000
  tokens (`hermesContext`), checked before the install too. While the installer runs the file
  `.pocketmind-installing` is in `AI/hermes`. It stays after a cancel, and when Pocketmind itself
  ended during the install; Hermes then does not count as installed and the next open runs the
  installer again. The file holds the number and start time of the Pocketmind that installs
  (empty after a cancel): while that process lives, a second install and a removal are refused, also
  from another Pocketmind program. An installer that fails by itself after placing the `hermes`
  program does count as installed. Its chat page runs on port 9133.
- Web search: `pocketmind web search|read|check`, built into the program, on the agents' PATH as
  `web` through a small wrapper in `AI/web-bin`. Search reads the public result pages of search
  engines; no account or key.
- Offline library: `pocketmind mcp-library` is an MCP server over standard input and output with
  three tools (`library_list`, `library_search`, `library_read`) that search and read the archives
  through the local `kiwix-serve` (port 8090, `libraries.go`). In offline mode Claude Code also
  gets `--add-dir KIT`, so it can read the guides.
- Agents are terminal programs. From the page, "open" starts a terminal window that runs
  `pocketmind agent claude|pi|hermes [folder]`. `AGENT_ARGS` adds words to the agent's command
  line; `WORKDIR` names the folder when none is given.

## Safety rules in the code

- `/api` requests are refused unless the host is 127.0.0.1 or localhost, the session key is given
  (header `X-PM-Token` or cookie `pm_token`), and the browser does not say they come from another
  page (`Origin` other than this server, or `Sec-Fetch-Site` other than `same-origin`/`none`). A
  page served from another port of this computer cannot call it. The launcher opens `/?k=<key>`,
  which sets the cookie. `ui.url` holds the key and is 0600.
- Claude Code: `Read`, `Glob`, `Grep` and the library tools are pre-approved. In normal mode
  `web search` and `web check` are pre-approved too; `web read` is not, so it asks, as any Claude
  Code does (with reading pre-approved, a planted instruction could otherwise read a file and send
  it out). `CLAUDE_MODE=auto` approves everything. Reading is denied for key and password
  locations (`~/.ssh`, cloud and package-manager credentials, keychains, `.env` files, `AI/run`).
  Editing is denied for everything in KIT except `home/`: one rule per top-level entry.
- `web read` and the chat's `web_read` use `publicClient`: no connection to this computer, the
  local network or other non-public ranges, checked on the real address of every connection and by
  name on redirects. With a proxy set, only the proxy's own address is exempt.
- Chat: only tools offered in that round are run. `web_read` opens without asking: an address that
  already appeared in the conversation letter for letter (in a message of the user, attachments
  included; as a result of a `web_search`; as a link of a page read before; the front page of a
  site the user typed, as in "look at kiwix.org"), and anything on a site the user allowed for
  this chat (`sites` in the request) or for good (`OWN/allowed-sites.txt`). Results and links
  reach the known set as lists from the tools (`webSearchHits`, `webReadVia`), never by picking
  addresses out of result text, where the model's own words stand too. Comparison is exact
  (`exactURL`): only the case of the site, a `#part` and one closing slash are ignored. A page may
  send the reader on only within its own site or to a known address. A page opened under a
  whole-site permission makes only links on that same site known. An address with any kind of
  space in it is never known and never opened. Searches go through `searchClient`, which follows
  no redirect to another site, and search-engine shortcuts ("!w") are taken out of the query: the
  words of a search are the model's, and must not reach any site but the search engine. An address that appeared nowhere was made up by the model,
  which is how hidden instructions in a page or file would send data away; for it the user is asked.
  The stream then carries `{"pm":{"type":"ask","id","step","address","host"}}` and waits up to five
  minutes for `POST /api/chat/approve {"id","allow":"once"|"chat"|"always"|"no"}` (no answer = no).
  After "chat" or "always" it sends `{"pm":{"type":"site_allowed","host","scope"}}`; the page keeps
  chat-wide sites with the chat. `GET /api/allowed-sites` -> `{"sites":[...]}`,
  `POST /api/allowed-sites/remove {"host"}`. This is the rule Anthropic documents for Claude's web
  fetch tool, with the question added.
- Readers: PDF nesting is limited to 100 levels; a zip document may unpack to 300 MB in total; an
  EPUB chapter is read once; a damaged file gives one error message.
- Tests for the chat guard and the address ranges: `go test -run TestGuard`.

## Command line (`main.go`)

`pocketmind` (no arguments: start the server and open the browser, or show the page of the one
already running), `serve [--no-open]`, `menu`, `quit [--stop]`, `stats [--json]`, `status`,
`models`, `start [model]`, `stop`, `engine [auto|llama|splash|omlx]`, `offline [on|off]`,
`download MODEL [engine]`, `remove MODEL [engine]`, `libraries`, `download-library NAME`,
`remove-library NAME`, `location [pick|FOLDER|default]`, `context [MODEL]` (list the sizes, or
measure one model), `agent claude|pi|hermes [folder]`, `hermes chat|install|stop|remove`,
`text FILE` (print a document's text), `web search|read|check`, `mcp-library`, `version`, `help`.

Environment switches: `POCKETMIND_KIT`, `POCKETMIND_HOME`, `POCKETMIND_YES=1` (answers yes to
questions), `CLAUDE_MODE` (ask|edit|auto), `AGENT_ARGS`, `WORKDIR`, `LLAMA_ARGS`.

`pocketmind menu` (`tui.go`) is a full-screen text menu with what the page offers. Arrow keys and
Enter, or the number of a line.

## HTTP API (`server.go`)

All under `/api`, JSON in and out unless noted. An error is `{error}` with a 4xx or 5xx status.
While a context measurement runs, the routes that start or stop a model answer 409. The server
takes port 7777, or the next free one.

- `GET /api/state` -> `{version, machine: {os, chip, ramGB, gpu, vramGB, budgetGB}, mode:
  "normal"|"offline", engine: {pref, running}, model: {state: "off"|"loading"|"ready", name,
  family, port, ctx, engine, vision}, library: {state: "off"|"ready", port}, hermes: {installed,
  running}, dataDir, kitDir, ctxSetting, freeGB, recommended}`
- `GET /api/models` -> `[{family, runsAs, engine, engineTitle, title, blurb, memGB, fit:
  "fits"|"tight"|"big"|"missing", onDrive, missingGB, speedHere, speedM4, stats?: {coding,
  knowledge, reasoning, dutch, images, library}, running, recommended, ctx, ctxMeasured,
  canMeasure, packs: [{id, engines, onDrive, sizeGB, missingGB}]}]`
- `POST /api/models/start` `{family?, engine?}` -> `{job}` (no family: the recommended model)
- `POST /api/stop` -> `{ok}` (model, library server and Hermes)
- `POST /api/models/download` `{pack}` -> `{job}`; `POST /api/models/remove` `{pack}` -> `{ok}`;
  `POST /api/models/measure` `{family}` -> `{job}`
- `POST /api/context` `{value}` -> `{ok}` (4096 or more, as text; anything else clears the setting)
- `GET /api/engines` -> `[{id, title, supported, running, chosen, note}]`
- `POST /api/engine` `{pref}` -> `{ok, job?}` (a running model moves to the chosen engine)
- `POST /api/mode` `{mode}` -> `{ok}`; `POST /api/hermes/remove` -> `{ok}` (409
  while Hermes chat is being opened)
- `GET /api/libraries` -> `[{id, name, sizeGB, onDrive}]`; `POST /api/libraries/download` `{id}`
  -> `{job}`; `POST /api/libraries/remove` `{id}` -> `{ok}`
- `GET /api/software` -> `[{id, title, installed, onDrive, sizeMB}]`
- `POST /api/agents/open` `{agent: "claude"|"pi"|"hermes"|"hermes-chat", folder?}` -> `{ok}`, or
  `{job}` for `hermes-chat`
- `POST /api/location` `{path}` ("" or "default" = KIT) -> `{ok, dataDir}`;
  `POST /api/location/pick` (opens the system folder window) -> `{ok, dataDir}`
- `POST /api/folders/pick` -> `{path}` ("" when none was chosen)
- `GET /api/jobs` -> `[{id, kind, label, state: "running"|"done"|"failed", doneBytes, totalBytes,
  message, target, started}]` (`started`: Unix milliseconds; `totalBytes` 0 = not known); `POST /api/jobs/cancel` `{id}` -> `{ok}`
- `GET /api/stats` -> the live figures, see below; `POST /api/quit` `{stop}` -> `{ok}`, then the
  program ends (stop true: also what it started)
- `GET /api/guides` -> `[{name}]` (the README, then `guides/*.md`); `GET /api/guides/<name>` ->
  the markdown text
- `POST /api/files/text`: raw file bytes as body (up to 40 MB), header `X-File-Name` ->
  `{name, text, pages, truncated}` (text cut at 200,000 characters; pages for PDFs only)
- `GET /api/chats` -> `[{id, title, updated}]`, newest first; `GET /api/chats/<id>` -> the stored
  object; `PUT /api/chats/<id>` with the object as body -> `{ok}`; `DELETE /api/chats/<id>` ->
  `{ok}`. Ids: letters, digits, `-`, `_`. The page owns the object's shape (`title`, `updated`,
  `messages`, `folders`, `context: {used, model}`); the program stores it as is.
- `POST /api/chat`: see the next section.

## The chat (`chat.go`)

`POST /api/chat` is not a pass-through. The program runs the conversation: it sends it to the
engine with a list of tools, runs the tools the model asks for, and goes on until the model
answers. Tools are offered for 8 rounds; a ninth round without tools forces an answer.

Request: `{messages, tools?, folders?}`. `messages` is in OpenAI chat format: `content` is a string,
or a list of `{"type":"text","text"}` and `{"type":"image_url","image_url":{"url":"data:..."}}`
parts. The page sends only user and assistant turns; tool results stay inside one answer. `tools`
false = plain chat (default true). `folders` are the folders the user linked to this chat.

Answer: server-sent events, one `data: <json>` per event, ending with `data: [DONE]`.
- Model text: the engine's own chunks, unchanged (`choices[0].delta.content`, `.reasoning_content`).
- Tool activity: `{"pm":{"type":"tool_start","id","name","label"}}` and
  `{"pm":{"type":"tool_end","id","ok","summary"}}` (ok false: `summary` is the reason).
- An error at any point: `{"error":{"message"}}`, then `[DONE]`.

Tools: in normal mode `web_search(query)` and `web_read(address, start)`; in offline mode
`library_list()`, `library_search(query, archive)`, `library_read(archive, article, start)`; with
linked folders `list_files(folder)` and `read_file(path, start)` (inside linked folders only, read
only, 20,000 characters per call).

Documents (`docs.go`, `pdf.go`): `fileText(name, bytes)` reads PDF, docx, doc, xlsx, xls, pptx,
ppt, odt/ods/odp, RTF, EPUB, Apple Pages/Numbers/Keynote (through the preview inside), HTML and
plain text. `/api/files/text`, the tool `read_file` and `pocketmind text FILE` use it. The page
reads small plain text itself (up to 200 KB) and sends every other file to `/api/files/text`.
Pictures (up to 8 MB) become an `image_url` part and are offered only when `model.vision` is true.
An attached file becomes a text part `Attached file <name>:` followed by a fenced block; the chat
guard relies on that shape. Not read: scanned pages (no text recognition) and password-protected
files.

## Live figures (`stats.go`)

`GET /api/stats` (the same answer within one second) -> `{model: {state, name, title, engine,
engineTitle, ctx, memoryGB}, context: {used, size, percent}, speed: {tokensPerSecond,
tokensWritten}, busy, memory: {usedGB, totalGB, percent}, cpu: {percent}, gpu: {name, percent (-1 =
unknown), vramUsedGB?, vramTotalGB?}, mode, history: {everySeconds: 3, cpu: [], gpu: [], memory:
[], context: []}}` (history: up to 40 values, oldest first). `context` and `speed` come from the
page's chat only (the program asks the engine for token counts); agents talk to the engine directly
and are not counted. Sources: Mac `vm_stat`, `ps`, `ioreg`; Linux `/proc`; Windows
GlobalMemoryStatusEx and GetSystemTimes; `nvidia-smi` for NVIDIA cards; Splash's own `/status` for
the model's memory. `pocketmind stats [--json]` prints them.

## The page (`web/`, embedded in the program)

One page, no build step, no external resources. The mark and name at the top with the status
beside it, then the sections Chat, Models, Agents, Library, Downloads, Activity, Settings. It polls
the program about once a second. The live figures show in a panel at the foot of the side bar, on
the Activity section and as a context ring beside the message box.

A strip above every section (`#work-strip`) shows each running job of kind `start`, `agent` and
`service`: what it is, its latest message, how long it has been going, Cancel, and a bar that slides
while the size is not known. A `start` job is left out of the strip in the Chat section while the
model is loading, because Chat then shows it itself. The same message also shows at the thing that
was clicked: the Hermes chat row under Agents, the model's row under Models, and under the buttons
of Library. Jobs of kind `model` and `library` are drawn under Downloads and as a percentage in the
top bar, and `measure` in the model's row. A button whose request is still going shows a spinner
and, where it has one, a verb ("Stopping", "Removing"). The strip is not a live region, so a screen
reader does not read out every step. With reduced motion the spinner is a still ring and the sliding
bar an even tint.

## Menu bar and tray icon

The same menu everywhere: Open Pocketmind, Quit (the model keeps running), Quit and stop the model.
`pocketmind quit [--stop]` ends the running program from outside; the icons use it.
- Mac: `Pocketmind.app` is a small Objective-C program (`app/mac/tray.m`, no Dock icon) that shows
  the mark in the menu bar with a panel of the live figures, runs `bin/pocketmind-mac app`, and
  ends itself when the program was quit from its page. Opening the app again opens the page.
  `--render OUT.png [light|dark] [off|loading|ready|busy]` draws the panel to a file for checking.
- Windows: `tray_windows.go`, in the program itself; icon from `assets/pocketmind.ico`; click =
  open the page, right click = the menu, with the figures as text lines.
- Linux: `tray_linux.go` starts the system's python3 with a short script of our own that shows an
  app indicator (Ayatana or AppIndicator through GTK 3). No python3, no such library or no desktop:
  no icon, and nothing else changes.

`startTray` is called by `serve` when it opens the browser (not for `serve --no-open`).

Mac note: started by double-click, `Pocketmind.app` needs macOS's permission for files on a
removable volume. The app is ad-hoc signed, so every rebuild counts as a new app and macOS asks
again; until it is answered the program hangs in `open()` of its own file. Never copy a new
program over `bin/pocketmind-mac` in place: build beside it and rename.

## Source layout (`app/`)

`go.mod` (module pocketmind, no third-party dependencies) and one flat `package main`:
`main.go` (command line), `paths.go`, `machine.go`, `catalog.go`, `models.go`, `download.go`,
`software.go`, `engines.go`, `measure.go`, `libraries.go`, `agents.go`, `hermes.go`, `web.go` (the
web tool), `mcp.go` (the library MCP server), `chat.go`, `docs.go` and `pdf.go` (document readers),
`stats.go`, `server.go` (HTTP API), `jobs.go`, `run.go`, `tui.go` (text menu), `guard_test.go`,
`progress_test.go`.
What differs per system is in `*_unix.go` / `*_windows.go` (`machine`, `proc`, `rss`, `stats`,
`term`, `tty`) and `tray_darwin.go`, `tray_linux.go`, `tray_windows.go`. `mac/tray.m` is the Mac
menu bar starter. `web/` (index.html, app.js, style.css, mark.svg) is embedded with `//go:embed`.
`web-mock/mock.py` is a stand-in server for working on the page.

Build: `go build -trimpath -ldflags "-s -w"` for darwin/arm64, linux/amd64 and windows/amd64 into
`KIT/bin/pocketmind-mac`, `pocketmind-linux`, `pocketmind.exe`. Launchers in KIT: `Pocketmind.app`
(Mac), `Pocketmind.exe` (Windows, the same program without a console window), `Pocketmind.desktop`
and `pocketmind.sh` (Linux).
