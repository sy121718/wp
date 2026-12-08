#!/usr/bin/env bash
#
# 第一方浏览器代码的 TypeScript 严格类型检查。
#
# 为什么需要它：TS 的类型在构建时被擦除，转译产物跑起来和原 JS 一模一样 ——
# 于是「类型写错了」永远不会表现为运行时报错，只会表现为几个月后改字段时
# 找不到调用点。这一层只能在源码形态上判，且必须是零诊断（警告也算红）。
#
# 与 check-js-controls.sh 的分工：那条跑行为测试（产物/源码在 vm 里执行），
# 这条只做类型检查（不执行任何代码）。两者都不能替代对方。
#
# ## 覆盖范围
# tsconfig.json 的 include 是唯一口径，不在这里再抄一份文件清单。
# 当前只纳入已迁移的 TS 源；每迁一个属主就扩 include，不预先列空目录。
#
# ## 依赖与跳过
#
# 通过 Go 工具链（go.mod 的 `tool github.com/microsoft/typescript-go/cmd/tsgo`）直接运行，
# 不再依赖 Node 或 npm ci；缺 go 直接失败，不用 SKIP 冒充通过。
#
# 用法：scripts/check-ts-typecheck.sh
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

if ! command -v go >/dev/null 2>&1; then
  echo "✗ 未找到 go：TypeScript 类型检查（go tool tsgo）是本仓的必跑门禁，不能跳过" >&2
  exit 1
fi

echo "== TypeScript 严格检查 =="
echo "· tsgo 版本：$(go tool tsgo --version)"
echo "· 配置：tsconfig.json"

out="$(go tool tsgo -p tsconfig.json --noEmit 2>&1)"
status=$?
if [[ $status -ne 0 ]]; then
  # tsgo 的输出已经是「文件(行,列): error TSxxxx: 说明」，直接转发，不重新排版。
  printf '%s\n' "$out" >&2
  echo >&2
  echo "✗ TypeScript 类型检查未通过（$(printf '%s\n' "$out" | grep -c 'error TS') 条诊断）" >&2
  echo "  不允许用 as any / @ts-ignore / 空壳声明消音；确属预期失败的用例才用 @ts-expect-error。" >&2
  exit 1
fi

echo "✓ TypeScript 类型检查通过（零诊断）"
