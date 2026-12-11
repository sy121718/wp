#!/usr/bin/env bash
# 后台交互门禁：对运行中的开发服务跑 ui-probe 全站套餐，超过阈值即失败。
#
# 前置：
#   · 服务以 debug 模式运行（探针用 /admin/dev-login 一键登录）；
#   · 本机有 Chrome（chromedp 自动查找 google-chrome / chromium）。
#
# 用法：
#   scripts/ui-gate.sh                          # 默认 http://127.0.0.1:8080
#   scripts/ui-gate.sh http://127.0.0.1:8090    # 指定地址
#   scripts/ui-gate.sh http://127.0.0.1:8080 -max-switch-cls 0.03 -allow-vt-skip
#
# 判定（经验线，可在命令行覆盖）：
#   · 每次换页必须走 View Transition（-allow-vt-skip 可放宽）；
#   · 单次换页累计 CLS ≤ 0.02（-max-switch-cls）；
#   · 单次交互累计 CLS ≤ 0.02（-max-interaction-cls；富文本抽屉挂载约 0.011，留一倍余量）；
#   · 抽屉 / 页签 / 浮层 / 批量 / 外壳的目标必须真的打开；
#   · 视图切换（列表⇄卡片）属用户主动重排，只记录、不设门禁。
#
# 退出码：0 通过；1 门禁违规；2 服务不可达。
set -euo pipefail

base="${1:-http://127.0.0.1:8080}"
if [ "$#" -gt 0 ]; then shift; fi

code=$(curl -s -o /dev/null -w '%{http_code}' "$base/" 2>/dev/null || true)
if [ "$code" = "000" ]; then
  echo "ui-gate: 服务不可达 $base（先在项目根启动 air 或 go run ./cmd）" >&2
  exit 2
fi

cd "$(dirname "$0")/.."
exec go run ./cmd/ui-probe -suite pages -gate -base "$base" "$@"
