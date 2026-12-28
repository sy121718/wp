#!/usr/bin/env bash
# schema-adopt.sh — 把「已按本仓结构建好」的现有库接入 public/schema 水位。
#
# 接入的含义：往该库写一行 sys_baseline，登记 public/schema 的内容摘要（与 schema.Apply 的判定同源）。
# 之后启动或 -migrate-only 时 schema.Apply 命中同摘要水位跳过结构与系统数据重放，仍执行 defaults.sql。
#
# 不加 --apply 只读目标库，仍会创建和清理独立的比对库。核验失败不登记水位。
#   1. 库必须可连，sys_baseline 最多一行（已有一行时需 --refresh）；
#   2. 结构与「空库载入 public/schema 再跑 -migrate-only 的临时库」一致
#      （两侧都是 pg_dump 输出，月分区与 deparse 差异已归一；现有库多出的表会被点名）；
#   3. 必需业务键齐备：词条 (item_key, lang)、资源 (非空 permission_code)
#      以及角色和策略的必需键都必须存在于现有库。
# 注意 --drop-extra 与 --apply 同用会在核验完成前逐表执行 DROP TABLE CASCADE，
# 可删除非空表和依赖对象，后续核验失败不会回滚这些操作。
#
# 用法：
#   bash scripts/schema-adopt.sh --db DBNAME                         # 只核验
#   bash scripts/schema-adopt.sh --db DBNAME --apply                 # 核验通过后写入水位
#   bash scripts/schema-adopt.sh --db DBNAME --refresh --apply       # 刷新水位（遇多余表即拒绝，空表也不删）
#   bash scripts/schema-adopt.sh --db DBNAME --refresh --drop-extra --apply  # 先删多余表，核验通过才刷新水位
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
APP_ROOT="${APP_ROOT:-$ROOT_DIR}"
CONFIG_PATH="${CONFIG_PATH:-$APP_ROOT/config.yaml}"
cd "$APP_ROOT"
GO_WP_BIN="${GO_WP_BIN:-$SCRIPT_DIR/../go_wp}"

run_migrate_only() {
  if [ -x "$GO_WP_BIN" ]; then
    "$GO_WP_BIN" -config "$CONFIG_PATH" -migrate-only
  else
    (cd "$ROOT_DIR" && go run ./cmd -config "$CONFIG_PATH" -migrate-only)
  fi
}

schema_digest() {
  if [ -x "$GO_WP_BIN" ]; then
    "$GO_WP_BIN" -schema-digest
  else
    (cd "$ROOT_DIR" && go run ./cmd/schema-digest)
  fi
}

yaml_db() {
  [ -f config.yaml ] || return 0
  awk -v key="$1" '/^database:/{in_db=1;next} /^[a-zA-Z]/{in_db=0} in_db && $1==key":"{print $2;exit}' config.yaml
}

# 优先与 config/snapshot.go 相同的 GOWP_DATABASE_* 环境变量，再回落 config.yaml database.*。
DB_HOST="${GOWP_DATABASE_HOST:-$(yaml_db host)}"
[ -n "$DB_HOST" ] || DB_HOST=127.0.0.1
DB_PORT="${GOWP_DATABASE_PORT:-$(yaml_db port)}"
[ -n "$DB_PORT" ] || DB_PORT=5432
DB_USER="${GOWP_DATABASE_USER:-$(yaml_db user)}"
if [ -n "${GOWP_DATABASE_PASSWORD+x}" ]; then
  export PGPASSWORD="$GOWP_DATABASE_PASSWORD"
else
  export PGPASSWORD="$(yaml_db password)"
fi

MONTH_PARTITION='*_[0-9][0-9][0-9][0-9]_[0-9][0-9]'
TARGET_DB=""
APPLY=0
REFRESH=0
DROP_EXTRA=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --db) TARGET_DB="$2"; shift 2 ;;
    --apply) APPLY=1; shift ;;
    --refresh) REFRESH=1; shift ;;
    --drop-extra) DROP_EXTRA=1; shift ;;
    -h|--help) sed -n '2,23p' "$0"; exit 0 ;;
    *) echo "✗ 未知参数：$1" >&2; exit 2 ;;
  esac
done
[ -n "$TARGET_DB" ] || { echo "✗ 需要 --db DBNAME" >&2; exit 2; }

TMP=$(mktemp -d)
REPLAY_DB="wp_schema_adopt_replay_$$"
admin_psql() { psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d postgres -v ON_ERROR_STOP=1 "$@"; }
cleanup() {
  admin_psql -c "DROP DATABASE IF EXISTS \"$REPLAY_DB\" WITH (FORCE)" >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT
fail() { echo "✗ $*" >&2; exit 1; }

db_psql() { psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$TARGET_DB" -tA -v ON_ERROR_STOP=1 "$@"; }
[ "$(db_psql -c 'SELECT 1')" = "1" ] || fail "连不上库 $TARGET_DB"

existing=$(db_psql -c "SELECT count(*) FROM sys_baseline" 2>/dev/null || echo "-")
if [ "$existing" = "-" ]; then
  echo "  · sys_baseline 不存在，本次将建立水位"
elif [ "$existing" -gt 1 ]; then
  fail "库 $TARGET_DB 有 $existing 行 sys_baseline，水位不唯一；先人工核对并保留一行"
elif [ "$existing" = "1" ]; then
  if [ "$REFRESH" -ne 1 ]; then
    fail "库 $TARGET_DB 已有水位；结构或系统数据更新后用 --refresh 更新水位"
  fi
  echo "  · 已有水位，核验通过后将更新它（--refresh）"
fi

normalize() {
  sed -E \
    -e 's/\(\(ARRAY\[(.*)\]\)::text\[\]\)/(ARRAY[\1])/' \
    -e "s/\('([^']*)'::character varying\)::text/'\1'::character varying/g" \
    -e '/^-- Dumped (from|by|on) /d' \
    -e '/^\\(un)?restrict /d' \
    -e '/^SET (transaction_timeout|idle_in_transaction_session_timeout) =/d' \
    -e 's/[[:space:]]+$//'
}

echo "… 在临时库 $REPLAY_DB 载入 public/schema"
admin_psql -c "DROP DATABASE IF EXISTS \"$REPLAY_DB\" WITH (FORCE)" >/dev/null 2>&1 || true
admin_psql -c "CREATE DATABASE \"$REPLAY_DB\"" >/dev/null
if ! GOWP_DATABASE_HOST="$DB_HOST" GOWP_DATABASE_PORT="$DB_PORT" GOWP_DATABASE_USER="$DB_USER" GOWP_DATABASE_PASSWORD="${PGPASSWORD:-}" GOWP_DATABASE_DBNAME="$REPLAY_DB" GOWP_DATABASE_REQUIRE_RLS_ROLE=false GOWP_DATABASE_ALLOW_RLS_BYPASS_IN_RELEASE=true run_migrate_only >"$TMP/replay.log" 2>&1; then
  tail -30 "$TMP/replay.log" >&2
  fail "临时库载入 public/schema 失败"
fi

echo "… 核验结构（现有库 vs 临时库）"
struct_dump() {
  local extra_excludes=()
  # 首次接管（目标库尚无 sys_baseline 表）时，忽略水位表及其序列本身，避免与 replay 临时库产生虚假差异。
  if [ "$existing" = "-" ]; then
    extra_excludes=(--exclude-table=public.sys_baseline --exclude-table=public.sys_baseline_id_seq)
  fi
  pg_dump -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$1" \
    --schema-only --no-owner --no-privileges --no-comments \
    --exclude-table="$MONTH_PARTITION" "${extra_excludes[@]}" 2>/dev/null | normalize
}
tables_of() {
  grep -oE '^CREATE TABLE public\.[^ ]+' "$1" | sed -E 's/^CREATE TABLE public\."?([^"]*)"?/\1/' | sort -u
}
struct_dump "$REPLAY_DB" >"$TMP/replay.sql"
struct_dump "$TARGET_DB" >"$TMP/live.sql"
extra=$(comm -13 <(tables_of "$TMP/replay.sql") <(tables_of "$TMP/live.sql"))
if [ -n "$extra" ]; then
  non_empty_extra=""
  droppable_extra=""
  while IFS= read -r tbl; do
    [ -n "$tbl" ] || continue
    cnt=$(db_psql -c "SELECT count(*) FROM public.\"$tbl\"" 2>/dev/null || echo "?")
    if [ "$DROP_EXTRA" -eq 1 ] && [ "$APPLY" -eq 1 ]; then
      droppable_extra="${droppable_extra}${tbl} (${cnt} 行)"$'\n'
    else
      non_empty_extra="${non_empty_extra}  + ${tbl} (${cnt} 行)"$'\n'
    fi
  done <<< "$extra"

  if [ -n "$non_empty_extra" ]; then
    echo "── 现有库多出的表（非本仓当前结构产物）──" >&2
    printf "%s" "$non_empty_extra" >&2
    if [ "$APPLY" -ne 1 ]; then
      fail "库 $TARGET_DB 存在多余表（只读预检未改动任何对象）；确认无用后显式执行 --drop-extra --apply"
    else
      fail "库 $TARGET_DB 存在多余表；普通 --refresh --apply 不会自动删表，确认无业务数据后显式加 --drop-extra --apply"
    fi
  fi

  if [ -n "$droppable_extra" ]; then
    while IFS= read -r tbl; do
      [ -n "$tbl" ] || continue
      cnt=$(db_psql -c "SELECT count(*) FROM public.\"$tbl\"" 2>/dev/null || echo "?")
      echo "  · 清理多余/退役表：public.$tbl ($cnt 行)"
      db_psql -c "DROP TABLE IF EXISTS public.\"$tbl\" CASCADE" >/dev/null
    done <<< "$extra"
    struct_dump "$TARGET_DB" >"$TMP/live.sql"
  fi
fi
if ! diff -u "$TMP/replay.sql" "$TMP/live.sql" >"$TMP/struct.diff"; then
  echo "── 结构差异（前 60 行）──" >&2
  head -60 "$TMP/struct.diff" >&2
  if python3 - "$TMP/replay.sql" "$TMP/live.sql" <<'PY'
import sys

def canonicalize_col_order(path):
    out = []
    in_table = False
    cols = []
    with open(path, encoding="utf-8") as f:
        for line in f:
            if not in_table:
                out.append(line)
                if line.startswith("CREATE TABLE ") and line.rstrip().endswith("("):
                    in_table = True
                    cols = []
            else:
                if line.rstrip() == ");" or line.startswith(") "):
                    norm_cols = sorted(c.rstrip("\r\n").rstrip(",") for c in cols)
                    out.extend(c + "\n" for c in norm_cols)
                    out.append(line)
                    in_table = False
                    cols = []
                else:
                    cols.append(line)
    return out

replay_sig = canonicalize_col_order(sys.argv[1])
live_sig = canonicalize_col_order(sys.argv[2])
sys.exit(0 if replay_sig == live_sig else 1)
PY
  then
    echo "提示：检测到两库结构仅存在 CREATE TABLE 列序差异（列定义、约束、索引与其余对象一致）。" >&2
    echo "      pg_dump 按物理列序输出；本脚本保留严格 diff 不自动放行，请人工核对后处理。" >&2
  fi
  fail "库 $TARGET_DB 的结构与 public/schema 不一致，先核对差异再接入"
fi
echo "  ✓ 结构一致"

echo "… 核验必需业务键"
required_key_missing=0
key_check_failed=0
check_required_keys() {
  local tbl="$1" cols="$2" filter="${3:-}" cond out
  cond=$(printf '%s' "$cols" | awk -F, '{for(i=1;i<=NF;i++){printf "%st.%s=b.%s", (i>1?" AND ":""), $i, $i}}')
  if ! psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$REPLAY_DB" -tA -v ON_ERROR_STOP=1 \
    -c "COPY (SELECT $cols FROM public.$tbl) TO STDOUT" >"$TMP/$tbl.keys"; then
    echo "  ✗ $tbl：导出仓库键失败（SQL 错误）" >&2
    key_check_failed=1
    return 1
  fi
  # -q 必须加：不加会把 CREATE TABLE AS / COPY n 状态标签混进输出，anti-join 为空也会被判成缺键。
  if ! out=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$TARGET_DB" -q -tA -v ON_ERROR_STOP=1 <<SQL
CREATE TEMP TABLE _schema_keys AS SELECT $cols FROM public.$tbl WITH NO DATA;
\copy _schema_keys FROM '$TMP/$tbl.keys'
SELECT b.* FROM _schema_keys b
WHERE NOT EXISTS (SELECT 1 FROM public.$tbl t WHERE $cond) $filter;
SQL
  ); then
    echo "  ✗ $tbl：键存在性查询失败（SQL 错误）" >&2
    key_check_failed=1
    return 1
  fi
  if [ -n "$out" ]; then
    echo "  ! $tbl 缺少仓库里的键（前 5 条）：" >&2
    printf '%s\n' "$out" | head -5 | sed 's/^/    /' >&2
    required_key_missing=$((required_key_missing + 1))
    return 1
  fi
  echo "  ✓ $tbl：仓库键全部存在"
}
check_required_keys sys_i18n item_key,lang || true
check_required_keys sys_resource permission_code 'AND b.permission_code IS NOT NULL' || true
check_required_keys sys_role role_code || true
check_required_keys sys_casbin_rule ptype,v0,v1,v2 'AND b.v0 IS NOT NULL AND b.v1 IS NOT NULL AND b.v2 IS NOT NULL' || true
if [ "$key_check_failed" -ne 0 ]; then
  fail "必需键核验过程中有 SQL 错误，核验未成立，拒绝接入"
fi
if [ "$required_key_missing" -gt 0 ]; then
  fail "$required_key_missing 张系统表缺少仓库里的必需键，拒绝接入"
fi

mapfile -t DIGEST_LINES < <(schema_digest)
sha="${DIGEST_LINES[0]:-}"
version="${DIGEST_LINES[1]:-}"
[ -n "$sha" ] && [ -n "$version" ] || fail "读取 public/schema 摘要失败"

if [ "$APPLY" -ne 1 ]; then
  echo "… 核验通过（未写库）。--apply 将执行："
  if [ "$REFRESH" -eq 1 ] && [ "$existing" = "1" ]; then
    echo "    UPDATE sys_baseline SET version='$version', manifest_sha256='$sha', applied_at=now()"
  else
    echo "    INSERT INTO sys_baseline (version, manifest_sha256, note)"
    echo "    VALUES ('$version', '$sha', '现有库接入 public/schema');"
  fi
  exit 0
fi

echo "… 写入水位"
db_psql -c "CREATE TABLE IF NOT EXISTS sys_baseline (
  id bigserial PRIMARY KEY,
  version text NOT NULL,
  manifest_sha256 char(64) NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now(),
  note text NOT NULL DEFAULT ''
)" >/dev/null
if [ "$REFRESH" -eq 1 ] && [ "$existing" = "1" ]; then
  db_psql -c "UPDATE sys_baseline SET version = '$version', manifest_sha256 = '$sha', applied_at = now(), note = '结构不变，刷新 public/schema 水位'" >/dev/null
else
  db_psql -c "INSERT INTO sys_baseline (version, manifest_sha256, note) VALUES ('$version', '$sha', '现有库接入 public/schema')" >/dev/null
fi
echo "✓ 已接入：$TARGET_DB → $version ($sha)"
