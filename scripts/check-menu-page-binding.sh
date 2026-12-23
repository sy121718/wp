#!/usr/bin/env bash
# 仅展示且有地址的内部导航入口需要 GET 路由。空地址分组、外链与隐藏操作不参与。
set -euo pipefail
cd "$(dirname "$0")/.."

# 工作树可显式复用隔离审计配置；默认仍取仓库配置。
CONFIG_PATH="${GOWP_AUDIT_CONFIG:-config.yaml}"

if ! command -v psql >/dev/null 2>&1; then
    echo "缺少 psql，无法比对菜单与路由。" >&2
    exit 1
fi

yaml_db() {
    awk -v key="$1" '
        /^database:/ { in_db = 1; next }
        /^[a-zA-Z]/ { in_db = 0 }
        in_db && $1 == key":" { print $2; exit }
    ' "$CONFIG_PATH"
}

# 优先级：显式 DB_* 覆盖 → 应用的环境变量 → config.yaml（与 check-permission-gaps.sh 同规则）。
DB_HOST="${DB_HOST:-${GOWP_DATABASE_HOST:-$(yaml_db host)}}"
DB_PORT="${DB_PORT:-${GOWP_DATABASE_PORT:-$(yaml_db port)}}"
DB_USER="${DB_USER:-${GOWP_DATABASE_USER:-$(yaml_db user)}}"
DB_PASS="${DB_PASSWORD:-${GOWP_DATABASE_PASSWORD:-$(yaml_db password)}}"
DB_NAME="${DB_NAME:-${GOWP_DATABASE_DBNAME:-$(yaml_db dbname)}}"

tmp_raw=$(mktemp); tmp_gets=$(mktemp); tmp_menus=$(mktemp); tmp_dead=$(mktemp)
trap 'rm -f "$tmp_raw" "$tmp_gets" "$tmp_menus" "$tmp_dead"' EXIT

echo "→ 装配路由表（会初始化一次组件，需要数据库 ${DB_HOST}:${DB_PORT}/${DB_NAME}）…"
# 与 check-permission-gaps.sh 同源：审计只读路由，不因库水位摘要过期而拒绝装配。
WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test ./internal/routers/ -run TestDumpRoutesForAudit -count=1 -v 2>/dev/null > "$tmp_raw"
awk '$1=="RESOURCE" && $2=="GET" && $6=="true" {print $3" "$4" "$5}' "$tmp_raw" | sort -u > "$tmp_gets"
if [ ! -s "$tmp_gets" ]; then
    echo "路由表为空 —— 组件装配失败（先确认数据库可连、config.yaml 正确）。" >&2
    exit 1
fi

PGPASSWORD="$DB_PASS" psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc \
    "SELECT path || ' ' || api_method || ' ' || api_path FROM sys_resource WHERE type = 2 AND path <> '' AND status = 1 AND is_hidden = 0 AND deleted_at IS NULL;" \
    | sed "s/^[[:space:]]*//;s/[[:space:]]*$//" | grep -v "^$" | sort -u > "$tmp_menus"

comm -23 "$tmp_menus" "$tmp_gets" > "$tmp_dead" || true

echo "  菜单入口与授权对象 $(wc -l < "$tmp_menus") 条 / GET 页面路由 $(wc -l < "$tmp_gets") 条"

if [ -s "$tmp_dead" ]; then
    echo
    echo "✗ 以下资源没有对应的可导航页面或实际授权对象不一致："
    sed "s/^/    /" "$tmp_dead"
    echo "  在资源管理中重新选择已注册的页面，或关闭菜单展示。"
    exit 1
fi

echo "✓ 菜单入口与授权对象全部命中真实页面路由"
