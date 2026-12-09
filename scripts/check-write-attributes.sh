#!/usr/bin/env bash
# HTML 写请求属性契约：HTMX 原生编码与交换，wp-htmx 只做共享接线。
# judge 入口与全模板扫描共用解析器；旧模块未迁导致失败时，不增加兼容白名单。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PARSER="$(mktemp)"
trap 'rm -f "$PARSER"' EXIT

# Python 代码落临时文件，保留 stdin 给 judge 夹具使用。
read -r -d '' SOURCE <<'PY' || true
import re
import sys
from pathlib import Path

ROOT = Path(sys.argv[1])
MODE = sys.argv[2] if len(sys.argv) > 2 else ''
BASE = ROOT / 'pkg/view/ui/assets/js/ui/wp-htmx.js'
FLAGS = {'data-write-reload', 'data-write-status', 'data-write-host'}
# result 是 Jet 的 hx-target 钩子，不是基座执行属性。
HOOKS = {'data-write-result'}
VALUES = {'data-write-nav', 'data-write-next', 'data-write-close', 'data-write-builder', 'data-write-session'}
REMOVED = {
    'data-write-' + name for name in (
        'url', 'api', 'mode', 'confirm', 'extra', 'outcome', 'number', 'float', 'bool',
        'array', 'skip-empty', 'flash', 'flash-target', 'html', 'json', 'json-single',
        'json-wrap', 'lines', 'keep-empty', 'ids-scope', 'rows', 'object',
        'items', 'latest', 'handler')
} | {'data-close-on-ok', 'data-reload-on-ok'}
WRITE_METHODS = ('hx-post', 'hx-put', 'hx-patch', 'hx-delete')
TAG_START = re.compile(r'<([a-z][a-z0-9:-]*)(?=[\s/>])', re.I)
WS = re.compile(r'\s+')
ATTR = re.compile(r'''([^\s"'<>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>]+)))?''')
TAB = '\t'


def tags(text):
    # 注释里的历史例子不参与判定；只在引号外的 > 结束标签。
    text = re.sub(r'\{\*.*?\*\}|<!--.*?-->', '', text, flags=re.S)
    pos = 0
    while True:
        match = TAG_START.search(text, pos)
        if not match:
            return
        i, quote = match.end(), None
        while i < len(text):
            char = text[i]
            if quote:
                if char == quote:
                    quote = None
            elif char in ('"', "'"):
                quote = char
            elif char == '>':
                yield match.group(1).lower(), WS.sub(' ', text[match.start():i + 1])
                break
            elif text.startswith('{{', i):
                end = text.find('}}', i)
                if end < 0:
                    raise ValueError('标签内 Jet 表达式未闭合')
                i = end + 2
                continue
            i += 1
        else:
            raise ValueError('标签未闭合: ' + text[match.start():match.end()])
        pos = i + 1


def attrs_of(kind, tag):
    body = tag[1 + len(kind):].removesuffix('>').removesuffix('/')
    return [(m.group(1).lower(), next((v for v in m.groups()[1:] if v is not None), None))
            for m in ATTR.finditer(body)]


def judge(kind, tag):
    attrs = attrs_of(kind, tag)
    own = {}
    errors = []
    for name, value in attrs:
        own.setdefault(name, value)
        if name in REMOVED:
            errors.append(('E1', name, '已删除；使用原生控件字段、HTMX 与 Jet HTML'))
        elif name.startswith('data-write-') and name not in FLAGS | HOOKS | VALUES:
            errors.append(('E4', name, '未登记的写属性'))
        elif name in FLAGS | HOOKS and value is not None:
            errors.append(('E5a', name, '行为开关与结果钩子必须写成裸属性'))
        elif name in VALUES and not (value or '').strip():
            errors.append(('E4', name, '必须声明非空值'))
        if name == 'data-write-session' and value != 'visitor':
            errors.append(('E4', name, '访客会话必须显式声明 visitor；后台不声明此属性'))
        if name == 'data-json-type' or (name == 'hx-ext' and 'form-json' in re.split(r'[,\s]+', value or '')):
            errors.append(('E7', name, '旧 form-json 字段整形已退役；复杂对象使用明确 JSON 输入'))
    # 单标签判据不推断父表单；按钮仅覆盖 mode/端点时，无需复制 form 的完整声明。
    if kind not in ('form', 'button') or 'data-write' not in own:
        return errors
    methods = [name for name in WRITE_METHODS if name in own]
    if kind == 'form':
        if len(methods) != 1:
            errors.append(('E2', 'hx-post', '写表单必须声明且只声明一个 HTMX 写方法'))
        for name in ('hx-target', 'hx-swap'):
            if not (own.get(name) or '').strip():
                errors.append(('E2', name, '写表单必须显式声明成功目标与交换方式'))
    elif methods and (own.get('type') or '').lower() != 'button':
        errors.append(('E2', 'type', '有独立 HTMX 端点的按钮必须 type="button"，避免原生 submit 双执行'))
    if len(methods) > 1 and kind == 'button':
        errors.append(('E2', 'hx-post', '按钮只能声明一个 HTMX 写方法'))
    for method in methods:
        url = own.get(method) or ''
        # 动态模板值（Jet 表达式）在扫描期不可判协议：E3b 只裁决字面 URL；
        # 动态值运行期由固定常量生成（form 的 SubmitPath）或经 wp-htmx 同源检查，
        # 静态门禁不制造不可验证的判据。
        if url.startswith('{{'):
            continue
        if not url.startswith('/') or url.startswith('//') or '\\' in url or re.search(r'[\x00-\x1f]', url):
            errors.append(('E3b', method, '必须使用本站绝对路径；不按 /api/ 前缀判断协议'))
    return errors


def reverse_errors():
    errors = []
    if not BASE.is_file():
        errors.append('写基座不存在: ' + str(BASE))
    else:
        source = BASE.read_text(encoding='utf-8')
        for name in sorted(FLAGS | VALUES | {'data-write'}):
            literal = re.escape(name) + '|' + re.escape('[' + name + ']')
            if not re.search(r'''['"](?:''' + literal + r''')['"]''', source):
                errors.append('登记属性在 wp-htmx 中没有消费点: ' + name)
    return errors


# ---------------------------------------------------------------------------
# 写宿主判据（E8）：写请求必须有能交出 CSRF 的宿主。
#
# 单标签判据（judge）看不到父子关系，因此「页面里裸写 <button hx-post>」能溜过去 ——
# dataforseo / google 的「测试连通性」就是这样返回 403 的：按钮既不在表单里，也没有
# CSRF 载荷，写基座（wp-htmx 的 write-base）拿不到 token 就不设 X-CSRF-Token，
# 服务端 CSRF 中间件直接拒绝。这里按整份模板的元素树核对宿主，三种合法形态：
#   1) 宿主表单带 data-write（写基座据此装配 CSRF、错误区与生命周期）；
#   2) 宿主表单自带 CSRF 载荷（name="csrf_token" 字段 / csrfField() / ["csrf_token"]），
#      即 AGENTS.md 说的「Jet 原生 form + HTMX」普通提交，token 随请求体带出；
#   3) 宿主表单位于 [data-write-host] 容器内（容器提供错误区与就绪通知）；
#   4) 元素自身带 data-write（写基座的宿主解析是「表单 → elt.form → 最近表单 → 自己」，
#      独立端点按钮就落在这一档，CSRF 取自页面 meta[name=csrf-token]）。
# 跨文件引用（hx-include 指向父页面表单）静态不可见，只能逐条登记白名单并写理由；
# 白名单是台账：条目不再命中即失败，避免「加了白名单就再没人看」。
VOID = {'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
        'link', 'meta', 'param', 'source', 'track', 'wbr'}
CLOSE_TAG = re.compile(r'</\s*([a-z][a-z0-9:-]*)\s*>', re.I)
CSRF_MARK = re.compile(r'name\s*=\s*["\']csrf_token["\']|csrfField\s*\(|\[\s*["\']csrf_token["\']\s*\]')
WRITE_HOST_EXEMPT = {
    ('internal/templates/admin/content/drawers/article_seo_drawer.html', '/admin/articles/score'):
        '抽屉片段的「重新评分」用 hx-include="#article-form" 从父页面表单取 CSRF，'
        '宿主跨文件，静态扫描看不到；按钮自身 type=button + hx-sync，不会双提交',
    ('internal/templates/admin/partials/locale_rows.html', '/admin/settings/locales/rows'):
        '语言行片段的删除按钮用 hx-include="#locale-form" 从父页面表单取 CSRF，'
        '片段会被渲染进不同页面，宿主跨文件；按钮自身 type=button',
}


def element_tree(text):
    """按文档顺序记录每个元素的属性、开闭偏移与父元素，供写宿主判据使用。"""
    comments = [m.span() for m in re.finditer(r'\{\*.*?\*\}|<!--.*?-->', text, re.S)]
    elements, stack, pos = [], [], 0
    while True:
        lt = text.find('<', pos)
        if lt < 0:
            break
        if any(start <= lt < end for start, end in comments):
            pos = lt + 1
            continue
        if text.startswith('</', lt):
            match = CLOSE_TAG.match(text, lt)
            if not match:
                pos = lt + 1
                continue
            kind = match.group(1).lower()
            for index in range(len(stack) - 1, -1, -1):
                if elements[stack[index]]['kind'] == kind:
                    for pending in stack[index:]:
                        elements[pending]['close_start'] = lt
                    del stack[index:]
                    break
            pos = match.end()
            continue
        match = TAG_START.match(text, lt)
        if not match:
            pos = lt + 1
            continue
        index, quote = match.end(), None
        while index < len(text):
            char = text[index]
            if quote:
                if char == quote:
                    quote = None
            elif char in ('"', "'"):
                quote = char
            elif text.startswith('{{', index):
                end = text.find('}}', index)
                if end < 0:
                    raise ValueError('标签内 Jet 表达式未闭合')
                index = end + 2
                continue
            elif char == '>':
                break
            index += 1
        else:
            raise ValueError('标签未闭合: ' + text[lt:match.end()])
        kind = match.group(1).lower()
        tag = WS.sub(' ', text[lt:index + 1])
        node = {
            'kind': kind, 'tag': tag, 'own': {name: value for name, value in attrs_of(kind, tag)},
            'open_start': lt, 'open_end': index + 1, 'close_start': None,
            'parent': stack[-1] if stack else None,
        }
        elements.append(node)
        if not text[index - 1] == '/' and kind not in VOID:
            stack.append(len(elements) - 1)
        else:
            node['close_start'] = index + 1
        pos = index + 1
    for index in stack:
        elements[index]['close_start'] = len(text)
    return elements


def owner_of(elements, node):
    """写请求的宿主：自身是 form / form= 关联 / 最近外层 form；都没有则为 None。"""
    if node['kind'] == 'form':
        return node
    target = node['own'].get('form')
    if target:
        for candidate in elements:
            if candidate['kind'] == 'form' and candidate['own'].get('id') == target:
                return candidate
    parent = node['parent']
    while parent is not None:
        if elements[parent]['kind'] == 'form':
            return elements[parent]
        parent = elements[parent]['parent']
    return None


def host_ok(elements, node, owner, text):
    if 'data-write' in owner['own']:
        return True
    if 'data-write-host' in owner['own']:
        return True
    parent = owner['parent']
    while parent is not None:
        if 'data-write-host' in elements[parent]['own']:
            return True
        parent = elements[parent]['parent']
    return bool(CSRF_MARK.search(text[owner['open_end']:owner['close_start']]))


def write_host_errors(path, elements, text):
    errors, matched = [], set()
    for node in elements:
        methods = [name for name in WRITE_METHODS if name in node['own']]
        if not methods:
            continue
        owner = owner_of(elements, node)
        if host_ok(elements, node, owner if owner is not None else node, text):
            continue
        key = (str(path), node['own'][methods[0]])
        if key in WRITE_HOST_EXEMPT:
            matched.add(key)
            continue
        line = text.count('\n', 0, node['open_start']) + 1
        if owner is None:
            errors.append('%s:%d: E8 %s: 写请求没有宿主表单（既无 data-write 也无法交出 CSRF）；'
                          '用 <form data-write> + {{csrfField()}} 承载，或把按钮放进已有写表单'
                          % (path, line, methods[0]))
        else:
            errors.append('%s:%d: E8 %s: 宿主表单既没带 data-write 也没有 CSRF 载荷；'
                          '补 data-write 或 name="csrf_token"（{{csrfField()}}）'
                          % (path, line, methods[0]))
    return errors, matched


def main():
    bad = 0
    if MODE == 'judge':
        for raw in sys.stdin:
            if not raw.strip():
                continue
            kind, sep, tag = raw.rstrip('\n').partition(TAB)
            errors = judge(kind, tag) if sep else [('E0', '', '缺少 kind TAB 分隔')]
            for code, name, message in errors:
                print(TAB.join((code, tag, name, message)))
            bad += len(errors)
        print('BAD' + TAB + str(bad))
        return 1 if bad else 0
    # 构建期应用物料和公共控件中的属性与内置模板使用同一判据。
    files = []
    for root_name in ('internal/templates', 'internal/builder/extensions', 'pkg/view/ui/templates', 'pkg/builder'):
        base = ROOT / root_name
        if not base.is_dir():
            print(f'扫描根不存在：{root_name}', file=sys.stderr)
            bad += 1
            continue
        files.extend(p for p in base.rglob('*')
                     if p.suffix in ('.html', '.jet') and (not MODE or MODE in str(p)))
    if not files:
        print(f'写请求属性未检查：范围 {MODE or "全部"} 没有模板', file=sys.stderr)
        bad += 1
    files.sort()
    exempt_matched = set()
    for path in files:
        try:
            text = path.read_text(encoding='utf-8-sig')
            for kind, tag in tags(text):
                for code, name, message in judge(kind, tag):
                    print(f'{path.relative_to(ROOT)}: {code} {name}: {message}', file=sys.stderr)
                    bad += 1
            # 写宿主判据要父子关系，只能按整份模板的元素树核对。
            host_errors, matched = write_host_errors(path.relative_to(ROOT), element_tree(text), text)
            exempt_matched |= matched
            for error in host_errors:
                print(error, file=sys.stderr)
            bad += len(host_errors)
        except (OSError, ValueError) as error:
            print(f'{path.relative_to(ROOT)}: 标签提取失败: {error}', file=sys.stderr)
            bad += 1
    # 白名单是台账：登记的跨文件宿主若已不再命中（改了选择器 / 换了端点 / 删除），
    # 条目必须同步清理，否则它会静默盖住下一个真缺陷。
    for key in sorted(set(WRITE_HOST_EXEMPT) - exempt_matched):
        print(f'{key[0]}: E8 白名单条目未命中 {key[1]}：跨文件宿主已不存在，请清理台账', file=sys.stderr)
        bad += 1
    # 反向登记即使没有模板违规也必须影响退出码，不能打印错误后仍返回成功。
    for error in reverse_errors():
        print(error, file=sys.stderr)
        bad += 1
    if bad:
        print(f'写请求属性门禁失败：{bad} 项；见 internal/templates/CLAUDE.md「写操作」。', file=sys.stderr)
        return 1
    print(f'写请求属性合规：扫描 {len(files)} 模板，HTMX 单执行入口、属性消费点与写宿主核对通过。')
    return 0


sys.exit(main())
PY
printf '%s\n' "$SOURCE" > "$PARSER"
python3 "$PARSER" "$ROOT" "$@"
