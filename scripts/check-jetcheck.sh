#!/usr/bin/env bash
# 各项独立检查，保留所有失败诊断。只按退出状态判断，不解析工具输出。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1
status=0

run_jetcheck() {
  local dir="$1" label="$2" output
  shift 2
  if output=$(go run ./cmd/jetcheck -dir "$dir" "$@" 2>&1); then
    printf '✓ %s：%s通过\n' "$dir" "$label"
  else
    printf '✗ %s：%s失败（退出码 %d）\n%s\n' "$dir" "$label" "$?" "$output" >&2
    status=1
  fi
}

for dir in internal/templates pkg/view/ui/templates pkg/builder internal/builder cmd/ui-showcase/templates; do
  run_jetcheck "$dir" "Jet 指令、HTML 结构与动态 URL 校验" -url-only -ext .html,.jet
done
run_jetcheck internal/templates "页面字段和非词条模板检查" -lang-dir=
run_jetcheck pkg/builder/components "模板静态检查"
run_jetcheck internal/templates "模板静态检查"

if go run ./cmd/jet-html-data -check; then
  printf "✓ Jet 编辑器数据与注册表一致\n"
else
  status=1
fi

exit "$status"
