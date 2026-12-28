# Notes for software.tsv

Checked on 2026-12-27. 29 rows.

## How each row was checked

Every address was requested with `curl -sIL`. Each ended in status 200 with a Content-Length equal to the size of the downloaded copy. Every SHA-256 in the catalog was computed from that copy.

| Rows | Publisher checksum | Result |
|---|---|---|
| llama, llama-cudart (9) | GitHub API `digest` for release b13368 | equals the downloaded copy |
| pi (3) | GitHub API `digest` and the release's `SHA256SUMS` | equals the downloaded copy |
| splash (1) | GitHub API `digest` and the 1.9.2 release's `SHA256SUMS` | equals the downloaded copy |
| omlx-python (1) | GitHub API `digest` and the release's `SHA256SUMS` | equals the downloaded copy |
| omlx (1) | GitHub API `digest`, release v0.8.7 | equals the downloaded copy |
| git-windows (1) | GitHub API `digest`, release v2.56.1.windows.2 | equals the downloaded copy |
| claude (3) | `manifest.json` at the official address | checksum and size equal the downloaded copy |
| kiwix (3) | MD5 only (`<address>.md5`) | MD5 equals the downloaded copy; no SHA-256 is published |
| libgomp (1) | none fetched | the .deb (147,836 bytes) was downloaded and hashed; it equals the SHA-256 given for it |
| fd, ripgrep (6) | not recorded in these notes | the catalog SHA-256 is that of the downloaded copy |

## Things to know

- **Kiwix** publishes no SHA-256 for kiwix-tools (`.sha256`, `.meta4` and `.mirrorlist` return 404). The catalog SHA-256 is that of the downloaded copy, backed by a matching size and a matching published MD5. The address redirects to `mirror.download.kiwix.org`.
- **Claude Code**: the address is `https://downloads.claude.ai/claude-code-releases/2.1.352/<platform>/<binary>`, with `<platform>` and `<binary>` taken from the manifest (`darwin-arm64/claude`, `linux-x64/claude`, `win32-x64/claude.exe`). The manifest is at `.../2.1.352/manifest.json` (SHA-256 98571b70...cab4 when this was checked). The `linux-x64` file is the glibc build; the manifest also lists `linux-x64-musl`, which is not in the catalog.
- **Python for oMLX**: the file name has a `+`, written `%2B` in the address. The stored file name keeps the `+`.
- **libgomp**: the row is the Ubuntu package, not the library. The package holds `usr/lib/x86_64-linux-gnu/libgomp.so.1.0.0` (352,304 bytes, SHA-256 9764c1d1...1402) inside `data.tar.zst`. The program unpacks it with the system's `dpkg-deb`. The same .deb is also served, with the same size, from `http://security.ubuntu.com/ubuntu/pool/main/g/gcc-14/`. Ubuntu removes superseded package versions from the pool, so this address can stop working when a newer libgomp1 is published.
- **Git for Windows**: the release tag is `v2.56.1.windows.2`.
- **fd and ripgrep** are for Pi, which would otherwise fetch them itself.

## Python packages for oMLX

`omlx` is not published on PyPI: `https://pypi.org/pypi/omlx/json` and `https://pypi.org/simple/omlx/` both return 404 (a control request for another package returned 200). So `pip install omlx==0.8.7` from PyPI is not possible. The wheel comes from the GitHub release (the `omlx` row) and is checked against the catalog. pip then fetches oMLX's dependencies from PyPI; those are not in the catalog and not checked against it.

An optional folder `python/wheels-mac-omlx/` on the drive can hold the dependencies. When it does, pip uses only that folder. The set used when this was checked: 113 files, all `.whl`, 537,940,909 bytes in total (about 538 MB). Whether all 113 are on PyPI in these exact versions was not checked.
