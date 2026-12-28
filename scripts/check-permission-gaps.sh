#!/usr/bin/env bash
# check-permission-gaps.sh — 运行时路由 ↔ 数据库鉴权策略对账。
#
# 现状：代码里**不写权限码**。鉴权只由数据库决定 ——
#   · sys_casbin_rule 的 p 策略：p = sub, obj, act, code；obj 是请求路径，act 是方法。
#     mw.CasbinMiddleware 用 (路径, 方法) enforce，code 不参与判定，用于内部授权范围。
#   · sys_resource 统一保存导航入口和授权目标。
#
# 于是唯一会静默失败的位置是「路由注册了，但库里没有对应策略行」：那条入口对任何角色都 403
# （含超管），表现是「接口明明在，点一下就是无权限」。反向同样要防：目录里指向
# 不存在端点的权限码，授权界面上勾得上、勾了没用。
#
# 判据：
#   A. 受保护面（/api 下除访客前缀）每条运行时路由都必须命中策略 (obj, act)，
#      或由守卫明确指向其他鉴权对象。仅限代调的入口要求每个后台目标同时有策略；
#      页面及动作还要核验 RESOURCE 解析出的真实目标（含组级自授权）和 AUTHZ 的显式守卫；
#   B. sys_resource 每条 (api_method, api_path) 必须指向真实运行时路由
#      （或一个实际鉴权目标）。
#   C. 填写了路径的启用内部资源必须有真实入口，具体导航资格由 check-menu-page-binding.sh 核对。
#
# 用法：bash scripts/check-permission-gaps.sh
# 依赖：本地数据库可连（config.yaml 的 database 段）、psql、库结构已按 public/schema 建好。
# 退出码：0 = 无缺口；1 = 有缺口或环境不满足。
set -euo pipefail
cd "$(dirname "$0")/.."

CONFIG_PATH="${GOWP_AUDIT_CONFIG:-config.yaml}"

# 访客面：/api/site/* 由访客会话、限流与 CSRF 各自处理，不挂后台 Casbin。
# 认证/自助端点：登录发生在前置阶段；登出与个人资料只认 SessionAuth + CSRF，
# 验证码在登录前获取、没有后台权限可挂，三者的结果都不按后台权限码判定，
# 也不应凭空造一条谁都需要的策略。它们不是访客面，但同样不走 Casbin。
# 新增这两类前缀必须改这里并写明理由。
VISITOR_PREFIX='^/api/site/'
AUTH_SELF_PREFIX='^/api/(admin/(login|logout|profile)|captcha)$'

# 对账函数自检：受保护路由减去策略与显式对象，必须只剩真正的缺口。
gap_of() {
    comm -23 "$1" "$2"
}
self_routes=$(printf '%s\n' 'GET /api/a' 'GET /api/b' | sort)
self_covered=$(printf '%s\n' 'GET /api/a' | sort)
if [[ "$(gap_of <(printf '%s\n' "$self_routes") <(printf '%s\n' "$self_covered"))" != 'GET /api/b' ]]; then
    echo "权限缺口对账自检失败：未覆盖的路由没有被报出来" >&2
    exit 1
fi

# AUTHZ 是 obj act，RESOURCE 是 act obj，并且已将空目标展开为真实路由。
# 后者由 resourceRoutes 排除了仅代调入口，代调关系由 delegated_coverage 逐项核验。
runtime_targets() {
    awk '
        $1 == "RESOURCE" && NF == 6 { print toupper($4) " " $5; next }
        $1 == "AUTHZ" && NF == 5 { print toupper($5) " " $4; next }
        $1 == "AUTHZ" && NF == 4 { print toupper($2) " " $4; next }
        $1 == "AUTHZ" || $1 == "RESOURCE" { print "无效的授权元数据：" $0 > "/dev/stderr"; exit 1 }
    '
}

self_targets=$(printf '%s\n' 'RESOURCE GET /admin/list GET /admin/list true' \
    'RESOURCE GET /admin/edit POST /admin/save false' 'AUTHZ POST /admin/remove /admin/delete POST' \
    'DELEGATE POST /api/draft POST /admin/save' | runtime_targets)
if [[ "$self_targets" != $'GET /admin/list\nPOST /admin/save\nPOST /admin/delete' ]]; then
    echo "权限缺口对账自检失败：组授权、显式授权或代调目标解析错误" >&2
    exit 1
fi

# DELEGATE 由真实路由元数据导出。逐个目标匹配策略，不能用代调路径自己的策略替代。
delegated_coverage() {
    awk '
        FILENAME == ARGV[1] { policy[$0] = 1; next }
        $1 == "DELEGATE" {
            route = $2 " " $3
            target = $4 " " $5
            if (NF != 5 || !(target in policy)) {
                print "代调入口 " route " 缺少后台权限策略 " target > "/dev/stderr"
                bad = 1
            }
            routes[route] = 1
        }
        END {
            if (bad) exit 1
            for (route in routes) print route
        }
    ' "$1" "$2"
}

self_delegates=$(printf '%s\n' 'DELEGATE POST /api/draft GET /api/a' 'DELEGATE POST /api/draft POST /api/b')
if [[ "$(delegated_coverage <(printf '%s\n' 'GET /api/a' 'POST /api/b') <(printf '%s\n' "$self_delegates"))" != 'POST /api/draft' ]] ||
    delegated_coverage <(printf '%s\n' 'POST /api/draft' 'GET /api/a' 'GET /api/b') <(printf '%s\n' "$self_delegates") >/dev/null 2>&1; then
    echo "权限缺口对账自检失败：复合代调目标没有按路径和方法逐项核对" >&2
    exit 1
fi

if ! command -v psql >/dev/null 2>&1; then
    echo "缺少 psql，无法比对策略与权限目录。" >&2
    exit 1
fi

yaml_db() {
    awk -v key="$1" '
        /^database:/ { in_db = 1; next }
        /^[a-zA-Z]/ { in_db = 0 }
        in_db && $1 == key":" { print $2; exit }
    ' "$CONFIG_PATH"
}

# 优先级：显式 DB_* 覆盖 → 应用的环境变量 → config.yaml。
DB_HOST="${DB_HOST:-${GOWP_DATABASE_HOST:-$(yaml_db host)}}"
DB_PORT="${DB_PORT:-${GOWP_DATABASE_PORT:-$(yaml_db port)}}"
DB_USER="${DB_USER:-${GOWP_DATABASE_USER:-$(yaml_db user)}}"
DB_PASS="${DB_PASSWORD:-${GOWP_DATABASE_PASSWORD:-$(yaml_db password)}}"
DB_NAME="${DB_NAME:-${GOWP_DATABASE_DBNAME:-$(yaml_db dbname)}}"

psql_q() {
    PGPASSWORD="$DB_PASS" psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc "$1" \
        | sed "s/^[[:space:]]*//;s/[[:space:]]*$//" | { grep -v "^$" || true; }
}

tmp_raw=$(mktemp); tmp_routes=$(mktemp); tmp_protected=$(mktemp)
tmp_delegated=$(mktemp); tmp_policy=$(mktemp); tmp_forpath=$(mktemp); tmp_covered=$(mktemp)
tmp_perm=$(mktemp); tmp_reachable=$(mktemp); tmp_gap=$(mktemp)
trap 'rm -f "$tmp_raw" "$tmp_routes" "$tmp_protected" "$tmp_delegated" "$tmp_policy" "$tmp_forpath" "$tmp_covered" "$tmp_perm" "$tmp_reachable" "$tmp_gap"' EXIT

echo "→ 装配路由表（会初始化一次组件，需要数据库 ${DB_HOST}:${DB_PORT}/${DB_NAME}）…"
WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test ./internal/routers/ -run '^TestDumpRoutesForAudit$' -count=1 -v > "$tmp_raw" 2>&1 || {
    echo "路由装配失败 —— 先确认数据库可连、库结构与 public/schema 一致（scripts/schema-adopt.sh）。" >&2
    tail -20 "$tmp_raw" >&2
    exit 1
}
grep -E "^[A-Z]+ /" "$tmp_raw" | awk '{print $1" "$2}' | sort -u > "$tmp_routes"
if [ ! -s "$tmp_routes" ]; then
    echo "路由表为空 —— 组件装配失败（先确认数据库可连、config.yaml 正确）。" >&2
    exit 1
fi

# 先列出需检查的 API。页面和动作的实际鉴权对象由下方运行时元数据补齐。
grep -E '^[A-Z]+ /api/' "$tmp_routes" \
    | grep -Ev "^[A-Z]+ ${VISITOR_PREFIX#^}" \
    | grep -Ev "^[A-Z]+ ${AUTH_SELF_PREFIX#^}" \
    | sort -u > "$tmp_protected"

# 策略：p 策略的 (obj, act) 判定集合。code（v3）不参与判定。
psql_q "SELECT DISTINCT upper(v2) || ' ' || v1 FROM sys_casbin_rule
        WHERE ptype = 'p' AND v1 IS NOT NULL AND v2 IS NOT NULL;" | sort -u > "$tmp_policy"

# 页面/写入口可以显式指向别的鉴权对象（CasbinMiddlewareForPath* / PageAuthz*），
# 那对 (obj, act) 同样必须能通过 Casbin —— 它没有同名 API 路由，但确实是某条真实入口在检查它。
# 复合守卫的附加目标可能没有独立的 RESOURCE 记录，保留源码核对。
{
    runtime_targets < "$tmp_raw" || exit 1
    python3 - <<'PY'
import pathlib, re

call_re = re.compile(r'\b(CasbinMiddlewareForPath|PageAuthz)(As)?\(\s*"([^"]+)"(?:\s*,\s*(?:"([A-Z]+)"|http\.Method(Get|Post|Put|Delete|Patch)))?')
verb_re = re.compile(r'\.(GET|POST|PUT|DELETE|PATCH)\s*\(')
devmode_re = re.compile(r'\bif\s+mw\.DevMode\(\)\s*\{')
results = set()

def strip_devmode_blocks(src):
    """移除仅在 mw.DevMode() 下注册的分支块，避免 release 场景的源码兜底扫描误报开发路由。"""
    out = []
    i = 0
    while True:
        m = devmode_re.search(src, i)
        if not m:
            out.append(src[i:])
            break
        out.append(src[i:m.start()])
        depth = 1
        j = m.end()
        in_str = None
        while j < len(src) and depth > 0:
            ch = src[j]
            if in_str:
                if ch == '\\' and in_str != '`':
                    j += 2
                    continue
                if ch == in_str:
                    in_str = None
            elif ch in ('"', "'", '`'):
                in_str = ch
            elif ch == '{':
                depth += 1
            elif ch == '}':
                depth -= 1
            j += 1
        # 用等量换行保留行号大致结构，避免上下文窗口误跨块。
        out.append('\n' * src[m.start():j].count('\n'))
        i = j
    return ''.join(out)

for path in pathlib.Path("internal").rglob("*.go"):
    if path.name.endswith("_test.go"):
        continue
    raw_text = path.read_text(encoding="utf-8", errors="ignore")
    text = strip_devmode_blocks(raw_text)
    for m in call_re.finditer(text):
        kind, as_suffix, obj, explicit_str, explicit_const = m.group(1), m.group(2), m.group(3), m.group(4), m.group(5)
        explicit_act = explicit_str or (explicit_const.upper() if explicit_const else "")
        if explicit_act:
            results.add(f"{explicit_act.upper()} {obj}")
            continue
        if kind == "PageAuthz" and not as_suffix:
            results.add(f"GET {obj}")
            continue
        # 无显式 act 时按所在路由注册方法（.GET/.POST/.PUT/.DELETE/.PATCH）判定，禁止盲目展开为全部 5 种方法。
        line_start = text.rfind("\n", 0, m.start()) + 1
        ctx = text[max(0, line_start - 200):m.start()]
        stmt_start = max(ctx.rfind(";"), ctx.rfind("\n\t"), ctx.rfind("\n"))
        near = ctx[max(0, stmt_start):] if stmt_start >= 0 else ctx
        verbs = verb_re.findall(near)
        if not verbs:
            verbs = verb_re.findall(ctx)
        if verbs:
            results.add(f"{verbs[-1]} {obj}")
        else:
            # 确实无法在局部定位 HTTP 动词时（如抽出的通用 helper）保守回落为记录占位注释不制造假阳性。
            pass

for item in sorted(results):
    print(item)
PY
} | sort -u > "$tmp_forpath"

delegated_coverage "$tmp_policy" "$tmp_raw" | sort -u > "$tmp_delegated"
cat "$tmp_policy" "$tmp_forpath" "$tmp_delegated" | sort -u > "$tmp_covered"

echo "  运行时路由 $(wc -l < "$tmp_routes") 条 / 受保护 $(wc -l < "$tmp_protected") 条 / 策略 $(wc -l < "$tmp_policy") 条 / 鉴权目标 $(wc -l < "$tmp_forpath") 条 / 核验仅代调入口 $(wc -l < "$tmp_delegated") 条"

# 方向 A1：受保护路由必须命中策略或鉴权目标。
comm -23 "$tmp_protected" "$tmp_covered" > "$tmp_gap"
if [ -s "$tmp_gap" ]; then
    echo
    echo "✗ 以下入口在 /api 下注册，但数据库里没有对应策略行 —— 任何角色（含超管）访问都是 403："
    sed "s/^/    /" "$tmp_gap"
    echo
    echo "  修法：在 sys_casbin_rule 与 sys_resource 补齐目标，"
    echo "  obj/v1 = 真实路径，act/v2 = 方法，code/v3 = 权限码；后台授权界面据此列出可勾选项。"
    echo "  若这是访客面或认证自助端点（不该走后台鉴权），把前缀加进 VISITOR_PREFIX / AUTH_SELF_PREFIX 并写明理由。"
    exit 1
fi

# 方向 A2：实际鉴权目标本身必须真实存在于 sys_casbin_rule 的 p 策略中。
comm -23 "$tmp_forpath" "$tmp_policy" > "$tmp_gap"
if [ -s "$tmp_gap" ]; then
    echo
    echo "✗ 以下实际鉴权目标在 sys_casbin_rule 中不存在策略行 —— 对应入口对任何角色（含超管）都是 403："
    sed "s/^/    /" "$tmp_gap"
    echo
    echo "  修法：为以上 (act, obj) 补齐 sys_casbin_rule p 策略，或修正 CasbinMiddlewareForPath / PageAuthz 引用。"
    exit 1
fi
echo "✓ 受保护路由与鉴权目标全部有策略行"

# 方向 B：目录里的权限码必须指向真实端点（或一个实际鉴权目标）。
#   C. 填写了路径的启用内部资源必须有真实入口，具体导航资格由 check-menu-page-binding.sh 核对。
psql_q "SELECT DISTINCT upper(api_method) || ' ' || api_path FROM sys_resource
        WHERE type = 2 AND deleted_at IS NULL AND btrim(api_path) <> '';" | sort -u > "$tmp_perm"
if [ ! -s "$tmp_perm" ]; then
    echo "权限目录为空 —— 无法做方向 B 检查（先确认迁移已执行）。" >&2
    exit 1
fi
# 代调入口不是可独立分配的鉴权对象。
cat "$tmp_routes" "$tmp_forpath" | sort -u | comm -23 - "$tmp_delegated" > "$tmp_reachable"
comm -23 "$tmp_perm" "$tmp_reachable" > "$tmp_gap"
if [ -s "$tmp_gap" ]; then
    echo
    echo "✗ 以下权限点指向的路径不在运行时路由表里 —— 授权界面勾了也没用（端点不存在）："
    sed "s/^/    /" "$tmp_gap"
    echo
    echo "  修法：路由改名/搬走后同步改 sys_resource.api_path 与 sys_casbin_rule.v1，"
    echo "  或者删掉这条权限点（功能已经下线）。"
    exit 1
fi

# 方向 C：实际入口与借用的授权对象分开校验，后者可与入口方法、路径均不同。
psql_q "SELECT DISTINCT upper(method) || ' ' || path FROM sys_resource
        WHERE type = 2 AND path <> '' AND deleted_at IS NULL AND status = 1;" | sort -u > "$tmp_perm"
comm -23 "$tmp_perm" "$tmp_routes" > "$tmp_gap"
if [ -s "$tmp_gap" ]; then
    echo "✗ 以下内部资源没有已注册入口，请重新选择路由或停用资源："
    sed 's/^/    /' "$tmp_gap"
    exit 1
fi
echo "✓ 资源入口和授权目标均在运行时注册"
