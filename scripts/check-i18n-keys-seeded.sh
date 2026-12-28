#!/usr/bin/env bash
# 按真实取词调用检查扁平短 key；禁止旧点分与动态拼接。
# 词条台账只认 public/lang/{zh-CN,en-US}/<module>.json（go:embed 进 pkg/i18n）；
# 结构快照不再承载词条，注释、ConditionSQL 与迁移旧新映射都不当 seed。
# 静态扫描不代替 PG 终态验证；运营译文、额外语言与恢复默认由真实库测试验证。
# 缺任一基础语言均失败；
# 运行期事实另列来源。新增的未知表达式、缺词、拼键均阻止通过。
set -euo pipefail

ROOT="${GOWP_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
INTERNAL="$ROOT/internal"
PKG_BUILDER="$ROOT/pkg/builder"
UI_TEMPLATES="$ROOT/pkg/view/ui/templates"
PUBLIC="$ROOT/public"
LIST_FILE="${I18N_KEYS_LIST:-/tmp/i18n-keys-missing.txt}"
UNPAIRED_FILE="${I18N_KEYS_UNPAIRED:-/tmp/i18n-keys-unpaired.txt}"

for d in "$INTERNAL" "$PUBLIC"; do
  if [ ! -d "$d" ]; then
    echo "找不到目录：$d（可用 GOWP_ROOT 指向仓库根）" >&2
    exit 2
  fi
done

SCAN_DIRS="internal"
if [ -d "$PKG_BUILDER" ]; then
  SCAN_DIRS="internal, pkg/builder"
fi
if [ -d "$UI_TEMPLATES" ]; then
  SCAN_DIRS="$SCAN_DIRS, pkg/view/ui/templates"
fi
echo "扫描词条目录：$SCAN_DIRS（词条目录：public/lang）"

COUNTS=$(python3 - "$INTERNAL" "$PKG_BUILDER" "$UI_TEMPLATES" "$PUBLIC" "$LIST_FILE" "$UNPAIRED_FILE" <<'PYEOF'
import json, os, re, sys

internal, pkg_builder, ui_templates, public, out_path, unpaired_path = sys.argv[1:]

FLAT = re.compile(r'^[A-Za-z][A-Za-z0-9]{0,14}$')
CALL = re.compile(r"(?<![\w])(?:t|tr|tf|tn)\s*\(|\[\s*[\"'](?:t|tr|tf|tn)[\"']\s*\]\s*\(")
LITERAL = re.compile(r"\s*([\"'`])((?:\\.|(?!\1).)*)\1\s*(?=,|\))", re.S)
PAIR = {'zh-CN', 'en-US'}

def source_without_comments(src):
    # 保留字符串中的 URL、SQL 与中文，避免把字面量中的注释符误删。
    token = re.compile(r'''("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`[^`]*`)|\{\*.*?\*\}|<!--.*?-->|/\*.*?\*/|//[^\n]*''', re.S)
    return token.sub(lambda m: m.group(1) or '\n' * m.group(0).count('\n'), src)

def walk(root, exts):
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in ('.git', 'node_modules', 'vendor')]
        for fn in filenames:
            if fn.endswith(exts):
                yield os.path.join(dirpath, fn)

def first_argument(src, start):
    """截取取词调用的第一个实参及其边界。

    只看到第一个实参结束（同层的 , 或 )）为止，按括号配对跳过嵌套调用。
    旧做法取「到下一个换行」再找 +，会把取词结果参与外层拼接（如
    `tr(k) + x`、多行函数调用的后续参数）误判成「key 是拼出来的」。
    """
    depth = 0
    quote = ''
    escaped = False
    for i in range(start, len(src)):
        ch = src[i]
        if quote:
            if escaped:
                escaped = False
            elif ch == '\\' and quote != '`':
                escaped = True
            elif ch == quote:
                quote = ''
            continue
        if ch in '"\'`':
            quote = ch
        elif ch in '([{':
            depth += 1
        elif ch in ')]}':
            if depth == 0:
                return src[start:i].strip()
            depth -= 1
        elif ch == ',' and depth == 0:
            return src[start:i].strip()
    return ''

# 从消费者表达式区分有限映射、运行期消息和业务名称。字段选择只能是静态路径，
# 自定义库存名称由工程在数据库里维护，不能把运行时可能出现的值当成出厂词条。
fields = r'TitleKey|LabelKey|StatusKey|EntityKey|PlaceholderKey|HintKey|ErrorKey|ErrKey|NoteKey|LangStatusKey|FailedStageKey|StageKey|SuffixKey|LastActionKey|EntityTypeKey|LockHintKey|LastFieldKey|ActionKey|FieldKey|EmptyKey|SuccessKey|PendingHintKey|TypeKey|LastOrderStatusKey|MembershipNoticeKey'
fact_path = re.compile(r'(?:\w+(?:\[\w+\])?)?(?:\.\w+(?:\[\w+\])?)*\.(' + fields + r'|Key)')
def fact_source(relative, src, arg, rest):
    if relative.endswith('.go'):
        if arg == 'key' and re.match(r',\s*(?:RunText|DeliveryErr)Fallback\(key\)', rest):
            return '历史消息载荷'
        if arg == 'it.Key' and 'range editorBridgeTexts' in src:
            return '编辑器桥词表'
        return ''
    if not relative.endswith('.html'):
        return ''
    if re.fullmatch(r'slot(?:Kind)?Key\([.\w]+\)', arg):
        return '槽位映射'
    if arg == 'labelKey' and re.search(r'\bblock\s+\w+\([^)]*\blabelKey\b', src):
        return '块参数标签'
    if relative.startswith('internal/templates/admin/inventory/'):
        base, _, field = arg.rpartition('.')
        # 只有原因字典项或流水的原因字段可以把名称当成词条。仓库和商品名称是原文。
        if field == 'ReasonName' and re.match(r',\s*' + re.escape(base) + r'\.ReasonCode\b', rest):
            return '库存原因（含运营名称）'
        if field == 'Name' and re.fullmatch(r'\w+', base):
            var = re.escape(base)
            records = (r'\b' + var + r'\s+(?:in|:=)\s+\.(?:Adjust)?Reasons\b')
            if re.search(records, src) and re.match(r',\s*' + var + r'\.Code\b', rest):
                return '库存原因（含运营名称）'
            if 'inventory/reason/update' in src and re.search(r'\b' + var + r'\s*:=\s*\.Row\b', src) and re.match(r',\s*""\s*\)', rest):
                return '库存原因（含运营名称）'
    if re.fullmatch(r'\w+\.RuleID', arg) and relative.startswith('internal/templates/admin/traffic/'):
        return '抓取规则'
    if re.fullmatch(r'\w+\.Help', arg) and relative.startswith('internal/templates/admin/payment/'):
        return '支付驱动说明'
    if re.fullmatch(r'\w+\.Label', arg) and 'block correctionDrawer(' in src:
        return '单据更正字段'
    if re.fullmatch(r'\w+\.PauseReason', arg) and relative.startswith('internal/templates/admin/mail/'):
        return '账号暂停原因'
    m = fact_path.fullmatch(arg)
    if not m:
        return ''
    if m[1] == 'Key':
        # 通用 Key 同时可能是业务标识，只认明确的回退文案或共享消息出口。
        if re.match(r',\s*' + re.escape(arg[:-3]) + r'Fallback\b', rest):
            return '具名文案事实'
        if arg == '.Key' and re.match(r',\s*t\(\s*"uiOpSuccess"', rest):
            return '操作回执'
        if arg.endswith('.Reason.Key') and re.match(r',\s*t\(\s*"wbStError"', rest):
            return '操作回执'
        return ''
    return '字段事实 ' + m[1]

def dynamic(relative, src, call, arg, source):
    line = 1 + src.count('\n', 0, call.start())
    ref = f'{relative}:{line}: {arg}'
    if '+' in arg:
        invalid.append(ref + ': 动态拼接取词 key')
    elif source:
        facts.append(source + '\t' + ref)
        return
    else:
        invalid.append(ref + ': 未知动态取词来源，请使用完整字面量或补充生产者检查')
    unresolved.append(ref)

# 只收真实调用及声明；权限码和写基座标识不是词条。
used, unresolved, invalid, facts = {}, [], [], []

scan_roots = [internal, pkg_builder, ui_templates]
repo_root = os.path.dirname(internal)
# Go 取词常量按真实模块和标识符解析，未声明的引用不能被误判成已检查。
constants = {}
for path in walk(os.path.join(internal, 'module'), ('.go',)):
    if os.sep + 'enums' + os.sep not in path or path.endswith('_test.go'):
        continue
    src = source_without_comments(open(path, encoding='utf-8').read())
    pkg = re.search(r'\bpackage\s+(\w+)', src)
    if pkg:
        for name, value in re.findall(r'^\s*(?:const\s+)?(\w+)\s*=\s*"([^"\n]+)"', src, re.M):
            constants[pkg[1] + '.' + name] = value

for scan_root in scan_roots:
    for path in walk(scan_root, ('.go', '.html', '.js')):
        if path.endswith('_test.go') or os.sep + 'test' + os.sep in path:
            continue
        # testdata/ 下是浏览器/组件测试的夹具页面（fxTtl 之类），不是产品界面文案：
        # 它们不该有、也不该被迫有 sys_i18n 词条。
        if os.sep + 'testdata' + os.sep in path:
            continue
        raw = open(path, encoding='utf-8').read()
        # assetbuild 生成的压缩产物（首行带受管标记）不参与文本取词扫描：
        # 压缩后的局部变量名可能恰好是 t/tr/tf/tn，造成「动态拼接取词」误报；
        # 真正的取词 key 在未压缩的模板/Go 源码里逐字检查。
        if raw.startswith('// 由 go run ./cmd/assetbuild') or raw.startswith('/* 由 go run ./cmd/assetbuild'):
            continue
        src = source_without_comments(raw)
        relative = os.path.relpath(path, repo_root)
        calls = CALL
        if path.endswith('.html'):
            aliases = {'t', 'tr', 'tf', 'tn'}
            assignments = re.findall(r'''\{\{\s*([A-Za-z_]\w*)\s*:?=\s*(?:\.\[\s*["'](t|tr|tf|tn)["']\s*\]|([A-Za-z_]\w*))\s*\}\}''', src)
            # 每轮至少增加一个别名才继续，链式赋值也能覆盖且必定终止。
            while True:
                found = {name for name, direct, previous in assignments if direct or previous in aliases}
                if found <= aliases:
                    break
                aliases.update(found)
            calls = re.compile(CALL.pattern + r'|(?<![\w])(?:' + '|'.join(re.escape(name) for name in sorted(aliases)) + r')\s*\(')
        # 只解析直接遍历纯字符串列表且随即取词的循环。表达式、重赋值和嵌套作用域继续报告。
        finite_calls = set()
        if path.endswith('.html'):
            for entry in re.finditer(r'\{\{\s*range\s+_,\s*key\s*:=\s*slice\(([^()]*)\)\s*}}\s*\{\{\s*(?:\w+\s*:=\s*)?(t\(key\s*,)', src):
                if re.fullmatch(r'\s*"[^"]+"(?:\s*,\s*"[^"]+")*\s*,?\s*', entry[1]):
                    for key in re.findall(r'"([^"]+)"', entry[1]):
                        used.setdefault(key, relative)
                        if not FLAT.fullmatch(key):
                            invalid.append(relative + ': 非法列表词条 ' + key)
                    finite_calls.add(entry.start(2))
        for call in calls.finditer(src):
            if call.start() in finite_calls:
                continue
            literal = LITERAL.match(src, call.end())
            if not literal:
                arg = first_argument(src, call.end())
                if path.endswith('.go') and arg in constants:
                    used.setdefault(constants[arg], relative)
                    continue
                source = fact_source(relative, src, arg, src[call.end():].lstrip()[len(arg):].lstrip())
                dynamic(relative, src, call, arg, source)
                continue
            key = literal.group(2)
            used.setdefault(key, relative)
            if not FLAT.fullmatch(key):
                invalid.append(relative + ': 非法扁平 key ' + repr(key))
        if path.endswith('.html'):
            for m in re.finditer(r'(?:^|\s)t="([^"\n]+)"|(?:^|\s)t=\'([^\'\n]+)\'', src):
                key = (m.group(1) or m.group(2) or '').strip()
                if key:
                    used.setdefault(key, relative)
                    if not FLAT.fullmatch(key):
                        invalid.append(relative + ': 非法扁平 key ' + repr(key))
            for m in re.finditer(r'(?:^|\s)t:[A-Za-z][A-Za-z0-9_-]*=(?:"([^"|\n]+)\||\'([^\'|\n]+)\|)', src):
                key = (m.group(1) or m.group(2) or '').strip()
                if key:
                    used.setdefault(key, relative)
                    if not FLAT.fullmatch(key):
                        invalid.append(relative + ': 非法扁平 key ' + repr(key))
        # 权限码不是界面词条：AGENTS.md 明确权限码、按钮权限标识不适用短 key 规则，
        # 也不进 sys_i18n。permission_codes.go 里的 ProductTranslationsSave 这类名字
        # 只是和文本常量同前缀，按文本词条扫它会永远缺基础语言。
        is_permission_codes = path.endswith(os.sep + 'permission_codes.go')
        # 动态取词需要检查上游声明。只采集有词条语义的字段、枚举和显式键表。
        if path.endswith('.go') and not is_permission_codes:
            for key in re.findall(r'\b(?:' + fields + r')\s*[:=]\s*"([^"\n]+)"', src):
                used.setdefault(key, relative)
            if os.sep + 'enums' + os.sep in path:
                prefixes = r'Err|Msg|RunKey|DeliveryErr(?!Arg)|LabelKey|Key|PanelBlockName|Bridge|Hint|Impact|ReturnStatusKey|LangNote|VariantStatusMissing'
                if os.sep + 'product' + os.sep in path:
                    prefixes += r'|Detail|Bulk|VariantSkip|BundleMember|ProductTranslations|ProductsAction'
                for name, key in re.findall(r'^\s*(?:const\s+)?((?:' + prefixes + r')\w*)\s*=\s*"([^"\n]+)"', src, re.M):
                    used.setdefault(key, relative)
                    if not FLAT.fullmatch(key):
                        invalid.append(relative + ': 非法业务词条 ' + name + '=' + key)
                for key in re.findall(r'\breturn\s+"([^"\n]+)",\s*"[^"]+"', src):
                    used.setdefault(key, relative)
            if '/payment/outbound/drivers/' in relative:
                for key in re.findall(r'\bHelp:\s*"([^"]+)"', src):
                    used.setdefault(key, relative)
            if relative.endswith('/seo_crawl_rules.go'):
                for key in re.findall(r'\b(?:RuleID\s*:|rule\s*:?=)\s*"([^"]+)"', src):
                    used.setdefault(key, relative)
            for key in re.findall(r'\b(?:LabelPair|LabelFact)\{\s*"([^"\n]+)"', src):
                used.setdefault(key, relative)

            # 显式构造函数中的首参是译文键；随后各列的文本值可能是网址或业务内容。
            if '/seo/service/' in relative:
                for key in re.findall(r'\b(?:reportMetric|reportColumn|reportKeyCell|reportTable|caveat)\(\s*"([^"]+)"', src):
                    used.setdefault(key, relative)
            if 'CorrectionFieldView{' in src:
                for body in re.findall(r'CorrectionFieldView\{(.*?)\n\s*\}', src, re.S):
                    for key in re.findall(r'\bLabel:\s*"([^"]+)"', body):
                        used.setdefault(key, relative)
            if '/mail/service/' in relative:
                for key in re.findall(r'\bRiskReasonBounceBreak\s*=\s*"([^"]+)"', src):
                    used.setdefault(key, relative)
            if 'func variantStatusFact(' in src:
                for key in re.findall(r'\breturn\s+"([^"]+)",\s*"[^"]+"', src):
                    used.setdefault(key, relative)

# 槽位和结账字段按固定映射取词。空返回表示直接显示原始路径。
for path in [os.path.join(repo_root, 'pkg/view/jet/funcs.go'),
             os.path.join(internal, 'builder/extensions/checkoutform/jet.go')]:
    if os.path.isfile(path):
        src = source_without_comments(open(path, encoding='utf-8').read())
        for body in re.findall(r'func (?:slotKey|slotKindKey|groupTitleKeyOf)\([^)]*\) string\s*\{(.*?)(?:\n\}|\Z)', src, re.S):
            for key in re.findall(r'\breturn\s+"([^"]+)"', body):
                used.setdefault(key, os.path.relpath(path, repo_root))

# 资源标题和内置库存原因的默认键在建表数据中，运营自行录入的名称不属于出厂词库。
tables = os.path.join(public, 'schema', 'tables')
for table, pattern in [
    ('sys_resource', r",\s*'([^']+)'\)[,;]\s*$"),
    ('inventory_change_reasons', r"^\s*\(NULL,\s*'[^']+',\s*'([^']+)'"),
]:
    path = os.path.join(tables, table + '.sql')
    if os.path.isfile(path):
        data = open(path, encoding='utf-8').read().split('-- @phase data')[-1]
        for key in re.findall(pattern, data, re.M):
            used.setdefault(key, os.path.relpath(path, repo_root))

# 画布控件的静态词条还要经过宿主词典，漏传时浏览器会退回中文。
def check_editor(editor, dictionary, call_name):
    editor_keys = set()
    if os.path.isfile(dictionary):
        text = source_without_comments(open(dictionary, encoding='utf-8').read())
        for group in re.finditer(r'\brange\s+_,\s*key\s*:=\s*slice\((.*?)\)\s*}}', text, re.S):
            for key in re.findall(r'"([A-Za-z0-9]+)"', group.group(1)):
                editor_keys.add(key)
                used.setdefault(key, os.path.relpath(dictionary, repo_root))
    for path in walk(editor, ('.ts',)):
        if path.endswith('.d.ts'):
            continue
        relative = os.path.relpath(path, repo_root)
        src = source_without_comments(open(path, encoding='utf-8').read())
        # 控件按设备或字段选择词条。逐个检查字面量与实际宿主，非字面量调用仍进入核对清单。
        translated = re.compile(r'\b' + re.escape(call_name) + r'\s*\(\s*(\w+)\s*\[')
        tables_used = set(translated.findall(src))
        checked_tables = set()
        keys = []
        if re.search(r'\b' + re.escape(call_name) + r'\s*\(\s*\w+\.labelKey\b', src):
            keys = re.findall(r"""\blabelKey:\s*['"]([^'"]+)['"]""", src)
        label_table = bool(keys)
        for name, table in re.findall(r'\b(\w+_KEY)\b[^=;]*=\s*\{([^{}]*)\}', src):
            if name not in tables_used:
                continue
            if re.fullmatch(r"""(?:\s*\w+\s*:\s*['"][^'"]+['"]\s*,?)+\s*""", table):
                checked_tables.add(name)
            keys.extend(re.findall(r""":\s*['"]([^'"]+)['"]""", table))
        for key in keys:
            used.setdefault(key, relative)
            if key not in editor_keys:
                invalid.append(relative + ': 宿主词典缺少 ' + key)
        for call in re.finditer(r'\b' + re.escape(call_name) + r'\s*\(', src):
            if re.search(r'\bfunction\s+$', src[max(0, call.start()-32):call.start()]):
                continue
            literal = LITERAL.match(src, call.end())
            if not literal:
                arg = first_argument(src, call.end())
                table = re.fullmatch(r'(\w+)\[[.\w]+\]',arg)
                if (table and table[1] in checked_tables) or label_table and re.fullmatch(r'\w+\.labelKey',arg):
                    continue
                dynamic(relative, src, call, arg, '')
                continue
            key = literal.group(2)
            used.setdefault(key, relative)
            if not FLAT.fullmatch(key):
                invalid.append(relative + ': 非法画布 key ' + repr(key))
            elif key not in editor_keys:
                invalid.append(relative + ': 宿主词典缺少 ' + key)

templates = os.path.join(internal, 'templates')
check_editor(os.path.join(pkg_builder, 'editor', 'src'), os.path.join(templates, 'workbench', 'editor_texts.html'), 'wbText')
check_editor(os.path.join(templates, 'src', 'js', 'editor-app'), os.path.join(templates, 'workbench', 'editor_texts.html'), 'wbText')
for directory, page in [('automation', 'mail_automation_canvas.html'), ('template', 'mail_template_editor.html')]:
    check_editor(os.path.join(templates, 'src', 'js', directory), os.path.join(templates, 'admin', 'mail', page), 'mailText')

# data-* 的连字符会被浏览器转成驼峰。即使词库有值，属性拼错或放错词组也会回落中文。
word_groups = {}
for root in (templates, ui_templates):
    for path in walk(root, ('_words.html',)):
        src = source_without_comments(open(path, encoding='utf-8').read())
        for group, attrs in re.findall(r'id="(words-[a-z-]+)"([^>]*)>', src):
            # 原生属性和 Jet 取词指令最终写入同一 dataset，按同一规则校验。
            bindings = re.findall(r'\sdata-([a-z0-9-]+)="\{\{\s*t\("([A-Za-z0-9]+)"', attrs)
            bindings.extend(re.findall(r"""\st:data-([a-z0-9-]+)=["']([A-Za-z0-9]+)\|""", attrs))
            for attr, key in bindings:
                field = re.sub(r'-([a-z])', lambda m: m[1].upper(), attr)
                if field != key:
                    invalid.append(f'{group}: data-{attr} 与词条 {key} 不一致')
                word_groups.setdefault(group, set()).add(key)
for root in (os.path.join(templates, 'src'), os.path.join(os.path.dirname(ui_templates), 'src')):
    for path in walk(root, ('.ts',)):
        src = open(path, encoding='utf-8').read()
        if 'uiWords' not in src:
            continue
        src = source_without_comments(src)
        host = re.search(r"""getElementById(?:\?\.)?\(['"](words-[a-z-]+)['"]\)""", src)
        keys = set(re.findall(r'\buiWords\??\.(\w+)', src))
        for key in sorted(keys - word_groups.get(host[1] if host else '', set())):
            invalid.append(os.path.relpath(path, repo_root) + ': 控件词组缺少 ' + key)

# 词条默认源是 public/lang/{zh-CN,en-US}/<module>.json（go:embed 进 pkg/i18n）；
# 结构快照里不再有词条 INSERT，只认这些 JSON 的 entries[].key。
seeded = {}
lang_root = os.path.join(public, 'lang')
lang_dirs = sorted(d for d in os.listdir(lang_root)) if os.path.isdir(lang_root) else []
# MustLoad 的两条硬不变量（pkg/i18n/seed.go 的 ValidKey + 严格升序）过去只以 panic
# 形式存在：谁把 key 插错位置，要等某次 go test 编到 embed 快照才炸，且现象与真实
# 缺陷无关。这里把它们变成提交前的红灯，并且一次报出全部违规而不是第一条就停。
lang_files = 0
order_violations = 0
for lang_dir in lang_dirs:
    dir_path = os.path.join(lang_root, lang_dir)
    if not os.path.isdir(dir_path):
        continue
    for fn in sorted(os.listdir(dir_path)):
        if not fn.endswith('.json'):
            continue
        path = os.path.join(dir_path, fn)
        relative = os.path.relpath(path, repo_root)
        try:
            payload = json.load(open(path, encoding='utf-8'))
        except (OSError, ValueError) as exc:
            invalid.append(relative + ": 词库文件不可解析 " + str(exc))
            continue
        lang_files += 1
        if payload.get('lang') != lang_dir:
            invalid.append(relative + ": lang 字段与目录不一致 " + repr(payload.get('lang')))
        prev_key = None
        for index, entry in enumerate(payload.get('entries') or [], 1):
            key = str(entry.get('key', ''))
            if not FLAT.fullmatch(key):
                invalid.append(relative + ": 非法种子 key " + repr(key))
            if prev_key is not None and key <= prev_key:
                order_violations += 1
                invalid.append('%s:第 %d 条 key 未严格升序：%s -> %s' % (relative, index, prev_key, key))
            prev_key = key
            if lang_dir in seeded.get(key, set()):
                invalid.append(relative + ': 跨词库重复 key ' + key)
            seeded.setdefault(key, set()).add(lang_dir)

for key, path in used.items():
    if not FLAT.fullmatch(key):
        invalid.append(path + ': 非法取词声明 ' + repr(key))
missing = sorted(k for k in used if k not in seeded)
unpaired = sorted(k for k in used if k in seeded and not PAIR <= seeded[k])

with open(out_path, 'w', encoding='utf-8') as f:
    f.write('\n'.join('%s\t(%s)' % (k, used[k]) for k in missing) + ('\n' if missing else ''))
with open(unpaired_path, 'w', encoding='utf-8') as f:
    f.write('\n'.join('%s\t(已有语言: %s)' % (k, ','.join(sorted(seeded[k]))) for k in unpaired) + ('\n' if unpaired else ''))
with open(out_path + '.unresolved', 'w', encoding='utf-8') as f:
    f.write('\n'.join(sorted(unresolved)) + ('\n' if unresolved else ''))
with open(out_path + '.facts', 'w', encoding='utf-8') as f:
    for ref in sorted(facts):
        print(ref, file=f)
for entry in invalid:
    print(entry, file=sys.stderr)
for key in missing + unpaired:
    print('短 key 缺基础语言: ' + key + ' (' + used[key] + ')', file=sys.stderr)
print(len(missing))
print(len(unpaired))
print(len(invalid))
print(len(unresolved))
print(lang_files)
print(order_violations)
print(len(facts))
PYEOF
)

CURRENT=$(printf '%s\n' "$COUNTS" | sed -n '1p')
UNPAIRED=$(printf '%s\n' "$COUNTS" | sed -n '2p')
STRICT=$(printf '%s\n' "$COUNTS" | sed -n '3p')
UNRESOLVED=$(printf '%s\n' "$COUNTS" | sed -n '4p')
LANG_FILES=$(printf '%s\n' "$COUNTS" | sed -n '5p')
ORDER_BAD=$(printf '%s\n' "$COUNTS" | sed -n '6p')
FACTS=$(printf '%s\n' "$COUNTS" | sed -n '7p')
echo "运行期事实取词 $FACTS 处（按来源归类，值依赖运行期数据：$LIST_FILE.facts）"
if [ "$UNRESOLVED" -gt 0 ]; then
  echo "另有 $UNRESOLVED 处动态事实取词无法静态确定，待核对清单：$LIST_FILE.unresolved"
fi
echo "被引用但未 seed 的 i18n key 数：$CURRENT"
if [ "$UNPAIRED" -gt 0 ]; then
  echo "缺少基础语言的 i18n key 数：$UNPAIRED（清单：$UNPAIRED_FILE）" >&2
fi
if [ "$ORDER_BAD" -gt 0 ]; then
  # 与 MustLoad 同一条不变量：key 不合法或未严格升序时词库加载会 panic。
  echo "词库顺序/合法性违规 $ORDER_BAD 处（见上方逐条输出；判据同 pkg/i18n/seed.go ValidKey + 严格升序）" >&2
fi
if [ "$STRICT" -gt 0 ] || [ "$CURRENT" -gt 0 ] || [ "$UNPAIRED" -gt 0 ] || [ "$ORDER_BAD" -gt 0 ]; then
  echo "短词条校验失败：非法取词或种子 $STRICT 处，缺词 $CURRENT 个，缺基础语言 $UNPAIRED 个，顺序/合法性 $ORDER_BAD 处" >&2
  exit 1
fi
echo "短词条校验通过（非法、缺词、缺基础语言均为 0）；顺序与 key 合法性 ✓（$LANG_FILES 文件）"
