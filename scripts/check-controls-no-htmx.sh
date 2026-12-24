#!/usr/bin/env bash
# 检查实际嵌入的控件产物，包括写请求基座和合并包。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
python3 - <<'PY'
from pathlib import Path
import re
import sys

calls = re.compile(r'(?<![\w-])htmx\s*(?:\?\.|\.|\[)|\b(?:window|globalThis)\s*\[\s*["\x27]htmx["\x27]|["\x27`]htmx:[\w:-]+')
files = []
for directory in ('pkg/view/ui/assets/js/ui', 'internal/templates/static/js/ui'):
    if not Path(directory).is_dir():
        sys.exit('控件扫描根不存在：' + directory)
    files.extend(sorted(Path(directory).glob('*.js')))
if not files:
    sys.exit('未生成任何控件资产')
errors = []
for path in files:
    text = re.sub(r'/\*.*?\*/|^\s*//[^\n]*', '', path.read_text(encoding='utf-8'), flags=re.S | re.M)
    match = calls.search(text)
    if match or path.name in ('htmx.js', 'htmx.min.js'):
        errors.append(f'{path}: 控件不得依赖 HTMX')
if errors:
    sys.exit('\n'.join(errors))
print(f'已检查 {len(files)} 个控件产物，未发现 HTMX 调用和事件。')
PY
