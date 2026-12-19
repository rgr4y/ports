# ports

List listening TCP/UDP sockets, or kill the process on a port. Single static
binary — drop it on any machine, no runtime deps.

```
$ ports
+-------+------+-----------+--------------------+
| Proto | Port | Address   | PID/Process        |
+-------+------+-----------+--------------------+
| tcp   | 6379 | 127.0.0.1 | 911/redis-server   |
| tcp   | 8080 | *         | 4141/node          |
+-------+------+-----------+--------------------+

$ ports -k 8080          # SIGTERM the process listening on 8080
Killing PID 4141 (4141/node) on port 8080...
```

## Usage

```
ports              list all listening sockets
ports -k PORT      SIGTERM the process listening on PORT
ports --no-color   disable ANSI color (also honors NO_COLOR)
ports --color      force color even when piped
ports -h           help
```

Output is colorized on a TTY (proto tcp/udp, port, PID and process each get
their own color) and auto-plain when piped or when `NO_COLOR` is set.

## Install

Run `install.sh` — it detects this host's OS/arch, picks the matching binary
from `dist/`, and copies it to `/usr/local/bin` (via `sudo` if that isn't
writable):

```sh
./install.sh                       # copy dist/<binary> -> /usr/local/bin/ports
./install.sh ~/bin                 # install into a different dir
INSTALL_MODE=symlink ./install.sh  # symlink instead of copy
```

Symlink keeps `ports` in sync with `./build.sh` rebuilds, but needs the repo
to stay put.

Or grab a binary from `dist/` by hand and drop it on `$PATH`:

```sh
install -m755 dist/ports-linux-amd64 ~/bin/ports   # or wherever
```

## How it works

| Platform        | Enumeration                                             |
|-----------------|--------------------------------------------------------|
| Linux / Android | Pure Go: parses `/proc/net/{tcp,tcp6,udp,udp6}` and maps socket inodes to PIDs via `/proc/*/fd`. No `ss`/`lsof` needed. |
| macOS           | Shells out to `lsof`/`ps` (always present; Apple ships no `/proc` and no static libc). |

The Linux binaries are **static-PIE** (musl, via `zig cc`) — zero shared-library
deps, no glibc loader, and position-independent so they also run where non-PIE
executables are refused. They run on any Linux: servers, Raspberry Pi,
containers, distroless. Targets:

| Binary                | Arch                                  |
|-----------------------|---------------------------------------|
| `ports-linux-amd64`   | x86_64                                 |
| `ports-linux-arm64`   | aarch64 (64-bit ARM, incl. Pi 4+)     |
| `ports-linux-armv7`   | 32-bit ARM (older Pi, 32-bit boards)  |
| `ports-linux-armv6`   | ARMv6 (Pi Zero / Pi 1)                 |
| `ports-linux-386`     | 32-bit x86                             |
| `ports-linux-riscv64` | RISC-V 64                              |
| `ports-linux-mips`    | MIPS big-endian, softfloat (routers) — plain static, no PIE |
| `ports-linux-mipsle`  | MIPS little-endian, softfloat (routers) — plain static, no PIE |
| `ports-darwin-amd64`  | Intel Mac                              |
| `ports-darwin-arm64`  | Apple Silicon Mac                      |

## Android / Termux

Cross-built binaries **do not run on Android** — Bionic (Android's libc) rejects
musl static-PIE binaries (TLS-alignment / loader incompatibility). Build it
on-device instead; the `/proc` path is identical:

```sh
pkg install golang
git clone <repo> && cd ports    # or copy the .go files over
go build -o $PREFIX/bin/ports .
ports
```

Caveat: on Android 10+ (SELinux, hidepid, qtaguid), non-root callers can list
sockets but **cannot** map them to PIDs — the `PID/Process` column shows `-`.
Run as root for full resolution.

## Build

```sh
./build.sh        # this host's target only (falls back to plain static if no zig)
./build.sh all    # cross-compiles all targets into dist/ + SHA256SUMS
./build.sh linux-armv7 darwin-arm64   # just these
./build.sh --list # target names
go build -o ports .   # just the host binary
```

Requires Go 1.26+ and `zig` (`brew install zig`) for the Linux static-PIE
targets. macOS targets and the host build need only Go. No external Go modules.

CI (`.github/workflows/build.yml`) builds every `--list` target as its own
matrix job on each push/PR. Pushing a `v*` tag publishes all binaries +
`SHA256SUMS` as a GitHub release.

## Files

- `main.go` — CLI, table rendering, kill logic (shared)
- `ports_linux.go` — `/proc` parser (build tag `linux`, covers Android)
- `ports_darwin.go` — `lsof`/`ps` parser (build tag `darwin`)
- `ports.pl` — original Perl implementation, kept for reference
