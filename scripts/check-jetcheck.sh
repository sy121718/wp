#!/usr/bin/env bash
# 模板静态门禁：语法、extends/import/include 引用、短标签注册、词条对账（T54-A3/T55-B），
# 以及组件模板 `.V.<Field>` 与组件视图结构体（`type View struct`）的字段对齐（T55-B）。
#
# 两类目录分开判：
#   · pkg/builder/components —— 组件模板是构建期产物的一部分，必须 0 问题；
#   · internal/templates    —— 后台/工作台模板，仍有存量占位符漂移（模板兜底与
#     public/lang 词条参数个数不一致），用台账登记已知条数，只减不增。
#
# 台账双向登记：问题数变多 = 新增缺陷（红）；变少 = 已修一项却没删登记（红，
# 提示更新 BASELINE），避免「改好了但没人知道」。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

# internal/templates 现存的已知问题条数（2026-12-05 T55-B 接入时实测）。
# 全部是占位符漂移：模板兜底与词条参数个数不一致，集中在 analytics / comment / product。
BASELINE=12
STATUS=0

# URL 与页面字段是独立硬门禁，既有词条计数不得抵消这两类新缺陷。
for dir in internal/templates pkg/view/ui/templates pkg/builder/components internal/builder pkg/builder/editor/templates; do
  if ! go run ./cmd/jetcheck -dir "$dir" -url-only; then
    echo "✗ $dir：动态 URL 校验失败" >&2
    STATUS=1
  fi
done
page_out=$(go run ./cmd/jetcheck -dir internal/templates -lang-dir= 2>&1)
page_code=$?
if [ "$page_code" -ne 0 ]; then
  printf '%s\n' "$page_out"
  echo "✗ 页面字段或非词条模板规则失败" >&2
  STATUS=1
fi

run_check() {
  local dir="$1"
  local output
  output=$(go run ./cmd/jetcheck -dir "$dir" 2>&1)
  local code=$?
  if [ $code -eq 0 ]; then
    echo "✓ $dir：模板静态检查通过"
    return 0
  fi
  echo "$output" | sed 's/^/  /'
  local count
  count=$(echo "$output" | grep -c ': ' || true)
  echo "$count"
  return 1
}

if ! run_check "pkg/builder/components"; then
  echo "✗ 组件模板存在静态问题（必须为 0）" >&2
  STATUS=1
else
  :
fi

templates_out=$(go run ./cmd/jetcheck -dir internal/templates 2>&1)
templates_code=$?
if [ $templates_code -eq 0 ]; then
  echo "✓ internal/templates：模板静态检查通过（题库已清零，请把 BASELINE 改成 0 或直接移除台账）"
else
  templates_count=$(printf '%s\n' "$templates_out" | sed -n 's/^jetcheck: \([0-9]\+\) 个问题.*/\1/p' | head -1)
  : "${templates_count:=0}"
  if [ "$templates_count" -gt "$BASELINE" ]; then
    printf '%s\n' "$templates_out" | sed 's/^/  /'
    echo "✗ internal/templates 静态问题从 $BASELINE 增加到 $templates_count" >&2
    STATUS=1
  elif [ "$templates_count" -lt "$BASELINE" ]; then
    echo "✗ internal/templates 静态问题从 $BASELINE 减少到 $templates_count —— 请同步更新本脚本的 BASELINE" >&2
    STATUS=1
  else
    echo "· internal/templates：$templates_count 条已知占位符漂移（台账内，待业务迭代修复）"
  fi
fi

exit $STATUS
