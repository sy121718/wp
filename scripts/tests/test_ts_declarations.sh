#!/usr/bin/env bash
# 在独立夹具中验证没有 TS 消费者的错误声明也能触发真实诊断。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp tsconfig{,.declarations}.json "$tmp"
mkdir -p "$tmp/pkg/view/ui/src/js/ui"
target="$tmp/pkg/view/ui/src/js/ui/probe.generated.d.ts"
echo 'export type Result = { id: string };' >"$target"
go tool tsgo -p "$tmp/tsconfig.declarations.json"
echo 'export type Broken = MissingGeneratedType;' >>"$target"
if go tool tsgo -p "$tmp/tsconfig.declarations.json" >"$tmp/errors" 2>&1; then
  echo '生成声明中的未知类型未被检查' >&2
  exit 1
fi
grep -F 'MissingGeneratedType' "$tmp/errors"
