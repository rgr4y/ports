#!/usr/bin/env bash
# Detect this host's OS/arch, pick the matching binary from dist/, and copy it
# onto $PATH as `ports`. Uses sudo when the target dir isn't writable.
#
# Usage:
#   ./install.sh                       # copy dist/<binary> -> /usr/local/bin/ports
#   ./install.sh ~/bin                 # install into a different dir
#   INSTALL_MODE=symlink ./install.sh  # symlink instead of copy
#
# Symlink keeps `ports` in sync with ./build.sh rebuilds, but needs this repo
# to stay put.
set -euo pipefail
cd "$(dirname "$0")"
repo="$(pwd)"

dest_dir="${1:-/usr/local/bin}"
mode="${INSTALL_MODE:-copy}"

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

# sudo only if we can't write the dir (or create it) ourselves
sudo=""
if [ "$(id -u)" -ne 0 ] && ! { mkdir -p "$dest_dir" 2>/dev/null && [ -w "$dest_dir" ]; }; then
  command -v sudo >/dev/null 2>&1 || {
    echo "$dest_dir not writable and sudo not found — rerun as root or pass a writable dir" >&2
    exit 1
  }
  echo "$dest_dir not writable — using sudo"
  sudo=sudo
fi

$sudo mkdir -p "$dest_dir"
target="$dest_dir/ports"

case "$mode" in
  symlink)
    $sudo ln -sf "$repo/$bin" "$target"
    echo "linked $target -> $repo/$bin"
    ;;
  copy)
    $sudo install -m755 "$repo/$bin" "$target"
    echo "copied $bin -> $target"
    ;;
  *) echo "unknown INSTALL_MODE: $mode (use symlink|copy)" >&2; exit 1 ;;
esac

case ":$PATH:" in
  *":$dest_dir:"*) ;;
  *) echo "note: $dest_dir not on \$PATH" >&2 ;;
esac
