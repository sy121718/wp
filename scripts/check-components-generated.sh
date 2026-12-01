#!/usr/bin/env bash
# 校验 builtins.go 与 extensions.go 是否与组件/扩展目录一致。
# 新增/删除组件目录后运行：go run ./cmd/gen-components（或 go generate ./pkg/builder/components ./internal/builder/extensions）
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

go run ./cmd/gen-components -check
