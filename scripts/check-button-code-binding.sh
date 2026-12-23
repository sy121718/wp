#!/usr/bin/env bash
# 按钮直接检查挂载路由，不再下发权限或按钮码集合。
set -euo pipefail
cd "$(dirname "$0")/.."
bad_text=$(python3 scripts/button-code-scan.py)
if [[ -n "$bad_text" ]]; then
    echo "✗ 请在模板中改用 canAccess 检查真实路由："
    echo "$bad_text"
    exit 1
fi
echo "✓ 模板没有依赖按钮码或权限集合"
