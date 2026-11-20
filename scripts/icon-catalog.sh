#!/usr/bin/env bash
#
# 图标数据一致性门禁。
#
# 为什么需要它：图标库同时被 Go 模板渲染（Jet 的 {{ icon(...) }}、组件 jet.go）
# 与浏览器选择器（/static/js/icons.js）使用。曾经两边各存一份手写数据，漂了
# 不会报错 —— 实测已经漂了一处：Go 的 FilterIcons 搜 keywords，前端的 filter
# 只搜名字与标签，搜 "magnifying" 时 Go 命中 zoom-in、前端返回空。
#
# 现在改成单一真源 + 生成：
#
#   pkg/view/ui/icons/svg/*.svg      SVG 内容
#   pkg/view/ui/icons/catalog.go     分类 / 标签 / 关键词
#          ↓ go run ./cmd/icon-catalog
#   internal/templates/src/js/icons/generated-*.ts
#
# 本脚本校验生成物与真源一致；不一致说明有人改了 Go 侧却没重新生成。
#
# 用法：scripts/icon-catalog.sh
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

echo "== 图标数据一致性 =="
if ! go run ./cmd/icon-catalog -check; then
  echo "✗ 图标数据已漂移：运行 go run ./cmd/icon-catalog 重新生成" >&2
  exit 1
fi
