#!/bin/sh
# Linux: run this file to open Pocketmind (sh pocketmind.sh). Any words after it are passed on, e.g. "status".
d="$(cd "$(dirname "$0")" && pwd)"
b="$d/bin/pocketmind-linux"
if [ ! -x "$b" ]; then   # drives that do not keep "may be run" marks: use a copy in the home folder
  mkdir -p "$HOME/pocketmind/bin" && cp "$b" "$HOME/pocketmind/bin/pocketmind-linux" && chmod +x "$HOME/pocketmind/bin/pocketmind-linux"
  POCKETMIND_KIT="$d" exec "$HOME/pocketmind/bin/pocketmind-linux" "$@"
fi
exec "$b" "$@"
