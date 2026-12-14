#!/usr/bin/env bash
# Depot 镜像的残缺工具链会在恢复时撞上已有的 cargo-clippy。整个任务使用同一份全新安装，不改镜像目录。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
: "${GITHUB_ENV:?需要 GitHub Actions 的跨步骤环境文件}"
RUSTUP_HOME="$(mktemp -d "${RUNNER_TEMP:?需要任务临时目录}/msime-rustup.XXXXXXXX")"
export RUSTUP_HOME
bash scripts/rustup-install.sh "$@"
printf 'RUSTUP_HOME=%s\n' "$RUSTUP_HOME" >> "$GITHUB_ENV"
