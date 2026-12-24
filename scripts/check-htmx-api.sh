#!/usr/bin/env bash
# 保留 check-all 入口名。模板和增强脚本统一走原生协议，禁止重新引入 HTMX。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
python3 - <<'PY'
from pathlib import Path
import re
import sys

roots = ('internal/templates', 'internal/builder/extensions', 'pkg/view/ui/templates',
         'pkg/view/ui/src', 'pkg/builder')
for root in roots:
    if not Path(root).is_dir():
        sys.exit('扫描根不存在：' + root)

# 只识别声明和实际 API，不把拒绝 hx-* 的属性前缀、正则和选择器当作请求。
attribute = r'(?:data-)?hx-[a-z][\w:.-]*'
markup = re.compile(r'(?:\s|\}\}):?' + attribute + r'(?=[\s=/>]|\{\{)', re.I)
vendor = re.compile(r'(?<![\w-])htmx(?:\.org\b|(?:\.min)?\.js\b|@[\d.]+)', re.I)
script = re.compile(
    r'(?<![\w-])htmx\s*(?:\?\.|\.|\[)|\b(?:window|globalThis)\s*(?:\.\s*htmx\b|\[\s*["\x27]htmx["\x27])'
    r'|["\x27`]htmx:[\w:-]+|\b(?:setAttribute|toggleAttribute)\s*\(\s*["\x27`]' + attribute +
    r'|\b(?:import|require|from)\s*\(?\s*["\x27]htmx["\x27]', re.I)
comments = re.compile(r'\{\*.*?\*\}|<!--.*?-->', re.S)
js_comments = re.compile(r'/\*.*?\*/|^\s*//[^\n]*', re.S | re.M)
def blank(match):
    return '\n' * match.group().count('\n')

errors = []
def scan(path, text, pattern):
    for match in pattern.finditer(text):
        line = text.count('\n', 0, match.start()) + 1
        errors.append(f'{path}:{line}: 禁止重新引入 HTMX：{match.group().strip()}')

for directory in ('pkg/view/ui/assets', 'internal/templates/static'):
    for path in Path(directory).rglob('*.js'):
        if vendor.fullmatch(path.name):
            errors.append(f'{path}: 禁止重新打包 HTMX')

count = 0
for root in roots:
    for path in sorted(Path(root).rglob('*')):
        if path.suffix not in ('.html', '.jet', '.ts', '.js') or not path.is_file():
            continue
        if path.suffix == '.js' and ('assets' in path.parts or 'static' in path.parts or 'testdata' in path.parts):
            continue
        count += 1
        text = path.read_text(encoding='utf-8')
        if path.suffix in ('.html', '.jet'):
            text = comments.sub(blank, text)
        else:
            text = js_comments.sub(blank, text)
        scan(path, text, vendor)
        scan(path, text, markup)
        scan(path, text, script)
if errors:
    sys.exit('\n'.join(errors))
print(f'已检查 {count} 个模板和脚本，未发现 HTMX 依赖。')
PY
