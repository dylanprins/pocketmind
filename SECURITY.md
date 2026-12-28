# Security

## Reporting a problem

Please do not open a public issue for a security problem. Use **Report a vulnerability** on the
Security tab of this repository (GitHub's private reporting). It reaches the maintainer only, and
you get an answer there.

Say what you did, what happened, and on which system (macOS, Windows, Linux) and Pocketmind
version (`pocketmind version`).

## What Pocketmind is built to hold

- Its page and its API listen on this computer only (127.0.0.1). Every request needs the key of
  that session, and requests coming from another web page are refused.
- Models, engines and library archives come from the addresses in `catalog/` and are checked
  against the SHA-256 recorded there before they are used. The two exceptions are named in the
  README: Hermes's own installer script, and the Python packages of the oMLX engine.
- The chat's web tool does not open addresses on this computer or the local network. It opens
  without asking only addresses that already appeared in the conversation (in your messages, in
  search results, in pages it read) and sites you allowed. For an address the model made up itself,
  which is how hidden instructions in a page or file would send your data away, you are asked first.
- Claude Code may read and search without asking, but not in the places where keys and passwords
  live, and it asks before it opens a web page. Its "auto" mode approves everything; that is your
  choice when you switch it on.

## What it does not protect against

- The model engine (llama.cpp, Splash, oMLX) listens on 127.0.0.1 without a password of its own.
  Other programs on the same computer can use the model while it runs.
- A local model can be talked into things by the text it reads (a web page, a document). The rules
  above limit what such text can cause; they do not make the model immune.
- Pi and Hermes act without asking before each step. Open them in a folder you are willing to let
  them change.
- File permissions mean nothing on drives formatted as exFAT or FAT. Anyone who has the drive can
  read the chats and the agents' memory on it.
