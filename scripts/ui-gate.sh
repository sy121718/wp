#!/usr/bin/env bash
# 后台交互门禁：对运行中的开发服务跑 public/test/ui 的全站套餐，超过阈值即失败。
#
# 前置：
#   · 服务以 debug 模式运行（测试用 /admin/dev-login 一键登录）；
#   · 本机有 Chrome（pkg/test 自动查找 google-chrome / chromium）。
#
# 用法：
#   scripts/ui-gate.sh                          # 默认 http://127.0.0.1:8080
#   scripts/ui-gate.sh http://127.0.0.1:8090    # 指定地址
#   GOWP_TEST_MAX_SWITCH_CLS=0.03 GOWP_TEST_ALLOW_VT_SKIP=1 scripts/ui-gate.sh
#
# 判定（经验线，可用环境变量覆盖）：
#   · 每次换页必须走 View Transition（GOWP_TEST_ALLOW_VT_SKIP=1 可放宽）；
#   · 单次换页累计 CLS ≤ 0.02（GOWP_TEST_MAX_SWITCH_CLS）；
#   · 单次交互累计 CLS ≤ 0.02（GOWP_TEST_MAX_INTERACT_CLS；富文本抽屉挂载约 0.011）；
#   · 抽屉 / 页签 / 浮层 / 批量 / 外壳的目标必须真的打开，页面零故障；
#   · 视图切换（列表⇄卡片）必须真的完成，主动重排不设 CLS 阈值。
#
# 退出码：0 通过；1 门禁违规或测试失败；2 服务不可达。
set -euo pipefail

base="${1:-http://127.0.0.1:8080}"

code=$(curl -s --max-time 5 -o /dev/null -w '%{http_code}' "$base/" 2>/dev/null || true)
if [ "$code" = "000" ]; then
  echo "ui-gate: 服务不可达 $base（先在项目根启动 air 或 go run ./cmd）" >&2
  exit 2
fi

cd "$(dirname "$0")/.."
export GOWP_TEST_BASE="$base"
log=$(mktemp)
trap 'rm -f "$log"' EXIT
go test -tags uitest -count=1 -timeout 20m -run '^TestAdminInteractionSuite$' -v ./public/test/ui 2>&1 | tee "$log"
if ! grep -q '^--- PASS: TestAdminInteractionSuite ' "$log" || grep -q '^--- SKIP:' "$log"; then
  printf '%s\n' 'ui-gate: 后台巡检未实际通过' >&2
  exit 1
fi
