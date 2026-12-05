# PROGRESS

## 2026-12-05 — CI build matrix + more targets

- **Outcome:** `build.sh` is now table-driven (`--list`, per-target args). Added linux-386, linux-armv6, linux-riscv64 (zig/musl static-PIE) and linux-mips/mipsle (plain static, softfloat; Go has no PIE on MIPS). `install.sh` detects the new arches (MIPS endianness via `od`). New `.github/workflows/build.yml`: one matrix job per target, combined artifact + SHA256SUMS, GitHub release on `v*` tags.
- **Changed:** build.sh, install.sh, README.md, .github/workflows/build.yml
- **Verification:** full local `./build.sh` built all 10 targets; `file` confirms static-pie/static per arch; darwin-arm64 runs. Workflow YAML parses; not yet run on GitHub.
- **Follow-up:** dotfiles `ing.sh` could fetch the matching binary from the latest release.
