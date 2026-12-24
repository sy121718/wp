#!/usr/bin/env bash
# 常规检查只使用 go.mod 锁定的工具。候选演练按需显式调用，不参与构建。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
if [[ ${1:-} == --trial ]]; then
  shift
  exec bash scripts/trial-ts-tool.sh "$@"
fi
if (( $# )); then
  echo '用法：bash scripts/check-ts-typecheck.sh [--trial tsgo|esbuild 版本 [提交]]' >&2
  exit 2
fi
go tool tsgo --version
for config in tsconfig.declarations.json tsconfig.json; do
  echo "== 检查 $config =="
  # 声明检查单独覆盖没有被运行时源码导入的声明，保留 rootDirs 和实际严格选项。
  go tool tsgo --project "$config" --noEmit --skipLibCheck false
done
