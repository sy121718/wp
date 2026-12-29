"""字段和路由门禁共用的 Jet 表单静态地址展开，具体路由解析由各门禁提供。"""
import os
import re
import subprocess
import tempfile
from pathlib import Path


# :action 对应 Jet 表达式。先还原为 action，再与普通表单共用分支展开和字段归属检查。
BOUND_ACTION = re.compile(r'''\s:(action|formaction)\s*=\s*(['"])(.*?)\2''', re.S)
LOCAL_PATH = r'/[^\s"<>\\{}?#%]*'
CONDITION = r'\.?[A-Za-z_]\w*(?:\.\w+)*(?:\s*!=\s*0)?'


# 只接收完整调用、单斜杠开头的静态路径和明确的参数形状，不按前缀推测写入端点。
QUERY_BASE = r'"(/(?!/)[\w./-]+)"'
QUERY_FIELD = r'\.?[A-Za-z_]\w*(?:\.\w+)*'
QUERY_ARG = r'(?:' + QUERY_FIELD + r'|\(' + QUERY_FIELD + r'(?:\s*\?\?\s*"")?\))'
ENCODED_QUERY = re.compile(r'withQuery\(\s*' + QUERY_BASE + r'\s*,\s*' + QUERY_ARG + r'(?:\s*\?\?\s*"")?\s*\)')
QUERY_PAIR = r'\s*,\s*"[\w.-]+"\s*,\s*(?:' + QUERY_ARG + r'|"[^"\\{}]*"|\d+)'
RAW_QUERY = re.compile(r'queryURL\(\s*' + QUERY_BASE + r'(?:' + QUERY_PAIR + r')+\s*\)')


def query_endpoint(expr):
    match = ENCODED_QUERY.fullmatch(expr) or RAW_QUERY.fullmatch(expr)
    if match and not {'.', '..'}.intersection(match[1].split('/')):
        return match[1]
    return None


def bound_action(expr, preceding, resolve):
    if re.fullmatch(r'[A-Za-z_]\w*', expr):
        assignments = list(re.finditer(r'\{\{\s*' + re.escape(expr) + r'\s*(:?=)(.*?)\}\}', preceding, re.S))
        if not assignments or assignments[0][1] != ':=':
            return None
        if len(assignments) == 2:
            # 初值 + 紧邻的单次条件改写，其他重赋值不能证明所有可达地址。
            choice = re.match(r'\s*\{\{\s*if\s+(!?)(' + CONDITION + r')\s*\}\}\s*'
                              r'\{\{\s*' + re.escape(expr) + r'\s*=\s*"(' + LOCAL_PATH + r')"\s*\}\}\s*'
                              r'\{\{\s*end\s*\}\}', preceding[assignments[0].end():])
            initial = re.fullmatch(r'"(' + LOCAL_PATH + r')"', assignments[0][2].strip())
            if not choice or not initial:
                return None
            yes, no = choice[3], initial[1]
            if choice[1]:
                yes, no = no, yes
            return '{{if ' + choice[2] + '}}' + yes + '{{else}}' + no + '{{end}}'
        if len(assignments) != 1:
            return None
        expr = assignments[0][2].strip()
    for path in ('"(' + LOCAL_PATH + ')"', QUERY_PATH):
        branch = re.fullmatch(r'(' + CONDITION + r')\s*\?\s*' + path + r'\s*:\s*' + path, expr)
        if branch:
            return '{{if ' + branch[1] + '}}' + branch[2] + '{{else}}' + branch[3] + '{{end}}'
    query_branch = re.fullmatch(r'(' + CONDITION + r')\s*\?\s*(' + RAW_QUERY.pattern + r')\s*:\s*(' + RAW_QUERY.pattern + r')', expr)
    if query_branch:
        yes, no = query_endpoint(query_branch[2]), query_endpoint(query_branch[4])
        if yes and no:
            return '{{if ' + query_branch[1] + '}}' + yes + '{{else}}' + no + '{{end}}'
        return None
    literal = re.fullmatch(r'"(' + LOCAL_PATH + r')"', expr)
    if literal:
        return literal[1]
    # 路径段可在两种明确字面量间切换，不能替换为任意变量。
    choice = re.fullmatch(r'sprintf\(\s*"(' + LOCAL_PATH + r')%s"\s*,\s*(' + CONDITION +
                          r')\s*\?\s*"([\w-]+)"\s*:\s*"([\w-]+)"\s*\)', expr)
    if choice:
        return choice[1] + '{{if ' + choice[2] + '}}' + choice[3] + '{{else}}' + choice[4] + '{{end}}'
    return resolve(expr)


# 查询值可以变化，两个路径必须各自完整、本站且不含动态段。
QUERY_PATH = r'sprintf\(\s*"(/(?!/)[\w./-]+)\?\w+=%s"\s*,\s*\.?[A-Za-z_]\w*(?:\.\w+)*\s*\)'
QUERY_CHOICE = re.compile(
    r"(?P<attr>\saction\s*=\s*')\{\{\s*safeURL\(\s*(" + CONDITION + r")\s*\?\s*" +
    QUERY_PATH + r"\s*:\s*" + QUERY_PATH + r"\s*\)\s*\}\}'")


def expand_bound_actions(src, resolve):
    src = QUERY_CHOICE.sub(r"\1{{if \2}}\3{{else}}\4{{end}}'", src)

    def replace(match):
        expr = match[3].strip()
        path = bound_action(expr, src[:match.start()], resolve)
        if not path and re.fullmatch(r'[A-Za-z_]\w*(?:\.\w+)*', expr):
            path = '{{safeURL((' + expr + '))}}'
        return ' ' + match[1] + '="' + (path or '{{unresolvedAction}}') + '"'
    return BOUND_ACTION.sub(replace, src)

def rendered_preview_forms(rel, source):
    """预览地址与可提交字段取决于四种宿主，按实际 Jet 输出分别对账。"""
    if rel != 'internal/templates/workbench/layout.html':
        return source
    pattern = re.compile(r'<form\b[^>]*\bid="wb-preview-form"[^>]*>.*?</form>', re.S)
    if len(pattern.findall(source)) != 1:
        raise ValueError('画布需保留唯一预览表单')
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / 'preview.html'
        subprocess.run(['go', 'test', '-count=1', '-run', '^TestEditorPreviewForms$',
                        './internal/module/workbench/http'], check=True,
                       env=dict(os.environ, GOWP_PREVIEW_FORMS=str(path)))
        output = path.read_text(encoding='utf-8')
        if len(pattern.findall(output)) != 4:
            raise ValueError('未得到全部四种预览表单')
        return pattern.sub(lambda _: output, source)
