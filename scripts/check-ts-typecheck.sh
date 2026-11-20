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
# 依赖必须显式装好：node 缺失或没跑过 npm ci 都直接失败，不用 SKIP 冒充通过
# （任务书明确「缺工具、数据服务或出现 SKIP 不算该项通过」）。本地第一次跑
# 之前执行一次 `npm ci`，之后 node_modules 常驻。
#
# 用法：scripts/check-ts-typecheck.sh
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

if ! command -v node >/dev/null 2>&1; then
  echo "✗ 未找到 node：TypeScript 类型检查是本仓的必跑门禁，不能跳过" >&2
  echo "  安装 node 后重跑；本地没有依赖时先执行 npm ci" >&2
  exit 1
fi

if [[ ! -x node_modules/.bin/tsc ]]; then
  echo "✗ 未安装 TypeScript（node_modules/.bin/tsc 不存在）" >&2
  echo "  在仓库根目录执行：npm ci" >&2
  exit 1
fi

echo "== TypeScript 严格检查 =="
echo "· tsc 版本：$(node_modules/.bin/tsc --version)"
echo "· 配置：tsconfig.json"

out="$(node_modules/.bin/tsc -p tsconfig.json --noEmit 2>&1)"
status=$?
if [[ $status -ne 0 ]]; then
  # tsc 的输出已经是「文件(行,列): error TSxxxx: 说明」，直接转发，不重新排版。
  printf '%s\n' "$out" >&2
  echo >&2
  echo "✗ TypeScript 类型检查未通过（$(printf '%s\n' "$out" | grep -c 'error TS') 条诊断）" >&2
  echo "  不允许用 as any / @ts-ignore / 空壳声明消音；确属预期失败的用例才用 @ts-expect-error。" >&2
  exit 1
fi

echo "✓ TypeScript 类型检查通过（零诊断）"
