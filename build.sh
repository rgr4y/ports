#!/usr/bin/env bash
# Cross-compile ports into dist/.
#
#   ./build.sh                  # just this host's target
#   ./build.sh all              # all targets + SHA256SUMS
#   ./build.sh linux-armv7 ...  # just these targets (no checksum, dist/ kept)
#   ./build.sh --list           # print target names (used by CI matrix)
#
# Linux: static-PIE via zig cc + musl (no shared-lib deps, no glibc-loader
#   PT_INTERP) — runs on any Linux: servers, Raspberry Pi, containers,
#   distroless. PIE so it also works where non-PIE ET_EXEC is refused.
# Linux MIPS: Go has no PIE on mips/mipsle, so plain static (CGO off,
#   softfloat) — fine for OpenWrt routers.
# macOS: native CGO-free build (shells to lsof at runtime).
#
# Requires: go 1.26+, zig (brew install zig) for the static-PIE Linux targets.
# Android: build on-device in Termux (pkg install golang && go build) — Bionic's
#   loader rejects musl binaries, so cross-building for Android isn't worth it.
set -euo pipefail
cd "$(dirname "$0")"

# name           goos   goarch   variant  zig target
TARGETS="
linux-amd64      linux  amd64    -        x86_64-linux-musl
linux-386        linux  386      -        x86-linux-musl
linux-arm64      linux  arm64    -        aarch64-linux-musl
linux-armv7      linux  arm      7        arm-linux-musleabihf
linux-armv6      linux  arm      6        arm-linux-musleabihf
linux-riscv64    linux  riscv64  -        riscv64-linux-musl
linux-mips       linux  mips     softfloat -
linux-mipsle     linux  mipsle   softfloat -
darwin-amd64     darwin amd64    -        -
darwin-arm64     darwin arm64    -        -
"

if [ "${1:-}" = "--list" ]; then
  echo "$TARGETS" | awk 'NF{print $1}'
  exit 0
fi

# host target name, e.g. linux-arm64, linux-armv7
host="$(go env GOOS)-$(go env GOARCH)"
case "$host" in *-arm) host="${host}v$(go env GOARM | cut -d, -f1)" ;; esac

build() {
  local name="$1" goos="$2" goarch="$3" variant="$4" ztarget="$5"
  local out="dist/ports-${name}"
  local goarm="" gomips=""
  case "$goarch" in arm) goarm="$variant" ;; mips*) gomips="$variant" ;; esac

  if [ "$ztarget" != "-" ]; then
    if ! command -v zig >/dev/null 2>&1; then
      if [ "$name" = "$host" ]; then
        # native build needs no cross toolchain; plain static, not static-PIE
        echo "zig not found — building ${out} natively (static, CGO off, not PIE)" >&2
        CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out" .
      else
        echo "WARNING: zig not found — skipping ${out} (brew install zig)" >&2
      fi
      return 0
    fi
    echo "building ${out} (zig/musl static-pie)"
    CGO_ENABLED=1 GOOS="$goos" GOARCH="$goarch" GOARM="$goarm" \
      CC="zig cc -target ${ztarget}" \
      go build -trimpath -buildmode=pie \
        -ldflags='-s -w -linkmode=external -extldflags "-static-pie"' \
        -o "$out" .
  else
    echo "building ${out} (static, CGO off)"
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" GOMIPS="$gomips" \
      go build -trimpath -ldflags='-s -w' -o "$out" .
  fi
}

mkdir -p dist

[ $# -gt 0 ] || set -- "$host"

if [ "$1" != "all" ]; then
  for want in "$@"; do
    line="$(echo "$TARGETS" | awk -v t="$want" '$1==t')"
    [ -n "$line" ] || { echo "unknown target: $want (see --list)" >&2; exit 1; }
    # shellcheck disable=SC2086
    build $line
  done
  exit 0
fi

rm -f dist/ports-* dist/SHA256SUMS
echo "$TARGETS" | while read -r line; do
  [ -n "$line" ] || continue
  # shellcheck disable=SC2086
  build $line
done

echo "checksums"
( cd dist && shasum -a 256 ports-* > SHA256SUMS )
ls -la dist/
