#!/usr/bin/env bash
# DI 依赖图静态检查：扫描 pkg/app 的 Provide/Bind/Get，检查缺失、重复、环和接口绑定。
#
# 工具单独放在 tools/di-check，避免把 x/tools 带进主模块。
# 迁移初期 provider 可能为 0，此脚本仍会通过；第一处 Provide 落地后即开始生效。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/tools/di-check"
go run . -root "$ROOT" -app go_wp/pkg/app ./...
