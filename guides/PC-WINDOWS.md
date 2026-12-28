# A PC with an NVIDIA card (Windows)

> **Do this once while you have internet.** The Windows program is built from the same code as
> the Mac and Linux ones and has not been run by a person yet. If it fails, try the manual
> steps at the bottom of this guide, or use Linux on the same PC.

## 1. The NVIDIA driver

In PowerShell: `nvidia-smi`. If it is missing or very old, install the current driver from
NVIDIA's website. The driver is not on the drive. Without an NVIDIA card Pocketmind still works, on
the processor or through Vulkan; big models are then slow.

## 2. Open Pocketmind

Double-click **`Pocketmind.exe`** on the drive. A page opens in your browser; that page is
Pocketmind. For a text menu with the same options, run `bin\pocketmind.exe menu` in PowerShell.

Go to **Models** and start one; what is not on the drive is downloaded first. The programs are
unpacked into `%USERPROFILE%\pocketmind`. The first time you open Claude Code, Pocketmind installs
Git for Windows, which Claude Code needs (Windows asks for permission once).

See `PC-LINUX.md`, "How the models use the card": the same applies.

Windows Firewall may ask about `llama-server` and `kiwix-serve`. They only listen on this computer;
you can choose Cancel.

## Checklist (do it once, then again with the network unplugged)

1. `bin\pocketmind.exe status` shows your card on its "Computer" line.
2. `Pocketmind.exe` opens the page.
3. **Models**: start `qwen4`. It shows as running. **Chat** answers.
4. **Library**: download a small archive (WikiVet is 57 MB) and turn on offline mode. **Read the
   library in a new tab** appears: open it and search.
5. **Agents**, **Claude Code**: ask it to search WikiVet.

## If Pocketmind does not work: by hand

This needs the engine files and the model on the drive (in `software\llama\`,
`software\llama-cudart\` and `models\`). When they are not there, download them from the addresses
in `catalog\software.tsv` and `catalog\model-files.tsv`. In PowerShell, with `E:` as the drive:

```powershell
mkdir $env:USERPROFILE\pocketmind\bin
Expand-Archive E:\Pocketmind\software\llama\llama-b13368-bin-win-cuda-13.5-x64.zip $env:USERPROFILE\pocketmind\bin
Expand-Archive E:\Pocketmind\software\llama-cudart\cudart-llama-bin-win-cuda-13.5-x64.zip $env:USERPROFILE\pocketmind\bin
cd $env:USERPROFILE\pocketmind\bin
.\llama-server.exe -m E:\Pocketmind\models\qwen4-compact\Qwen4-35B-A3B-UD-IQ4_XS-00001-of-00002.gguf --mmproj E:\Pocketmind\models\qwen4-official\mmproj-Qwen4-35B-A3B-Q8_0.gguf -c 32768 --jinja
```

Then open http://localhost:8080 in a browser.
