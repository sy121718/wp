#!/usr/bin/env bash
# scripts/init-db-extensions.sh — 数据库扩展初始化管理。
#
# 设计口径：
#   · 标准档只要求 pg_trgm（contrib），必须位于 ext_shared，存量位置不符时停止。
#   · pgvector / zhparser / pg_jieba 是增强档，必须显式 --with-* 才安装；
#     找不到发行版包时只打印源码编译提示，不自动联网下载/编译。
#   · 安装需要 OS/root 权限；本脚本由部署初始化执行，应用启动只做能力探测。
#   · 幂等：重复执行不会重复装包或重复 CREATE EXTENSION。
#
# 用法：
#   bash scripts/init-db-extensions.sh --check
#   sudo bash scripts/init-db-extensions.sh --apply
#   sudo bash scripts/init-db-extensions.sh --apply --with-pgvector
#   sudo bash scripts/init-db-extensions.sh --apply --with-pgvector --with-zhparser --with-pg-jieba
#
# 连接信息优先级：GOWP_DATABASE_* 环境变量 → config.yaml 的 database 段。
# 本脚本不保存、不打印数据库口令。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

CHECK_ONLY=1
WANT_VECTOR=0
WANT_ZHPARSER=0
WANT_JIEBA=0

usage() {
    sed -n '2,22p' "$0" | sed 's/^# \{0,1\}//'
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --check) CHECK_ONLY=1; shift ;;
        --apply) CHECK_ONLY=0; shift ;;
        --with-pgvector) WANT_VECTOR=1; shift ;;
        --with-zhparser) WANT_ZHPARSER=1; shift ;;
        --with-pg-jieba) WANT_JIEBA=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "未知参数：$1" >&2; usage >&2; exit 2 ;;
    esac
done

yaml_db() {
    [ -f config.yaml ] || return 0
    awk -v key="$1" '/^database:/{in_db=1;next} /^[a-zA-Z]/{in_db=0} in_db && $1==key":"{print $2;exit}' config.yaml
}

DB_HOST="${GOWP_DATABASE_HOST:-$(yaml_db host)}"
DB_PORT="${GOWP_DATABASE_PORT:-$(yaml_db port)}"
DB_USER="${GOWP_DATABASE_USER:-$(yaml_db user)}"
DB_PASS="${GOWP_DATABASE_PASSWORD:-$(yaml_db password)}"
DB_NAME="${GOWP_DATABASE_DBNAME:-$(yaml_db dbname)}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-wp}"

export PGPASSWORD="$DB_PASS"
psql_q() {
    psql -X -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tA -v ON_ERROR_STOP=1 "$@"
}
psql_exec() {
    psql -X -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 "$@" >/dev/null
}

echo "== 数据库扩展检查 =="
echo "  连接：$DB_HOST:$DB_PORT/$DB_NAME（用户 $DB_USER）"

if ! psql_q -c 'SELECT 1' >/dev/null 2>&1; then
    echo "✗ 连不上数据库；先确认 config.yaml 或 GOWP_DATABASE_* 与 PG 已启动。" >&2
    exit 1
fi

SERVER_VERSION_NUM="$(psql_q -c 'SHOW server_version_num')"
PG_MAJOR=$((SERVER_VERSION_NUM / 10000))
echo "  服务端：PostgreSQL $PG_MAJOR（server_version_num=$SERVER_VERSION_NUM）"

if command -v pg_config >/dev/null 2>&1; then
    PG_CONFIG_VERSION="$(pg_config --version 2>/dev/null | awk '{print $2}' | cut -d. -f1)"
    if [ -n "${PG_CONFIG_VERSION:-}" ] && [ "$PG_CONFIG_VERSION" != "$PG_MAJOR" ]; then
        echo "  ! pg_config 主版本 $PG_CONFIG_VERSION 与服务端 $PG_MAJOR 不一致：装包/编译要按服务端版本。" >&2
    fi
fi

ext_installed() {
    psql_q -c "SELECT extversion FROM pg_catalog.pg_extension WHERE extname = '$1'"
}
ext_available() {
    psql_q -c "SELECT default_version FROM pg_catalog.pg_available_extensions WHERE name = '$1'"
}

# 与 public/schema/base.sql 一致。IF NOT EXISTS 不会修正已安装扩展的位置。
# 新装时把核验和 DDL 放在同一个 psql -c 事务内，避免并发安装到别处时误报成功。
TRGM_CHECK_SQL="$(cat <<'SQL'
DO $check$
DECLARE
    actual_schema text;
BEGIN
    SELECT n.nspname INTO actual_schema
    FROM pg_catalog.pg_extension e JOIN pg_catalog.pg_namespace n ON n.oid = e.extnamespace
    WHERE e.extname = 'pg_trgm';
    IF actual_schema IS DISTINCT FROM 'ext_shared' THEN
        RAISE EXCEPTION 'pg_trgm 实际位置为 %，要求 ext_shared。请由数据库管理员核对依赖及权限后处理，脚本不会自动迁移。', coalesce(actual_schema, '未安装');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_catalog.pg_opclass c
        JOIN pg_catalog.pg_namespace n ON n.oid = c.opcnamespace
        JOIN pg_catalog.pg_am a ON a.oid = c.opcmethod
        WHERE n.nspname = 'ext_shared' AND c.opcname = 'gin_trgm_ops' AND a.amname = 'gin'
    ) THEN
        RAISE EXCEPTION 'pg_trgm 缺少索引所需的 ext_shared.gin_trgm_ops，请由数据库管理员检查扩展完整性。';
    END IF;
END
$check$;
SQL
)"

status_of() {
    local name="$1" installed available
    installed="$(ext_installed "$name")" || return 1
    available="$(ext_available "$name")" || return 1
    if [ -n "$installed" ]; then
        printf '已安装 %s' "$installed"
    elif [ -n "$available" ]; then
        printf '可安装 %s（未启用）' "$available"
    else
        printf '不可用（需装包/编译）'
    fi
}

echo
echo "  扩展状态："
for ext in pg_trgm vector zhparser pg_jieba; do
    status="$(status_of "$ext")"
    printf '  %-10s %s\n' "$ext" "$status"
done
echo

installed="$(ext_installed pg_trgm)"
available="$(ext_available pg_trgm)"
if [ -n "$installed" ]; then
    psql_exec -c "$TRGM_CHECK_SQL"
    echo "  · 已核验 ext_shared.gin_trgm_ops。"
elif [ -n "$available" ]; then
    echo "  · pg_trgm 可用但未启用；--apply 会将其安装到 ext_shared。"
else
    echo "✗ pg_trgm 不可用；标准档无法启动。请安装 postgresql-contrib 或对应发行版包。" >&2
    exit 1
fi

if [ "$CHECK_ONLY" -eq 1 ]; then
    echo "== 仅检查完成；安装请用 --apply（可加 --with-pgvector / --with-zhparser / --with-pg-jieba）=="
    exit 0
fi

if [ "$(id -u)" -ne 0 ]; then
    echo "✗ --apply 需要 root（装包/写 PG 扩展目录）。请用 sudo 执行。" >&2
    exit 1
fi

PKG_MGR=""
if command -v apt-get >/dev/null 2>&1; then
    PKG_MGR="apt"
elif command -v brew >/dev/null 2>&1; then
    PKG_MGR="brew"
fi

pkg_candidates() {
    case "$1" in
        vector) printf '%s\n' "postgresql-${PG_MAJOR}-pgvector" "postgresql-${PG_MAJOR}-vector" ;;
        zhparser) printf '%s\n' "postgresql-${PG_MAJOR}-zhparser" ;;
        pg_jieba) printf '%s\n' "postgresql-${PG_MAJOR}-pg-jieba" "postgresql-${PG_MAJOR}-pgjieba" "postgresql-${PG_MAJOR}-jieba" ;;
        *) return 1 ;;
    esac
}

install_package() {
    local ext="$1" pkg
    case "$PKG_MGR" in
        apt)
            while IFS= read -r pkg; do
                if apt-cache show "$pkg" >/dev/null 2>&1; then
                    echo "  · apt-get install $pkg"
                    DEBIAN_FRONTEND=noninteractive apt-get install -y "$pkg"
                    return 0
                fi
            done < <(pkg_candidates "$ext")
            ;;
        brew)
            case "$ext" in
                vector)
                    if brew info pgvector >/dev/null 2>&1; then
                        echo "  · brew install pgvector"
                        brew install pgvector
                        return 0
                    fi
                    ;;
                zhparser|pg_jieba)
                    echo "  ! Homebrew 没有 $ext 的现成 formula；需按 PG 主版本源码编译。" >&2
                    return 1
                    ;;
            esac
            ;;
        *)
            echo "  ! 未识别包管理器；请按发行版手动安装 $ext。" >&2
            return 1
            ;;
    esac
    return 1
}

ensure_extension() {
    local ext="$1" installed available sql
    installed="$(ext_installed "$ext")" || return 1
    if [ -n "$installed" ]; then
        if [ "$ext" = pg_trgm ]; then
            psql_exec -c "$TRGM_CHECK_SQL" || return 1
        fi
        echo "  · $ext 已安装（$installed），跳过"
        return 0
    fi

    available="$(ext_available "$ext")" || return 1
    if [ -z "$available" ]; then
        echo "  · $ext 当前不可用，尝试安装发行版包…"
        if ! install_package "$ext"; then
            echo "  ✗ $ext 没有可用的自动安装路径。" >&2
            case "$ext" in
                zhparser)
                    echo "    手动路径：安装 libscws 开发包，再按 PostgreSQL $PG_MAJOR 编译 zhparser，make install 后重跑本脚本。" >&2 ;;
                pg_jieba)
                    echo "    手动路径：准备 cppjieba，按 PostgreSQL $PG_MAJOR 编译 pg_jieba，make install 后重跑本脚本。" >&2 ;;
                vector)
                    echo "    手动路径：安装 postgresql-${PG_MAJOR}-pgvector，或按官方文档编译安装。" >&2 ;;
            esac
            return 1
        fi
    fi

    available="$(ext_available "$ext")" || return 1
    if [ -z "$available" ]; then
        echo "  ✗ 装包后仍不可用：$ext（确认包装到了服务端 PG $PG_MAJOR 的扩展目录）" >&2
        return 1
    fi

    echo "  · CREATE EXTENSION $ext"
    if [ "$ext" = pg_trgm ]; then
        sql="CREATE SCHEMA IF NOT EXISTS ext_shared;
             CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA ext_shared;
             $TRGM_CHECK_SQL"
    else
        sql="CREATE EXTENSION IF NOT EXISTS \"$ext\""
    fi
    if ! psql_exec -c "$sql"; then
        echo "  ✗ CREATE EXTENSION $ext 失败；当前用户需要超级权限或该扩展的可信权限。" >&2
        return 1
    fi
    installed="$(ext_installed "$ext")" || return 1
    echo "  ✓ $ext $installed"
    return 0
}

echo "== 应用标准档扩展 =="
ensure_extension pg_trgm || exit 1

FAILED=0
if [ "$WANT_VECTOR" -eq 1 ]; then
    echo "== 增强档：pgvector =="
    ensure_extension vector || FAILED=1
fi
if [ "$WANT_ZHPARSER" -eq 1 ]; then
    echo "== 增强档：zhparser =="
    ensure_extension zhparser || FAILED=1
fi
if [ "$WANT_JIEBA" -eq 1 ]; then
    echo "== 增强档：pg_jieba =="
    ensure_extension pg_jieba || FAILED=1
fi

echo
echo "== 结果 =="
for ext in pg_trgm vector zhparser pg_jieba; do
    status="$(status_of "$ext")"
    printf '  %-10s %s\n' "$ext" "$status"
done

if [ "$FAILED" -ne 0 ]; then
    echo "✗ 部分增强扩展未装成；标准档仍可用，应用会按能力探测回退。" >&2
    exit 1
fi
echo "✓ 扩展初始化完成。"
