"""从本地 The7 归档静态提取 FSE 和传统样式及原生样板，不运行 WordPress 或第三方脚本。"""

from __future__ import annotations

import argparse
import json
import re
from hashlib import sha256
from pathlib import Path
from zipfile import ZipFile

if __package__:
    from .presets import (
        evidence_item,
        flatten,
        put,
        tokens_from_json,
        validate_settings,
    )
    from .the7_patterns import sample
else:
    from presets import evidence_item, flatten, put, tokens_from_json, validate_settings
    from the7_patterns import sample

BASE = "dt-the7/fse/versions/"
LIST = "https://repo.the7.io/demo-content/list.json"


def digest(raw):
    return sha256(raw).hexdigest()


def save(path, obj):
    path.write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n", encoding="utf8")


def add(settings, evidence, target, expression, raw_value, value, source, checksum):
    if not value or target in flatten(settings):
        return
    put(settings, target, value)
    evidence.append({**evidence_item(source, checksum, expression, target, value), "raw": raw_value})


def fse(raw, name):
    text = raw.decode()
    data = json.loads(text)
    settings, evidence = tokens_from_json(data, name, text)
    values = flatten(data)
    for e in evidence:
        expressions = e["expression"].split(" -> ")[0].split(" = ")
        e["raw"] = {p: values.get(p, e["value"]) for p in expressions}
    checksum = digest(raw)

    def record(target, expr, original, value):
        add(settings, evidence, target, expr, original, value, name, checksum)

    names = {
        "primary": ("bbe-primary-500", "accent-1"),
        "secondary": ("bbe-secondary-500", "accent-2"),
        "accent": ("bbe-primary-600", "accent-1-dark"),
        "surface": ("bbe-neutral-050", "background-2"),
        "border": ("bbe-neutral-200", "separators"),
        "background": ("bbe-neutral-000", "background-1"),
    }
    for i, item in enumerate(data["settings"]["color"]["palette"]):
        for key, slugs in names.items():
            if item["slug"] in slugs:
                record("colors." + key, f"settings.color.palette[{i}].color", item, item["color"])
    for i, item in enumerate(data["settings"]["typography"]["fontSizes"]):
        p = "styles.elements.h1.typography.fontSize"
        if values.get(p) == f"var(--wp--preset--font-size--{item['slug']})":
            record(
                "typography.heading.fontSize",
                f"{p} -> settings.typography.fontSizes[{i}].size",
                values[p],
                item["size"],
            )
    return validate_settings(settings), evidence


def literal_fields(text):
    """只认源包导出的独立标量行及其缩进层级。拒绝函数、拼接、转义和跨行内容。"""
    parents = []
    values = {}
    for i, line in enumerate(text.splitlines(), start=1):
        m = re.fullmatch(r"( +)'([a-zA-Z0-9_-]+)' => *(?:'([^'\\]*)',)?", line)
        if not m or len(m[1]) % 2:
            continue
        level = len(m[1]) // 2 - 1
        if level > len(parents):
            continue
        parents = parents[:level]
        if m[3] is None:
            parents.append(m[2])
            continue
        key = ".".join([*parents, m[2]])
        if key in values:
            raise ValueError(f"重复的来源字段 {key}")
        values[key] = (i, m[3])
    return values


def classic(raw, name):
    fields = literal_fields(raw.decode())
    settings = {"schemaVersion": 1}
    checksum = digest(raw)
    evidence = []

    def get(key):
        return fields.get(key, (None, ""))[1]

    def record(target, key, value=None, conditions=(), rule=""):
        if not get(key):
            return
        source_keys = [key, *conditions]
        expr = " + ".join(f"{k} (L{fields[k][0]})" for k in source_keys)
        add(
            settings,
            evidence,
            target,
            expr + rule,
            {k: get(k) for k in source_keys},
            get(key) if value is None else value,
            name,
            checksum,
        )

    for target, key in {
        "colors.text": "content-primary_text_color",
        "colors.heading": "content-headers_color",
        "colors.background": "general-bg_color",
        "colors.surface": "general-content_boxes_bg_color",
        "typography.link.color": "content-links_color",
        "typography.body.fontFamily": "fonts-font_family",
        "typography.body.fontSize": "fonts-normal_size.font_size",
        "typography.body.lineHeight": "fonts-normal_size.line_height",
        "typography.heading.fontSize": "fonts-h1-typography.responsive_font_size.desktop",
        "button.radius": "buttons-m_border_radius",
        "button.borderWidth": "buttons-m_border_width",
        "surface.radius": "general-border_radius",
    }.items():
        record(target, key)
    for key, target in [
        ("fonts-h1-typography.font_family", "typography.heading"),
        ("buttons-m-typography.font_family", "button"),
    ]:
        family, _, weight = get(key).partition(":")
        if target != "button":
            record(target + ".fontFamily", key, family, rule=" → 字族")
        if re.fullmatch("[1-9]00", weight):
            record(target + ".fontWeight", key, weight, rule=" → 字重")
    padding = "buttons-m_padding"
    parts = get(padding).split()
    if len(parts) == 4:
        for axis, i in [("X", 1), ("Y", 0)]:
            if parts[i] == parts[i + 2]:
                record("button.padding" + axis, padding, parts[i], rule=" → 对称" + axis + "轴")

    def color(target, key, mode, conditions=()):
        if get(mode) == "color":
            record(target, key, conditions=(mode, *conditions))
        if get(mode) == "gradient":
            stops = re.findall(r"\|(#[A-Fa-f0-9]{6})\b", get(key + "_gradient"))
            if stops:
                record(target, key + "_gradient", stops[0], (mode, *conditions), " → 渐变首色")

    color("colors.primary", "general-accent_bg_color", "general-accent_color_mode")
    for target, key in [
        ("background", "buttons-color"),
        ("color", "buttons-text_color"),
        ("hoverBackground", "buttons-hover_color"),
        ("hoverColor", "buttons-text_hover_color"),
    ]:
        mode = key + "_mode"
        if get(mode) == "accent":
            color("button." + target, "general-accent_bg_color", "general-accent_color_mode", (mode,))
        else:
            color("button." + target, key, mode)
    return validate_settings(settings), evidence


def demos(archive, listing):
    source = "dt-the7/inc/class-the7-remote-api.php"
    api = archive.read(source)
    if LIST.encode() not in api:
        raise ValueError("公开演示清单来源已变化")
    report = {
        "state": "not-fetched",
        "source": source,
        "sha256": digest(api),
        "catalog": LIST,
        "reason": "包内无整站演示内容。本轮仅转换模板和样式预设，未请求演示下载。",
        "demos": [],
    }
    if listing:
        raw = listing.read_bytes()
        report["catalogSHA256"] = digest(raw)
        for item in json.loads(raw).values():
            report["demos"].append(
                {key: item.get(key) for key in ("id", "title", "link", "tags", "required_plugins")}
            )
    return report


def convert(path, output, listing=None):
    presets = output / "presets"
    presets.mkdir(parents=True, exist_ok=True)
    styles = {}
    reports = {}
    by_value = {}
    with ZipFile(path) as archive:
        entries = archive.infolist()
        if (
            len(entries) > 12000
            or sum(e.file_size for e in entries) > 256 * 1024**2
            or len(set(archive.namelist())) != len(entries)
        ):
            raise ValueError("归档条目过多、重名或超出容量上限")
        bad = archive.testzip()
        if bad:
            raise ValueError(f"归档 CRC 未通过 {bad}")
        for name in sorted(archive.namelist(), reverse=True):
            full = re.fullmatch(BASE + r"(v\d+)/(?:theme|styles/(fse-[\w-]+))\.json", name)
            skin = re.fullmatch(r"dt-the7/inc/presets/((?:skin|wizard)[0-9]+[a-z]?)\.php", name)
            if not full and not skin:
                continue
            raw = archive.read(name)
            key = full[1] + "-" + (full[2] or "theme") if full else skin[1]
            settings, evidence = (fse if full else classic)(raw, name)
            if {e["target"]: e["value"] for e in evidence} != {
                k: v for k, v in flatten(settings).items() if k != "schemaVersion"
            }:
                raise ValueError(f"缺少样式证据 {name}")
            canonical = by_value.setdefault(json.dumps(settings, sort_keys=True), key)
            reports[key] = {"source": name, "sha256": digest(raw), "preset": canonical, "fields": evidence}
            styles[key] = settings
        theme, layout = sample(archive, styles)
        catalog = demos(archive, listing)
    expected = set(by_value.values())
    if any(p.stem not in expected for p in presets.glob("*.json")):
        raise ValueError("预设目录混有其他数据，请选择空目录")
    save(output / "verification.json", {"state": "unverified"})
    for key in sorted(expected):
        save(presets / (key + ".json"), styles[key])
    save(output / "theme.json", theme)
    save(
        output / "mapping.json",
        {
            "archive": path.name,
            "sha256": digest(path.read_bytes()),
            "sources": reports,
            "layout": layout,
            "scope": "样式样板和原生区块，未转换原 demo 整站。字体只保留来源声明和系统回落。",
        },
    )
    save(output / "demos.json", catalog)
    return {
        "sources": len(reports),
        "styles": len(expected),
        "pages": len(theme["pages"]),
        "demoList": len(catalog["demos"]),
        "demoImport": catalog["state"],
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--demo-list", type=Path)
    args = parser.parse_args()
    print(convert(args.archive, args.output, args.demo_list))
