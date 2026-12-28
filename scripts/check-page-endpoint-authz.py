#!/usr/bin/env python3
# check-page-endpoint-authz.py — 页面写端点的鉴权门禁（审计 H3）。
#
# 对 POST/PUT/PATCH/DELETE 注册点，按 Go 声明对象和实际调用核对路由组及 Casbin。
# 访客 /api/site/ 单独核对 CSRF。豁免按方法、文件、路由对账，过期即失败。

from __future__ import annotations

import json
import subprocess
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ALLOW_FILE = os.path.join(ROOT, "scripts", "page-endpoint-authz-allow.txt")
SCAN_ROOTS = ("internal", "cmd")
WRITE_METHODS = ("POST", "PUT", "PATCH", "DELETE")

def iter_go_files():
    for base in SCAN_ROOTS:
        base_dir = os.path.join(ROOT, base)
        if not os.path.isdir(base_dir):
            continue
        for dirpath, dirnames, filenames in os.walk(base_dir):
            dirnames[:] = [d for d in dirnames if d not in ("vendor", "testdata")]
            for name in sorted(filenames):
                if not name.endswith(".go") or name.endswith("_test.go"):
                    continue
                full = os.path.join(dirpath, name)
                yield os.path.relpath(full, ROOT)


def strip_comments(src):
    """去掉注释但**保持字符位置与行号**，并标出「哪些字符在字符串字面量里」。

    位置必须保持：报错要能直接给人文件行号，而注释里的 `.POST(` 不能被当成调用。
    """
    out = []
    mask = []
    i = 0
    n = len(src)
    state = "code"

    def emit(ch, in_str):
        # 逐字符 append：mask 与 clean 必须**逐下标对齐**，多字符一次 append 会让
        # 后面的 mask[j] 越界（踩过）。
        for c in ch:
            out.append(c)
            mask.append(in_str)

    while i < n:
        ch = src[i]
        nxt = src[i + 1] if i + 1 < n else ""
        if state == "code":
            if ch == "/" and nxt == "/":
                state = "line_comment"
                emit("  ", False)
                i += 2
                continue
            if ch == "/" and nxt == "*":
                state = "block_comment"
                emit("  ", False)
                i += 2
                continue
            if ch == '"':
                state = "dquote"
            elif ch == "'":
                state = "squote"
            elif ch == "`":
                state = "backtick"
            emit(ch, state != "code")
            i += 1
            continue
        if state == "line_comment":
            if ch == "\n":
                state = "code"
                emit("\n", False)
            else:
                emit(" ", False)
            i += 1
            continue
        if state == "block_comment":
            if ch == "*" and nxt == "/":
                state = "code"
                emit("  ", False)
                i += 2
                continue
            emit("\n" if ch == "\n" else " ", False)
            i += 1
            continue
        # 字符串状态：转义序列原样保留（否则 \" 会把状态机带偏）
        if ch == "\\" and state != "backtick" and i + 1 < n:
            emit(ch, True)
            emit(src[i + 1], True)
            i += 2
            continue
        if (state == "dquote" and ch == '"') or (state == "squote" and ch == "'") or (
            state == "backtick" and ch == "`"
        ):
            emit(ch, True)
            state = "code"
            i += 1
            continue
        emit(ch, True)
        i += 1

    return "".join(out), mask


def iter_calls(clean, mask, needle):
    """产出 (调用起点下标, 参数文本)，括号配平、跳过字符串内的同名文本。"""
    i = 0
    n = len(clean)
    while True:
        j = clean.find(needle, i)
        if j < 0:
            return
        i = j + len(needle)
        if mask[j]:
            continue
        # needle 以 '.' 开头（方法调用），不需要再排除「前面是标识符字符」——
        # 那样会把 `g.POST(` 里的 g 也当成人名而全部漏掉（踩过：扫出 0 个注册点）。
        line_start = clean.rfind("\n", 0, j) + 1
        if re.match(r"^\s*func\s*\([^)]*\)\s*$", clean[line_start:j]):
            continue  # 方法定义本身（`func (g *RouteGroup) POST(`），不是注册点
        recv = re.search(r"([A-Za-z_][\w.]*)$", clean[max(0, j - 80) : j])
        if recv and recv.group(1).endswith(".RouterGroup"):
            continue  # permission.RouteGroup 的底层转发：声明与 Casbin 组链已在前一步完成
        lp = j + len(needle) - 1
        depth = 0
        p = lp
        while p < n:
            if not mask[p]:
                if clean[p] == "(":
                    depth += 1
                elif clean[p] == ")":
                    depth -= 1
                    if depth == 0:
                        break
            p += 1
        yield j, clean[lp + 1 : p]


def split_args(text):
    args = []
    buf = []
    depth = 0
    quote = None
    i = 0
    n = len(text)
    while i < n:
        ch = text[i]
        if quote:
            buf.append(ch)
            if ch == "\\" and quote != "`" and i + 1 < n:
                buf.append(text[i + 1])
                i += 2
                continue
            if ch == quote:
                quote = None
            i += 1
            continue
        if ch in "\"'`":
            quote = ch
            buf.append(ch)
            i += 1
            continue
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            depth -= 1
        if ch == "," and depth == 0:
            args.append("".join(buf).strip())
            buf = []
            i += 1
            continue
        buf.append(ch)
        i += 1
    tail = "".join(buf).strip()
    if tail:
        args.append(tail)
    return args


def first_string_literal(arg):
    for quote in ('"', "`"):
        if arg.startswith(quote):
            end = arg.find(quote, 1)
            if end > 0:
                return arg[1:end]
    return arg.strip()


def line_of(clean, index):
    return clean.count("\n", 0, index) + 1


def receiver_of(clean, index):
    """取调用点前面的接收者标识符（`g.POST` → g），与 iter_calls 的跳过口径一致。"""
    m = re.search(r"([A-Za-z_][\w.]*)$", clean[max(0, index - 80):index])
    if not m:
        return ""
    return m.group(1).split(".")[-1]


def chained_group_receiver(clean, index):
    """链式注册（`rg.Group("/x").Scene("s").POST(...)`）里那个派生组的来源变量。"""
    scope = clean[max(0, index - 240):index]
    found = list(re.finditer(r"(\w+)(?:\.RouterGroup)?\.(?:Group|Scene|Page|Fragment|SuccessFragment|Action|JSON|Stream)\(", scope))
    return found[-1].group(1) if found else ""


def route_proofs(sources):
    """批量解析待查文件，返回每个调用点的组授权或显式守卫证据。"""
    inputs = {rel: clean for rel, clean, _ in sources
              if any("." + m + "(" in clean for m in WRITE_METHODS)}
    if not inputs:
        return {}
    proc = subprocess.run(["go", "run", "./scripts/pageauthz"], cwd=ROOT,
                          input=json.dumps(inputs, ensure_ascii=False),
                          stdout=subprocess.PIPE, text=True, check=True)
    return json.loads(proc.stdout)


IDENT_RE = re.compile(r"[A-Za-z_]\w*")
FUNC_SIG_RE = re.compile(r"^\s*func\s+(?:\([^)]*\)\s+)?([A-Za-z_]\w*)\s*\(", re.M)
ASSIGN_LINE_RE = re.compile(r"^[ \t]*([A-Za-z_]\w*)\s*(?::=|=|:)\s*", re.M)
MW_PARAM_RE = re.compile(r"([A-Za-z_]\w*)\s+(?:\.\.\.\s*)?(?:\[\]\s*)?(?:[A-Za-z_]\w*\.)?Middleware\b")


def identifiers(text):
    return set(IDENT_RE.findall(text))


def mentions_csrf(text, csrf_names):
    return bool(identifiers(text) & csrf_names)


def balanced_body(text, open_index):
    """从 `text[open_index]`（左括号）配平到对应右括号，返回括号内文本。"""
    depth = 0
    i = open_index
    n = len(text)
    while i < n:
        ch = text[i]
        if ch == "(":
            depth += 1
        elif ch == ")":
            depth -= 1
            if depth == 0:
                return text[open_index + 1:i]
        i += 1
    return ""


def read_expr(clean, pos):
    """从 pos 读一个顶层表达式片段（括号配平，遇顶层 , / ; / 换行 / 右括号结束）。"""
    depth = 0
    i = pos
    n = len(clean)
    while i < n:
        ch = clean[i]
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            if depth == 0:
                break
            depth -= 1
        elif depth == 0 and ch in ",\n;":
            break
        i += 1
    return clean[pos:i]


def _carries_csrf_rhs(rhs, names):
    """右侧整体是不是携带访客 CSRF 的中间件值（切片字面量或标识符链）。"""
    s = rhs.strip()
    if not s:
        return False
    if re.match(r"^\[\]\s*(?:[A-Za-z_]\w*\.)?Middleware\s*\{", s):
        return mentions_csrf(s, names)
    if re.fullmatch(r"[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*", s):
        return s.split(".")[-1] in names
    return False


def scoped_csrf_names(sources):
    """按模块包隔离组合根字段、函数形参与局部变量，避免跨模块同名链路串权。"""
    roots = {rel: clean for rel, clean, _ in sources if os.path.dirname(rel) == "internal/routers"}
    bindings = {}
    if roots:
        proc = subprocess.run(["go", "run", "./scripts/pageauthz", "-csrf"], cwd=ROOT,
                              input=json.dumps(roots, ensure_ascii=False),
                              stdout=subprocess.PIPE, text=True, check=True)
        bindings = json.loads(proc.stdout)
    grouped = {}
    for rel, clean, _ in sources:
        grouped.setdefault(os.path.dirname(rel), []).append((rel, clean))
    return {path: visitor_csrf_names(files, {field for field, ok in bindings.get(path, {}).items() if ok})
            for path, files in grouped.items() if any(".Group(" in src for _, src in files)}


def visitor_csrf_names(sources, injected=()):
    """识别「携带访客 CSRF 中间件」的标识符名：字段/变量赋值与中间件参数调用点的不动点。

    只从中间件切片字面量与标识符链传播；不从任意调用表达式实参传播，否则
    `g := router.Group(..., m.Deps.PublicMiddleware...)` 会把 g 误当成访客 CSRF 名。
    """
    names = {"VisitorCSRFMiddleware", *injected}
    all_text = "\n".join(clean for _, clean in sources)
    changed = True
    while changed:
        changed = False
        for _, clean in sources:
            for m in ASSIGN_LINE_RE.finditer(clean):
                name = m.group(1)
                if name in names or not _carries_csrf_rhs(read_expr(clean, m.end()), names):
                    continue
                names.add(name)
                changed = True
        for _, clean in sources:
            for m in FUNC_SIG_RE.finditer(clean):
                params = {p for p in MW_PARAM_RE.findall(balanced_body(clean, m.end() - 1)) if p not in names}
                if not params:
                    continue
                fname = m.group(1)
                for call in re.finditer(r"\b" + re.escape(fname) + r"\s*\(", all_text):
                    before = all_text[max(0, call.start() - 200):call.start()]
                    if re.search(r"\bfunc\s+(?:\([^)]*\)\s+)?$", before):
                        continue
                    if mentions_csrf(balanced_body(all_text, call.end() - 1), names):
                        names |= params
                        changed = True
                        break
    return names


def shadowed(scope, name):
    """局部声明或参数同名时，不能按导入名或包级函数认定守卫。"""
    ident = re.escape(name) + r"\b"
    return bool(re.search(r"(?<![.\w])" + ident +
                          r"\s*(?:(?:,\s*\w+\s*)*:=|\*?[\w.]+\s*[,)]|=)|\bvar\s+" + ident, scope))


def fragment_guards(clean, mask):
    """GuardFragment[As] 仅保护直接传入的第一个 RouteHandle，不按附近文字放行。"""
    if ".GuardFragment" not in clean:
        return set()
    aliases = set()
    for imp in re.finditer(r'(?m)^\s*import\s+(\([^)]*\)|[^\n]+)', clean):
        if mask[imp.start()]:
            continue
        for match in re.finditer(r'(?m)^\s*(?:(\w+)\s+)?"go_wp/pkg/middleware"\s*$', imp[1].strip("()")):
            aliases.add(match[1] or "middleware")
    guarded = set()
    for name, count in ((".GuardFragment(", 2), (".GuardFragmentAs(", 3)):
        for start, body in iter_calls(clean, mask, name):
            owner = re.search(r"(?<![.\w])(\w+)$", clean[:start])
            if not owner or owner[1] not in aliases:
                continue
            scope = clean[clean.rfind("\nfunc ", 0, start) + 1:owner.start()]
            if shadowed(scope, owner[1]):
                continue
            args = split_args(body)
            if len(args) != count:
                continue
            handle = args[0]
            _, quoted = strip_comments(handle)
            for method, pos, text in iter_write_calls(handle, quoted):
                prefix = handle[:pos]
                suffix = handle[pos + len(method) + len(text) + 3:]
                if (re.fullmatch(r"[\w.]+(?:\.(?:Group|Scene|Page|Fragment|SuccessFragment|Action|With)\([^()]*\))*", prefix)
                        and re.fullmatch(r"(?:\.(?:Name|Scene|Page|Fragment|SuccessFragment|Action)\([^()]*\))*", suffix)):
                    guarded.add(start + len(name) + body.index(handle) + pos)
    return guarded


def group_has_csrf(args, scope, scope_mask, signature, csrf_names):
    """Group 复制创建时的中间件链。只认本函数内无条件、直接追加的访客守卫。"""
    for arg in args:
        spread = re.fullmatch(r"(\w+)\s*\.\.\.", arg)
        if not spread:
            if mentions_csrf(arg, csrf_names):
                return True
            continue
        name = spread[1]
        # 字符串里的花括号、赋值或守卫名均不是代码。
        code = "".join(" " if quoted else ch for ch, quoted in zip(scope, scope_mask))
        carries = name in csrf_names
        direct = not shadowed(signature + code, "VisitorCSRFMiddleware")
        # 任意替换、截断、覆盖元素或条件赋值均使之前的推断失效。
        mutation = re.compile(r"(?<![.\w])" + name + r"\s*(?:\[[^\]]*\]\s*)?(?:,\s*\w+\s*)*:?=(?!=)|"
                              r"\b(?:clear|copy)\s*\(\s*" + name + r"\b")
        for write in mutation.finditer(code):
            before = code[:write.start()]
            rhs = read_expr(code, write.end()).strip()
            plain = not before[before.rfind("\n") + 1:].strip() and before.count("{") == before.count("}")
            if not plain or "[" in write[0] or "," in write[0]:
                carries = False
                continue
            literal = re.fullmatch(r"\[\](?:\w+\.)?Middleware\s*\{(.*)\}", rhs, re.S)
            if literal:
                items = split_args(literal[1])
                carries = False
            elif rhs.startswith("append(") and rhs.endswith(")"):
                items = split_args(rhs[len("append("):-1])
                carries = bool(items) and items.pop(0) == name and carries
            else:
                carries = _carries_csrf_rhs(rhs, csrf_names)
                continue
            # append 把已证明的形参切片复制到本地链，必须按追加前的状态检查其是否被替换。
            if items and re.fullmatch(r"\w+\s*\.\.\.", items[-1]):
                source = items[-1].split(".")[0].strip()
                if source in MW_PARAM_RE.findall(signature) and source in csrf_names and source != name:
                    carries = carries or group_has_csrf([items[-1]], scope[:write.start()], scope_mask[:write.start()], signature, csrf_names)
            if direct and any(re.fullmatch(r"VisitorCSRFMiddleware\(\s*\)", item) for item in items):
                carries = True
        if carries:
            return True
    return False


def strip_chained_modifiers(expr):
    """剥离表达式末尾连续的 .Scene(...)/.Page()/.Fragment()/.SuccessFragment()/.Action()/.JSON()/.Stream()/.WithMeta(...)。"""
    s = expr.strip()
    mod_names = ("Scene", "Page", "Fragment", "SuccessFragment", "Action", "JSON", "Stream", "WithMeta")
    while s.endswith(")"):
        depth = 0
        i = len(s) - 1
        quote = None
        while i >= 0:
            ch = s[i]
            if quote:
                if ch == quote and (i == 0 or s[i - 1] != "\\"):
                    quote = None
                i -= 1
                continue
            if ch in "\"'`":
                quote = ch
            elif ch == ")":
                depth += 1
            elif ch == "(":
                depth -= 1
                if depth == 0:
                    break
            i -= 1
        if i <= 0 or depth != 0:
            break
        m = re.search(r"\.([A-Za-z_]\w*)$", s[:i])
        if not m or m.group(1) not in mod_names:
            break
        s = s[:m.start()].rstrip()
    return s


def site_chain(clean, mask, start, route, csrf_names):
    """按语句顺序与块作用域解析当前函数内的 *gin.Engine / *web.Router → Group 路径。

    返回 (是否 /api/site/ 写端点, 是否挂访客 CSRF)。
    支持连续链式修饰（如 `router.Scene(s).Group("/api/site/x", mw...)` 与
    `parent.JSON().Group("", ...)`），并避免后置同名遮蔽/重赋值污染先前派生的子组。
    """
    functions = list(re.finditer(r"^func\s+(?:\([^\n]*?\)\s+)?\w+\s*\([^\n]*", clean[:start], re.M))
    if not functions:
        return False, False
    fn = functions[-1]
    signature = fn.group(0)
    base_paths = {name: "" for name in re.findall(r"(\w+)\s+\*(?:gin\.Engine|web\.Router)", signature)}
    base_carries = {name: False for name in base_paths}
    scope = clean[fn.end():start]
    scope_mask = mask[fn.end():start]
    code_chars = [ch if not quoted else " " for ch, quoted in zip(scope, scope_mask)]
    code = "".join(code_chars)

    # 跟踪花括号块深度：用于隔离 `:=` 同名遮蔽与避免把 `if { g.Use(...) }` 当成无条件守卫。
    scopes = [(dict(base_paths), dict(base_carries))]
    brace_offsets = []
    for idx, ch in enumerate(code):
        if ch in "{}":
            brace_offsets.append((idx, ch))

    def lookup(name):
        for pmap, cmap in reversed(scopes):
            if name in pmap:
                return pmap[name], cmap.get(name, False)
        return None, False

    def assign(name, op, path, has_csrf):
        if op == ":=":
            scopes[-1][0][name] = path
            scopes[-1][1][name] = has_csrf
            return
        for pmap, cmap in reversed(scopes):
            if name in pmap:
                pmap[name] = path
                cmap[name] = has_csrf
                return
        scopes[-1][0][name] = path
        scopes[-1][1][name] = has_csrf

    def resolve_base(expr, offset):
        base = strip_chained_modifiers(expr)
        # 同一接收者连续 Group 时，内层链的前缀和中间件都被外层继承。
        if base.endswith(")") and ".Group(" in base:
            _, quoted = strip_comments(base)
            for at, body in iter_calls(base, quoted, ".Group("):
                if at + len(body) + len(".Group()") != len(base):
                    continue
                args = split_args(body)
                if not args or not args[0].startswith(('"', '`')):
                    return None, False
                path, guarded = resolve_base(base[:at], offset)
                if path is None:
                    return None, False
                part = first_string_literal(args[0])
                return (path.rstrip("/") + "/" + part.lstrip("/") if part else path,
                        guarded or group_has_csrf(args[1:], scope[:offset], scope_mask[:offset], signature, csrf_names))
        if not base:
            return None, False
        path, ok = lookup(base)
        if path is not None:
            return path, ok
        if base.endswith(".Router") and re.fullmatch(r"[\w.]+", base):
            return "", False
        return None, False

    events = []
    for idx, ch in brace_offsets:
        events.append((idx, 0, "brace", ch))
    for offset, args_text in iter_calls(scope, scope_mask, ".Group("):
        events.append((offset, 1, "group", args_text))
    for offset, args_text in iter_calls(scope, scope_mask, ".Use("):
        events.append((offset, 1, "use", args_text))
    for m in re.finditer(r"(?m)^[ \t]*(\w+)\s*(:?=)\s*([^;\n]+)$", scope):
        # 含 `.Group(` 的赋值已由 group 事件处理；这里处理纯协议/场景派生 `sub := parent.JSON()`。
        rhs = m.group(3).strip()
        if ".Group(" in rhs or not re.search(r"\.(?:Scene|Page|Fragment|SuccessFragment|Action|JSON|Stream)\(", rhs):
            continue
        events.append((m.start(), 2, "alias", (m.group(1), m.group(2), rhs)))

    events.sort(key=lambda item: (item[0], item[1]))
    top_scope = True
    for offset, _, kind, payload in events:
        if kind == "brace":
            if payload == "{":
                scopes.append(({}, {}))
                top_scope = False
            elif len(scopes) > 1:
                scopes.pop()
                top_scope = len(scopes) == 1
            continue
        if kind == "group":
            args = split_args(payload)
            if not args or not args[0].startswith(('"', '`')):
                continue
            line_start = scope.rfind("\n", 0, offset) + 1
            before = scope[line_start:offset]
            assignment = re.search(r"(\w+)\s*(:?=)\s*(.+)$", before)
            if not assignment:
                continue
            lhs, op, rhs = assignment[1], assignment[2], assignment[3]
            base, parent_csrf = resolve_base(rhs, offset)
            if base is None:
                # 遮蔽或重赋值为非 Router 表达式时，清除本作用域内同名旧记录。
                if op == ":=" or lookup(lhs)[0] is not None:
                    assign(lhs, op, None, False)
                continue
            part = first_string_literal(args[0])
            full_path = base.rstrip("/") + "/" + part.lstrip("/") if part else base
            has_csrf = parent_csrf or group_has_csrf(
                args[1:], scope[:offset], scope_mask[:offset], signature, csrf_names)
            assign(lhs, op, full_path, has_csrf)
            continue
        if kind == "use":
            # 只有函数顶层无条件 `.Use(...)` 才能证明整组受保护。
            if not top_scope or not mentions_csrf(payload, csrf_names):
                continue
            owner = receiver_of(scope, offset)
            path, _ = lookup(owner)
            if path is not None:
                for pmap, cmap in reversed(scopes):
                    if owner in pmap:
                        cmap[owner] = True
                        break
            continue
        if kind == "alias":
            lhs, op, rhs = payload
            base, parent_csrf = resolve_base(rhs, offset)
            if base is not None:
                assign(lhs, op, base, parent_csrf)

    # 解析注册点接收者：先剥离末尾链式修饰（如 `returns.Fragment().POST(...)`）。
    line_start = clean.rfind("\n", 0, start) + 1
    before = clean[line_start:start]
    owner_expr = strip_chained_modifiers(before)
    owner = owner_expr.split(".")[-1] if re.fullmatch(r"[\w.]+", owner_expr) else ""
    if not owner:
        owner = chained_group_receiver(clean, start)
    path, ok = lookup(owner) if owner else (None, False)
    if path is None:
        return False, False
    full = path.rstrip("/") + "/" + route.lstrip("/")
    if not full.startswith("/api/site/"):
        return False, False
    return True, ok


def site_api_route(clean, mask, start, route):
    """只判完整路径是否落在 /api/site/ 访客面（不含 CSRF 链判定）。"""
    return site_chain(clean, mask, start, route, set())[0]


def load_allow():
    entries = {}
    if not os.path.isfile(ALLOW_FILE):
        return entries
    with open(ALLOW_FILE, encoding="utf-8") as fh:
        for raw in fh:
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            target, _, reason = line.partition("\t")
            parts = target.split(None, 2)
            if len(parts) != 3:
                continue
            method, path, route = parts
            entries[(method.upper(), path.strip(), route.strip())] = reason.strip()
    return entries


def iter_write_calls(clean, mask):
    """产出 (method, 调用起点下标, 参数文本)：POST/PUT/PATCH/DELETE 四种写方法注册点。"""
    for method in WRITE_METHODS:
        for start, args_text in iter_calls(clean, mask, f".{method}("):
            yield method, start, args_text


def scan_source(rel, clean, mask, allow, csrf_names, proofs=None):
    """扫一个已去注释的源文件，返回 (hits, used, stats)。

    hits 项：(rel, line, method, route, kind)，kind ∈ {"casbin", "site-csrf"}。
    """
    hits = []
    used = set()
    stats = {"total": 0, "route_group": 0, "guarded": 0, "allowed": 0, "site_api": 0}
    guarded = fragment_guards(clean, mask)
    if proofs is None:
        proofs = route_proofs([(rel, clean, mask)]).get(rel, {})
    for method, start, args_text in iter_write_calls(clean, mask):
        args = split_args(args_text)
        if len(args) < 2:
            continue
        stats["total"] += 1
        route = first_string_literal(args[0])
        # 访客面先于后台组链判定：/api/site 写端点即使挂在已鉴权 Router 变量上，
        # 也必须由访客 CSRF 中间件或豁免清单保护。
        is_site, csrf_ok = site_chain(clean, mask, start, route, csrf_names)
        if is_site:
            if csrf_ok or mentions_csrf(" ".join(args[1:]), csrf_names):
                stats["site_api"] += 1
                continue
            key = (method, rel, route)
            if key in allow:
                used.add(key)
                stats["allowed"] += 1
                continue
            hits.append((rel, line_of(clean, start), method, route, "site-csrf"))
            continue
        proof = proofs.get(str(start))
        if proof and proof.startswith("/"):
            route = proof + route
        if proof == "route_group":
            stats["route_group"] += 1
            continue
        if start in guarded or proof == "guarded":
            stats["guarded"] += 1
            continue
        key = (method, rel, route)
        if key in allow:
            used.add(key)
            stats["allowed"] += 1
            continue
        hits.append((rel, line_of(clean, start), method, route, "casbin"))
    return hits, used, stats


def main():
    allow = load_allow()
    used = set()
    hits = []
    stats = {"total": 0, "route_group": 0, "guarded": 0, "allowed": 0, "site_api": 0}

    sources = []
    for rel in iter_go_files():
        with open(os.path.join(ROOT, rel), encoding="utf-8") as fh:
            src = fh.read()
        clean, mask = strip_comments(src)
        sources.append((rel, clean, mask))
    csrf_by_dir = scoped_csrf_names(sources)

    proofs = route_proofs(sources)
    for rel, clean, mask in sources:
        csrf_names = csrf_by_dir.get(os.path.dirname(rel), {"VisitorCSRFMiddleware"})
        file_hits, file_used, file_stats = scan_source(rel, clean, mask, allow, csrf_names, proofs.get(rel, {}))
        hits.extend(file_hits)
        used |= file_used
        for key, value in file_stats.items():
            stats[key] += value

    stale = sorted(k for k in allow if k not in used)

    if hits:
        print("✗ 写端点没有鉴权（后台未挂 Casbin / 访客面未挂访客 CSRF 中间件，且未在豁免清单里登记理由）：", file=sys.stderr)
        for rel, line, method, route, kind in hits:
            mark = "  [访客面 /api/site/ 缺访客 CSRF 中间件]" if kind == "site-csrf" else ""
            print(f"    {rel}:{line}  {method} {route}{mark}", file=sys.stderr)
        print(
            "  修法：后台写端点与相邻端点同形，按本路由授权用 RouteAuthz()，共享授权用 CasbinMiddlewareForPath(\"<对应 API 路径>\")；"
            "/api/site/ 访客写端点挂 VisitorCSRFMiddleware（或由组合根 PublicMiddleware / SiteMiddleware 注入）；"
            "确认不需要鉴权（公开端点 / 验签回调 / 只读端点）就登记到 scripts/page-endpoint-authz-allow.txt。",
            file=sys.stderr,
        )

    if stale:
        print("✗ 豁免清单有过期条目（已不再命中，别留下只增不减的清单）：", file=sys.stderr)
        for method, rel, route in stale:
            print(f"    {method} {rel}  {route}", file=sys.stderr)

    summary = (
        f"写端点注册点 {stats['total']} 个（POST/PUT/PATCH/DELETE）："
        f"RouteGroup（装配层挂链）{stats['route_group']}、显式 Casbin {stats['guarded']}、"
        f"访客面（挂访客 CSRF）{stats['site_api']}、豁免 {stats['allowed']}"
    )

    if hits or stale:
        print(f"扫描 {summary}、违规 {len(hits)}、过期豁免 {len(stale)}", file=sys.stderr)
        return 1

    print(f"✓ 页面写端点鉴权齐备（{summary}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
