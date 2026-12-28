#!/usr/bin/env bash
# check-duplicate-indexes.sh — 找出**前缀重复**的索引（B08 / DB-11 的只读前置）。
#
# 前缀一致只表示检索键可匹配，窄索引仍可能节省范围扫描或外键反查的开销。
# 长索引可以是主键或唯一约束。巡检不会把这些受保护的索引列为删除候选。
#
# 用法：
#   bash scripts/check-duplicate-indexes.sh            # 只报告（查询失败时返回错误）
#   bash scripts/check-duplicate-indexes.sh --strict   # 有同序前缀候选即退出码 1（CI 收紧时用）
#
# 连接参数与其它 DB 脚本一致：来自 config.yaml，可用 PG* 环境变量覆盖。

set -uo pipefail
cd "$(dirname "$0")/.."

STRICT=0
[[ "${1:-}" == "--strict" ]] && STRICT=1

if ! command -v psql >/dev/null 2>&1; then
  echo "· psql 不可用，跳过重复索引巡检"
  exit 0
fi

# 从 config.yaml 的 **database 段**读连接信息。
#
# 必须限定段：`port:` 在 server(8080) / redis(6379) / database(5432) 三处都有，
# 全局 grep 第一条会拿到 8080（实测踩过：脚本报"127.0.0.1:8080/wp 不可用"）。
cfg_get() {
  local key="$1" fallback="$2"
  local val
  val=$(awk -v k="$key" '
    /^database:[[:space:]]*$/ { in_db = 1; next }
    in_db && /^[^[:space:]#]/ { in_db = 0 }
    in_db && $0 ~ "^[[:space:]]+" k ":" {
      sub("^[[:space:]]+" k ":[[:space:]]*", "")
      sub("[[:space:]]+#.*$", "")
      gsub(/^"|"$/, "")
      print
      exit
    }
  ' config.yaml 2>/dev/null)
  [[ -z "$val" ]] && val="$fallback"
  printf '%s' "$val"
}

export PGHOST="${PGHOST:-$(cfg_get host 127.0.0.1)}"
export PGPORT="${PGPORT:-$(cfg_get port 5432)}"
export PGUSER="${PGUSER:-$(cfg_get user root)}"
export PGPASSWORD="${PGPASSWORD:-$(cfg_get password '')}"
export PGDATABASE="${PGDATABASE:-$(cfg_get dbname wp)}"

if ! psql -Xq -d "$PGDATABASE" -c 'SELECT 1' >/dev/null 2>&1; then
  # 连不上不等于代码有问题：与其它 DB 脚本同口径，明确说明而不是静默成功。
  echo "· PostgreSQL 不可用（$PGHOST:$PGPORT/$PGDATABASE），跳过重复索引巡检"
  exit 0
fi

# 只比较有效 B-tree 的检索键。INCLUDE 列不参与检索，短索引有附带列时
# 也不能推断其覆盖读能力可被另一棵树替代。向量从 0 起，两边取同一切片。
read -r -d '' SQL <<'SQL'
WITH idx AS (
  SELECT x.indrelid, c.relname AS tablename, i.relname AS indexname,
         x.indnkeyatts AS nkeys, x.indkey, x.indclass, x.indcollation, x.indoption,
         (x.indisunique OR x.indisexclusion OR x.indisclustered OR x.indisreplident
           OR x.indnatts <> x.indnkeyatts) AS preserve,
         s.idx_scan
  FROM pg_index x
  JOIN pg_class c ON c.oid = x.indrelid
  JOIN pg_class i ON i.oid = x.indexrelid
  JOIN pg_am am ON am.oid = i.relam
  LEFT JOIN pg_stat_user_indexes s ON s.indexrelid = x.indexrelid
  WHERE c.relnamespace = 'public'::regnamespace AND am.amname = 'btree'
    AND x.indisvalid AND x.indisready AND x.indislive
    AND x.indpred IS NULL AND x.indexprs IS NULL
)
SELECT CASE WHEN a.indoption[0:a.nkeys-1] = b.indoption[0:a.nkeys-1]
            THEN '前缀候选' ELSE '排序不同' END,
       a.tablename, a.indexname, b.indexname,
       COALESCE(a.idx_scan::text || ' 次', '未采集'),
       COALESCE(b.idx_scan::text || ' 次', '未采集')
FROM idx a JOIN idx b ON a.indrelid = b.indrelid
WHERE NOT a.preserve AND a.nkeys < b.nkeys
  AND a.indkey[0:a.nkeys-1] = b.indkey[0:a.nkeys-1]
  AND a.indclass[0:a.nkeys-1] = b.indclass[0:a.nkeys-1]
  AND a.indcollation[0:a.nkeys-1] = b.indcollation[0:a.nkeys-1]
ORDER BY a.tablename, a.indexname, b.indexname;
SQL

if ! rows=$(psql -XqAt -v ON_ERROR_STOP=1 -F $'\t' -d "$PGDATABASE" -c "$SQL"); then
  echo "索引巡检查询失败" >&2
  exit 2
fi

if [[ -z "$rows" ]]; then
  echo "✓ 无前缀重复索引（public schema）"
  exit 0
fi

count=0
while IFS=$'\t' read -r kind table shorter longer short_scans long_scans; do
  if [[ "$kind" == "前缀候选" ]]; then
    ((count+=1))
  fi
  printf '  %s  %s\n    短索引 %s（扫描 %s）\n    长索引 %s（扫描 %s）\n' \
    "$kind" "$table" "$shorter" "$short_scans" "$longer" "$long_scans"
done <<< "$rows"

echo "发现 $count 组同序前缀候选（只报告，不自动删除）。排序或 NULL 顺序不同的索引单列。"
echo "请结合完整业务周期的扫描增量、执行计划和写入开销判断。保留主键和唯一约束。"
if [[ $STRICT -eq 1 && $count -gt 0 ]]; then
  exit 1
fi
exit 0
