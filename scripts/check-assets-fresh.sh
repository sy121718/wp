#!/usr/bin/env bash
# 校验构建期资产产物是否与源文件一致。
#
# 产物（编辑器 bundle、Trix/theme/ui 的 min 版本）提交进仓库是因为 go:embed
# 需要编译期存在；源文件仍是唯一真源。改了源文件却没有重新生成，产物就会静默过期。
# 生成：go run ./cmd/assetbuild
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

go run ./cmd/assetbuild -check
