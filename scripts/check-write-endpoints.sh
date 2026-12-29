#!/usr/bin/env bash
# 原生表单与 HTMX 写端点按 METHOD+PATH 与真实路由精确对账，不按 /api 过滤或用动态前缀放行。
# 缺路由/数据库、动态路径与空扫描范围均报未检查并返回非零；可传模板相对路径前缀。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

routes_file="$(mktemp)" || exit 1
trap 'rm -f "$routes_file"' EXIT
if ! WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test ./internal/routers/ -run '^TestDumpRoutesForAudit$' -count=1 -v > "$routes_file" 2>&1; then
  printf '端点存在性未检查：真实路由装配失败；检查数据库与审计配置。\n' >&2
  exit 1
fi

python3 - "$routes_file" "${1:-}" <<'PY'
import re
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit

from scripts.write_actions import expand_bound_actions, query_endpoint, rendered_preview_forms

methods = ('POST', 'PUT', 'PATCH', 'DELETE')
routes = set()
named = {}
for line in Path(sys.argv[1]).read_text(encoding='utf-8').splitlines():
    parts = line.split()
    if len(parts) == 2 and parts[0] in methods and parts[1].startswith('/'):
        routes.add(tuple(parts))
    elif len(parts) == 4 and parts[0] == 'NAMED' and parts[1] in methods:
        named[(parts[1], parts[3])] = parts[2]
if not routes:
    sys.exit('端点存在性未检查：没有获得真实写路由表。')

# 只展开能确定完整路径的几种写法。查询参数允许动态值，路径不能靠前缀推断。
jet = re.compile(r'\{\{.*?\}\}', re.S)
branch = re.compile(r'\{\{\s*if\s+[^{}]+\}\}\s*([^{}\s]+)\s*\{\{\s*else\s*\}\}\s*([^{}\s]+)\s*\{\{\s*end\s*\}\}')
literal = r'"([^"\\{}]+)"'
arg = r'(?:[\w.]+|\([\w.]+(?:\s*\?\?\s*"")?\))'


def endpoints(method, value):
    match = branch.search(value)
    if match:
        return [value[:match.start()] + choice + value[match.end():] for choice in match.groups()]
    # 表达式必须独占属性值，不允许在已知端点后再拼动态路径。
    match = re.fullmatch(r'\{\{\s*([^{}]+?)\s*\}\}', value, re.S)
    if not match:
        return [value]
    expr = match[1]
    safe = re.fullmatch(r'safeURL\(\s*(.*?)\s*\)', expr, re.S)
    if safe:
        expr = safe[1]
    path = query_endpoint(expr)
    if path:
        return [path]
    name = re.fullmatch(r'route\(\s*"([\w.-]+)"(?:\s*,\s*(?:"[^"\\]*"|[\w.]+))*\s*\)', expr)
    if name:
        return [named.get((method, name[1]), value)]
    fixed = re.fullmatch(literal, expr)
    if fixed:
        return [fixed[1]]
    choice = re.fullmatch(r'[\w.]+\s*\?\s*' + literal + r'\s*:\s*' + literal, expr)
    if choice:
        return list(choice.groups())
    formatted = re.fullmatch(r'sprintf\(\s*' + literal + r'(?:\s*,\s*' + arg + r')+\s*\)', expr)
    if formatted and '?' in formatted[1] and '%' not in formatted[1].split('?', 1)[0]:
        return [formatted[1]]
    return [value]


found = {}


class EndpointParser(HTMLParser):
    def scan(self, source):
        # 先保护 Jet 内的引号和 >，避免 HTMLParser 将同一属性拆成多个。
        self.expressions = {}

        def protect(match):
            key = f'__JET_{len(self.expressions)}__'
            self.expressions[key] = match[0]
            return key

        self.feed(jet.sub(protect, source))
        self.close()

    def record(self, method, raw):
        value = re.sub(r'__JET_\d+__', lambda m: self.expressions.get(m[0], m[0]), raw or '')
        for endpoint in endpoints(method, value):
            found.setdefault((method, endpoint), set()).add(current)

    def handle_starttag(self, tag, pairs):
        attrs = dict(pairs)
        for method in methods:
            key = 'hx-' + method.lower()
            if key in attrs:
                self.record(method, attrs[key])
        if tag in ('button', 'input') and 'formaction' in attrs:
            self.record((attrs.get('formmethod') or 'post').upper(), attrs['formaction'])
        if tag == 'form' and {'x-write', 'x-drawer', 'x-action'} & attrs.keys():
            self.record('POST', attrs.get('action'))
        elif tag == 'form' and 'data-write' in attrs and (attrs.get('method') or '').lower() == 'post':
            if ':action' in attrs:
                self.record('POST', '{{' + (attrs[':action'] or '') + '}}')
            elif 'action' in attrs or not any('hx-' + m.lower() in attrs for m in methods):
                self.record('POST', attrs.get('action'))


roots = [Path('internal/templates'), Path('internal/builder/extensions')]
for root in roots:
    if not root.is_dir():
        sys.exit(f'端点存在性未检查：扫描根不存在 {root}')
for path in sorted(path for root in roots for path in root.rglob('*')):
    if path.suffix != '.html':
        continue
    current = str(path)
    if not (current.startswith(sys.argv[2]) or current.removeprefix('internal/templates/').startswith(sys.argv[2])):
        continue
    # testdata/ 是浏览器/组件测试的夹具页（假端点 POST /write/form 之类），
    # 不是产品界面，不该要求它在真实路由表里注册。
    if 'testdata/' in current or current.startswith('testdata'):
        continue
    source = path.read_text(encoding='utf-8')
    source = re.sub(r'\{\*.*?\*\}', '', source, flags=re.S)
    # 地址变量和条件分支与字段门禁共用，保留 route()/sprintf() 原式交给本次真实路由表。
    EndpointParser().scan(expand_bound_actions(rendered_preview_forms(current, source), lambda expr: '{{' + expr + '}}'))

if not found:
    sys.exit('没有写端点，端点存在性未验证；检查模板范围。')

violations = 0
for (method, url), files in sorted(found.items()):
    where = ', '.join(sorted(files))
    try:
        # 先屏蔽未知表达式，不能把 Jet 三元条件中的 ? 当成查询串起点。
        parsed = urlsplit(jet.sub('__JET_DYNAMIC__', url))
        static = (url.startswith('/') and not url.startswith('//')
                  and parsed.path.startswith('/') and not parsed.netloc and not parsed.scheme
                  and '__JET_DYNAMIC__' not in parsed.path and '\\' not in url)
    except ValueError:
        static = False
    if not static:
        print(f'{where}：未检查动态或非本站端点 {method} {url}；不使用前缀匹配', file=sys.stderr)
        violations += 1
    elif (method, parsed.path) not in routes:
        print(f'{where}：写端点 {method} {parsed.path} 没有注册（方法与路径均须匹配）', file=sys.stderr)
        violations += 1

if violations:
    sys.exit(1)
print(f'写端点精确对账通过：{len(found)} 个端点 / {len(routes)} 条真实写路由。')
PY
