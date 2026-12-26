#!/usr/bin/env bash
# 模板取词统一使用请求级 t(...)、t 与 t:属性。禁止旧数据键和直接调用旧别名。
# 注释不计入调用，诊断保留原文行号。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TPL_DIR="$ROOT/internal/templates"

if [ ! -d "$TPL_DIR" ]; then
  echo "没有找到模板目录 internal/templates：目录结构变了？" >&2
  exit 2
fi

python3 - "$TPL_DIR" "$ROOT" <<'PYEOF'
import pathlib
import re
import sys

tpl_dir = pathlib.Path(sys.argv[1])
root = pathlib.Path(sys.argv[2])

# Jet 注释 {* … *}（不支持嵌套，取到第一个 *}）。
COMMENT = re.compile(r'\{\*.*?\*}', re.S)
# 模板只保留一个取词入口 t(...)：
#   - 旧 data 形态 .["t"] / .["tf"] / .["tn"] 已退役；
#   - tr(...) / tf(...) / tn(...) 也已退役，带参数时统一写 t(key, fallback, args)。
# .["tr"] 是数据字段，不在本判据内。
BAD = re.compile(r'\.\s*\[\s*"(?:t|tf|tn)"\s*\]|(?<![\w.])t[rfn]\s*\(')
PUBLIC_TPL = root / 'pkg/view/ui/templates'


def mask_comments(text):
    """把注释换成等长空白（保留换行），行号与原文一一对应。"""
    return COMMENT.sub(lambda m: re.sub(r'[^\n]', ' ', m.group(0)), text)


def line_of(text, offset):
    return text.count('\n', 0, offset) + 1


files = sorted(tpl_dir.rglob('*.html'))
if PUBLIC_TPL.is_dir():
    files += sorted(PUBLIC_TPL.rglob('*.html'))
hits = []
for path in files:
    masked = mask_comments(path.read_text(encoding='utf-8'))
    for m in BAD.finditer(masked):
        hits.append((path.relative_to(root), line_of(masked, m.start()), m.group(0)))

if hits:
    print('✗ Jet 取词形态违规 %d 处（扫描 %d 个模板）' % (len(hits), len(files)))
    for rel, no, frag in hits:
        print('  %s:%d  ←  %s' % (rel, no, frag))
        print('    原因：模板只保留一个取词入口 t(...)；')
        print('         .["t"] / .["tf"] / .["tn"] 与 tr(...) / tf(...) / tn(...) 均已退役。')
        print('    改法：无参数 t(key, fallback)；带参数使用 t(key, fallback, args)；')
        print('         标签正文用 t，属性用 t:属性名。')
    sys.exit(1)

print('✓ 取词入口只有 t（扫描 %d 个模板，0 处违规）' % len(files))
PYEOF
