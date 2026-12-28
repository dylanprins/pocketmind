# Hermes: a chat window with a full agent behind it

Hermes Agent (Nous Research, https://hermesagent.com, https://github.com/NousResearch/hermes-agent)
is a separate program. It is **not on this drive and not part of Pocketmind's code**: the first time
you open it, Pocketmind runs Hermes's own official installer and points Hermes at the model that is
running.

## Open it

- In the Pocketmind page: **Agents**, then **Hermes chat** (a chat window in your browser) or
  **Hermes terminal**.
- Command line: `pocketmind hermes chat` or `pocketmind agent hermes`. Type `pocketmind` as
  `bin/pocketmind-mac` on a Mac, `bin/pocketmind-linux` on Linux and `bin\pocketmind.exe` on Windows.

The first time, Pocketmind asks before it downloads Hermes: about 6 GB on the computer and several
minutes, with an internet connection. After that it starts in seconds.

## What Pocketmind sets up

- Hermes is installed in `~/pocketmind/hermes`, with its home folder redirected there, so its
  settings, chats and memory stay in that one folder and nothing else on the computer is touched.
- Installed without a background service at login and without its own browser download.
- Pointed at the running model (`model.provider custom`, the local address, the model's context);
  its update check is switched off. Hermes's usage reporting is off unless you switch it on yourself.
- Stopping the model also stops Hermes. **Settings**, then **Remove Hermes** (or
  `pocketmind hermes remove`) deletes it, including its chats and memory.

## Good to know

- Hermes needs a model with a context of at least 64,000 tokens: use `qwen4`. For the small models
  use Pi or the chat page.
- Hermes is installed per computer, not on the drive: on another computer it is installed again and
  starts with empty memory.
- Measured on the Mac mini M4 with Qwen4 on Splash (27 December 2026): a question that needed the
  web was answered in 63 s (Pi 17 s, Claude Code 28 s).
- Not tested: Linux and Windows.
