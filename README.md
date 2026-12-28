<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/pocketmind-lockup-dark.svg">
    <img src="assets/pocketmind-lockup-light.svg" alt="Pocketmind" width="420">
  </picture>
</p>

<p align="center"><b>Your own AI, wherever you plug in.</b></p>

<p align="center">
  A local-AI kit that lives on a USB stick or SSD.<br>
  Plug it into a Mac, a Windows PC or a Linux PC, pick a model, and use it like any other AI tool.<br>
  The model runs on the computer in front of you, so what you type stays there.
</p>

<p align="center">
  <img src="assets/screens/chat.png" alt="The chat page of Pocketmind, with web search steps and live figures" width="860">
</p>

## What you get

| | |
|---|---|
| **A chat that can do things** | Searches the web, reads folders you link, and takes attachments: PDF, Word, Excel, PowerPoint, OpenDocument, RTF, EPUB, Apple Pages/Numbers/Keynote, text, code, and pictures when the model can read them. Chats are kept on the drive. |
| **Coding agents on a local model** | Claude Code, Pi and Hermes, pointed at the model that is running. No account needed. |
| **Offline mode, one switch** | No internet needed: the chat and the agents use a library on the drive (Wikipedia, medical, veterinary, survival and more), downloaded per archive. |
| **The fastest engine for the computer** | llama.cpp everywhere; Splash and oMLX on Apple Silicon Macs. Pocketmind picks one, and you can switch. |
| **Models and libraries as downloads** | Pick, download and remove them from the page. Every file comes from its maker and is checked against a SHA-256. You choose where they are kept. |
| **Your things travel with the drive** | Chats, the agents' memory, sessions and settings, and your work folder are on the drive, not on the computer. Start a conversation on one computer and continue it on another. |
| **Live figures** | Context use, speed, memory, processor and graphics load: in the page, and in the menu bar or system tray. |
| **A terminal version too** | `pocketmind menu` gives the same options as a text menu; every action is also a command. |

<p align="center">
  <img src="assets/screens/activity.png" alt="The Activity page: speed, context, memory, graphics and processor over the last two minutes" width="860">
</p>

<p align="center">
  <img src="assets/screens/menubar.png" alt="The menu bar panel: model, context bar, processor, graphics and memory graphs" width="292">
  &nbsp;&nbsp;
  <img src="assets/screens/menubar-busy.png" alt="The menu bar panel while the model answers" width="292">
</p>

<p align="center"><sub>The pictures show demonstration data.</sub></p>

## Get started

No technical knowledge needed. It takes about ten minutes, plus the time to download a model.

**What you need**

- A USB stick or external SSD with at least 64 GB free. Models are 5 to 25 GB each; a fast drive
  makes them load faster.
- A Mac with an Apple chip (M1 or newer), or a 64-bit Windows or Linux PC, with at least 8 GB of
  memory. More memory lets you run better models; Pocketmind shows which ones fit.
- Internet for the first downloads. After that it also works without internet.

**Steps**

1. **Download Pocketmind.** On this page, press the green **Code** button and choose
   **Download ZIP**. Unpack the ZIP file.
2. **Put the folder on your drive.** Copy the unpacked folder onto the USB stick or SSD.
3. **Open it.**

   | Computer | Do this |
   |---|---|
   | Mac | double-click **Pocketmind** (the app with the logo) |
   | Windows | double-click **Pocketmind.exe** |
   | Linux | double-click **Pocketmind** (the launcher), or run `sh pocketmind.sh` in a terminal |

   The first time, your computer asks whether you trust it, because Pocketmind is not from an app
   store:
   - **Mac:** if it says the app cannot be opened, go to System Settings, Privacy & Security, and
     press **Open Anyway**. Also press **Allow** when it asks for access to files on a removable
     volume: Pocketmind lives there.
   - **Windows:** if it says "Windows protected your PC", press **More info**, then **Run anyway**.
4. **Pick a model.** A page opens in your browser; that page is Pocketmind. Go to **Models**, take
   the one marked *recommended*, and press **Start**. Pocketmind tells you how big the download is,
   asks, shows the progress and checks the file. This is the long part: minutes on a fast
   connection, longer on a slow one.
5. **Chat.** Go to **Chat** and type.

**Good to know**

- **Next time, and on another computer:** plug in the drive and open Pocketmind. The models are
  already on the drive, so nothing is downloaded again. The other computer only fetches its own
  engine (small) the first time.
- **The small icon** in the menu bar (Mac) or beside the clock (Windows, and Linux desktops that
  show such icons) gives the live figures, opens the page again, and quits Pocketmind. You can also
  quit from Settings in the page.
- **Without internet:** switch on **Offline mode** at the top of the page. Download library archives
  first (under **Library**) if you want the model to look things up offline.
- **What it leaves on the computer:** one folder called `pocketmind` in your home folder, with the
  unpacked engine and a few settings. Delete that folder and the computer is as it was. Your chats
  and models are on the drive. Two exceptions: on Windows, Claude Code needs Git for Windows, which
  Pocketmind installs the first time you open Claude Code; and Hermes, if you install it, keeps its
  own folder inside `pocketmind`.
- **Something not working?** The guides are in the page under Settings, and in [`guides/`](guides/).

## How it works

```
 the drive                              the computer
┌──────────────────────────────┐       ┌─────────────────────────────────┐
│ Pocketmind (one program)     │──────▶│ engine: llama.cpp, Splash, oMLX │
│ catalog/   what exists, from │       │ the model, in memory            │
│            whom, its SHA-256 │       │ unpacked programs               │
│ models/    downloaded models │       │ (in "pocketmind" in your        │
│ knowledge/ offline library   │       │  home folder)                   │
│ chats/     your chats        │       └─────────────────────────────────┘
│ home/      agents' memory,   │                     ▲
│            settings, work    │       page in your browser · menu bar icon
└──────────────────────────────┘       terminal menu · Claude Code · Pi · Hermes
```

Pocketmind is one program per system, written in Go with no dependencies; its page is built in.
It listens on this computer only (127.0.0.1), every request needs the key of that session, and
there is no telemetry. In normal mode the only things that go over the internet are the web
searches and pages the model asks for, and the downloads you start.

## What is in this repository, and what is not

Pocketmind's own code and lists are here. **No third-party program or model is.** Engines, agents
and models are downloaded from their makers when you first use them, from the addresses in
`catalog/`, and each download is checked against the SHA-256 recorded there. Makers and licences:
[`SOURCES.md`](SOURCES.md).

Two things come straight from their makers without such a check, because they change with every
release: Hermes Agent is installed by its makers' own installer script (from hermesagent.com, the
address its own repository gives), and the oMLX engine fetches the Python packages it needs from
PyPI when it is installed.

| Folder | What |
|---|---|
| `app/` | the program (Go) and its page (`app/web/`); the Mac menu bar starter (`app/mac/tray.m`); the design notes (`app/SPEC.md`) |
| `catalog/` | lists of models, libraries and third-party programs with their official addresses |
| `bin/`, `Pocketmind.app`, `Pocketmind.exe`, `pocketmind.sh`, `Pocketmind.desktop` | the program built for the three systems, and its starters |
| `guides/`, `assets/` | guides (also shown in the page) and the logo |

## Command line

The program is `bin/pocketmind-mac`, `bin/pocketmind-linux` or `bin\pocketmind.exe`.

```
pocketmind                  open the page
pocketmind menu             the text menu
pocketmind status           computer, running model, mode
pocketmind models           what fits this computer
pocketmind start [model]    start a model (downloads what is missing)
pocketmind stop
pocketmind agent claude|pi|hermes [folder]
pocketmind offline on|off
pocketmind stats            live figures
pocketmind text FILE        print the text of a document
pocketmind help             everything else
```

## Build

```
cd app
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../bin/pocketmind-mac .
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../bin/pocketmind-linux .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../bin/pocketmind.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o ../Pocketmind.exe .
clang -O2 -fobjc-arc -mmacosx-version-min=13.0 -arch arm64 -framework Cocoa \
      -o ../Pocketmind.app/Contents/MacOS/Pocketmind mac/tray.m
```

Go 1.27 or newer. The page needs no build step. To look at the page without a model, with made-up
data: `python3 app/web-mock/mock.py`. Tests: `cd app && go test ./...`.

## State of testing

Version 0.3.0:

- **Mac (Apple Silicon, macOS 27):** where it was built and used. Models on all three engines, the
  chat with tools and documents, the agents, offline mode, downloads, the menu bar icon.
- **Linux:** commands, documents, the web tool's rules, starting a small model, a chat answer and
  the live figures passed in an Ubuntu 24.04 container. Not yet run on a real desktop or with an
  NVIDIA card; the tray icon has not been seen.
- **Windows:** built from the same code. Its commands, document readers and local server passed
  once on a Windows test machine; models, the tray icon and the agent windows have **not been run
  on Windows yet**. Expect rough edges.

## Licence

The code is open source under the [Apache License 2.0](LICENSE): use it, change it, share it.

The name "Pocketmind" and the logo are not part of that licence. A changed version needs its own
name and logo; saying it is "based on Pocketmind" is fine. The details are in
[`TRADEMARK.md`](TRADEMARK.md).
