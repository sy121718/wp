#!/usr/bin/env bash
# 全量门禁的统一入口（审计 R-02 / R-03）。
#
# 为什么需要它：门禁脚本曾散在 scripts/ 下 11 个，入口只跑其中一部分 ——
# 「本地全绿 ≠ CI 绿」，而**没人调用的脚本永远不会变红**。入口收敛后，新增脚本只要加进下面的数组就自动纳入。
#
# 用法：
#   scripts/check-all.sh              # 无外部依赖的门禁（unit 层可跑）
#   scripts/check-all.sh --db-only    # 只跑需要 PostgreSQL 的门禁（必须排在 schema.Apply 之后）
#   scripts/check-all.sh --with-db    # 两组合并（本地跑全量）
#
# 与 CI 的分工：CI 的 unit job 跑无依赖组、integration job 跑 `--db-only` 组 ——
# 两个 job 合起来正好是全量，且都经由这一个入口。
set -uo pipefail

# 与 CI 同口径：多端 CSS 守卫只在 error 模式下才是硬门禁（默认 warn 会静默放过）。
export SKY_CSS_GUARD=error

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

MODE="plain"
case "${1:-}" in
  --db-only) MODE="db" ;;
  --with-db) MODE="all" ;;
  "" ) MODE="plain" ;;
  *) echo "用法：$0 [--db-only|--with-db]" >&2; exit 2 ;;
esac

# 无外部依赖（纯文件扫描 / 纯计算），unit 层可跑。
PLAIN_SCRIPTS=(
  check-no-internal-error-leak.sh
  check-i18n-coverage.sh
  check-i18n-keys-seeded.sh
  test-i18n-keys-seeded.py
  check-service-db-boundary.sh
  check-page-endpoint-authz.py
  check_page_endpoint_authz_test.py
  check-multidevice-css.sh
  check-empty-state-table-head.sh
  check-workbench.sh
  check-contract-deps.sh
  check-dto-immutability.sh
  check-template-presentation.sh
  check-static-scans.sh
  # 媒体只能走媒体库：文件输入、上传端点字面量、Go 侧 multipart 文件读取都收在
  # internal/module/media 一处（编辑器富文本曾自建 XHR 直传，界面上看不出来）。
  check-media-single-source.sh
  # 第一方浏览器代码的 TS 严格检查：类型在构建期被擦除，写错不会在运行时暴露，
  # 只能靠源码形态判。CI 需先 npm ci（见 .github/workflows/go-test.yml）。
  check-ts-typecheck.sh
  # 图标数据（SVG / 分类 / 标签 / 关键词）唯一真源在 Go；
  # 前端数据模块由 go run ./cmd/icon-catalog 生成，这里校验它没过期。
  # 之前它是三份手写数据、靠人肉同步，已经漂过一次（Go 搜关键词、前端不搜）。
  icon-catalog.sh
  # 构建期资产产物（编辑器 bundle、Trix/theme/ui 的 min 版本）必须与源文件一致。
  check-assets-fresh.sh
  check-components-generated.sh
  check-viewtest.sh
  check-go-vet.sh
  check-page-title.sh
  check-help-popover.py
  check-route-registration-placement.sh
  check-controller-i18n-literals.sh
  check-shell-migration.sh
  check-jet-translation-call-sites.sh
  # 模板静态门禁（T55-B 接入）：组件模板必须 0 问题；后台模板的存量占位符漂移走台账。
  # 之前 cmd/jetcheck 只是拿来手动跑的工具，没有入口调用 → 报告的问题永远不会变红。
  check-jetcheck.sh
  check-js-controls.sh
  check-automation-canvas-js.sh
  check-controls-no-htmx.sh
  check-htmx-api.sh
  check-frontend-naming.sh
  check-write-attributes.sh
  check-write-combinations.sh
  # 字段门禁的数据源之一：先真实执行 JSON 对象提供器产出台账，
  # 再由 check-write-fields.sh 按台账摘出已核对的端点。
  tests/run_write_object_providers.sh
  check-write-fields.sh
  # 结构产物自身的静态判据：段序、order.txt 覆盖与摘要稳定。
  tests/test_schema_package.sh
  # 这两条曾经只在 scripts/ 下摆着、从未进过任何数组 —— 于是永远不会变红。
  # check-page-view-dto.sh 的台账里写着「gin.H 归零」，实际还在增长（mail 1 / order 2 /
  # inventory 3），因为没人跑它。纳管时已把 gin.H 清零。
  check-page-view-dto.sh
  check-component-colors.sh
  # CSS 前缀门禁已由 check-static-scans.sh（public/test/architecture）承接：同一判据用 Go 写能直接跑例子自测，不再维护第二份实现。
  # 扫描器判据自己的测试：门禁误判是双向损失（多算 = 合法写法永久挂账，
  # 少算 = 真视图混过去），所以判据本休也得有判据。
  tests/test_page_view_scan.py
  # 接入脚本的核验放行回归：SQL 失败曾被 || true 吞掉，仍报「键全部存在」并以 0 退出。
  tests/test_schema_adopt_guard.py
)

# 需要真实 PostgreSQL，且必须在迁移（go run ./cmd -migrate-only）之后。
DB_SCRIPTS=(
  check-write-endpoints.sh
  check-permission-gaps.sh
  check-menu-page-binding.sh
  check-button-code-binding.sh
  # 这两条只读巡检库存侧 SKU 编码（存量格式 / 前缀冲突），连接参数来自 config.yaml，
  # 且必须 psql 可连 —— 放 plain 组时 CI 的无服务 job 里只有 config.yaml.example、
  # 没有 config.yaml，脚本以 exit 2 结束，整个 unit job 因此长期是红的（与代码无关）。
  check-inventory-sku-format.sh
  check-stock-sku-prefix-collisions.sh
  # B08 / DB-11 的只读前置：报告前缀重复索引，不自动删除
  #（删索引不可逆，且"看起来冗余"与"真冗余"要靠扫描次数与执行计划区分）。
  # 无库时脚本自己打印"跳过"并退出 0 —— 与上面两条同口径。
  check-duplicate-indexes.sh
)

declare -a SELECTED=()
case "$MODE" in
  plain) SELECTED=("${PLAIN_SCRIPTS[@]}") ;;
  db)    SELECTED=("${DB_SCRIPTS[@]}") ;;
  all)   SELECTED=("${PLAIN_SCRIPTS[@]}" "${DB_SCRIPTS[@]}") ;;
esac

declare -a FAILED=()
echo "== 门禁（$MODE）：${#SELECTED[@]} 个脚本 =="

for script in "${SELECTED[@]}"; do
  if [[ ! -f "scripts/$script" ]]; then
    echo "✗ scripts/$script（脚本不存在 —— 改名/删除时记得同步这里）" >&2
    FAILED+=("$script")
    continue
  fi
  echo
  echo "── $script"
  cmd=("bash" "scripts/$script")
  [[ "$script" == *.py ]] && cmd=("python3" "scripts/$script")
  if "${cmd[@]}"; then
    rc=0
  else
    rc=$?
  fi
  if (( rc != 0 )); then
    echo "✗ $script（退出码 $rc）" >&2
    FAILED+=("$script")
  fi
done

echo
if (( ${#FAILED[@]} > 0 )); then
  echo "✗ 门禁未通过（${#FAILED[@]}/${#SELECTED[@]}）：${FAILED[*]}" >&2
  exit 1
fi
echo "✓ 全部门禁通过（$MODE，共 ${#SELECTED[@]} 个脚本）"
