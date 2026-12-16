#!/usr/bin/env python3
"""读取 theme.css 令牌校验 WCAG AA 对比度（正文 4.5:1）。

只读 theme.css，不维护第二份色值表：解析 [data-theme="light"] / [data-theme="dark"]
块里的 --c-* 令牌，校验常用前景/背景组合。任何一对低于 4.5 直接失败。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CSS = ROOT / "pkg" / "view" / "ui" / "assets" / "css" / "theme.css"

PAIRS = [
    ("--c-text", "--c-bg"),
    ("--c-text", "--c-bg-soft"),
    ("--c-text-secondary", "--c-bg"),
    ("--c-text-secondary", "--c-bg-soft"),
    ("--c-text-mute", "--c-bg"),
    ("--c-text-mute", "--c-bg-soft"),
    ("--c-text-faint", "--c-bg"),
    ("--c-text-faint", "--c-bg-soft"),
    ("--c-primary", "--c-bg"),
    ("--c-success", "--c-success-bg"),
    ("--c-warning", "--c-warning-bg"),
    ("--c-danger", "--c-danger-bg"),
    ("--c-danger", "--c-bg"),
]


def theme_tokens(css: str, theme: str):
    pattern = re.compile(r'\[data-theme="' + theme + r'"\]\s*\{([^}]*)\}', re.S)
    for m in pattern.finditer(css):
        block = m.group(1)
        if "--c-bg" not in block:
            continue
        tokens = {}
        for tm in re.finditer(r"(--c-[a-z-]+)\s*:\s*(#[0-9a-fA-F]{3,6})", block):
            tokens[tm.group(1)] = tm.group(2)
        return tokens
    return {}


def luminance(color: str) -> float:
    h = color.lstrip("#")
    if len(h) == 3:
        h = "".join(c * 2 for c in h)
    values = []
    for i in (0, 2, 4):
        c = int(h[i:i + 2], 16) / 255
        values.append(c / 12.92 if c <= 0.03928 else ((c + 0.055) / 1.055) ** 2.4)
    return 0.2126 * values[0] + 0.7152 * values[1] + 0.0722 * values[2]


def contrast(a: str, b: str) -> float:
    l1, l2 = luminance(a), luminance(b)
    if l1 < l2:
        l1, l2 = l2, l1
    return (l1 + 0.05) / (l2 + 0.05)


def main() -> int:
    css = CSS.read_text(encoding="utf-8")
    failed = 0
    checked = 0
    for theme in ("light", "dark"):
        tokens = theme_tokens(css, theme)
        if not tokens:
            print(f"✗ 读取不到 {theme} 主题令牌（theme.css 结构可能已变化）")
            return 1
        for fg, bg in PAIRS:
            if fg not in tokens or bg not in tokens:
                print(f"✗ {theme}: 缺少令牌 {fg} 或 {bg}")
                failed += 1
                continue
            checked += 1
            ratio = contrast(tokens[fg], tokens[bg])
            if ratio < 4.5:
                print(f"✗ {theme}: {fg} on {bg} 对比度 {ratio:.2f} < 4.5（{tokens[fg]} / {tokens[bg]}）")
                failed += 1
    if failed:
        print(f"✗ WCAG AA 对比度校验失败：{failed} 对不达标")
        return 1
    print(f"✓ WCAG AA 对比度通过：{checked} 组主题令牌组合全部 ≥ 4.5:1")
    return 0


if __name__ == "__main__":
    sys.exit(main())
