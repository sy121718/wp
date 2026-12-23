#!/usr/bin/env python3
# 扫描 Jet 模板中的旧授权集合，忽略注释。
import glob
import re

JET_COMMENT = re.compile(r"\{\*.*?\*\}", re.S)
HTML_COMMENT = re.compile(r"<!--.*?-->", re.S)
BAD = re.compile(r"\b(?:PermSet|Buttons)\s*\[")


def strip_comments(src: str) -> str:
    """把注释整段换成等长空白（保留行号与列位置）。"""
    blank = lambda m: re.sub(r"[^\n]", " ", m.group(0))
    return HTML_COMMENT.sub(blank, JET_COMMENT.sub(blank, src))


def main() -> int:
    files = sorted(path for root in ("internal/templates", "pkg/view/ui/templates")
                   for path in glob.glob(root + "/**/*.html", recursive=True))
    for path in files:
        src = strip_comments(open(path, encoding="utf-8").read())
        for lineno, line in enumerate(src.split("\n"), 1):
            if BAD.search(line):
                print(f"{path}:{lineno}:{line.strip()}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
