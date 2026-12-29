#!/usr/bin/env bash
# index-usage-report.sh — 索引使用量快照与增量对比（审计 IDX-018 的运维工具）。
#
# 为什么需要它：IDX-018 列的几条候选索引是否冗余，**不能靠读代码判断** ——
# 判据是 pg_stat_user_indexes 的 idx_scan 增量。而单次快照没有区分度：
# 开发库空表上连唯一约束索引都是 0 次扫描，本地跑一遍得到的「全是 0」什么也说明不了
# （迁移 194 的核对注释里记了这次实测）。真正要的是「生产库上间隔一个完整业务周期的
# 两次快照之差」—— 本脚本就是那个差的采集与比较工具。
#
# 用法：
#   bash scripts/index-usage-report.sh --save before     # 业务周期开始前（或变更前）
#   …跑一个完整业务周期…
#   bash scripts/index-usage-report.sh --diff before     # 与 before 对比，列出零增量候选
#   bash scripts/index-usage-report.sh --list            # 列出已有快照
#   bash scripts/index-usage-report.sh                   # 只打印当前快照（不落盘）
#
# 重要告诫（审计原文）：**增量为零不等于可以删**。低频但关键的查询可能在观察期内
# 根本没跑（月末对账、季度导出、故障恢复路径）。零增量只是「进入待复核清单」，
# 真正删之前还要确认：没有唯一/主键约束语义、没有 EXPLAIN 断言测试依赖它、
# 且能有替代索引覆盖同一查询面。
#
# 连接取自 DB_*、PG* 或 config.yaml。重启、换库、数据库统计重置或旧格式快照需重新采样。
# 单独重置某个索引的计数不会更新数据库重置时间，此时须手动重采。
# 快照落在 public/logs/index-usage/（运维产物，不参与构建、不进版本库）。
set -euo pipefail
cd "$(dirname "$0")/.."

SNAPSHOT_DIR="${INDEX_SNAPSHOT_DIR:-public/logs/index-usage}"
if [[ ${1:-} == --save || ${1:-} == --diff ]]; then
    [[ ${2:-} =~ ^[[:alnum:]_-][[:alnum:]_.-]*$ ]] || { echo "请提供不含路径的快照名" >&2; exit 1; }
fi

if ! command -v psql >/dev/null 2>&1; then
    echo "缺少 psql，无法采集索引统计。" >&2
    exit 1
fi

# 从 config.yaml 的 database 段取值（与 check-permission-gaps.sh 同一手法）。
yaml_db() {
    awk -v key="$1" '
        /^database:/ { in_db = 1; next }
        /^[a-zA-Z]/ { in_db = 0 }
        in_db && $1 == key":" { print $2; exit }
    ' config.yaml
}

# 显式 DB_* 参数优先，其次使用与重复索引巡检一致的 PG* 连接变量。
DB_HOST="${DB_HOST:-${PGHOST:-$(yaml_db host)}}"
DB_PORT="${DB_PORT:-${PGPORT:-$(yaml_db port)}}"
DB_USER="${DB_USER:-${PGUSER:-$(yaml_db user)}}"
DB_PASS="${DB_PASSWORD:-${PGPASSWORD:-$(yaml_db password)}}"
DB_NAME="${DB_NAME:-${PGDATABASE:-$(yaml_db dbname)}}"

# 采集：按 idx_scan 升序（零使用的排最前），带体积与约束类型 ——
# 后两者是判断「能不能删」的必要上下文，只看 idx_scan 会误导。
snapshot() {
    PGPASSWORD="$DB_PASS" psql -X -v ON_ERROR_STOP=1 -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAF'	' -c "
        SELECT
            s.schemaname || '.' || s.relname,
            s.indexrelname,
            s.idx_scan,
            s.idx_tup_read,
            s.idx_tup_fetch,
            pg_relation_size(s.indexrelid),
            CASE
                WHEN i.indisprimary THEN 'primary'
                WHEN i.indisunique  THEN 'unique'
                WHEN i.indisexclusion OR i.indisclustered OR i.indisreplident THEN 'protected'
                ELSE 'plain'
            END,
            md5(concat_ws('|', current_database(), d.datid, inet_server_addr(), inet_server_port(),
                         extract(epoch FROM pg_postmaster_start_time()), extract(epoch FROM d.stats_reset))),
            s.indexrelid,
            pg_relation_filenode(s.indexrelid)
        FROM pg_stat_user_indexes s
        JOIN pg_index i ON i.indexrelid = s.indexrelid
        JOIN pg_stat_database d ON d.datname = current_database()
        WHERE i.indisvalid AND i.indisready AND i.indislive
          AND pg_relation_filenode(s.indexrelid) IS NOT NULL
        ORDER BY s.idx_scan ASC, pg_relation_size(s.indexrelid) DESC;"
}

print_snapshot() {
    printf '%-46s %-46s %10s %10s %14s %8s\n' TABLE INDEX IDX_SCAN TUP_READ SIZE_BYTES KIND
    awk -F'	' '{
        printf "%-46s %-46s %10s %10s %14s %8s\n", $1, $2, $3, $4, $6, $7
    }'
}

case "${1:---show}" in
    --save)
        name="${2:-}"
        mkdir -p "$SNAPSHOT_DIR"
        out="$SNAPSHOT_DIR/$name.tsv"
        tmp=$(mktemp "$SNAPSHOT_DIR/.index-usage.XXXXXX")
        trap 'rm -f "$tmp"' EXIT
        snapshot > "$tmp"
        [[ -s "$tmp" ]] || { echo "未采集到索引" >&2; exit 1; }
        mv "$tmp" "$out"
        trap - EXIT
        echo "✓ 快照已保存：$out（$(wc -l < "$out") 个索引）"
        echo "  提示：一个完整业务周期后再跑 $0 --diff $name"
        ;;
    --diff)
        name="${2:-}"
        before="$SNAPSHOT_DIR/$name.tsv"
        [ -f "$before" ] || { echo "找不到基线快照：$before" >&2; exit 1; }
        now=$(mktemp); trap 'rm -f "$now"' EXIT
        snapshot > "$now"
        echo "→ 基线 $before → 当前"
        awk -F'	' -v OFS='	' '
            # 重启、换库或数据库级统计重置后须重新采样。同名重建、重建物理文件及新索引另计。
            function invalid() {
                print "快照格式或统计周期不一致，请重新采样" > "/dev/stderr"
                failed = 1
                exit 1
            }
            NR == 1 { stamp = $8 }
            NF != 10 || $8 == "" || $8 != stamp || $3 !~ /^[0-9]+$/ || $9 !~ /^[0-9]+$/ || $10 !~ /^[0-9]+$/ { invalid() }
            { id = $9 SUBSEP $10 }
            FILENAME == ARGV[1] { base[id] = $3; kind[id] = $7; next }
            {
                current++
                if (!(id in base) || kind[id] != $7 || $3 < base[id]) {
                    incomparable++
                    next
                }
                if ($7 == "plain" && $3 == base[id]) {
                    rows[++n] = sprintf("%-46s %-44s %9d %10s %8s", $1, $2, 0, $6, $7)
                }
            }
            END {
                if (failed) exit 1
                if (!current || NR == current) invalid()
                printf "%-46s %-44s %9s %10s %8s\n", "TABLE", "INDEX", "DELTA", "SIZE_BYTES", "KIND"
                for (k = 1; k <= n; k++) print rows[k]
                printf "\n零增量候选（plain 索引、观察期内一次未扫描）：%d 条，不可比：%d 条\n", n, incomparable
            }
        ' "$before" "$now"
        echo
        echo "注意：增量为零只是进入待复核清单 —— 低频但关键的查询（月末对账、导出、"
        echo "      故障恢复路径）可能在观察期内没跑。删除前确认没有唯一约束语义、"
        echo "      没有 EXPLAIN 断言测试依赖它、且有替代索引覆盖同一查询面。"
        ;;
    --list)
        if [ -d "$SNAPSHOT_DIR" ]; then
            ls -la "$SNAPSHOT_DIR"
        else
            echo "还没有任何快照（先跑 $0 --save <名字>）"
        fi
        ;;
    --show)
        echo "→ 当前索引使用量（数据库 ${DB_HOST}:${DB_PORT}/${DB_NAME}）"
        snapshot | print_snapshot
        echo
        echo "提示：单次快照没有区分度（空表上所有索引都是 0 次扫描）。"
        echo "      要判断冗余请用 --save 建立基线，一个业务周期后 --diff 对比。"
        ;;
    *) echo "用法：$0 [--show|--list|--save 名称|--diff 名称]" >&2; exit 1 ;;
esac
