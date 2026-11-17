#!/usr/bin/env bash
# check-service-style.sh — 服务层装配风格检查。
#
# 硬失败：service 里重新定义 contract 错误别名（第二份错误清单）。
# 提示项：Set* 数量、RequireWiring、缺少 New<Mod>Module 入口的模块。
# 提示项不阻塞，用于观察存量收敛进度。
set -euo pipefail
cd "$(dirname "$0")/.."

fail=0

echo "== 错误别名（硬失败） =="
aliases=$(grep -rnE '= [a-zA-Z0-9_]+contract\.Err[A-Za-z]+' internal/module/*/service/*.go || true)
if [[ -n "$aliases" ]]; then
	echo "$aliases"
	fail=1
else
	echo "✓ 无 contract 错误别名"
fi

echo
echo "== Set* 方法（提示） =="
count=$(grep -rhoE '^func \(s \*Service\) Set[A-Z][A-Za-z]*' internal/module/*/service/*.go | wc -l | tr -d ' ')
echo "当前 Set* 方法：${count} 个"
grep -rlE '^func \(s \*Service\) Set[A-Z]' internal/module/*/service/*.go \
	| sed -E 's#internal/module/([^/]+)/service/.*#\1#' | sort | uniq -c | sort -rn

echo
echo "== RequireWiring（提示） =="
wiring=$(grep -rl 'func (s \*Service) RequireWiring' internal/module/*/service/*.go || true)
if [[ -n "$wiring" ]]; then echo "$wiring"; else echo "无"; fi

echo
echo "== 缺少模块入口的模块（提示） =="
missing=0
for d in internal/module/*/; do
	mod=$(basename "$d")
	[[ -d "$d/service" ]] || continue
	if ! grep -rqE 'func New[A-Z][A-Za-z]*Module\(' "$d/inbound/http" 2>/dev/null; then
		echo "  - $mod"
		missing=$((missing + 1))
	fi
done
echo "缺少入口：${missing} 个模块"

echo
if [[ "$fail" -ne 0 ]]; then
	echo "✗ 服务层风格检查失败"
	exit 1
fi
echo "✓ 服务层风格检查通过（提示项不阻塞）"
