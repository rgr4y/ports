#!/usr/bin/env bash
# Detect this host's OS/arch, pick the matching binary from dist/, and link it
# onto $PATH as `ports`.
#
# Usage:
#   ./install.sh                 # symlink dist/<binary> -> ~/bin/ports
#   ./install.sh /usr/local/bin  # install into a different dir
#   INSTALL_MODE=copy ./install.sh   # copy instead of symlink
#
# Symlink (default) keeps `ports` in sync with ./build.sh rebuilds. Use copy
# when the target machine won't have this repo around (e.g. a server).
set -euo pipefail
cd "$(dirname "$0")"
repo="$(pwd)"

dest_dir="${1:-$HOME/bin}"
mode="${INSTALL_MODE:-symlink}"

# OS
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux)  os=linux ;;
  *) echo "unsupported OS: $(uname -s)" >&2; exit 1 ;;
esac

# Arch
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64)  arch=amd64 ;;
  armv7l|armv7|armhf) arch=armv7 ;;
  armv6l|armv6)  arch=armv6 ;;
  i386|i486|i586|i686|x86) arch=386 ;;
  riscv64)       arch=riscv64 ;;
  mips)
    # uname -m says "mips" for both endians; check byte order
    if [ "$(printf '\001\000' | od -An -tx2 | tr -d ' ')" = "0001" ]; then
      arch=mipsle
    else
      arch=mips
    fi ;;
  *) echo "unsupported arch: $(uname -m)" >&2; exit 1 ;;
esac

# everything but amd64/arm64 is Linux-only in dist/
bin="dist/ports-${os}-${arch}"

if [ ! -x "$repo/$bin" ]; then
  echo "missing $bin — run ./build.sh first" >&2
  exit 1
fi

mkdir -p "$dest_dir"
target="$dest_dir/ports"

case "$mode" in
  symlink)
    ln -sf "$repo/$bin" "$target"
    echo "linked $target -> $repo/$bin"
    ;;
  copy)
    install -m755 "$repo/$bin" "$target"
    echo "copied $bin -> $target"
    ;;
  *) echo "unknown INSTALL_MODE: $mode (use symlink|copy)" >&2; exit 1 ;;
esac

case ":$PATH:" in
  *":$dest_dir:"*) ;;
  *) echo "note: $dest_dir not on \$PATH" >&2 ;;
esac
