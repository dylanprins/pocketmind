# RTX 3090 PC with Ubuntu

> **Do this once now, while you still have internet.** The PC was not available when the kit was
> built. The Linux program is built from the same code that was tested on the Mac and in an Ubuntu
> 24.04 container, but it has not run on the PC. The checklist at the bottom takes ten minutes.

## 1. The NVIDIA driver

In a terminal: `nvidia-smi`. It should show the RTX 3090.

If it does not:
- **With internet:** `sudo ubuntu-drivers install`, then restart.
- **When installing Ubuntu:** tick "Install third-party software for graphics and Wi-Fi hardware".
  The driver then comes from the installer itself.
- The driver is not on the drive. This is the one step that needs internet, which is why it
  should be done now.

Without the driver the kit still works, on the processor only. Big models are then very slow.
You do not need the CUDA toolkit: Pocketmind gets the CUDA files it needs itself.

## 2. Open Pocketmind

Plug in the drive. Ubuntu mounts it at `/media/$USER/SanDisk`. Double-click **Pocketmind** (the
launcher) in the drive's folder, or in a terminal:

```
sh /media/$USER/SanDisk/Pocketmind/pocketmind.sh
```

A page opens in your browser; that page is Pocketmind. For a text menu with the same options, run
`/media/$USER/SanDisk/Pocketmind/bin/pocketmind-linux menu`.

Pocketmind detects the 3090 and uses the GPU version of the engine. Go to **Models** and start
one; what is not on the drive is downloaded first. With 24 GB of GPU memory plus system memory,
every model fits.

## How the models use the 3090

- `qwen4-compact`, `qwen4-uncensored`, `gptoss`, `medgemma`, `inkling`, `small` and `tiny` fit entirely on the GPU
  (the two Qwen4 ones keep a lookup table in system memory, by design). Expect them
  to be much faster than on the Mac.
- `qwen4` is larger than 24 GB, which is why Pocketmind recommends `qwen4-compact` on this PC. llama.cpp puts as much as fits on the GPU
  and keeps the rest in system memory, automatically. Because only a small part of the model is
  used per word, this stays fast. With 32 GB of system memory, close other programs first; with
  64 GB there is plenty of room. Check yours with `free -h`.
- To control the split yourself:
  `LLAMA_ARGS="-ngl 99 --n-cpu-moe 10" bin/pocketmind-linux start qwen4`
  (raise 10 if the GPU runs out of memory, lower it if there is room left).


## Checklist (do it once, then again with the network cable unplugged)

1. `nvidia-smi` shows the RTX 3090.
2. `bin/pocketmind-linux status` shows the 3090 on its "Computer" line.
3. Open Pocketmind. **Models**: start `qwen4`. It shows as running.
4. **Chat**: ask something. **Library**, **Read the library in a new tab**: search Wikipedia.
5. Turn on offline mode. **Agents**, **Claude Code**: "Search WikiVet for feline hyperthyroidism
   and summarise it."
6. **Agents**, **Claude Code**: ask it to write and run a small Python script.

If a step fails, the engine's log is `~/pocketmind/logs/llama-server.log`.
