#!/usr/bin/env bash
# 后台抽屉和局部读取声明，以及原生 POST 和 HTMX 写请求的属性契约。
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
BASE = ROOT / 'pkg/view/ui/assets/js/ui/request.js'
FLAGS = {'data-write-snapshot', 'data-write-auto', 'data-write-reload', 'data-write-status', 'data-write-host'}
# result 是 Jet 结果区钩子。
HOOKS = {'data-write-result'}
VALUES = {'data-write-feedback', 'data-write-sync', 'data-write-include', 'data-write-regions', 'data-write-oob', 'data-write-target', 'data-write-swap', 'data-write-nav', 'data-write-next', 'data-write-close', 'data-write-builder', 'data-write-session'}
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
    # Jet 条件紧贴裸属性时仍是同一个 HTML 开始标签。
    body = re.sub(r'(?<=\w)(?=\{\{(?:if\s|end\}\}|else\}\}))', ' ', body)
    return [(m.group(1).lower(), next((v for v in m.groups()[1:] if v is not None), None))
            for m in ATTR.finditer(body)]


# 静态检查后台局部读取的唯一发起方与目标。访客模板独立按自己的交互协议检查。
READ_PROPS = {'src', 'trigger', 'target', 'swap', 'interval', 'include', 'select', 'search', 'delay'}


def read_errors(kind, attrs, admin):
    names = [name.lstrip(':') for name, _ in attrs]
    own = {name.lstrip(':'): (value or '').strip() for name, value in attrs}
    if kind == 'x-widget':
        return [('E10', kind, '请在 div 上声明 x-widget')]
    widget = 'x-widget' in names
    if widget and (kind != 'div' or attrs.count(('x-widget', None)) != 1 or names.count('x-widget') != 1
                   or names.count('src') != 1 or any(name.startswith('data-read-') for name in names)):
        return [('E10', 'x-widget', 'div 只声明一次裸 x-widget 和唯一 src，不能混用 data-read-*')]
    prefix = '' if widget else 'data-read-'
    if admin and ('hx-get' in names or 'data-hx-get' in names):
        return [('E10', 'hx-get', '后台局部读取请使用 data-read-target 和原生地址')]
    if not widget and not any(name.startswith(prefix) for name in names):
        return []
    errors = []
    if any(name.startswith(('hx-', 'data-hx-')) for name in names) or 'data-write' in own:
        errors.append(('E10', 'data-read-target', '局部读取不能同时挂载其他传输协议'))
    for name in names:
        if name.startswith('data-read-') and (name[10:] not in READ_PROPS or names.count(name) > 1):
            errors.append(('E10', name, '未知或重复的局部读取属性'))
    def literal(key):
        value = own.get(prefix + key, '')
        return None if '{{' in value or any(name == ':' + prefix + key for name, _ in attrs) else value
    key = prefix + 'src'
    if kind == 'form':
        if own.get('method', '').lower() != 'get' or key in own:
            errors.append(('E10', key, '读取表单只声明 method="get" 和 action'))
        key = 'action'
    elif kind == 'a' and key not in own:
        key = 'href'
    value = own.get(key, '')
    if not value or (not any(k == ':' + key for k, _ in attrs) and not value.startswith('{{') and not re.match(r'^/(?![/\\])', value)):
        errors.append(('E10', key, '局部读取需要本站地址'))
    if not widget and literal('target') is not None and not re.fullmatch(r'this|#[^\s#]+', literal('target')):
        errors.append(('E10', 'data-read-target', '读取目标仅支持 this 或 #id'))
    if (not widget or 'swap' in own) and literal('swap') not in (None, 'innerHTML', 'outerHTML'):
        errors.append(('E10', prefix + 'swap', '交换方式仅支持 innerHTML、outerHTML、delete 或 morph'))
    trigger = literal('trigger')
    if widget:
        if trigger not in (None, '', 'load', 'tab', 'intersect') or 'interval' in own:
            errors.append(('E10', 'trigger', 'x-widget 仅支持 load、tab、intersect，不接受轮询间隔'))
    elif trigger not in (None, '', 'load', 'tab', 'intersect', 'poll') or (trigger == 'poll' and prefix + 'interval' not in own):
        errors.append(('E10', prefix + 'trigger', '使用 load、tab、intersect 或指定间隔的 poll'))
    for prop in ('interval', 'delay'):
        if prefix + prop in own and literal(prop) is not None and not re.fullmatch('[1-9][0-9]*', literal(prop)):
            errors.append(('E10', prefix + prop, '时间需要正整数毫秒'))
    selectors = ('include', 'includesel', 'include-sel') if widget else ('include', 'select', 'search')
    for prop in selectors:
        if prefix + prop in own and literal(prop) is not None and not re.fullmatch(r'#[^\s#]+', literal(prop)):
            errors.append(('E10', prefix + prop, '仅支持 #id'))
    return errors


def mutex_branches(kind, tag):
    """解析开标签顶层 {{if ...}}..{{else if ...}}..{{end}} 互斥分支里出现的属性名列表。"""
    body = tag[1 + len(kind):].removesuffix('>').removesuffix('/')
    body = re.sub(r'(?<=\w)(?=\{\{(?:if\s|end\}\}|else\b))', ' ', body)
    groups, depth, cur, in_if, pos = [], 0, [], False, 0
    while pos < len(body):
        start = body.find('{{', pos)
        if start < 0:
            if in_if and depth == 1:
                cur.extend(m.group(1).lower() for m in ATTR.finditer(body[pos:]))
            break
        seg = body[pos:start]
        if in_if and depth == 1:
            cur.extend(m.group(1).lower() for m in ATTR.finditer(seg))
        end = body.find('}}', start + 2)
        if end < 0:
            break
        ctrl = body[start + 2:end].strip()
        if ctrl.startswith('if ') or ctrl.startswith('if('):
            depth += 1
            if depth == 1:
                in_if, cur, branch_list = True, [], []
                groups.append(branch_list)
        elif (ctrl == 'else' or ctrl.startswith('else ')) and depth == 1 and in_if:
            groups[-1].append(set(cur))
            cur = []
        elif ctrl == 'end' and depth > 0:
            if depth == 1 and in_if:
                groups[-1].append(set(cur))
                in_if, cur = False, []
            depth -= 1
        pos = end + 2
    return groups


def judge(kind, tag, admin=False):
    attrs = attrs_of(kind, tag)
    own = {}
    errors = read_errors(kind, attrs, admin)
    for directive, host in (('x-csrf', 'input'), ('x-row-check', 'td')):
        flags = [(key, value) for key, value in attrs if key.lstrip(':') == directive]
        if kind == directive or flags and (kind != host or flags != [(directive, None)]):
            errors.append(('E8', directive, f'{directive} 必须是 {host} 上的裸指令'))
    for name, value in attrs:
        own.setdefault(name, value)
        if admin and name.lstrip(':').startswith(('hx-', 'data-hx-')):
            errors.append(('E2', name, '后台和工作台采用原生表单和局部读取，不再装载 HTMX'))
        if name in REMOVED:
            errors.append(('E1', name, '已删除；使用原生控件字段、HTMX 与 Jet HTML'))
        elif name.startswith('data-write-') and name not in FLAGS | HOOKS | VALUES:
            errors.append(('E4', name, '未登记的写属性'))
        elif name in FLAGS | HOOKS and value is not None:
            errors.append(('E5a', name, '行为开关与结果钩子必须写成裸属性'))
        elif name in VALUES and not (value or '').strip():
            errors.append(('E4', name, '必须声明非空值'))
        if name == ':data-write-feedback' or (name == 'data-write-feedback' and value not in ('toast', 'inline', 'silent')):
            errors.append(('E4', name, '操作成功提示仅支持 toast、inline 或 silent'))
        if name == 'data-write-session' and value != 'visitor':
            errors.append(('E4', name, '访客会话必须显式声明 visitor；后台不声明此属性'))
        if name == 'data-json-type' or (name == 'hx-ext' and 'form-json' in re.split(r'[,\s]+', value or '')):
            errors.append(('E7', name, '旧 form-json 字段整形已退役；复杂对象使用明确 JSON 输入'))
    # 原生写表单与提交按钮上的动态地址和静态地址属于同一属性。
    for name in ('action', 'formaction'):
        if ':' + name not in own:
            continue
        expression = (own[':' + name] or '').strip()
        if name in own or not expression or sum(k == ':' + name for k, _ in attrs) != 1:
            errors.append(('E2', name, '提交地址必须唯一且非空'))
        literal = re.fullmatch(r'"([^"]*)"', expression)
        own[name] = literal[1] if literal else '{{' + expression + '}}'
    if kind == 'form' and {'x-write', 'x-drawer', 'x-action'} & own.keys():
        # x-action 要求显式 POST，其余两个公共表单允许省略方法。
        if ':method' in own:
            errors.append(('E2', 'method', '公共写表单的方法固定为 POST'))
        if 'x-action' not in own:
            own.setdefault('method', 'post')
        else:
            if ':swap' in own or 't:swap' in own or '{{' in (own.get('swap') or ''):
                errors.append(('E2', 'swap', '行操作需要静态交换方式'))
            if own.get('swap', 'innerHTML') != 'innerHTML' and ':target' not in own and own.get('target', 'result') == 'result':
                errors.append(('E2', 'target', '替换或移除节点需要明确指定 this 或 #id'))
        own['data-write'] = None
        for prop, default in (('action', ''), ('target', 'result'), ('swap', 'innerHTML')):
            key = prop if prop == 'action' else 'data-write-' + prop
            value = '{{dynamic}}' if own.get(':' + prop) else own.get(prop, default)
            own.setdefault(key, value)
    if 'x-csrf' in own and own.get('type') != 'hidden':
        errors.append(('E8', 'x-csrf', 'CSRF 控件必须显式使用 type="hidden"'))
    if kind == 'x-row-check-for' or any(name.lstrip(':') == 'x-row-check-for' for name in own):
        errors.append(('E8', 'x-row-check-for', '外部表单行勾选使用 td 上的 x-row-check 和 form 属性'))
    # 远程入口与抽屉内的步骤均由同一原生控件处理，不能再交给 HTMX。
    if {'data-drawer-open', 'data-drawer-src', ':data-drawer-src', 'data-drawer-step', 'x-drawer-trigger'} & own.keys():
        names = [name.lstrip(':') for name, _ in attrs]
        if any(name.startswith(('hx-', 'data-hx-')) for name in names):
            errors.append(('E9', 'data-drawer-open', '抽屉入口不能同时声明 HTMX 请求或交换'))
        local = own.get('data-drawer-open') or ''
        if local:
            if not local.startswith('#') or 'data-drawer-src' in names or 'x-drawer-trigger' in names:
                errors.append(('E9', 'data-drawer-open', '本地抽屉仅声明 #模板，不可同时指定远程地址'))
        else:
            if 'data-drawer-step' in own:
                key = 'action'
                if kind != 'form' or (own.get('method') or '').lower() != 'get':
                    errors.append(('E9', key, '抽屉步骤表单需要 method="get"'))
            else:
                key = 'src' if 'x-drawer-trigger' in own else 'data-drawer-src'
            value = (own.get(key) or own.get(':' + key) or '').strip()
            if names.count(key) != 1 or not value or (key != 'data-drawer-src' and 'data-drawer-src' in names):
                errors.append(('E9', key, '抽屉必须声明唯一的请求地址'))
            elif ':' + key not in own and not value.startswith('{{') and not re.match(r'^/(?![/\\])', value):
                errors.append(('E9', key, '抽屉只接受本站路径'))
    if 'data-write-oob' in own:
        if not own.get('id') or own.get('data-write-oob') not in ('innerHTML', 'outerHTML'):
            errors.append(('E2', 'data-write-oob', '附加区域需要 id 与 innerHTML 或 outerHTML'))
    # 后台原生表单的默认组合与 Jet 展开一致。只补全整组，按钮和访客表单保持显式。
    if (admin and kind == 'form' and 'data-write' in own and
            not {'data-write-target', 'data-write-swap'}.intersection(own)):
        own['data-write-target'] = 'result'
        own['data-write-swap'] = 'innerHTML'
    if 'data-write-auto' in own and (kind != 'form' or 'data-write-target' not in own):
        errors.append(('E2', 'data-write-auto', '自动提交只适用于有目标的原生写表单'))
    for key in ('data-write-include', 'data-write-regions'):
        if key not in own:
            continue
        value = own[key] or ''
        if key == 'data-write-regions' and '{{' in value:
            continue
        pattern = r'[A-Za-z][\w-]*' + (r'(?::[A-Za-z][\w-]*)?' if key == 'data-write-include' else '')
        tokens = value.split()
        if len(tokens) != len(set(tokens)) or not all(re.fullmatch(pattern, token) for token in tokens):
            errors.append(('E2', key, '用空格分隔表单或区域 id，仅附加表单可用 id:字段'))
    methods = [name for name in WRITE_METHODS if name in own]
    override = kind in ('button', 'input') and 'formaction' in own
    native = kind == 'form' and ('data-write-target' in own or 'data-write-swap' in own)
    if not native and not override and (kind not in ('form', 'button') or 'data-write' not in own):
        return errors
    if native or override:
        if any(name.lstrip(':').startswith(('hx-', 'data-hx-')) for name in own):
            errors.append(('E2', 'action', '原生写表单不声明 HTMX 属性'))
        if override:
            action = own.get('formaction') or ''
            if ((own.get('type') or '').lower() != 'submit' or (own.get('formmethod', 'post') or '').lower() != 'post' or 'formenctype' in own
                    or not (action.startswith('{{') or re.match(r'^/(?![/\\])', action))):
                errors.append(('E2', 'formaction', '独立动作只用 submit 提交到本站地址'))
        elif 'data-write' not in own or (own.get('method') or '').lower() != 'post' or not own.get('action'):
            errors.append(('E2', 'action', '原生写表单需要 POST 和显式 action'))
        for name in ('data-write-target', 'data-write-swap'):
            if not (own.get(name) or '').strip():
                errors.append(('E2', name, '原生写表单需要目标和交换方式'))
        names = [name for name, _ in attrs]
        groups = mutex_branches(kind, tag)
        for name in ('action', 'formaction', 'method', 'data-write-target', 'data-write-swap', 'data-write-include', 'data-write-regions', 'data-write-sync', 'data-write-snapshot', 'data-write-feedback'):
            count = names.count(name)
            if count > 1:
                # 互斥 {{if}}..{{else if}}..{{end}} 内各分支至多输出一次的有限静态值不视作重复。
                in_mutex = sum(1 for branches in groups for br in branches if name in br)
                mutex_group_hits = sum(1 for branches in groups if any(name in br for br in branches))
                if not (mutex_group_hits == 1 and count == in_mutex and len([br for branches in groups for br in branches if name in br]) == count):
                    errors.append(('E2', name, '原生写表单属性重复'))
        target = own.get('data-write-target') or ''
        swap = own.get('data-write-swap') or ''
        if '{{' not in target and not re.fullmatch(r'result|this|#[^\s#]+', target):
            errors.append(('E2', 'data-write-target', '目标仅支持 result、this 或 #id'))
        if 'data-write-sync' in own and own['data-write-sync'] != 'replace':
            errors.append(('E2', 'data-write-sync', '请求同步策略仅支持 replace'))
        if '{{' not in swap and swap not in ('innerHTML', 'outerHTML', 'delete', 'morph'):
            errors.append(('E2', 'data-write-swap', '交换方式仅支持 innerHTML、outerHTML、delete 或 morph'))
        methods = ['formaction' if override else 'action']
    elif kind == 'form':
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
        # 动态值运行期由固定常量生成（form 的 SubmitPath）或经 request 同源检查，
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
        native = BASE.with_name('native-form' + BASE.suffix)
        if native.is_file():
            source += native.read_text(encoding='utf-8')
        for name in sorted(FLAGS | VALUES | {'data-write'}):
            literal = re.escape(name) + '|' + re.escape('[' + name + ']')
            if not re.search(r'''['"](?:''' + literal + r''')['"]''', source) and '[' + name + ']' not in source:
                errors.append('登记属性在 request 中没有消费点: ' + name)
    return errors


# ---------------------------------------------------------------------------
# 写宿主判据（E8）：写请求必须有能交出 CSRF 的宿主。
#
# 单标签判据（judge）看不到父子关系，因此「页面里裸写 <button hx-post>」能溜过去 ——
# dataforseo / google 的「测试连通性」就是这样返回 403 的：按钮既不在表单里，也没有
# CSRF 载荷，写基座（request 的 write-base）拿不到 token 就不设 X-CSRF-Token，
# 服务端 CSRF 中间件直接拒绝。这里按整份模板的元素树核对宿主，三种合法形态：
#   1) 宿主表单带 data-write（写基座据此装配 CSRF、错误区与生命周期）；
#   2) 宿主表单自带 CSRF 载荷（name="csrf_token" 字段 / csrfField() / ["csrf_token"]），
#      即 AGENTS.md 说的「Jet 原生 form + HTMX」普通提交，token 随请求体带出；
#   3) 宿主表单位于 [data-write-host] 容器内（容器提供错误区与就绪通知）；
#   4) 元素自身带 data-write（写基座的宿主解析是「表单 → elt.form → 最近表单 → 自己」，
#      独立端点按钮就落在这一档，CSRF 取自页面 meta[name=csrf-token]）。
VOID = {'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
        'link', 'meta', 'param', 'source', 'track', 'wbr'}
CLOSE_TAG = re.compile(r'</\s*([a-z][a-z0-9:-]*)\s*>', re.I)
CSRF_MARK = re.compile(r'name\s*=\s*["\']csrf_token["\']|csrfField\s*\(|\[\s*["\']csrf_token["\']\s*\]')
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
    for field in elements:
        if (field['kind'] == 'input' and 'x-csrf' in field['own'] and field['own'].get('type') == 'hidden'
                and owner_of(elements, field) is owner):
            return True
    return bool(CSRF_MARK.search(text[owner['open_end']:owner['close_start']]))


def write_host_errors(path, elements, text):
    errors = []
    for node in elements:
        methods = [name for name in WRITE_METHODS if name in node['own']]
        if not methods:
            continue
        owner = owner_of(elements, node)
        if host_ok(elements, node, owner if owner is not None else node, text):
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
    return errors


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
                     if p.suffix == '.html' and (not MODE or MODE in str(p)))
    if not files:
        print(f'写请求属性未检查：范围 {MODE or "全部"} 没有模板', file=sys.stderr)
        bad += 1
    files.sort()
    for path in files:
        try:
            text = path.read_text(encoding='utf-8-sig')
            relative = path.relative_to(ROOT).as_posix()
            admin = relative.startswith(('internal/templates/admin/', 'pkg/view/ui/templates/admin/',
                                         'internal/templates/workbench/', 'internal/templates/fragments/',
                                         'pkg/builder/editor/templates/'))
            for kind, tag in tags(text):
                for code, name, message in judge(kind, tag, admin):
                    print(f'{path.relative_to(ROOT)}: {code} {name}: {message}', file=sys.stderr)
                    bad += 1
            # 写宿主判据要父子关系，只能按整份模板的元素树核对。
            host_errors = write_host_errors(path.relative_to(ROOT), element_tree(text), text)
            for error in host_errors:
                print(error, file=sys.stderr)
            bad += len(host_errors)
        except (OSError, ValueError) as error:
            print(f'{path.relative_to(ROOT)}: 标签提取失败: {error}', file=sys.stderr)
            bad += 1
    # 反向登记即使没有模板违规也必须影响退出码，不能打印错误后仍返回成功。
    for error in reverse_errors():
        print(error, file=sys.stderr)
        bad += 1
    if bad:
        print(f'写请求属性门禁失败：{bad} 项；见 internal/templates/CLAUDE.md「写操作」。', file=sys.stderr)
        return 1
    print(f'写请求属性合规：扫描 {len(files)} 模板，抽屉与局部读取、写表单执行入口、属性消费点和宿主核对通过。')
    return 0


sys.exit(main())
PY
printf '%s\n' "$SOURCE" > "$PARSER"
python3 "$PARSER" "$ROOT" "$@"
