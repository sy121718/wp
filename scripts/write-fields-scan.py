#!/usr/bin/env python3
"""对账写表单和可覆盖提交端点的字段契约。"""
import hashlib
import json
import os
import re
import subprocess
import sys
from functools import lru_cache
from html import escape
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

from write_actions import BOUND_ACTION, CONDITION, expand_bound_actions, query_endpoint, rendered_preview_forms

if len(sys.argv) < 2:
    sys.exit('字段门禁未检查：缺少写端点契约文件参数（先跑 go run ./cmd/write-contracts）')
contracts = json.load(open(sys.argv[1], encoding='utf-8'))
if not contracts:
    # 空契约会让每个提交入口都「不在契约里」或全部静默通过；两种都不能当已对账。
    sys.exit('字段门禁未检查：写端点契约为空')

# JSON 对象提供器台账：由 scripts/write-object-keys.js 真实执行 provider 后产出，
# 键是「METHOD PATH」，值含该端点实际核对通过的 DTO。只有台账里确实跑过、
# 且 DTO 与当前契约一致的端点，才从「对象提供器未检查」里摘出。
OBJECT_PROVIDERS = {}
# 台账必须登记产出它的驱动脚本；字段门禁对照**当前**驱动文件判证据是否过期。
DRIVER_SOURCE = 'scripts/write-object-keys.js'
_provider_ledger = Path(sys.argv[1]).with_name('write-object-providers.json')
if _provider_ledger.is_file():
    OBJECT_PROVIDERS = json.loads(_provider_ledger.read_text(encoding='utf-8'))
    # 台账只允许登记真实契约里的端点；陈旧台账（端点已退役）必须显式报错，
    # 否则它会一直替一个不存在的端点「证明已核对」。
    stale = sorted(set(OBJECT_PROVIDERS) - set(contracts))
    if stale:
        sys.exit('字段门禁未检查：对象提供器台账含已退役端点（重跑 scripts/tests/run_write_object_providers.sh）：' + ', '.join(stale))


# STATIC_FIELD_SOURCES：模板用循环展开 name 的端点 → 该名字集合的 Go 侧静态来源。
#
# 只为「名字来自编译期常量表、且 Go 侧有测试钉住表 ⊆ DTO」的端点登记；
# 登记必须与该端点的当前 DTO 字段表完全一致，否则判过期。
STATIC_FIELD_SOURCES = {
    # internal/module/project/http/project_page.go 的 themeFieldGroups，
    # 由 TestThemeSettingsFieldGroupNamesInDTO 钉住每个 Name 都在 DTO 的 form tag 里。
    'POST /admin/themes/settings/save': {
        'go_test': 'internal/module/project/http:TestThemeSettingsFieldGroupNamesInDTO',
        'required': True,
        'fields': [
            'images.lazyLoad', 'images.skeleton',
            'colors.primary', 'colors.secondary', 'colors.accent', 'colors.success',
            'colors.warning', 'colors.danger', 'colors.text', 'colors.heading',
            'colors.background', 'colors.surface', 'colors.border',
            'typography.heading.color', 'typography.heading.weight', 'typography.heading.size',
            'typography.heading.spacing', 'typography.heading.font',
            'typography.body.color', 'typography.body.size', 'typography.body.line', 'typography.body.font',
            'typography.link.color', 'typography.link.hover', 'typography.link.underline',
            'button.background', 'button.color', 'button.radius', 'button.weight',
            'button.py', 'button.px', 'button.hoverBg', 'button.hoverColor',
            'button.borderWidth', 'button.borderStyle', 'button.borderColor', 'button.shadow',
            'surface.radius', 'surface.borderWidth', 'surface.borderColor', 'surface.shadow',
            'motion.duration', 'motion.easing', 'motion.entrance',
        ],
    },
}


SITE_FORM_ENDPOINT = 'POST /api/site/form/submit'
SITE_FORM_TEMPLATE = 'pkg/builder/components/form/form.html'
# 只在公共部件定义处识别对应的入口参数。业务调用处必须展开并核对真实地址。
GENERIC_FORM_SHELL_PARAMS = {
    'pkg/view/ui/templates/admin/partials/drawer_shell.html': 'action',
    'pkg/view/ui/templates/admin/partials/form_shell.html': 'action',
    'pkg/view/ui/templates/admin/partials/template_binding.html': 'bindURL',
}


def shell_parameter(expression):
    """还原安全 URL 中的单个块参数，拒绝拼接和任意表达式。"""
    safe = re.fullmatch(r'safeURL\(\s*(.*?)\s*\)', expression)
    if not safe:
        return None
    value = safe[1]
    if value.startswith('(') and value.endswith(')'):
        value = value[1:-1].strip()
    return value if re.fullmatch(r'[A-Za-z_]\w*', value) else None


# 静态路由名映射与确定性路径还原（只还原零歧义、无路径参数的静态地址）。
ROUTE_CALL = re.compile(r'^route\(\s*"([^"]+)"')
SPRINTF_PATH = re.compile(r'^sprintf\(\s*"(/[^"?%#\s<>\\]*)\?[^"]*"\s*,')


def _join_route_path(prefix_path, sub):
    base = (prefix_path or '').rstrip('/')
    tail = (sub or '').strip()
    if not tail:
        return base or '/'
    if not tail.startswith('/'):
        tail = '/' + tail
    return (base + tail) if base else tail


def _skip_parens(src, open_idx):
    """从 '(' 起做括号配对（跳过字符串字面量），返回匹配 ')' 之后的索引。"""
    depth, i, n = 0, open_idx, len(src)
    while i < n:
        ch = src[i]
        if ch in ('"', '`'):
            quote = ch
            i += 1
            while i < n:
                if src[i] == '\\' and quote == '"':
                    i += 2
                    continue
                if src[i] == quote:
                    i += 1
                    break
                i += 1
            continue
        if ch == '(':
            depth += 1
        elif ch == ')':
            depth -= 1
            if depth == 0:
                return i + 1
        i += 1
    return -1


@lru_cache(maxsize=1)
def static_named_routes():
    """从 Go 路由声明静态提取「路由名 -> 完整路径」（仅收录无 {param} 路径参数的写路由）。"""
    routes = {}
    group_decl = re.compile(r'\b([A-Za-z_]\w*)\s*:=\s*([A-Za-z_]\w*)\.Group\(\s*"([^"]*)"')
    call_head = re.compile(r'\b([A-Za-z_]\w*)(?:\.[A-Za-z_]\w*\([^)]*\))*\.(POST|PUT|PATCH|DELETE)\(')
    success_tail = re.compile(r'\s*\.\s*OnSuccess\s*\(')
    name_tail = re.compile(r'\s*\.\s*Name\(\s*"([^"]+)"\s*\)')
    path_arg = re.compile(r'^\s*"([^"]*)"')
    for router_file in sorted(Path('.').glob('internal/module/*/http/*_router.go')):
        try:
            src = router_file.read_text(encoding='utf-8')
        except OSError:
            continue
        prefixes = {'adminPages': '/admin', 'pages': '/admin', 'api': '/api', 'router': ''}
        for var_name, parent_name, sub in group_decl.findall(src):
            if parent_name in prefixes:
                prefixes[var_name] = _join_route_path(prefixes[parent_name], sub)
        for m in call_head.finditer(src):
            var_name = m.group(1)
            if var_name not in prefixes:
                continue
            pm = path_arg.match(src[m.end():])
            if not pm:
                continue
            end_idx = _skip_parens(src, m.end() - 1)
            if end_idx < 0:
                continue
            # 只允许固定成功消息夹在注册与命名之间，消息参数可以有嵌套调用。
            success = success_tail.match(src, end_idx)
            if success:
                end_idx = _skip_parens(src, success.end() - 1)
                if end_idx < 0:
                    continue
            nm = name_tail.match(src, end_idx)
            if not nm:
                continue
            full_path = _join_route_path(prefixes[var_name], pm.group(1))
            if '{' in full_path or '}' in full_path:
                continue
            routes[nm.group(1)] = full_path
    return routes


def static_endpoint(expression):
    """只有完整调用才能提供路径。不能把后续拼接、动态路径或外站地址截成站内端点。"""
    expr = expression.strip()
    if expr.startswith('safeURL(') and _skip_parens(expr, expr.index('(')) == len(expr):
        expr = expr[len('safeURL('):-1].strip()
    if expr.startswith(('withQuery(', 'queryURL(')):
        return query_endpoint(expr)
    if not expr.startswith(('route(', 'sprintf(')) or _skip_parens(expr, expr.index('(')) != len(expr):
        return None
    route = ROUTE_CALL.match(expr)
    if route and expr[route.end():].lstrip().startswith((',', ')')):
        return static_named_routes().get(route[1])
    fmt = SPRINTF_PATH.match(expr)
    if fmt and not fmt[1].startswith('//'):
        return fmt[1]
    return None


def resolve_static_endpoint_tags(src):
    return JET_TAG.sub(lambda m: static_endpoint(m[1]) or m[0], src)


SITE_FORM_TEST = 'TestPublishedFormFieldNames'
USER_FORMS_TEMPLATE = 'pkg/builder/components/userforms/user_forms_widget.html'
USER_UI_PREFIX = 'POST /api/site/user/ui/'
# 这两张表单的最终字段必须取自真实发布物：结算按作者配置展开，退货要等就绪并克隆所选行。
COMMERCE_FORMS = {
    'internal/builder/extensions/checkoutform/checkoutform.html': ('checkout', 'POST /api/site/cart/ui/checkout'),
    'pkg/builder/components/orderlist/orders_widget.html': ('returns', 'POST /api/site/orders/ui/returns'),
}


@lru_cache(maxsize=None)
def builder_test_events(pattern):
    try:
        run = subprocess.run(['go', 'test', '-mod=readonly', '-json', '-count=1', '-run', pattern, './pkg/builder'],
                             capture_output=True, text=True, timeout=600)
        events = [json.loads(line) for line in run.stdout.splitlines()]
    except (OSError, ValueError, subprocess.TimeoutExpired) as err:
        print(err, file=sys.stderr)
        return []
    if run.returncode:
        print(''.join(e.get('Output', '') for e in events) + run.stderr, file=sys.stderr)
        return []
    return [e for e in events if e.get('Package') == 'go_wp/pkg/builder']


@lru_cache(maxsize=1)
def published_form_fields_verified():
    """只认本次 Go 测试中实际通过的实例对账；包通过、跳过或零匹配都不是证据。"""
    events = builder_test_events(f'^{SITE_FORM_TEST}$')
    passed = {e.get('Test', '') for e in events if e.get('Action') == 'pass'}
    instances = sorted(name for name in passed if name.startswith(SITE_FORM_TEST + '/'))
    if SITE_FORM_TEST not in passed or not instances:
        return False
    print(f'{SITE_FORM_ENDPOINT}：真实渲染与发布字段对账通过，{len(instances)} 个表单实例。')
    return True


def provider_source_hash(rel):
    """按台账里登记的源文件路径算当前指纹，用于判「provider 改过、台账过期」。

    台账与契约文件同目录，源路径可能相对仓库根（生产）或相对契约目录（测试夹具）：
    两处都试，取第一个存在的。都读不到时返回空，调用方按「证据过期」处理。
    """
    candidates = [Path(rel), Path(sys.argv[1]).resolve().parent / rel]
    for candidate in candidates:
        try:
            return hashlib.sha256(candidate.read_bytes()).hexdigest()[:16]
        except OSError:
            continue
    return ''


@lru_cache(maxsize=1)
def driver_source_hash():
    """当前对象提供器驱动的源码指纹，用于判「驱动改过、台账过期」。

    与 provider_source_hash 同样两处都试：仓库根（生产）或契约目录旁边（测试夹具）。
    读不到时返回空，调用方按「证据过期」处理 —— 宁可重跑，不可放过。
    """
    # 先试契约目录旁边（测试夹具），再试仓库根（生产）：生产的契约目录下没有
    # scripts/，夹具则把「当前驱动」放在契约目录旁，必须优先命中夹具那份。
    candidates = [Path(sys.argv[1]).resolve().parent / DRIVER_SOURCE, Path(DRIVER_SOURCE)]
    for candidate in candidates:
        try:
            return hashlib.sha256(candidate.read_bytes()).hexdigest()[:16]
        except OSError:
            continue
    return ''


def provider_ledger_valid(endpoint, spec):
    """台账是否仍能证明该端点已核对：DTO、字段表、provider 源码指纹都必须一致。

    任何一项变了（DTO 改名、字段增删、provider 逻辑改动）都说明旧证据已过期，
    必须重跑对账，不能拿旧台账继续摘掉未知项。
    """
    entry = OBJECT_PROVIDERS.get(endpoint)
    if not entry or entry.get('dto') != spec.get('dto'):
        return False
    # 名字集合必须一致。
    fields = sorted(field.get('name') for field in spec.get('fields', []))
    entry_fields = sorted(f.get('name') if isinstance(f, dict) else f for f in entry.get('fields', []))
    if entry_fields != fields:
        return False
    # required 不在名字集合里，必须由指纹单独覆盖：只比名字会放过
    # 「projectId 变必填、provider 却不产出它」这类破坏性变更。
    if entry.get('fieldsHash') != fields_fingerprint(spec):
        return False
    # 场景形状指纹：只能证明台账内部自洽，证明不了它出自当前驱动（见下一条）。
    if entry.get('caseShape') != case_shape_digest(entry):
        return False
    # 驱动定义指纹：对照**当前**驱动脚本文件，而不是台账里记的 cases。
    # 只比 caseShape 等于让台账自证 —— 驱动改了场景名/预期值/嵌套断言而台账没重跑时，
    # 台账里的 cases 与它自己的指纹照样一致，旧证据会被一直沿用。
    if entry.get('driver') != DRIVER_SOURCE:
        return False
    if not entry.get('driverHash') or entry.get('driverHash') != driver_source_hash():
        return False
    source = entry.get('source')
    if not source or entry.get('sourceHash') != provider_source_hash(source):
        return False
    return True


def _canonical(payload):
    """与 JS 侧一致的规范 JSON：键序稳定、无多余空白。

    台账由 Node 生成，Python 必须用同一种序列化，否则同一个事实会算出两个指纹。
    """
    return hashlib.sha256(
        json.dumps(payload, ensure_ascii=False, separators=(',', ':')).encode('utf-8')
    ).hexdigest()[:16]


def fields_fingerprint(spec):
    """字段契约指纹：名字 + required，任一变化都让旧台账失效。"""
    payload = sorted([[f.get('name'), bool(f.get('required'))] for f in spec.get('fields', [])],
                     key=lambda pair: pair[0])
    return _canonical(payload)


def case_shape_digest(entry):
    """场景形状指纹：场景名与它产出的键集合。

    驱动脚本改动场景（改名、增删场景、改字段）后，旧台账不再引用同一份证据。
    """
    cases = entry.get('cases') or []
    payload = sorted([[c.get('name', ''), sorted(c.get('keys', []))] for c in cases],
                     key=lambda pair: json.dumps(pair, ensure_ascii=False))
    return _canonical(payload)

# 应用模板、应用自有物料、公共 UI 和工具物料的声明都必须可被定向对账。
TEMPLATE_ROOTS = (
    'internal/templates',
    'internal/builder/extensions',
    'pkg/view/ui/templates',
    'pkg/builder',
)
# 参数形态：<contracts> [--module <相对路径前缀>] [扫描根...]
# --module 只过滤待查模板，不裁掉解析绝对 import 所需的公共模板根。
extra = sys.argv[2:]
module_prefix = ''
if '--module' in extra:
    at = extra.index('--module')
    if at + 1 >= len(extra) or not extra[at + 1]:
        sys.exit('字段门禁未检查：--module 缺少取值')
    module_prefix = extra[at + 1]
    extra = extra[:at] + extra[at + 2:]
roots = extra if extra else list(TEMPLATE_ROOTS)
roots = [r for r in roots if r]
missing = [r for r in roots if not Path(r).is_dir()]
if missing:
    sys.exit('字段门禁未检查：扫描根不存在：' + ', '.join(missing))
if not roots:
    sys.exit('字段门禁未检查：没有扫描根')

# 绝对导入按逻辑键跨挂载根定位；不能因正在扫描调用方而丢掉公共控件。
logical_roots = {Path(r).resolve() for r in roots}
logical_roots = {r.parent if r.name == 'admin' else r for r in logical_roots}
prefix = module_prefix

violations = 0
checked_forms = 0
checked_templates = 0


def strip_comments(src):
    out = []
    while True:
        i = src.find('{*')
        if i < 0:
            out.append(src)
            return ''.join(out)
        out.append(src[:i])
        j = src.find('*}', i)
        if j < 0:
            return ''.join(out)
        src = src[j + 2:]


# 与 Jet 词法器保持一致，空白裁剪符只在和空格成对出现时生效。
JET_TAG = re.compile(r'\{\{(?:- )?(.*?)(?: -)?\}\}', re.S)
STATIC_IMPORT = re.compile(r'^\s*import\s+"([^"]+)"')
STATIC_INCLUDE = re.compile(r'^\s*include\s+"([^"]+)"')
YIELD_BLOCK = re.compile(r'^\s*yield\s+([A-Za-z_]\w*)\s*\(')
BLOCK_START = re.compile(r'^\s*block\s+([A-Za-z_]\w*)\s*\(([^)]*)\)')
SLOT_CALL = re.compile(r'^\s*yield\s+[A-Za-z_]\w*\s*\(.*\)\s+(?:.*\s+)?content\s*$', re.S)
YIELD_CONTENT = re.compile(r'^\s*yield\s+content\b')
NESTED_START = re.compile(r'^\s*(?:block|if|range|try)\b')


@lru_cache(maxsize=None)
def template_source(path):
    return strip_comments(path.read_text(encoding='utf-8'))


def template_path(path, name):
    if name.startswith('/'):
        matches = [base / name[1:] for base in logical_roots if (base / name[1:]).is_file()]
        if len(matches) != 1:
            sys.exit(f'字段门禁未检查：模板逻辑键 {name} 应有唯一属主，找到 {len(matches)} 个')
        return matches[0]
    return (path.parent / name).resolve()


def closing_tag(tags, index):
    """配对 block 或调用内容槽的 end，内部的条件、循环与槽有各自的边界。"""
    depth = 1
    for tag in tags[index + 1:]:
        token = tag.group(1).strip()
        if token == 'end':
            depth -= 1
            if not depth:
                return tag
        elif NESTED_START.match(token) or SLOT_CALL.match(token):
            depth += 1


def template_blocks(path, visited=()):
    """只收集 block 定义；导入文件的其它内容不属于调用方表单。"""
    if path in visited or not path.is_file():
        return {}
    source = template_source(path)
    tags = list(JET_TAG.finditer(source))
    blocks = {}
    for tag in tags:
        imported = STATIC_IMPORT.match(tag.group(1))
        if imported:
            blocks.update(template_blocks(template_path(path, imported.group(1)), visited + (path,)))
    for index, tag in enumerate(tags):
        start = BLOCK_START.match(tag.group(1))
        if not start:
            continue
        end = closing_tag(tags, index)
        if end:
            blocks[start.group(1)] = (path, start.group(2), source[tag.end():end.start()])
    return blocks


def expand_template(path, source=None, blocks=None, active=(), content=''):
    """沿真实 include/yield 调用展开控件，防止未调用的片段补齐必填项。"""
    if source is None:
        source = template_source(path)
    available = dict(blocks or {})
    available.update(template_blocks(path))

    def expand_tag(tag, slot):
        token = tag.group(1)
        if YIELD_CONTENT.match(token):
            return content
        included = STATIC_INCLUDE.match(token)
        if included:
            target = template_path(path, included.group(1))
            identity = ('include', target)
            if target.is_file() and identity not in active:
                return expand_template(target, blocks=available, active=active + (identity,))
        yielded = YIELD_BLOCK.match(token)
        if yielded and yielded.group(1) in available:
            owner, params, body = available[yielded.group(1)]
            identity = ('yield', owner, yielded.group(1))
            if identity not in active:
                return expand_template(owner, source=substitute_block_args(body, params, token),
                                       blocks=available, active=active + (identity,), content=slot)
        return tag.group(0)

    tags = list(JET_TAG.finditer(source))
    out, pos = [], 0
    for index, tag in enumerate(tags):
        if tag.start() < pos:
            continue
        out.append(source[pos:tag.start()])
        pos, slot = tag.end(), ''
        if SLOT_CALL.match(tag.group(1)):
            end = closing_tag(tags, index)
            if not end:
                sys.exit(f'字段门禁未检查：{path} 的内容槽缺少 end')
            slot = expand_template(path, source[pos:end.start()], available, active, content)
            pos = end.end()
        out.append(expand_tag(tag, slot))
    return ''.join(out) + source[pos:]


SIMPLE_ARG = re.compile(
    r'\s*([A-Za-z_]\w*)\s*=\s*("[^"]*"|\'[^\']*\'|route\("[^"]*"[^)]*\)|[A-Za-z_]\w*(?:\.\w+)*)\s*([,)])',
    re.S,
)


def substitute_block_args(body, params, token):
    """只传递完整的字面量、确定性 route() 与变量路径；碰到复杂表达式即停止，不把它猜成已核对的名字。"""
    declared = {p.split('=')[0].strip() for p in params.split(',')}
    values, pos = {}, token.index('(') + 1
    while arg := SIMPLE_ARG.match(token, pos):
        name, value, delimiter = arg.groups()
        if name in declared:
            if value[0] in ('"', "'"):
                values[name] = escape(value[1:-1])
            else:
                values[name] = '{{ ' + value + ' }}'
        if delimiter == ')':
            break
        pos = arg.end()

    def replace_tag(tag):
        raw = tag.group(1).strip()
        if raw in values:
            return values[raw]
        wrapped = shell_parameter(raw)
        if wrapped in values:
            return values[wrapped]
        return tag.group(0)

    def replace_bound_address(match):
        param = match[3].strip()
        if param not in values:
            return match[0]
        return ' ' + match[1] + '="' + values[param] + '"'

    return JET_TAG.sub(replace_tag, BOUND_ACTION.sub(replace_bound_address, body))


WRITE_METHODS = ('post', 'put', 'patch', 'delete')


def write_endpoint(attrs):
    for method in WRITE_METHODS:
        if attrs.get('hx-' + method):
            return method.upper(), attrs['hx-' + method]
    if (attrs.get('method') or '').lower() in WRITE_METHODS and attrs.get('action'):
        return attrs['method'].upper(), attrs['action']
    return None


HX_VALS_PAIR = re.compile(
    r'("[^"]+"|\'[^\']+\'|[A-Za-z_][\w.\-]*)\s*:\s*("[^"]*"|\'[^\']*\'|[^\s,}]+)')
HX_VALS_BARE = re.compile(r'^[A-Za-z_][\w.\-]*(?:,[A-Za-z_][\w.\-]*)*$')


def hx_vals_fields(value):
    """把 hx-vals 的静态字面量解析成具名字段集合；解析不了返回 None。

    htmx 4 的取值器先试 JSON（以 `{` 开头），失败再按 `name:value` / `name` 的
    松散语法解析。这里只认这两种、且值必须是字面量或数字：含 Jet 表达式或
    动态拼接的仍按「未检查」处理，不猜。
    返回 (字段名集合, None)；无法静态确定时返回 None。
    """
    raw = (value or '').strip()
    if not raw:
        return set()
    if raw.startswith('{'):
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            return None
        if not isinstance(parsed, dict):
            return None
        keys = {str(k) for k in parsed}
    elif HX_VALS_BARE.match(raw):
        keys = {part.strip() for part in raw.split(',') if part.strip()}
    else:
        pairs = HX_VALS_PAIR.findall(raw)
        if not pairs:
            return None
        keys = {name.strip('"\'').strip() for name, _ in pairs}
    # htmx 会把 `a.b` 这类键合并成嵌套对象，DTO 的 form tag 不折叠点号：
    # 含点号的键仍按「无法静态对账」处理，不放宽。
    if any('.' in key for key in keys):
        return None
    return keys


def unresolved_endpoint(attrs):
    """写端点是否仍含未展开的 Jet 表达式（动态字段名 / 路径）。

    控件自身的 hx-* 与原生表单的 action 都算：只看其中一个会让
    action 里的 {{r.ID}} 混过掩码后变成 `__JET_…__` 却被当成静态路径。
    """
    for name, value in attrs.items():
        if name.startswith('hx-') and str(value or '').find('__JET_') >= 0:
            return True
    if attrs.get('action') and str(attrs['action']).find('__JET_') >= 0:
        return True
    return False


def action_param_names(expr):
    """x-action 简写的隐藏字段。只认字面键与简单值，不从嵌套调用里猜键。"""
    params = re.fullmatch(r'map\((.*)\)', expr.strip(), re.S)
    if not params:
        return None
    pair = re.compile(r'\s*"([\w.-]+)"\s*,\s*(?:\.?[A-Za-z_]\w*(?:\.\w+)*|-?\d+|"[^"\\]*")\s*(?:,|$)')
    names, pos = set(), 0
    while pos < len(params[1]):
        match = pair.match(params[1], pos)
        if not match or match[1] in names:
            return None
        names.add(match[1])
        pos = match.end()
    return names


class FormParser(HTMLParser):
    """保留 form 归属与 template 边界，外部控件不能混入相邻批量表单。"""
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.forms = []
        self.controls = []
        self.form = None
        self.templates = []
        self.elements = []
        self.serial = 0
        self.include_source = self
        self.param_bindings = {}

    def handle_data(self, data):
        # 只接收表单前唯一声明的 map。重赋值或重名时不能确定实际可达字段。
        for token in re.findall(r'__JET_[0-9a-f]{16}__', data):
            assignment = re.fullmatch(r'([A-Za-z_]\w*)\s*(:?=)\s*(.*)', masked_expressions.get(token, ''), re.S)
            if assignment:
                name, op, expr = assignment.groups()
                unique = op == ':=' and name not in self.param_bindings
                self.param_bindings[name] = action_param_names(expr) if unique else None

    def row_selectable(self, attrs, external):
        """表级开启后行级只能收紧。动态条件按可能提交检查。"""
        def enabled(bindings, default):
            value = bindings.get(':selectable', bindings.get('selectable', default))
            return (value or '').strip() != 'false'

        table = next((el['attrs'] for el in reversed(self.elements) if el['tag'] == 'table'), {})
        if 'x-table' in table:
            return enabled(table, 'false') and enabled(attrs, 'true')
        # 独立调用保留组件自己的默认值。
        return enabled(attrs, 'true' if external else 'false')

    def handle_starttag(self, tag, pairs):
        attrs = dict(pairs)
        # 只有公共写表单由 Jet 固定为 POST；普通表单不能推断方法。
        if tag == 'form' and ('x-drawer' in attrs or 'x-write' in attrs):
            attrs.setdefault('method', 'post')
            if 'builder' in attrs:
                attrs['data-write-builder'] = attrs['builder']
        element = {'tag': tag, 'attrs': attrs}
        if tag == 'legend' and self.elements and self.elements[-1]['tag'] == 'fieldset':
            fieldset = self.elements[-1]
            element['exempts'] = fieldset if not fieldset.get('legend_seen') else None
            fieldset['legend_seen'] = True
        if tag == 'template':
            self.serial += 1
            # x-switch 是编译分支，浏览器不会收到这一层 template。
            self.templates.append(None if 'x-switch' in attrs else self.serial)
        uncertain = set()
        for ancestor in self.elements:
            uncertain.update(set(ancestor['attrs']) & {'hx-inherit', 'hx-disinherit'})
            # 额外的 HTMX 选择器不能作为原生字段的证据。
            if 'hx-include' in ancestor['attrs']:
                uncertain.add('hx-include')
            if ancestor['tag'] != 'form':
                uncertain.update(set(ancestor['attrs']) & {'hx-vals', 'hx-encoding'})
            elif 'hx-vals' in ancestor['attrs'] and not hx_vals_fields(ancestor['attrs']['hx-vals']):
                uncertain.add('hx-vals')
        uncertain.update(set(attrs) & {'hx-inherit', 'hx-disinherit', 'hx-include'})
        vals = attrs.get('hx-vals')
        if vals is not None and not hx_vals_fields(vals):
            uncertain.add('hx-vals')
        # table_shell.html 的行勾选默认提交 ids。动态禁用仍可能提交，只有明确禁用才排除。
        if tag == 'td' and 'x-row-check' in attrs:
            external = 'form' in attrs or ':form' in attrs
            if self.row_selectable(attrs, external):
                self.elements.append(element)  # 保留 td 的闭合边界，避免嵌套表格误弹出外层单元格。
                name = attrs.get('name', 'ids')
                if ':name' in attrs or 't:name' in attrs or not (name or '').strip():
                    uncertain.add('name')
                    name = '__JET_ROW_NAME__'
                checkbox = {'type': 'checkbox', 'name': name}
                if external:
                    key = ':form' if ':form' in attrs else 'form'
                    checkbox[key] = attrs[key]
                if (('disabled' in attrs and attrs['disabled'] != 'false')
                        or (attrs.get(':disabled') or '').strip() == 'true'):
                    checkbox['disabled'] = None
                attrs = checkbox
                tag = 'input'
        elif tag == 'input' and 'x-csrf' in attrs and attrs.get('type') == 'hidden':
            attrs = {'type': 'hidden', 'name': 'csrf_token'}
        if tag == 'form':
            self.form = {'attrs': attrs, 'scope': tuple(filter(None, self.templates)), 'parent': self.form,
                         'uncertain': uncertain}
            if 'x-action' in attrs and ':params' in attrs:
                expr = (attrs[':params'] or '').strip()
                keys = self.param_bindings[expr] if expr in self.param_bindings else action_param_names(expr)
                if keys is None:
                    uncertain.add(':params')
                else:
                    self.form['param_names'] = keys
            self.form['result_count'] = 0
            self.forms.append(self.form)
        if self.form is not None and 'data-write-result' in attrs and self.form['scope'] == tuple(filter(None, self.templates)):
            self.form['result_count'] += 1
        if (self.form is not None and tag == 'div' and 'data-user-challenge' in attrs
                and self.form['scope'] == tuple(filter(None, self.templates))):
            self.form.setdefault('challenge_fields', []).append(attrs['data-user-challenge'])
        if tag in ('input', 'select', 'textarea', 'button'):
            # data-requires-js 初始化后会启用这些提交按钮，不能漏查独立 formaction。
            disabled = 'disabled' in attrs and not ('formaction' in attrs and 'data-requires-js' in attrs)
            for ancestor in self.elements:
                if ancestor['tag'] == 'fieldset' and 'disabled' in ancestor['attrs']:
                    disabled |= not any(parent.get('exempts') is ancestor for parent in self.elements)
            self.controls.append({'attrs': attrs, 'tag': tag, 'parent': self.form,
                                  'scope': tuple(filter(None, self.templates)), 'disabled': disabled,
                                  'uncertain': uncertain})
        if tag not in ('area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'param', 'source', 'track', 'wbr'):
            self.elements.append(element)

    def handle_endtag(self, tag):
        if tag == 'form' and self.form:
            self.form = self.form['parent']
        if tag == 'template' and self.templates:
            self.templates.pop()
        for index in range(len(self.elements) - 1, -1, -1):
            if self.elements[index]['tag'] == tag:
                del self.elements[index:]
                break

    def owner(self, control):
        attrs = control['attrs']
        if ':form' in attrs:
            # 只配对同作用域的相同逐行 ID 表达式，不能把未识别的外置控件归入父表单。
            expr = (attrs[':form'] or '').strip()
            if not re.fullmatch(r'sprintf\("[A-Za-z][\w-]*%[vds][\w-]*",\s*\.?[A-Za-z_]\w*(?:\.\w+)*\)', expr):
                return None
            matches = [form for form in self.forms if form['scope'] == control['scope']
                       and (form['attrs'].get(':id') or '').strip() == expr]
            return matches[0] if len(matches) == 1 else None
        if 'form' not in attrs:
            return control['parent']
        return next((form for form in self.forms if form['attrs'].get('id') == attrs['form']
                     and form['scope'] == control['scope']), None)

    def fields_of(self, form):
        """表单自身提交时带上的具名字段。data-write-include 引入的字段另行合并。"""
        out = set()
        for control in self.controls:
            if self.owner(control) is not form or control['scope'] != form['scope'] or control['disabled']:
                continue
            attrs = control['attrs']
            kind = attrs.get('type', 'submit' if control['tag'] == 'button' else 'text').lower()
            if kind in ('submit', 'button', 'reset', 'image') or write_endpoint(attrs):
                continue
            if attrs.get('name'):
                out.add(attrs['name'])
        return out

    def included_fields(self, form, source, uncertain):
        """依 form 的实际归属合并字段，只接收静态的表单 id 和可选字段名。"""
        merged = set()
        seen = {}
        key = 'data-write-include'
        if key not in source:
            return merged
        entries = (source[key] or '').split()
        if not entries:
            uncertain.add(key)
        for entry in entries:
            if '__JET_' in entry or not re.fullmatch(r'[A-Za-z][\w-]*(?::[A-Za-z][\w-]*)?', entry):
                uncertain.add(key)
                continue
            form_id, _, field = entry.partition(':')
            owners = [f for f in self.include_source.forms if f['scope'] == form['scope'] and f['attrs'].get('id') == form_id]
            selected = seen.setdefault(form_id, set())
            if (len(owners) != 1 or form_id == form['attrs'].get('id') or field == 'csrf_token' or field in selected
                    or '' in selected or (not field and selected)):
                uncertain.add(key)
                continue
            selected.add(field)
            fields = self.include_source.fields_of(owners[0]) - {'csrf_token'}
            if field and field not in fields:
                uncertain.add(key)
                continue
            merged.update({field} if field else fields)
        return merged

    def actions(self):
        for form in self.forms:
            controls = [control for control in self.controls if self.owner(control) is form
                        and control['scope'] == form['scope'] and not control['disabled']]
            fields = set(form.get('param_names', ()))
            buttons = []
            shared_uncertain = set(form['uncertain'])
            for control in controls:
                attrs = control['attrs']
                kind = attrs.get('type', 'submit' if control['tag'] == 'button' else 'text').lower()
                if kind == 'submit' or write_endpoint(attrs):
                    buttons.append(control)
                elif kind not in ('button', 'reset', 'image') and attrs.get('name'):
                    fields.add(attrs['name'])
                    shared_uncertain.update(control['uncertain'])
            # 独立 type=button 不替代原表单的提交入口。
            if not any(control['attrs'].get('type', 'submit').lower() == 'submit' for control in buttons):
                buttons.append({'attrs': {}, 'uncertain': set()})
            # 独立按钮的选择器只影响自己的请求，不能遮蔽普通提交的端点和字段检查。
            for control in buttons:
                button = control['attrs']
                uncertain = shared_uncertain | control['uncertain']
                endpoint = write_endpoint(button) or write_endpoint(form['attrs'])
                if not any('hx-' + method in button or 'hx-' + method in form['attrs'] for method in WRITE_METHODS):
                    native = {**form['attrs']}
                    for source, target in (('formmethod', 'method'), ('formaction', 'action'), ('formenctype', 'enctype')):
                        if source in button:
                            native[target] = button[source]
                    endpoint = write_endpoint(native)
                if endpoint:
                    offered = fields | ({button['name']} if button.get('name') else set())
                    attrs = {**form['attrs'], **button}
                    source = button if 'formaction' in button else form['attrs']
                    offered |= self.included_fields(form, source, uncertain)
                    vals = hx_vals_fields(attrs.get('hx-vals'))
                    if vals:
                        offered |= vals
                    if button.get('formenctype'):
                        attrs['enctype'] = button['formenctype']
                    # 独立请求和改写参数的按钮不是整张表单的普通提交，不能借用表单的运行时证据。
                    normal = not write_endpoint(button) and not any(k in button for k in (
                        'formaction', 'formmethod', 'formenctype', 'hx-include', 'hx-vals', 'name'))
                    yield endpoint, attrs, offered, uncertain, form if normal else None
        for control in self.controls:
            if self.owner(control) is None and not control['disabled'] and write_endpoint(control['attrs']):
                attrs = control['attrs']
                offered = {attrs['name']} if attrs.get('name') else set()
                vals = hx_vals_fields(attrs.get('hx-vals'))
                if vals:
                    offered |= vals
                yield write_endpoint(attrs), attrs, offered, control['uncertain'], None


masked_expressions = {}


def mask_jet(match):
    # 不让 Jet 内部的引号和 > 干扰 HTML 属性解析；相同表达式仍可匹配 form/id。
    key = '__JET_' + hashlib.sha256(match.group(1).encode('utf-8')).hexdigest()[:16] + '__'
    masked_expressions[key] = match.group(1).strip()
    return key


def published_field_names(source):
    """只认 .V.Fields 循环内的完整 f.Name；同名变量从别处绑定不能借用证据。"""
    names = set()
    depth = 0
    for tag in JET_TAG.finditer(source):
        expr = tag.group(1).strip()
        if re.fullmatch(r'range\s+_,\s*f\s*:=\s*\.V\.Fields', expr):
            depth += 1
        elif re.search(r'(?:^|[\s,])f\s*(?:,|:?=(?!=))', expr):
            return set()
        elif depth and NESTED_START.match(expr):
            depth += 1
        elif depth and expr == 'end':
            depth -= 1
        elif expr == 'f.Name':
            if not depth:
                return set()
            names.add(mask_jet(tag))
    return names


# 二元字面量分支（{{if C}}/a{{else}}/b{{end}}）静态可判定：两个端点都是确定的
# 本站路径，只是按条件二选一。与 check-write-endpoints.sh 同一判据：展开成两条
# 端点分别对账，而不是降级成「动态端点未检查」；含变量拼接、三支以上或非 / 开头的
# 仍保持未检查。
BINARY_FULL = re.compile(
    r'\{\{\s*if\s+([^}]+?)\s*\}\}\s*(/[^\s"\'<>{}]*)\s*\{\{\s*else\s*\}\}\s*(/[^\s"\'<>{}]*)\s*\{\{\s*end\s*\}\}',
    re.S)
BINARY_SEG = re.compile(
    r'(/[^\s"\'<>{}]*?)\{\{\s*if\s+([^}]+?)\s*\}\}\s*([^\s"\'{}]*?)\s*\{\{\s*else\s*\}\}\s*([^\s"\'{}]*?)\s*\{\{\s*end\s*\}\}',
    re.S)


# 原生 action 要求完整动态值经过 safeURL。仅接受两个都是站内字面路径的分支。
SAFE_CHOICE = re.compile(
    r'\{\{\s*safeURL\(\s*(\.?[A-Za-z_]\w*)\s*\?\s*"(/[^\s"<>\\{}]*)"\s*:\s*"(/[^\s"<>\\{}]*)"\s*\)\s*\}\}')


class BranchControls(HTMLParser):
    """只在表单地址的确定分支中排除互斥的 x-if 控件。"""
    def __init__(self, src, cond_name, truthy):
        super().__init__()
        self.src = src
        self.condition = re.compile(r'(!?)\s*' + re.escape(cond_name))
        self.truthy = truthy
        self.hidden = []
        self.lines = [0] + [m.end() for m in re.finditer('\n', src)]
        # 屏蔽 Jet 内的引号和尖括号，保留原行列位置。
        self.feed(JET_TAG.sub(lambda m: re.sub(r'[^\n]', '_', m[0]), src))

    def handle_starttag(self, tag, pairs):
        if tag not in ('input', 'select', 'textarea', 'button'):
            return
        conditions = [value for key, value in pairs if key == 'x-if']
        if len(conditions) != 1 or not conditions[0]:
            return
        match = self.condition.fullmatch(conditions[0].strip())
        if match and self.truthy == bool(match[1]):
            row, col = self.getpos()
            start = self.lines[row - 1] + col
            end = start + len(self.get_starttag_text())
            # 循环可能重新绑定当前对象或同名变量，无法证明仍是端点条件。
            if not re.search(r'\bx-for\s*=|\{\{\s*range\b|\{\{[^{}]*:?=(?!=)', self.src[:end]):
                self.hidden.append((start, end, tag))


def _prune_simple_if(src, cond_name, truthy):
    """按端点的确切条件或取反选择字段，保留其它条件的全部内容。"""
    tags = list(JET_TAG.finditer(src))
    stack, branches = [], {}
    for index, tag in enumerate(tags):
        expr = tag[1].strip()
        if NESTED_START.match(expr) or SLOT_CALL.match(expr):
            stack.append(index)
        elif expr == 'end' and stack:
            branches.setdefault(stack.pop(), []).append(tag)
        elif expr.startswith('else') and stack:
            branches.setdefault(stack[-1], []).append(tag)
    out, pos = [], 0
    for index, tag in enumerate(tags):
        if tag.start() < pos:
            continue
        cond = re.fullmatch(r'if\s+(!?)\s*' + re.escape(cond_name), tag[1].strip())
        boundaries = branches.get(index, [])
        if not cond or not boundaries or boundaries[-1][1].strip() != 'end':
            continue
        if len(boundaries) > 2 or (len(boundaries) == 2 and boundaries[0][1].strip() != 'else'):
            continue
        out.append(src[pos:tag.start()])
        if truthy != bool(cond[1]):
            out.append(src[tag.end():boundaries[0].start()])
        elif len(boundaries) == 2:
            out.append(src[boundaries[0].end():boundaries[1].start()])
        pos = boundaries[-1].end()
    result = ''.join(out) + src[pos:]
    if 'x-if' in result:
        # 保留标签边界，去掉不可达控件的字段名、独立端点等全部提交属性。
        for start, end, tag in reversed(BranchControls(result, cond_name, truthy).hidden):
            result = result[:start] + '<' + tag + ' disabled>' + result[end:]
    return result


def expand_binary_endpoints(src):
    # 若表单使用单个简单标识符条件（如 {{if isEdit}}update{{else}}create{{end}}），
    # 为真/假两支分别生成仅含对应分支字段的独立 <form> 副本进行严格对账，
    # 避免把只在编辑态出现的 hidden id 误算进 create 端点，同时保留真实泄漏检测。
    form_pat = re.compile(r'<form\b[^>]*>.*?</form>', re.S | re.I)

    def _split_form(fm):
        block = fm.group(0)
        for pat, is_seg in ((SAFE_CHOICE, False), (BINARY_FULL, False), (BINARY_SEG, True)):
            m = pat.search(block)
            if not m:
                continue
            cond = (m.group(2) if is_seg else m.group(1)).strip()
            if not re.fullmatch(CONDITION, cond):
                continue
            if is_seg:
                true_url = m.group(1) + m.group(3)
                false_url = m.group(1) + m.group(4)
            else:
                true_url = m.group(2)
                false_url = m.group(3)
            b_true = block[:m.start()] + true_url + block[m.end():]
            b_false = block[:m.start()] + false_url + block[m.end():]
            return _prune_simple_if(b_true, cond, True) + '\n' + _prune_simple_if(b_false, cond, False)
        return block

    src = form_pat.sub(_split_form, src)
    src = BINARY_FULL.sub(lambda m: m.group(2) + '" data-alt-endpoint="' + m.group(3), src)
    return BINARY_SEG.sub(
        lambda m: m.group(1) + m.group(3) + '" data-alt-endpoint="' + m.group(1) + m.group(4), src)




def report(message):
    global violations
    print(message)
    violations += 1


def visitor_native_form(parser, form, whole=False, checkout=False):
    """发布物证据只适用于访客原生提交。会话启用前禁用的按钮也不能改送别处。"""
    attrs = form['attrs']
    if (attrs.get('method', '').lower() != 'post' or 'data-write' not in attrs
            or attrs.get('data-write-session') != 'visitor'
            or attrs.get('data-write-target') != ('this' if whole else 'result')
            or attrs.get('data-write-swap') != ('outerHTML' if whole else 'innerHTML')
            or form['result_count'] != (0 if whole else 1)):
        return False
    prohibited = {'data-write-builder', 'data-write-include', 'formaction', 'formmethod', 'formenctype'}
    fields = [attrs] + [c['attrs'] for c in parser.controls if parser.owner(c) is form]
    if checkout:
        # 结算有唯一的先行核价按钮。它在访客会话就绪后启用，由真实发布样本点击并读取令牌。
        quotes = [field for field in fields if 'data-cart-checkout-quote' in field]
        if len(quotes) != 1 or attrs.get('data-cart-operation') != 'checkout':
            return False
        quote = quotes[0]
        target = quote.get('data-write-target') or ''
        if (not any(c['tag'] == 'button' and c['attrs'] is quote for c in parser.controls)
                or quote.get('type') != 'submit' or 'name' in quote or 'disabled' not in quote
                or quote.get('formaction') != '/api/site/cart/ui/checkout/quote'
                or quote.get('data-write-swap') != 'innerHTML' or quote.get('data-write-session') != 'visitor'
                or not target.startswith('#checkout-quote-')
                or masked_expressions.get(target.removeprefix('#checkout-quote-')) != '.NodeID'):
            return False
        fields = [{k: v for k, v in field.items() if k != 'formaction'} if field is quote else field for field in fields]
    return not any(key in prohibited or key.startswith(('hx-', 'data-hx-')) for field in fields for key in field)


def commerce_fields(rel, endpoint, spec, parser, form, source):
    """动态或禁用字段只用当前属主、真实目标和本次 Chromium FormData；不修改通用控件判据。"""
    kind, expected = COMMERCE_FORMS[rel]
    path = expected.split(' ', 1)[1]
    attrs = form['attrs']
    if (expected != endpoint or attrs.get('action') != path or not visitor_native_form(parser, form, checkout=kind == 'checkout')
            or spec != contracts.get(expected.replace('/ui/', '/'))
            or spec.get('protocol') != 'form' or spec.get('reason') or spec.get('variants')):
        report(f'{rel}：未检查 {endpoint}：普通表单、原生 action 或真实 handler/binder 与发布证据不符')
        return None
    test = 'TestPublishedCommerceWriteFields'
    events = [e for e in builder_test_events(f'^{test}$/^{kind}$') if e.get('Test') == f'{test}/{kind}']
    proofs = [e['Output'].split('GOWP_NATIVE_FIELDS ', 1)[1] for e in events if 'GOWP_NATIVE_FIELDS ' in e.get('Output', '')]
    if not any(e.get('Action') == 'pass' for e in events) or len(proofs) != 1:
        report(f'{rel}：未检查 {endpoint}：缺少 {test}/{kind} 的真实 FormData 证据（跳过、零匹配或失败）')
        return None
    proof = json.loads(proofs[0])
    if (proof['endpoint'] != endpoint or proof['dto'] != spec.get('dto')
            or proof['source'] != hashlib.sha256(Path(rel).read_bytes()).hexdigest()):
        report(f'{rel}：未检查 {endpoint}：浏览器证据不是当前模板、提交地址或真实绑定 DTO')
        return None
    observed = set(proof['fields'])
    allowed = {f['name'] for f in spec['fields']}
    # items 是同一 binder 的整段 JSON 备选输入，不是原生退货明细；Go 测试确证按重复键逐行绑定。
    native = allowed - ({'items'} if kind == 'returns' else set())
    declared = {c['attrs']['name'] for c in parser.controls if c['attrs'].get('name') and parser.owner(c) is form}
    expanded = {mask_jet(m) for m in JET_TAG.finditer(source) if m.group(1).strip() == 'f.Key'} if kind == 'checkout' else set()
    if observed != native or declared - expanded - observed:
        report(f'{rel}：{endpoint} 原生字段不符：契约缺 {sorted(observed-native)}，发布表单缺 {sorted(native-observed)}，'
               f'未核实声明 {sorted(declared-expanded-observed)}')
        return None
    if kind == 'checkout':
        # 核价与下单共享表单及绑定协议，但由不同的控制器方法处理。
        quote = contracts.get('POST /api/site/cart/ui/checkout/quote', {})
        if (not spec.get('handler') or not quote.get('handler') or quote['handler'] == spec['handler']
                or dict(quote, handler=spec['handler']) != spec):
            report(f'{rel}：核价与下单必须分别绑定处理器并使用相同的表单契约')
            return None
    print(f'{endpoint}：当前发布物 3 种提交样本、{len(observed)} 个原生字段与真实 binder 已对账。')
    return observed


def is_generic_form_shell(rel, method, url, attrs):
    """通用表单壳里由块参数占位的 action / bindURL：调用点已展开真实地址并接受字段对账。"""
    # resourceActionOpen 接收 Jet 预先授权的资源对象。仅该壳的 POST 主地址使用它。
    if rel == 'pkg/view/ui/templates/admin/partials/resource.html':
        return (method == 'POST' and 'data-write' in attrs and 'formaction' not in attrs
                and attrs.get('action') == url and masked_expressions.get(url) == 'safeURL((action.URL))')
    param = GENERIC_FORM_SHELL_PARAMS.get(rel)
    return param is not None and shell_parameter(masked_expressions.get(url, '')) == param


def check_endpoint(rel, method, urls, attrs, submitted, published_names):
    """对账一张表单（或其二元分支的两个端点）；由调用方仅在通过后计数一次。"""
    passed = True
    checked = False
    for url in urls:
        if is_generic_form_shell(rel, method, url, attrs):
            continue
        checked = True
        offered = submitted
        parsed = urlsplit(url)
        if '__JET_' in parsed.path or not parsed.path.startswith('/') or parsed.netloc or parsed.scheme:
            report(f'{rel}：未检查动态或非本站端点 {method} {url}；不使用宽泛前缀匹配')
            passed = False
            continue
        endpoint = method + ' ' + parsed.path
        spec = contracts.get(endpoint)
        if spec is None:
            report(f'{rel}：端点 {endpoint} 不在写端点契约里（先重跑 go run ./cmd/write-contracts）')
            passed = False
            continue
        protocol = spec.get('protocol')
        if protocol not in ('form', 'multipart', 'json', 'query', 'nobody', 'raw') or spec.get('reason'):
            report(f'{rel}：未检查 {endpoint}：' + spec.get('reason', '契约缺少确定输入协议'))
            passed = False
            continue
        site_form = endpoint == SITE_FORM_ENDPOINT
        if site_form and (rel != SITE_FORM_TEMPLATE or protocol != 'form' or spec.get('variants')
                          or spec.get('dto') != 'go_wp/internal/module/presentation/dto.SiteFormSubmitForm'
                          or spec.get('handler') != 'go_wp/internal/module/presentation/http.(*SiteFormHandle).Submit-fm'):
            report(f'{rel}：未检查 {endpoint} 的动态字段名：模板、处理器或绑定契约不属于发布字段证据')
            passed = False
            continue
        encoding = attrs.get('hx-encoding') or attrs.get('enctype') or ''
        actual = 'json' if attrs.get('data-write-builder') else ('multipart' if encoding == 'multipart/form-data' else 'form')
        # 契约写的是端点的真实协议；encodings 写的是同一协议下它真实接受的**编码**。
        # 显式表单入口（Form）两种表单编码都收，所以 form 端点声明了
        # encodings=[urlencoded,multipart] 时，multipart 提交同样成立；反过来
        # 只声明 urlencoded 的端点（原生 FormPost）不接受 multipart，不能放过。
        accepted_encodings = spec.get('encodings') or []
        if protocol != 'json' and actual == 'multipart' and 'multipart' in accepted_encodings:
            actual = 'form'
        if protocol == 'nobody':
            # 处理器完全不读 body：表单只能带 CSRF 这类框架字段，业务字段会被静默丢弃。
            business = {f for f in offered if f != 'csrf_token'}
            if business:
                report(f'{rel}：{endpoint} 的处理器不读请求体，表单提交的业务字段会被静默丢弃：'
                       + ', '.join(sorted(business)[:5]))
                passed = False
                continue
            continue
        if protocol == 'raw':
            # 原始字节协议（支付回调、采集 beacon）：由外部协议定义，不由模板提交。
            report(f'{rel}：{endpoint} 是原始字节协议端点，不应由界面表单提交')
            passed = False
            continue
        if protocol == 'query':
            # 显式查询串端点：键在 action URL 的 query 上，body 不参与。
            if attrs.get('data-write-builder'):
                report(f'{rel}：{endpoint} 是查询串端点，不能用 data-write-builder 提交 JSON 体')
                passed = False
                continue
            if offered - {'csrf_token'}:
                report(f'{rel}：{endpoint} 是查询串端点，表单体字段不会生效：'
                       + ', '.join(sorted(offered - {'csrf_token'})[:5]))
                passed = False
                continue
            allowed_query = {field['name'] for field in spec.get('fields', [])}
            for key in parse_qs(parsed.query, keep_blank_values=True):
                if key == 'csrf_token':
                    continue
                if key not in allowed_query:
                    report(f'{rel}：查询串键 "{key}" 不在 {endpoint} 的 DTO 字段表里')
                    passed = False
            continue
        if protocol != actual:
            report(f'{rel}：{endpoint} 输入协议不匹配：模板 {actual}，真实 binder {protocol}')
            passed = False
            continue
        if protocol == 'json':
            if not provider_ledger_valid(endpoint, spec):
                report(f'{rel}：未检查 {endpoint} 的 JSON 对象提供器字段；需要真实对象链路验证'
                       f'（重跑 scripts/tests/run_write_object_providers.sh：DTO {spec.get("dto") or "?"}、'
                       '字段表、provider 源码指纹与驱动定义指纹必须与台账一致 ——'
                       '改了驱动场景/预期值/嵌套断言也会让旧台账失效）')
                passed = False
                continue
            # 模板声明的 builder 必须与台账登记的 provider 一致：写错 builder 名会让
            # 页面提交空对象，而台账仍替这个端点「证明已核对」。
            declared = attrs.get('data-write-builder')
            recorded = OBJECT_PROVIDERS[endpoint].get('provider')
            if declared and recorded and declared != recorded:
                report(f'{rel}：端点 {endpoint} 声明 data-write-builder="{declared}"，'
                       f'台账核对的是 provider "{recorded}" —— 模板与对象链路不一致')
                passed = False
                continue
            # 台账与声明都一致：该端点已真实核对；继续核对二元分支的另一端点。
            continue
        if not site_form:
            offered = offered - {'csrf_token'}
        # 变体是同一端点的第二个输入形状（入口按请求字段分叉）。
        variant_shapes = spec.get('variants') or []
        shapes = [spec.get('fields', [])] + [v.get('fields', []) for v in variant_shapes]
        allowed = {field['name'] for shape in shapes for field in shape}

        # 提交入口里**写死**的字段名必须落在契约里，即使这个端点还有动态名。
        # 否则「登记了动态来源」会顺带放过同表单里拼错的静态字段名。
        static_offered = {f for f in offered if '__JET_' not in f}
        for field in sorted(static_offered - allowed):
            report(f'{rel}：字段 name="{field}" 不在 {endpoint} 的 DTO 字段表里；原生 binder 不折叠点号或数组下标')
            passed = False

        dynamic = offered - static_offered
        if site_form:
            # 绑定 DTO 的所有字段都是定位发布实例的头，即使 tag 没有 required 也不能缺。
            missing = allowed - static_offered
            if missing:
                report(f'{rel}：{endpoint} 缺少必需绑定头：' + ', '.join(sorted(missing)))
                passed = False
            if not dynamic or dynamic - published_names:
                report(f'{rel}：未检查 {endpoint} 的动态字段名：发布证据只覆盖完整的 {{{{ f.Name }}}}（来自 .V.Fields）')
                passed = False
            if passed and not published_form_fields_verified():
                report(f'{rel}：未检查 {endpoint} 的动态字段名：缺少 {SITE_FORM_TEST} 的真实渲染与发布字段对账证据')
                passed = False
            continue

        if dynamic:
            # 其余动态字段名只有在该端点登记了「Go 侧静态来源」时才可对账：
            # 模板循环展开的名字来自编译期常量表，且 Go 侧有测试钉住表 ⊆ DTO。
            # 没有登记就如实报未检查 —— 不按模板名或端点白名单放过。
            static_src = STATIC_FIELD_SOURCES.get(endpoint)
            if static_src is None:
                report(f'{rel}：未检查 {endpoint} 的动态字段名')
                passed = False
                continue
            allowed_dynamic = set(static_src.get('fields', []))
            if not allowed_dynamic:
                report(f'{rel}：{endpoint} 登记了静态字段来源但字段表为空')
                passed = False
                continue
            dynamic_only = {f for f in offered if '__JET_' in f}
            if not dynamic_only and static_src.get('required'):
                report(f'{rel}：{endpoint} 的动态字段一个都没出现在表单里')
                passed = False
                continue
            # 动态名字本身不参与逐名比对（由 Go 表的测试保证 ⊆ DTO）；
            # 但登记的每个名字都必须仍在当前 DTO 字段表里，否则登记已过期。
            dto_fields = {f['name'] for f in spec.get('fields', [])}
            stale = sorted(allowed_dynamic - dto_fields)
            if stale:
                report(f'{rel}：{endpoint} 的动态字段来源登记已过期（DTO 已无这些字段：' +
                       ', '.join(stale[:5]) + ('…' if len(stale) > 5 else '') + '）')
                passed = False
                continue
            continue

        if variant_shapes:
            # 有变体不等于「随便哪支都行」：至少要有一支的必填字段在表单里齐备。
            # 所有分支的必填字段都缺失时，任何真实提交都必然被拒 —— 这是错误，
            # 不能因为「字段并集包含」就放过。
            complete = [shape for shape in shapes
                        if all(f['name'] in offered for f in shape if f.get('required'))]
            if not complete:
                missing = '；'.join(
                    (shape_dto_name(spec, i) or '分支') + ' 缺 ' + ', '.join(
                        sorted(f['name'] for f in shape if f.get('required') and f['name'] not in offered))
                    for i, shape in enumerate(shapes)
                    if any(f.get('required') and f['name'] not in offered for f in shape))
                report(f'{rel}：{endpoint} 的每个输入分支都缺必填字段，表单无法提交成功（{missing}）')
                passed = False
        else:
            for field in spec.get('fields', []):
                if field.get('required') and field['name'] not in offered:
                    report(f'{rel}：{spec["dto"]} 的必填字段 "{field["name"]}" 没有出现在表单里（端点 {endpoint}）')
                    passed = False
    return checked and passed


def shape_dto_name(spec, index):
    """取第 index 个输入形状的 DTO 名（0 是主契约，其余是变体）。"""
    if index == 0:
        return spec.get('dto') or ''
    variants = spec.get('variants') or []
    if index - 1 < len(variants):
        return variants[index - 1].get('dto') or ''
    return ''


def check_user_form_declarations(parser):
    """账号字段组初始禁用。额外核对真实声明，不把它当成就绪后的 FormData。"""
    expected = {key for key in contracts if key.startswith(USER_UI_PREFIX)}
    if not expected:
        report(f'{USER_FORMS_TEMPLATE}：账号 HTML 写端点契约为空')
    seen = set()
    for form in parser.forms:
        attrs = form['attrs']
        url = attrs.get('action') or ''
        endpoint = 'POST ' + url
        if endpoint not in expected or not visitor_native_form(parser, form):
            report(f'{USER_FORMS_TEMPLATE}：原生 method/action、访客会话及结果区必须匹配账号 HTML POST：'
                   f'{attrs.get("method")} {url}')
            continue
        if endpoint in seen:
            report(f'{USER_FORMS_TEMPLATE}：重复声明 {endpoint}')
        seen.add(endpoint)
        spec = contracts[endpoint]
        original = 'POST /api/site/user/' + endpoint[len(USER_UI_PREFIX):]
        if contracts.get(original) != spec:
            report(f'{USER_FORMS_TEMPLATE}：{endpoint} 与 {original} 的 handler 或输入契约不一致')
        # 不能用当前可提交字段检验声明：这些可选字段在会话就绪前全为空，连拼错名字都不会报错。
        declared = sorted(c['attrs']['name'] for c in parser.controls if c['attrs'].get('name')
                          and parser.owner(c) is form and c['scope'] == form['scope'])
        # 验证控件仅在服务要求挑战时由提供方插入，名字取自当前表单的真实挂载点。
        challenge = form.get('challenge_fields', [])
        if challenge:
            if challenge != ['challenge_token'] or endpoint not in (USER_UI_PREFIX+'login', USER_UI_PREFIX+'register'):
                report(f'{USER_FORMS_TEMPLATE}：{endpoint} 的验证控件声明异常')
            else:
                declared = sorted(declared + challenge)
        bound = sorted(f['name'] for f in spec['fields'])
        if declared != bound:
            report(f'{USER_FORMS_TEMPLATE}：{endpoint} 的声明字段 {declared} 与真实绑定字段 {bound} 不符')
    if expected - seen:
        report(f'{USER_FORMS_TEMPLATE}：缺少账号原生提交入口：' + ', '.join(sorted(expected - seen)))


# 属主模板消失时，不能让同目录的其他片段把零个提交入口变成绿灯。
def in_scope(template):
    return (not prefix or prefix in template) and any(Path(r).resolve() in Path(template).resolve().parents for r in roots)


saw_site_form = saw_user_forms = False
for scan_root in roots:
    root = scan_root
    for dirpath, _, files in os.walk(root):
        for name in sorted(files):
            if not name.endswith('.html'):
                continue
            path = os.path.join(dirpath, name)
            rel = os.path.relpath(path)
            if prefix and prefix not in rel:
                continue
            # testdata 是夹具，不是产品模板：它故意提交假端点，不能当产品表单对账。
            if rel.startswith('internal/templates/testdata/'):
                continue
            checked_templates += 1
            expanded = expand_template(Path(path).resolve())
            text = resolve_static_endpoint_tags(expand_binary_endpoints(expand_bound_actions(rendered_preview_forms(rel, expanded), static_endpoint)))
            parser = FormParser()
            if 'data-write-include' in expanded:
                # 还原提交字段按原始表单归属。二选一地址展开出的两个分支仍是同一张表单。
                parser.include_source = FormParser()
                active = re.sub(r'\{\{if [^{}]+\}\}<fieldset disabled[^>]*>\{\{end\}\}', '', expanded)
                parser.include_source.feed(JET_TAG.sub(mask_jet, active))
            published_names = published_field_names(text) if rel == SITE_FORM_TEMPLATE else set()
            parser.feed(JET_TAG.sub(mask_jet, text))
            if rel == USER_FORMS_TEMPLATE:
                saw_user_forms = True
                check_user_form_declarations(parser)
            commerce = COMMERCE_FORMS.get(rel)
            commerce_hosts = set()
            for (method, url), attrs, offered, uncertain, form in parser.actions():
                if rel == SITE_FORM_TEMPLATE and method + ' ' + urlsplit(url).path == SITE_FORM_ENDPOINT:
                    saw_site_form = True
                    if form is None or not visitor_native_form(parser, form, whole=True):
                        report(f'{rel}：未检查 {SITE_FORM_ENDPOINT}：非原生访客表单，不属于发布字段证据')
                        continue
                if uncertain:
                    report(f'{rel}：未检查 {method} {url} 的参数选择/继承声明：' + ', '.join(sorted(uncertain)))
                    continue
                urls = [url]
                if attrs.get('data-alt-endpoint'):
                    urls.append(attrs['data-alt-endpoint'])
                if commerce and form is not None and (method + ' ' + url) == commerce[1] and len(urls) == 1:
                    commerce_hosts.add(id(form))
                    fields = commerce_fields(rel, commerce[1], contracts.get(commerce[1], {}), parser, form, text)
                    if fields is None:
                        continue
                    offered = fields
                if check_endpoint(rel, method, urls, attrs, offered, published_names):
                    checked_forms += 1
            if commerce and len(commerce_hosts) != 1:
                report(f'{rel}：未检查 {commerce[1]}：未找到唯一对应的原生提交表单')

for template, (_, endpoint) in COMMERCE_FORMS.items():
    if in_scope(template) and not Path(template).is_file():
        report(f'{template}：未检查 {endpoint}：属主模板不存在')
if in_scope(SITE_FORM_TEMPLATE) and not saw_site_form:
    report(f'{SITE_FORM_TEMPLATE}：未检查 {SITE_FORM_ENDPOINT}：模板没有对应提交入口')
if in_scope(USER_FORMS_TEMPLATE) and not saw_user_forms:
    report(f'{USER_FORMS_TEMPLATE}：未检查账号写端点：属主模板不存在')
if checked_templates == 0:
    report(f'字段门禁未检查：范围 {prefix or ", ".join(roots)} 没有模板')
if violations:
    print(f'字段门禁未通过：{violations} 项错误或未检查项；已对账 {checked_forms} 个提交入口。', file=sys.stderr)
    sys.exit(1)
print(f'字段门禁通过：{checked_forms} 个提交入口，契约 {len(contracts)} 条；仅上方明确标出的入口运行了发布物对账。')
