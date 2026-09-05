#!/usr/bin/env bash
# Cross-compile ports into dist/.
#
# Linux: static-PIE via zig cc + musl (no shared-lib deps, no glibc-loader
#   PT_INTERP) — runs on any Linux: servers, Raspberry Pi, containers,
#   distroless. PIE so it also works where non-PIE ET_EXEC is refused.
# macOS: native CGO-free build (shells to lsof at runtime).
#
# Requires: go 1.26+, zig (brew install zig) for the Linux targets.
# Android: build on-device in Termux (pkg install golang && go build) — Bionic's
#   loader rejects musl binaries, so cross-building for Android isn't worth it.
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p dist
rm -f dist/ports-* dist/SHA256SUMS

build_linux() {
  local arch="$1" ztarget="$2" goarm="${3:-}"
  local out="dist/ports-linux-${arch}"; [ -n "$goarm" ] && out="dist/ports-linux-armv${goarm}"
  echo "building ${out} (zig/musl static-pie)"
  CGO_ENABLED=1 GOOS=linux GOARCH="$arch" GOARM="$goarm" \
    CC="zig cc -target ${ztarget}" \
    go build -trimpath -buildmode=pie \
      -ldflags='-s -w -linkmode=external -extldflags "-static-pie"' \
      -o "$out" .
}

build_darwin() {
  local arch="$1" out="dist/ports-darwin-$1"
  echo "building ${out}"
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" \
    go build -trimpath -ldflags='-s -w' -o "$out" .
}

if command -v zig >/dev/null 2>&1; then
  build_linux amd64 x86_64-linux-musl
  build_linux arm64 aarch64-linux-musl
  build_linux arm   arm-linux-musleabihf 7
else
  echo "WARNING: zig not found — skipping Linux targets (brew install zig)" >&2
fi

build_darwin amd64
build_darwin arm64

echo "checksums"
( cd dist && shasum -a 256 ports-* > SHA256SUMS )
ls -la dist/
