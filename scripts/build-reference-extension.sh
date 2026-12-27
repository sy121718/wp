#!/usr/bin/env bash
# 与后台下载的 ZIP 共享同一份构建输入和文件清单。
set -euo pipefail
cd "$(dirname "$0")/.."
exec go run ./cmd/assetbuild -browser-dir
