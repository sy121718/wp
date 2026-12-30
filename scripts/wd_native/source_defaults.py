"""静态读取本机 PHP 字面默认值与 WXR 序列化数据；不加载或执行第三方代码。"""

import ast
import re
from functools import lru_cache


def split_top(text, separator=","):
    result, start, depth, quote, escaped = [], 0, 0, "", False
    for i, char in enumerate(text):
        if quote:
            if escaped:
                escaped = False
            elif char == "\\":
                escaped = True
            elif char == quote:
                quote = ""
        elif char in "\"'":
            quote = char
        elif char in "([":
            depth += 1
        elif char in ")]":
            depth -= 1
        elif char == separator and depth == 0:
            result.append(text[start:i].strip())
            start = i + 1
    result.append(text[start:].strip())
    return result


def array_fields(text):
    text = text.strip()
    if text.startswith("array(") and text.endswith(")"):
        body = text[6:-1]
    elif text.startswith("[") and text.endswith("]"):
        body = text[1:-1]
    else:
        raise ValueError("不是 PHP 字面数组")
    result = {}
    for part in split_top(body):
        match = re.match(r"^('(?:\\.|[^'])*'|\"(?:\\.|[^\"])*\"|\d+)\s*=>\s*(.*)$", part, re.DOTALL)
        if match:
            result[str(literal(match[1]))] = match[2].strip()
    return result


def literal(text):
    text = text.strip()
    if text in ("true", "false", "null"):
        return {"true": True, "false": False, "null": None}[text]
    if re.fullmatch(r"-?\d+(?:\.\d+)?", text):
        return float(text) if "." in text else int(text)
    if len(text) >= 2 and text[0] == text[-1] and text[0] in "\"'":
        # 禁止 PHP 双引号插值，仅解码静态字符串。
        if text[0] == '"' and "$" in text:
            raise ValueError("动态 PHP 字符串不是静态默认值")
        return ast.literal_eval(text)
    if text.startswith(("array(", "[")):
        fields = array_fields(text)
        if fields:
            return {k: literal(v) for k, v in fields.items()}
        body = text[6:-1] if text.startswith("array(") else text[1:-1]
        return [literal(v) for v in split_top(body) if v]
    raise ValueError("默认值包含动态表达式，未执行")


def calls(text, marker):
    """只提取平衡括号内的源码文本，支持字符串中的括号。"""
    for match in re.finditer(re.escape(marker) + r"\s*\(", text):
        start = match.end()
        depth, quote, escaped = 1, "", False
        for i in range(start, len(text)):
            c = text[i]
            if quote:
                if escaped:
                    escaped = False
                elif c == "\\":
                    escaped = True
                elif c == quote:
                    quote = ""
            elif c in "\"'":
                quote = c
            elif c == "(":
                depth += 1
            elif c == ")":
                depth -= 1
                if not depth:
                    yield text[start:i], text[: match.start()].count("\n") + 1
                    break


def theme_root(data):
    for candidate in [data, *data.parents]:
        if (candidate / "footer.php").is_file() and (candidate / "inc").is_dir():
            return candidate
    return None


@lru_cache(maxsize=8)
def option_defaults(root):
    result = {}
    for path in sorted((root / "inc/admin/settings").glob("*.php")):
        for body, line in calls(path.read_text(), "Options::add_field"):
            try:
                fields = array_fields(body.strip())
                if "id" not in fields or "default" not in fields:
                    continue
                key, value = literal(fields["id"]), literal(fields["default"])
            except (ValueError, SyntaxError):
                # 动态定义留作未知；消费者在实际缺字段时明确报告，不伪造默认值。
                continue
            result[key] = {
                "value": value,
                "source": str(path.relative_to(root)),
                "sourceField": f"Options::add_field@{line}.default",
            }
    return result


def decode_data(raw):
    """解码 PHP serialize 的纯标量/数组；拒绝对象、引用和尾随内容。"""
    if not isinstance(raw, str):
        return raw
    data = raw.encode("utf8")
    pos = 0

    def parse(depth=0):
        nonlocal pos
        if depth > 80 or pos >= len(data):
            raise ValueError("序列化数据层级或长度无效")
        kind = chr(data[pos])
        pos += 1
        if kind == "N" and data[pos : pos + 1] == b";":
            pos += 1
            return None
        if data[pos : pos + 1] != b":":
            raise ValueError("序列化数据分隔符无效")
        pos += 1
        end = data.find(b":", pos) if kind in ("s", "a") else data.find(b";", pos)
        if end < 0:
            raise ValueError("序列化数据截断")
        length = data[pos:end]
        pos = end + 1
        if kind in ("i", "b", "d"):
            if kind == "d":
                return float(length)
            value = int(length)
            if kind == "b" and value not in (0, 1):
                raise ValueError("无效布尔值")
            return bool(value) if kind == "b" else value
        if kind == "s":
            size = int(length)
            if size < 0 or data[pos : pos + 1] != b'"' or data[pos + size + 1 : pos + size + 3] != b'";':
                raise ValueError("序列化字符串长度无效")
            value = data[pos + 1 : pos + size + 1].decode("utf8")
            pos += size + 3
            return value
        if kind == "a":
            size = int(length)
            if not 0 <= size <= 100000 or data[pos : pos + 1] != b"{":
                raise ValueError("序列化数组无效")
            pos += 1
            pairs = []
            for _ in range(size):
                key = parse(depth + 1)
                value = parse(depth + 1)
                if not isinstance(key, (str, int)):
                    raise TypeError("数组键不是标量")
                pairs.append((key, value))
            if data[pos : pos + 1] != b"}":
                raise ValueError("序列化数组未闭合")
            pos += 1
            if [k for k, _ in pairs] == list(range(size)):
                return [v for _, v in pairs]
            return dict(pairs)
        raise ValueError("拒绝对象、引用或未知序列化类型")

    result = parse()
    if pos != len(data):
        raise ValueError("序列化数据有尾随内容")
    return result


def source_versions(root):
    """读取当前授权包的真实注册项，忽略动态演示URL，不用旧版注册表补名。"""
    path = root / "inc/configs/versions.php"
    for body, _ in calls(path.read_text(), "apply_filters"):
        args = split_top(body)
        if len(args) < 2 or literal(args[0]) != "woodmart_get_versions_to_import":
            continue
        result = {}
        for key, value in array_fields(args[1]).items():
            fields = array_fields(value)
            item = {k: literal(fields[k]) for k in ("title", "type", "base", "process") if k in fields}
            result[key] = item
        return result
    raise ValueError("未找到当前包版本注册表")


def resolve_font_family(value, options, seen=()):
    """typography.php 的CSS变量映射；保留未知变量为错误，不当作字体名下载。"""
    aliases = {
        "--wd-text-font": "text-font",
        "--wd-title-font": "primary-font",
        "--wd-entities-title-font": "post-titles-font",
        "--wd-alternative-font": "secondary-font",
    }
    if not isinstance(value, str):
        return value
    match = re.fullmatch(r"var\(\s*(--[a-z-]+)\s*\)", value.strip())
    if not match:
        return value
    key = aliases.get(match[1])
    if not key or key in seen:
        raise ValueError("字体变量未知或形成循环：" + value)
    rows = options.get(key) or []
    if not isinstance(rows, list) or not rows or not rows[0].get("font-family"):
        raise ValueError("字体变量缺少对应来源选项：" + value)
    return resolve_font_family(rows[0]["font-family"], options, (*seen, key))


@lru_cache(maxsize=8)
def footer_configs(root):
    path = root / "inc/functions.php"
    for body, line in calls(path.read_text(), "apply_filters"):
        args = split_top(body)
        if len(args) > 1 and args[0].strip("'\"") == "woodmart_footer_configs_array":
            return literal(args[1]), {
                "source": "inc/functions.php",
                "sourceField": f"woodmart_footer_configs_array@{line}",
            }
    raise ValueError("未找到来源页脚列配置")


@lru_cache(maxsize=8)
def standard_fonts(root):
    path = root / "inc/configs/standard-fonts.php"
    for body, _ in calls(path.read_text(), "apply_filters"):
        args = split_top(body)
        if len(args) > 1 and args[0].strip("'\"") == "woodmart_get_standard_fonts":
            return {label: css for css, label in literal(args[1]).items()}
    raise ValueError("未找到来源系统字体配置")
