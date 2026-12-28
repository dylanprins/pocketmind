# Notes for software.tsv

Checked on 2026-12-27. 23 rows, nothing left out.

## How each row was checked

Every address was requested with `curl -sIL`. Each ended in status 200 with a Content-Length equal to the size of the copy on the drive. Every SHA-256 in the catalog was computed from the copy on the drive.

| Rows | Publisher checksum | Result |
|---|---|---|
| llama, llama-cudart (9) | GitHub API `digest` for release b13368 | equals the drive copy |
| pi (3) | GitHub API `digest` and the release's `SHA256SUMS` | equals the drive copy |
| splash (1) | GitHub API `digest` and the 1.9.2 release's `SHA256SUMS` | equals the drive copy |
| omlx-python (1) | GitHub API `digest` and the release's `SHA256SUMS` (kept on the drive as `SHA256SUMS.python`) | equals the drive copy |
| omlx (1) | GitHub API `digest`, release v0.8.7 | equals the drive copy |
| git-windows (1) | GitHub API `digest`, release v2.56.1.windows.2 | equals the drive copy |
| claude (3) | `manifest.json` at the official address | checksum and size equal the drive copy |
| kiwix (3) | MD5 only (`<address>.md5`) | MD5 equals the drive copy; no SHA-256 is published |
| libgomp (1) | none fetched | the .deb (147,836 bytes) was downloaded and hashed; it equals the SHA-256 given for it |

## Things to know

- **Kiwix** publishes no SHA-256 for kiwix-tools (`.sha256`, `.meta4` and `.mirrorlist` return 404). The catalog SHA-256 is that of the drive copy, backed by a matching size and a matching published MD5. The address redirects to `mirror.download.kiwix.org`.
- **Claude Code**: the address is `https://downloads.claude.ai/claude-code-releases/2.1.352/<platform>/<binary>`, with `<platform>` and `<binary>` taken from the manifest (`darwin-arm64/claude`, `linux-x64/claude`, `win32-x64/claude.exe`). The live `manifest.json` at `.../2.1.352/manifest.json` is byte-identical to `manifest-2.1.352.json` on the drive (SHA-256 98571b70...cab4). The `linux-x64` file is the glibc build; the manifest also lists `linux-x64-musl`, which is not in the catalog.
- **Python for oMLX**: the file name has a `+`, written `%2B` in the address. The stored file name keeps the `+`.
- **libgomp**: the row is the Ubuntu package, not the library. The package holds `usr/lib/x86_64-linux-gnu/libgomp.so.1.0.0` (352,304 bytes) inside `data.tar.zst`, so unpacking needs `ar` and zstd. That file's SHA-256 is 9764c1d1...1402, the same as the `libgomp.so.1` that was on the drive when this was checked. The same .deb is also served, with the same size, from `http://security.ubuntu.com/ubuntu/pool/main/g/gcc-14/`. Ubuntu removes superseded package versions from the pool, so this address can stop working when a newer libgomp1 is published.
- **Git for Windows**: the release tag is `v2.56.1.windows.2`.

## Python packages for oMLX

`python/wheels-mac-omlx/` holds 113 files, all `.whl`, 537,940,909 bytes in total (about 538 MB). The task brief said 106; the folder has 113.

`omlx` is not published on PyPI: `https://pypi.org/pypi/omlx/json` and `https://pypi.org/simple/omlx/` both return 404 (a control request for another package returned 200). So `pip install omlx==0.8.7` from PyPI is not possible. The wheel has to come from the GitHub release (the `omlx` row), and pip can then fetch the dependencies from PyPI. Whether all 113 dependency wheels are on PyPI in these exact versions was not checked.
