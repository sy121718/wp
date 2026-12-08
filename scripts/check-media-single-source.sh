#!/usr/bin/env bash
# 媒体单一入口门禁。
#
# 为什么需要它：媒体（图片/视频/PDF/压缩包）的入库、校验、审计、配额只有一处实现 ——
# internal/module/media 的 POST /api/media/upload。一旦某个面板自己再写一个上传
# 请求，它就绕过了鉴权、类型与大小校验、审计留痕，也绕过了「媒体库去重」这层。
# 这类复发的形态很具体：编辑器富文本工具条的附件按钮曾经自建 FormData +
# XMLHttpRequest 直传（pkg/builder/editor/src/js/editor/methods/controls/text.ts
# 的旧 bindRichAttachmentUpload），界面上一切正常，只是那批文件进了别的地方。
#
# 判据（按代码形态，不按文件名）：
#   1. type="file" 的文件输入只允许出现在白名单文件里（媒体库页/面板；AI 悬浮层的聊天临时附件是
#      按设计划出的边界，不是待整改项 —— 它把图片转成 data URI 随提问直发模型，不产生媒体资源）。
#   2. /api/media/upload 这个端点字面量只允许出现在白名单文件里。
#   3. Go 侧 multipart 文件读取（.FormFile( 与 multipart.FileHeader）只允许在媒体模块内。
#   4. 反向护栏：富文本走媒体库改道后，text.ts 不得再出现 FormData / XMLHttpRequest /
#      该端点字面量（防回退）。
#
# 注释里提到端点或历史是允许的：扫描前按语言去掉注释（与 check-controls-no-htmx.sh 同口径），
# 只判真实代码。
#
# 判定面：源码与模板。构建产物目录（编辑器 bundle、UI 资产的 js 产物）不扫 ——
# 它们由源码生成，源码已判；扫产物只会让同一处违规报两遍。
#
# 用法：scripts/check-media-single-source.sh
# 退出码 0 = 通过；1 = 有违规。
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1

python3 - "$ROOT" <<'PY'
import os, re, sys

root = sys.argv[1]
os.chdir(root)

SCAN_EXT = {'.go', '.ts', '.js', '.cjs', '.mjs', '.html', '.jet', '.py', '.sql', '.json'}

# 不扫的目录（生成物 / 依赖 / 夹具）。
SKIP_DIRS = {
    '.git', '.claude', 'node_modules', 'testdata', 'workbench-contracts',
    'tmp',  # 本地调试脚本/air 产物（.gitignore 的 /tmp/，不入库，不是产品代码）
    'internal/templates/static/js/editor-app',  # 编辑器 bundle 与转译产物
    'pkg/view/ui/assets/js',                    # UI 资产 js 产物
    'pkg/builder/editor/assets/js',             # .ts 转译 overlay
}
# 测试文件不判：夹具要构造 multipart 头、要断言端点字面量，这是验证不是绕过。
SKIP_FILE = [
    re.compile(r'\.min\.js$'), re.compile(r'\.gz$'), re.compile(r'\.d\.ts$'),
    re.compile(r'_test\.go$'), re.compile(r'\.test\.(c|m)?(j|t)s$'),
]

# 白名单：路径正则 + 理由。命中即跳过该文件的判定（但仍计入扫描数）。
# 加条目必须写理由 —— 没有理由的例外就是这个门禁失效的地方。
WHITELIST = [
    (r'^internal/module/media/', '媒体模块本身：唯一的上传/替换/删除端点实现'),
    (r'^internal/templates/admin/media/media_upload\.html$', '媒体库页：文件选择入口'),
    (r'^internal/templates/static/js/ui/media_upload\.js$', '媒体库页脚本：调上传端点'),
    (r'^internal/templates/src/js/editor-app/methods/media\.ts$', '编辑器内嵌媒体库：唯一的选图/上传实现'),
    (r'^pkg/view/ui/src/js/ui/mediafield\.ts$', '后台通用媒体选择弹窗：唯一选图控件内嵌就地上传，调用 /api/media/upload 统一入口'),
    (r'^internal/templates/src/js/editor-app/host\.ts$', '宿主装配：声明 uploadURL 常量，由 methods/media.ts 使用'),
    (r'^internal/templates/workbench/layout\.html$', '媒体库面板的隐藏 file 输入（单处，由 methods/media.ts 驱动）'),
    (r'^internal/templates/partials/ai_fab\.html$', '聊天会话的临时附件，不是媒体资源：图片在前端读成 data URI 随提问直发模型，不产生可复用的媒体 id 或存储地址，按设计不入库（用户在 2026-11-27 明确这条边界）'),
    (r'^internal/templates/admin/dashboard\.html$', '概览页内联的同一个 AI 悬浮层宿主：同一份聊天临时附件，按设计不入库'),
    (r'^pkg/view/ui/src/js/ui/ai-fab\.ts$', '聊天临时附件的 data URI 读取实现（配 FileReader，不落库）：附件只存在于对话上下文，按设计不入库'),
    (r'^public/schema/tables/sys_(permission|casbin_rule)\.sql$', '权限/策略数据行：声明该入口的权限码，不是上传实现'),
    (r'^scripts/wp-import/', 'WordPress 迁移 CLI：运维工具，直接灌媒体库'),
    (r'^scripts/tests/', '门禁脚本自己的测试夹具'),
    (r'^internal/templates/static/js/ui/write-contracts\.json$', '路由契约生成物：由 Go 路由反射生成，非实现'),
    (r'^pkg/web/binding\.go$', '请求绑定底座：只把 multipart 文件头回填进 DTO 字段，不落库、不写存储；文件的入库/校验/去重仍只在 media 模块唯一端点'),
]
WHITELIST_RE = [(re.compile(p), why) for p, why in WHITELIST]

FILE_INPUT = re.compile(r'''type\s*=\s*['"]file['"]''')
MEDIA_UPLOAD_LITERAL = re.compile(r'/api/media/upload')
GO_FORMFILE = re.compile(r'\.FormFile\(')
GO_FILEHEADER = re.compile(r'multipart\.FileHeader')

# 反向护栏：文件路径 → (禁止出现, 理由)
BANDS = [
    (re.compile(r'^pkg/builder/editor/src/js/editor/methods/controls/text\.ts$'),
     re.compile(r'FormData|XMLHttpRequest|/api/media/upload'),
     '富文本附件必须走媒体库：本文件不得自建上传请求'),
]

def strip_comments(src, ext):
    if ext in ('.ts', '.js', '.cjs', '.mjs'):
        src = re.sub(r'/\*.*?\*/', '', src, flags=re.S)
        return re.sub(r'(?m)^\s*//.*$', '', src)
    if ext in ('.go', '.json'):
        src = re.sub(r'/\*.*?\*/', '', src, flags=re.S)
        return re.sub(r'(?m)^\s*//.*$', '', src)
    if ext in ('.html', '.jet'):
        src = re.sub(r'\{\*.*?\*\}', '', src, flags=re.S)
        return re.sub(r'<!--.*?-->', '', src, flags=re.S)
    if ext == '.py':
        return re.sub(r'(?m)^\s*#.*$', '', src)
    if ext == '.sql':
        return re.sub(r'(?m)^\s*--.*$', '', src)
    return src

def walk():
    for dirpath, dirnames, filenames in os.walk('.'):
        rel_dir = os.path.relpath(dirpath, '.').replace(os.sep, '/')
        if rel_dir == '.':
            rel_dir = ''
        dirnames[:] = [d for d in dirnames
                       if d not in SKIP_DIRS
                       and (rel_dir + '/' + d).lstrip('/') not in SKIP_DIRS]
        for name in filenames:
            ext = os.path.splitext(name)[1]
            if ext not in SCAN_EXT:
                continue
            if any(p.search(name) for p in SKIP_FILE):
                continue
            yield (rel_dir + '/' + name).lstrip('/'), ext

def hit_lines(src, pattern):
    out = []
    for m in pattern.finditer(src):
        out.append((src[:m.start()].count('\n') + 1, m.group(0)))
    return out

violations = []
whitelist_hits = {i: 0 for i in range(len(WHITELIST_RE))}
scanned = 0

for path, ext in walk():
    scanned += 1
    try:
        with open(path, encoding='utf-8') as fh:
            raw = fh.read()
    except UnicodeDecodeError:
        continue
    src = strip_comments(raw, ext)

    waived_by = None
    for i, (rx, why) in enumerate(WHITELIST_RE):
        if rx.search(path):
            whitelist_hits[i] += 1
            waived_by = why
            break

    if waived_by is None:
        checks = []
        if ext in ('.html', '.jet', '.js', '.ts', '.cjs', '.mjs'):
            checks.append((FILE_INPUT, '存在 type="file" 文件输入 —— 选文件必须走媒体库（openMediaPicker / 媒体库页）'))
        checks.append((MEDIA_UPLOAD_LITERAL, '直接引用了上传端点 /api/media/upload —— 上传只由媒体库实现'))
        if ext == '.go':
            checks.append((GO_FORMFILE, '自行读取 multipart 文件（.FormFile）—— 文件入库只在 internal/module/media'))
            checks.append((GO_FILEHEADER, '出现 multipart.FileHeader —— 文件入库只在 internal/module/media'))
        for rx, why in checks:
            for line, text in hit_lines(src, rx):
                violations.append((path, line, text, why))

    for path_rx, band_rx, why in BANDS:
        if not path_rx.search(path):
            continue
        for line, text in hit_lines(src, band_rx):
            violations.append((path, line, text, why))

for i, (rx, why) in enumerate(WHITELIST_RE):
    if whitelist_hits[i] == 0:
        violations.append(('scripts/check-media-single-source.sh', 0,
                           rx.pattern,
                           '白名单条目的路径没有任何文件匹配 —— 拼错会静默放行，修掉或删掉它'))

if violations:
    for path, line, text, why in violations:
        print(f'✗ {path}:{line}：{why}（命中 {text}）', file=sys.stderr)
    print(file=sys.stderr)
    print('媒体的唯一入口见 internal/templates/CLAUDE.md「媒体单一入口」一节。', file=sys.stderr)
    sys.exit(1)

print(f'✓ 媒体单一入口（扫描 {scanned} 个文件，白名单 {len(WHITELIST_RE)} 条）')
PY
