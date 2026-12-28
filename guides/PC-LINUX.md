# A PC with an NVIDIA card (Linux)

> **Do this once while you have internet.** The Linux program was tested in an Ubuntu 24.04
> container, without a graphics card. It was not tested on a PC with an NVIDIA card. The checklist
> at the bottom takes ten minutes.

The commands below are for Ubuntu. No speed in this guide was measured on a PC.

## 1. The NVIDIA driver

In a terminal: `nvidia-smi`. It should show your card.

If it does not:
- **With internet:** `sudo ubuntu-drivers install`, then restart.
- **When installing Ubuntu:** tick "Install third-party software for graphics and Wi-Fi hardware".
  The driver then comes from the installer itself.
- The driver is not on the drive and Pocketmind does not install it.

Without the driver Pocketmind still works, on the processor only. Big models are then very slow.
You do not need the CUDA toolkit: Pocketmind gets the CUDA files it needs itself.

## 2. Open Pocketmind

Plug in the drive. Ubuntu mounts it under `/media/$USER/`, in a folder with the drive's name
(`YOUR-DRIVE` below). Double-click **Pocketmind** (the launcher) in the drive's folder, or in a
terminal:

```
sh /media/$USER/YOUR-DRIVE/Pocketmind/pocketmind.sh
```

A page opens in your browser; that page is Pocketmind. For a text menu with the same options, run
`/media/$USER/YOUR-DRIVE/Pocketmind/bin/pocketmind-linux menu`.

Pocketmind detects the NVIDIA card and uses the CUDA build of the engine. Go to **Models** and
start one; what is not on the drive is downloaded first. The **Models** page shows which models
fit: Pocketmind counts the card's memory plus the system memory. With a 24 GB card and 32 GB of
system memory every model in the list fits.

## How the models use the card

The example is a card with 24 GB.

- `qwen4` (it runs as `qwen4-compact` here), `qwen4-uncensored`, `gptoss`, `medgemma`, `inkling`,
  `small` and `tiny` fit entirely on the card. The two Qwen4 ones keep a lookup table in system
  memory, by design.
- On a card with 20 to 26 GB Pocketmind recommends `qwen4`, in the `qwen4-compact` packing.
- A model that is larger than the card's memory still runs: llama.cpp puts as much as fits on the
  card and keeps the rest in system memory, automatically. With little system memory, close other
  programs first. Check yours with `free -h`.
- To control the split yourself:
  `LLAMA_ARGS="-ngl 99 --n-cpu-moe 10" bin/pocketmind-linux start qwen4`
  (raise 10 if the card runs out of memory, lower it if there is room left).

## Checklist (do it once, then again with the network cable unplugged)

1. `nvidia-smi` shows your card.
2. `bin/pocketmind-linux status` shows the card on its "Computer" line.
3. Open Pocketmind. **Models**: start `qwen4`. It shows as running.
4. **Chat**: ask something.
5. **Library**: download a small archive (WikiVet is 57 MB) and turn on offline mode. **Read the
   library in a new tab** appears: open it and search.
6. **Agents**, **Claude Code**: "Search WikiVet for feline hyperthyroidism and summarise it."
7. **Agents**, **Claude Code**: ask it to write and run a small Python script.

If a step fails, the engine's log is `~/pocketmind/logs/llama-server.log`.
