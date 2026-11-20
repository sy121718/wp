#!/usr/bin/env python3
"""CSS 前缀成对门禁。

为什么需要：前缀缺失是**静默失效**——Safari 不认识未加前缀的属性时整条声明被丢弃，
页面不报错、日志干净，只是控件看起来"没生效"。这类问题只能靠静态判据兜住。

判据：同一个规则块内，需要前缀的属性必须同时出现标准写法与 `-webkit-` 写法。
按**规则块**而不是按文件比对：一个文件里某处写全了，不能替另一处漏写的兜底。

判据表只登记**本项目浏览器基线内仍然必需**的属性：
  后台基线 Chrome/Edge 110、Safari 16.4、Firefox 110
  前台基线 Chrome 90、Safari 15.0、Firefox 90
`clip-path` 在 Safari 15 起无前缀可用，因此**不**登记；`mask` / `user-select` /
`appearance` / `backdrop-filter` 在基线内仍需要 `-webkit-`。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

NEED_WEBKIT = {
    "user-select": "Safari 基线内只认 -webkit-user-select",
    "appearance": "Safari 15 仍只认 -webkit-appearance",
    "mask": "Safari 基线内只认 -webkit-mask",
    "mask-image": "Safari 基线内只认 -webkit-mask-image",
    "mask-position": "Safari 基线内只认 -webkit-mask-position",
    "mask-repeat": "Safari 基线内只认 -webkit-mask-repeat",
    "mask-size": "Safari 基线内只认 -webkit-mask-size",
    "backdrop-filter": "Safari 基线内只认 -webkit-backdrop-filter",
    "text-size-adjust": "移动端 Safari 只认 -webkit-text-size-adjust",
    "box-orient": "旧版 WebKit 的 -webkit-box 布局配套属性",
}

SKIP_PREFIXES = ("internal/templates/static/vendor/",)
SKIP_SUFFIXES = (".min.css", ".css.gz")

SCAN_ROOTS = (
    Path("pkg/builder/components"),
    Path("internal/builder/extensions"),
    Path("pkg/view/ui/assets"),
    Path("internal/templates/static"),
)

# 前缀可选；属性名从第二组取。允许同一行写多条声明（按 ; 切分后逐条匹配）。
DECL_RE = re.compile(r"(-[a-z]+-)?([a-z][a-z-]*)\s*:")


def iter_files():
    for root in SCAN_ROOTS:
        if not root.is_dir():
            continue
        for path in sorted(root.rglob("*.css")):
            rel = path.as_posix()
            if rel.startswith(SKIP_PREFIXES) or rel.endswith(SKIP_SUFFIXES):
                continue
            yield path, rel


def strip_comments_keep_lines(text: str) -> str:
    """去注释但保留换行，避免行号整体偏移。"""
    def repl(m: re.Match[str]) -> str:
        return "\n" * m.group(0).count("\n")
    return re.sub(r"/\*.*?\*/", repl, text, flags=re.S)


def iter_blocks(text: str):
    """产出最内层规则块：(起始行号, [(行号, 声明文本), ...])。

    只看大括号层级；DSL 的 `@if/@each` 不带大括号，因此会被并进同一块 ——
    这正是想要的：一个分支补了前缀、另一个分支漏了，不能算通过。
    """
    depth = 0
    start_line = 1
    start_idx = 0
    line = 1
    for idx, ch in enumerate(text):
        if ch == "\n":
            line += 1
        elif ch == "{":
            if depth == 0:
                start_line, start_idx = line, idx + 1
            depth += 1
        elif ch == "}":
            if depth == 0:
                continue
            depth -= 1
            if depth == 0:
                yield start_line, start_idx, idx


def declarations_with_lines(body: str, first_line: int):
    """把块正文按 ; 切成声明，返回 (行号, 声明)。支持一行多条。"""
    line = first_line
    out = []
    chunk = ""
    chunk_line = line
    for ch in body:
        if ch == "\n":
            line += 1
        if ch == ";":
            if chunk.strip():
                out.append((chunk_line, chunk))
            chunk, chunk_line = "", line
            continue
        if not chunk.strip() and not ch.isspace():
            chunk_line = line
        chunk += ch
    if chunk.strip():
        out.append((chunk_line, chunk))
    return out


def scan(path: Path, rel: str) -> list[str]:
    text = strip_comments_keep_lines(path.read_text(encoding="utf-8", errors="ignore"))
    violations = []
    for start_line, begin, end in iter_blocks(text):
        body = text[begin:end]
        # 块首行可能自带声明（`{ display: flex; }`），行号从起始行算起。
        decls = declarations_with_lines(body, start_line)
        present = set()
        for _, decl in decls:
            for m in DECL_RE.finditer(decl):
                present.add((m.group(1) or "") + m.group(2))
        for decl_line, decl in decls:
            for m in DECL_RE.finditer(decl):
                prefix, prop = m.group(1) or "", m.group(2)
                if prefix or prop not in NEED_WEBKIT:
                    continue
                if "-webkit-" + prop not in present:
                    snippet = " ".join(decl.split())[:60]
                    violations.append(
                        f"{rel}:{decl_line} `{snippet}` 缺少 `-webkit-{prop}`"
                        f"（{NEED_WEBKIT[prop]}）"
                    )
    return violations


def main() -> int:
    all_violations: list[str] = []
    scanned = 0
    for path, rel in iter_files():
        scanned += 1
        all_violations.extend(scan(path, rel))

    if all_violations:
        for v in all_violations:
            print(f"✗ {v}", file=sys.stderr)
        print(
            f"\n✗ CSS 前缀门禁未通过：{len(all_violations)} 处（扫描 {scanned} 个文件）。"
            "修法：在同一规则块内补 `-webkit-<属性>` 声明，标准写法保留在后。",
            file=sys.stderr,
        )
        return 1

    print(f"✓ CSS 前缀成对（扫描 {scanned} 个文件，{len(NEED_WEBKIT)} 类属性）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
