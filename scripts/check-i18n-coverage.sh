#!/usr/bin/env bash
# check-i18n-coverage.sh — 后台模板硬编码文案的覆盖率门禁（审计 I18N-001）。
#
# 递归检查后台、画布和站点模板。逐行筛查只提供线索，动态取词和同一行的混合文案仍需复核。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TPL_ROOT="$ROOT/internal/templates"
BASELINE_FILE="$ROOT/scripts/i18n-coverage-baseline.txt"
LIST_FILE="${I18N_COVERAGE_LIST:-/tmp/i18n-coverage-lines.txt}"

for d in "$TPL_ROOT/admin" "$TPL_ROOT/workbench" "$TPL_ROOT/site"; do
  if [ ! -d "$d" ]; then
    echo "找不到模板目录：$d" >&2
    exit 2
  fi
done

# 1) 剔除注释后逐行判断：含中日韩字符且不含 t() 调用 → 记为未 key 化。
#    -p 保留行号（便于直接跳到问题行）。
python3 - "$TPL_ROOT" "$LIST_FILE" <<'PYEOF'
import glob, os, re, sys
tpl_root, out_path = sys.argv[1], sys.argv[2]
cjk = re.compile('[一-鿿぀-ヿ]')
jet_comment = re.compile(r'\{\*.*?\*\}', re.S)
html_comment = re.compile(r'<!--.*?-->', re.S)
# <script> 整段剔除：JS 里的中文分两类，都不是「模板文案未 key 化」——
#   · JS 注释（脚本原本只剥 Jet / HTML 注释，剥不到 script 里的 // 与 /* */）；
#   · 兜底文案（msgOf(el, 'msgNetwork', '网络异常')：真文案由服务端按请求语言
#     渲染进 data-msg-* 属性，字符串只是属性缺失时的原文兜底，与 t(key, 中文兜底) 同性质）。
# 不剥会让门禁数字虚高，而虚高的数字会让人不再相信这个门禁。
script_block = re.compile(r'<script\b.*?</script>', re.S)
# <style> 整段剔除：与 script 块同理 —— CSS 里的中文是**注释**（/* … */），
#   是写给维护者的样式决策说明，既不渲染给访客看，也不该被要求取 i18n key 化
#   （CSS 注释没有「按请求语言渲染」的形态：同一份 <style> 对所有语言是同一份字节）。
# 不剥会让门禁数字虚高，而虚高的数字会让人不再相信这个门禁：
#   admin/login.html 的 <style> 里三行中文注释被当成「未 key 化文案」（实测 0 → 3）。
style_block = re.compile(r'<style\b.*?</style>', re.S)
# 语言自称（简体中文 / 繁體中文 / 日本語 / English / 한국어）在语言下拉里**刻意不翻译**：
# 语言名按自称显示，否则用户用看不懂的语言看到自己的语言名。整行豁免。
lang_self_name = re.compile('简体中文|繁體中文|日本語|한국어|English')
# 取词调用的两种写法都要认：
#   .["t"]("key", "兜底")            —— 直接调用
#   {{tr := .["t"]}} 然后 tr("key","兜底") —— range 内取词的唯一写法
#     （Jet 不支持在 range 内直接写 := 赋值，所以模板会先取变量再调）
# 只认第一种会让已经 key 化的行继续被计成硬编码 —— 门禁数字虚高，
# 而虚高的数字会让人低估覆盖率，进而怀疑整套机制没生效。
# 取词调用的判据按**形状**给，不按变量名列举：
#   `("点分 key", "兜底文案"` —— 点分 key 后面紧跟逗号与第二个字符串参数，是取词调用的特征。
# 为什么不用变量名白名单：局部变量名是任意的 —— `product_attribute_group_form.html` 用的是
# `{{gfTr := .["t"]}}` 之后 `gfTr("admin.x", "中文")`，白名单认不出 gfTr，那 4 行就被误算成
# 「硬编码」（实测踩过）；而每加一个新变量名都要回来改正则，迟早再漏一次。
# key 的三种合法形态：
#   · 点分 UI 词条（admin.x.y，历史形态，仍在用）；
#   · **扁平短 key**（现行规则：首字符字母、仅 ASCII 字母数字、长度 1–15，见 AGENTS.md）；
#   · 归口文案（MsgInternalError 这类 Msg* 常量；Err* 不算 —— 错误 key 不得当界面词条用，
#     那是 text_domain_test.go 的另一条门禁）。
# 只认点分会把已经 key 化的扁平短 key 行继续算成硬编码（实测 2026-11：262 行里 191 行是
# 这种误报），门禁数字虚高会让人不再相信它 —— 判据必须跟着现行 key 规则走。
flat_key = r'[A-Za-z][A-Za-z0-9]{0,14}'
t_call = re.compile(
    r'\(\s*"(?:[a-z][a-zA-Z0-9_.]*\.[a-zA-Z0-9_.]+|Msg[A-Z][A-Za-z0-9]*|' + flat_key + r')"\s*,\s*"')
# 动态 key 的合法形态：key 本身是 Controller 交来的业务消息事实（如 .Key = MsgSaved），
# 模板只提供兜底文案 —— `t(.Key, "已保存")`。这不是「硬编码文案」，是消息事实出口；
# 但扫描只能看到变量，因此单独认这种「取词函数 + 首个参数是变量、第二个是字面量」的调用。
t_call_dynamic = re.compile(r'\bt\(\s*\.?[A-Za-z_][A-Za-z0-9_.]*\s*,\s*"')
# 兜底形态：不带兜底文案的取词调用（t("key") / .["t"]("key")）。
t_call_bare = re.compile(r'(?:^|[^\w.])t\s*\(')
# 编译期标签取词语法糖：<th t="key">标题</th> 或 t:placeholder="key|兜底"
t_attr = re.compile(r'(?:^|\s)t(?::[A-Za-z][A-Za-z0-9_-]*)?\s*=\s*["\']' + flat_key + r'(?:\||["\'])')
rows = []
# **admin/ 必须递归**：admin/ 已按后端模块分子目录（admin/<模块>/x.html，根下只剩 layout / login /
# dashboard 三个壳页面）。写成 `admin/*.html` 会静默缩水成「只查 3 个文件」—— 门禁照样绿，
# 但它已经不再守任何东西（2026-09-23 实测：分目录后基线仍是 0，而真实水位不是）。
patterns = [os.path.join(tpl_root, root, '**', '*.html') for root in ('admin', 'workbench', 'site')]
paths = sorted(set(p for pat in patterns for p in glob.glob(pat, recursive=True)))
for path in paths:
    src = open(path, encoding='utf-8').read()
    src = jet_comment.sub(lambda m: re.sub(r'[^\n]', ' ', m.group(0)), src)
    src = html_comment.sub(lambda m: re.sub(r'[^\n]', ' ', m.group(0)), src)
    src = script_block.sub(lambda m: re.sub(r'[^\n]', ' ', m.group(0)), src)
    src = style_block.sub(lambda m: re.sub(r'[^\n]', ' ', m.group(0)), src)
    for i, line in enumerate(src.split('\n'), 1):
        if not cjk.search(line):
            continue
        if t_call.search(line) or t_call_bare.search(line) or t_call_dynamic.search(line) or t_attr.search(line):
            continue
        if lang_self_name.search(line):
            continue
        rows.append('%s:%d:%s' % (os.path.relpath(path, tpl_root), i, line.strip()[:120]))
with open(out_path, 'w', encoding='utf-8') as f:
    f.write('\n'.join(rows) + ('\n' if rows else ''))
print(len(rows))
PYEOF

CURRENT=$(python3 -c "import sys; print(sum(1 for _ in open(sys.argv[1], encoding='utf-8')))" "$LIST_FILE")
echo "模板未 key 化中文行数（admin + workbench + site 合并）：$CURRENT"

if [ ! -f "$BASELINE_FILE" ]; then
  echo "$CURRENT" > "$BASELINE_FILE"
  echo "已写入基线：$BASELINE_FILE"
  exit 0
fi

BASE=$(tr -d '[:space:]' < "$BASELINE_FILE")
if [ "$CURRENT" -gt "$BASE" ]; then
  echo "" >&2
  echo "✗ 新增了硬编码文案：$BASE → $CURRENT" >&2
  echo '  模板用 {{ t("pageTitle", "标题") }} 或 t 属性取词，按 AGENTS.md 同步 public/lang 中英文默认词条。' >&2
  echo "  新出现的行（前 20 条，完整清单见 $LIST_FILE）：" >&2
  tail -20 "$LIST_FILE" >&2
  exit 1
fi
if [ "$CURRENT" -lt "$BASE" ]; then
  echo "✓ 抽取了 $((BASE - CURRENT)) 行，请把基线下调为 $CURRENT："
  echo "    echo $CURRENT > \"$BASELINE_FILE\""
  exit 0
fi
echo "✓ 与基线一致（$BASE）"
