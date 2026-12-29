#!/usr/bin/env bash
# 使用独立的临时 PostgreSQL 集群。只开私有 Unix 套接字，不读取项目配置或连接开发库。
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
bin="$(pg_config --bindir)"
work="$(mktemp -d "${TMPDIR:-/tmp}/.gowp-ext.XXXXXX")"
cleanup() {
    if [[ -e "$work/data/postmaster.pid" ]]; then
        "$bin/pg_ctl" -D "$work/data" -m fast -w stop >/dev/null || {
            echo "停止临时 PostgreSQL 失败，保留目录 $work" >&2
            exit 1
        }
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
"$bin/initdb" -D "$work/data" -U installer --no-locale -E UTF8 --auth-local=trust --auth-host=reject --no-sync >/dev/null
"$bin/pg_ctl" -D "$work/data" -o "-F -h '' -k '$work'" -l "$work/server.log" -w start >/dev/null

query() {
    env -i HOME="$work" "$bin/psql" -XAt -h "$work" -p 5432 -U installer -d "$db" -v ON_ERROR_STOP=1 -c "$1"
}

extensions() {
    # 仅在独立用户命名空间内取得脚本要求的 root 身份，不使用 sudo，也不触发增强包安装。
    env -i HOME="$work" PATH="$bin:$PATH" GOWP_DATABASE_HOST="$work" GOWP_DATABASE_PORT=5432 \
        GOWP_DATABASE_USER=installer GOWP_DATABASE_PASSWORD=unused GOWP_DATABASE_DBNAME="$db" \
        unshare --user --map-root-user -- bash "$root/scripts/init-db-extensions.sh" "$@"
}

db=postgres
location="SELECT n.nspname FROM pg_extension e JOIN pg_namespace n ON n.oid=e.extnamespace WHERE e.extname='pg_trgm'"
extensions --check
[[ -z "$(query "$location")" && -z "$(query "SELECT to_regnamespace('ext_shared')")" ]]
extensions --apply
[[ "$(query "$location")" == ext_shared ]] || { echo '初始化未把 pg_trgm 装入 ext_shared' >&2; exit 1; }
# 在事务内用一次性视图实际创建索引，不依赖业务表。
query "BEGIN; CREATE MATERIALIZED VIEW trgm_probe AS SELECT 'test'::text AS label;
    CREATE INDEX ON trgm_probe USING gin (label ext_shared.gin_trgm_ops); ROLLBACK;"
oid="$(query "SELECT oid FROM pg_extension WHERE extname='pg_trgm'")"
extensions --check
extensions --apply
[[ "$(query "SELECT oid FROM pg_extension WHERE extname='pg_trgm'")" == "$oid" ]]

query "CREATE DATABASE wrong_schema"
db=wrong_schema
query "CREATE EXTENSION pg_trgm WITH SCHEMA public"
for mode in --check --apply; do
    if output="$(extensions "$mode" 2>&1)"; then
        echo "错误位置被误判为可用：$output" >&2
        exit 1
    fi
    [[ "$output" == *pg_trgm*public*ext_shared* ]] || { echo "未报告实际位置与要求位置：$output" >&2; exit 1; }
    [[ "$(query "$location")" == public && -z "$(query "SELECT to_regnamespace('ext_shared')")" ]]
done
echo "✓ pg_trgm 新装、幂等与存量位置保护验证通过"
