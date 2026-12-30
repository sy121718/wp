"""静态提取原生样式，输出现有粘贴导入 JSON 与承载样张区块的整站包。"""

import argparse
import fcntl
import hashlib
import json
import logging
import re
import subprocess
import time
from copy import deepcopy
from html import escape
from pathlib import Path

# 版本随模块加载固定，旧进程不能把修改后的磁盘文件标记为自己实际运行的代码。
_LOADED_TOOL_VERSION = hashlib.sha256(Path(__file__).read_bytes()).hexdigest()

FIELDS = {
    "colors": [
        "primary",
        "secondary",
        "accent",
        "success",
        "warning",
        "danger",
        "text",
        "heading",
        "background",
        "surface",
        "border",
        "colorSchemeMode",
    ],
    "typography.heading": ["color", "fontWeight", "fontSize", "spacing", "fontFamily"],
    "typography.body": ["color", "fontSize", "lineHeight", "fontFamily"],
    "typography.link": ["color", "hoverColor", "underline"],
    "typography": ["scale", "accent"],
    "button": [
        "background",
        "color",
        "radius",
        "fontWeight",
        "paddingY",
        "paddingX",
        "hoverBackground",
        "hoverColor",
        "borderWidth",
        "borderStyle",
        "borderColor",
        "shadow",
    ],
    "surface": ["radius", "borderWidth", "borderColor", "shadow", "density"],
    "motion": [
        "transitionDuration",
        "easing",
        "defaultEntrance",
        "viewTransitions",
        "viewTransitionStyle",
        "scrollRevealDefault",
        "scrollProgress",
    ],
    "images": ["lazyLoad", "skeleton"],
}
ALLOWED = {f"{group}.{field}" for group, fields in FIELDS.items() for field in fields}
ALIASES = {
    "colors.primary": [
        "--e-global-color-primary",
        "--wp--preset--color--primary",
        "--color-primary",
        "--primary-color",
    ],
    "colors.secondary": [
        "--e-global-color-secondary",
        "--wp--preset--color--secondary",
        "--color-secondary",
        "--secondary-color",
    ],
    "colors.accent": [
        "--e-global-color-accent",
        "--wp--preset--color--accent",
        "--color-accent",
        "--accent-color",
    ],
    "colors.text": ["--e-global-color-text", "--color-text", "--text-color", "--body-color"],
    "colors.heading": ["--color-heading", "--heading-color"],
    "colors.background": ["--color-background", "--background-color"],
    "colors.surface": ["--color-surface", "--surface-color", "--card-background"],
    "colors.border": ["--color-border", "--border-color"],
    "typography.heading.fontFamily": ["--e-global-typography-primary-font-family", "--heading-font-family"],
    "typography.body.fontFamily": ["--e-global-typography-text-font-family", "--body-font-family"],
    "typography.body.fontSize": ["--e-global-typography-text-font-size", "--body-font-size"],
    "typography.body.lineHeight": ["--e-global-typography-text-line-height", "--body-line-height"],
    "button.background": ["--button-background", "--button-bg"],
    "button.color": ["--button-color"],
    "button.radius": ["--button-border-radius", "--button-radius"],
    "button.paddingX": ["--button-padding-x"],
    "button.paddingY": ["--button-padding-y"],
    "surface.radius": ["--card-radius"],
    "surface.shadow": ["--card-shadow"],
}
COLOR_PATHS = {p for p in ALLOWED if p.startswith("colors.") and not p.endswith("Mode")}
COLOR_PATHS |= {
    p
    for p in ALLOWED
    if p.endswith((".color", ".background", ".hoverColor", ".hoverBackground", ".borderColor"))
}
DIMENSION_PATHS = {
    p
    for p in ALLOWED
    if p.endswith((".radius", ".fontSize", ".paddingX", ".paddingY", ".borderWidth", ".spacing"))
}
BOOL_PATHS = {"motion.viewTransitions", "motion.scrollRevealDefault", "images.skeleton"}
ENUMS = {
    "colors.colorSchemeMode": {"light", "dark", "auto", "toggle"},
    "surface.density": {"compact", "cozy"},
    "images.lazyLoad": {"on", "off"},
    "button.borderStyle": {"none", "solid", "dashed", "dotted", "double"},
    "typography.link.underline": {"none", "always", "hover"},
    "motion.viewTransitionStyle": {"off", "fade", "wipe-left", "clip-reveal", "scale-fade"},
    "motion.scrollProgress": {"off", "top-bar"},
}


def flatten(value, prefix=""):
    if not isinstance(value, dict):
        raise TypeError("样式必须为 JSON 对象")
    out = {}
    for key, item in value.items():
        path = f"{prefix}.{key}" if prefix else key
        if isinstance(item, dict):
            out.update(flatten(item, path))
        else:
            out[path] = item
    return out


def put(settings, path, value):
    parts = path.split(".")
    target = settings
    for part in parts[:-1]:
        target = target.setdefault(part, {})
    target[parts[-1]] = value


def validate_settings(settings):
    """本工具输出子集的严格预检；最终准入仍由 Go ParseThemeSettings/整站导入校验。"""
    if not isinstance(settings, dict):
        raise TypeError("样式必须为 JSON 对象")
    values = flatten(settings)
    for path, value in values.items():
        if path == "schemaVersion":
            if type(value) is not int or value != 1:
                raise ValueError("只输出 schemaVersion=1")
            continue
        if path not in ALLOWED:
            raise ValueError(f"本工具不支持的原生样式字段 {path}")
        if path in BOOL_PATHS:
            if type(value) is not bool:
                raise ValueError(f"{path} 必须为布尔值")
            continue
        if not isinstance(value, str) or not value.strip() or len(value) > 300:
            raise ValueError(f"{path} 必须为非空样式字符串")
        if re.search(r"[;{}<>\\\n\r]|url\s*\(|(?:https?|file|javascript):", value, re.IGNORECASE):
            raise ValueError(f"{path} 包含不支持的样式内容")
        if path in ENUMS and value not in ENUMS[path]:
            raise ValueError(f"{path} 非法选项 {value}")
        if path in COLOR_PATHS and not re.fullmatch(
            r"#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})|(?:rgb|hsl)a?\([0-9.% ,/+\-]+\)|transparent|currentColor|black|white",
            value,
        ):
            raise ValueError(f"{path} 不是可静态核对的颜色")
        if path in DIMENSION_PATHS and not re.fullmatch(
            r"0|(?:\d+(?:\.\d+)?|\.\d+)(?:px|rem|em|%|vh|vw|ch)", value
        ):
            raise ValueError(f"{path} 不是可静态核对的尺寸")
        if (
            path.endswith(("fontFamily", ".accent"))
            and path.startswith("typography")
            and not re.fullmatch(r"[A-Za-z0-9 ,_\-.'\"]+", value)
        ):
            raise ValueError(f"{path} 字体族不受原生契约支持")
        if path == "typography.scale" and not 1.05 <= float(value) <= 1.6:
            raise ValueError("排版比例超出原生范围")
    if not any(path != "schemaVersion" for path in values):
        raise ValueError("没有命中可转换的来源样式")
    return settings


def evidence_item(source, digest, expression, target, value):
    return {"source": source, "sha256": digest, "expression": expression, "target": target, "value": value}


def tokens_from_css(text, source):
    """只提取明确的 :root/custom-property 定义，不运行来源脚本或推测主题配色。"""
    clean = re.sub(r"/\*.*?\*/", "", text, flags=re.DOTALL)
    definitions = {}
    for match in re.finditer(r"([^{}]+)\{([^{}]*)\}", clean):
        selector = match[1].strip()
        if selector not in (":root", "html"):
            continue
        for item in re.finditer(r"(--[\w-]+)\s*:\s*([^;{}]+)\s*(?:;|$)", match[2]):
            value = re.sub(r"\s*!important\s*$", "", item[2]).strip()
            definitions[item[1]] = (value, selector)
    digest = hashlib.sha256(text.encode()).hexdigest()

    def resolve(value, visited):
        match = re.fullmatch(r"var\(\s*(--[\w-]+)\s*\)", value)
        if not match:
            return value
        key = match[1]
        if key in visited or key not in definitions:
            raise ValueError("变量未解析或循环引用")
        return resolve(definitions[key][0], visited | {key})

    settings = {"schemaVersion": 1}
    evidence = []
    for target, names in ALIASES.items():
        for name in names:
            if name not in definitions:
                continue
            raw, selector = definitions[name]
            try:
                value = resolve(raw, {name})
                validate_settings(_single(target, value))
            except ValueError:
                continue
            put(settings, target, value)
            evidence.append(evidence_item(source, digest, f"{selector} {name}: {raw}", target, value))
            break
    validate_settings(settings)
    return settings, evidence


def _single(target, value):
    settings = {"schemaVersion": 1}
    put(settings, target, value)
    return settings


def tokens_from_json(data, source, raw=None):
    """识别原生设置及FSE设计值；所有WP preset引用只查本文件实际定义。"""
    raw = raw if raw is not None else json.dumps(data, ensure_ascii=False)
    digest = hashlib.sha256(raw.encode()).hexdigest()
    values = flatten(data)
    references = {}
    wp_settings = data.get("settings", {})
    if not isinstance(wp_settings, dict):
        raise TypeError("settings 必须为对象")
    for group, field, value_key in [
        ("color", "palette", "color"),
        ("typography", "fontFamilies", "fontFamily"),
        ("typography", "fontSizes", "size"),
        ("spacing", "spacingSizes", "size"),
        ("shadow", "presets", "shadow"),
    ]:
        kind = {
            "palette": "color",
            "fontFamilies": "font-family",
            "fontSizes": "font-size",
            "spacingSizes": "spacing",
            "presets": "shadow",
        }[field]
        rows = wp_settings.get(group, {}).get(field, [])
        if not isinstance(rows, list):
            continue
        for index, entry in enumerate(rows):
            if isinstance(entry, dict) and isinstance(entry.get("slug"), str) and value_key in entry:
                references[(kind, entry["slug"])] = (
                    entry[value_key],
                    f"settings.{group}.{field}[{index}].{value_key}",
                )

    def resolve(value):
        if not isinstance(value, str):
            return value, ""
        match = re.fullmatch(r"var:preset\|([\w-]+)\|([\w-]+)", value) or re.fullmatch(
            r"var\(\s*--wp--preset--([\w-]+?)--([\w-]+)\s*\)", value
        )
        if not match:
            return value, ""
        if (match[1], match[2]) not in references:
            raise ValueError("WP preset引用缺少实际定义")
        return references[(match[1], match[2])]

    candidates = {key: (key, value) for key, value in values.items() if key in ALLOWED}
    for key, value in values.items():
        if key.startswith("settings.") and key[9:] in ALLOWED:
            candidates.setdefault(key[9:], (key, value))
    mappings = {
        "styles.color.text": "colors.text",
        "styles.color.background": "colors.background",
        "styles.typography.fontFamily": "typography.body.fontFamily",
        "styles.typography.fontSize": "typography.body.fontSize",
        "styles.typography.lineHeight": "typography.body.lineHeight",
        "styles.elements.heading.color.text": "colors.heading",
        "styles.elements.heading.typography.fontFamily": "typography.heading.fontFamily",
        "styles.elements.heading.typography.fontSize": "typography.heading.fontSize",
        "styles.elements.heading.typography.fontWeight": "typography.heading.fontWeight",
        "styles.elements.heading.typography.letterSpacing": "typography.heading.spacing",
        "styles.elements.link.color.text": "typography.link.color",
        "styles.elements.link.:hover.color.text": "typography.link.hoverColor",
    }
    button_fields = {
        "color.background": "background",
        "color.text": "color",
        "border.radius": "radius",
        "border.width": "borderWidth",
        "border.style": "borderStyle",
        "border.color": "borderColor",
        "typography.fontWeight": "fontWeight",
        "shadow": "shadow",
        ":hover.color.background": "hoverBackground",
        ":hover.color.text": "hoverColor",
    }
    for path, target in button_fields.items():
        for prefix in ["styles.elements.button", "styles.blocks.core/button"]:
            mappings[prefix + "." + path] = "button." + target
    for path, target in mappings.items():
        if path in values:
            candidates.setdefault(target, (path, values[path]))
    for target, sides in [("button.paddingX", ("left", "right")), ("button.paddingY", ("top", "bottom"))]:
        for prefix in ["styles.elements.button", "styles.blocks.core/button"]:
            keys = [prefix + ".spacing.padding." + side for side in sides]
            if all(key in values for key in keys):
                try:
                    a, _ = resolve(values[keys[0]])
                    b, _ = resolve(values[keys[1]])
                except ValueError:
                    continue
                if a == b:
                    candidates.setdefault(target, (" = ".join(keys), values[keys[0]]))
    for (kind, slug), (value, path) in references.items():
        if kind == "color" and slug in FIELDS["colors"]:
            candidates.setdefault("colors." + slug, (path, value))
    settings = {"schemaVersion": 1}
    evidence = []
    for target, (expression, raw_value) in candidates.items():
        try:
            value, reference = resolve(raw_value)
            validate_settings(_single(target, value))
        except (ValueError, TypeError):
            continue
        put(settings, target, value)
        evidence.append(
            evidence_item(
                source, digest, expression + (" -> " + reference if reference else ""), target, value
            )
        )
    validate_settings(settings)
    return settings, evidence


def node(kind, identity, props, children=None):
    value = {"type": "core." + kind, "id": identity, "props": props}
    if children:
        value["children"] = children
    return value


def style_package(name, slug, settings, evidence):
    validate_settings(settings)
    if not re.fullmatch(r"[a-z][a-z0-9-]{0,47}", slug) or not name.strip() or len(name) > 80:
        raise ValueError("名称或slug非法")
    mapped = {entry["target"]: entry for entry in evidence}
    for path, value in flatten(settings).items():
        if path == "schemaVersion":
            continue
        row = mapped.get(path)
        if (
            not row
            or row.get("value") != value
            or not row.get("source")
            or not row.get("expression")
            or not re.fullmatch(r"[a-f0-9]{64}", row.get("sha256", ""))
        ):
            raise ValueError(f"{path} 缺少逐字段来源证据")

    def text(identity, content, tag="p"):
        return node(
            "heading" if tag.startswith("h") else "text",
            identity,
            {"text": content, **({"tag": tag} if tag.startswith("h") else {})},
        )

    def container(identity, children, gap="24px", tag="section"):
        return node(
            "container",
            identity,
            {
                "tag": tag,
                "layout": {
                    "engine": "flex",
                    "flex": {"direction": {"desktop": "column"}, "gap": {"desktop": gap}},
                },
                "advanced": {
                    "padding": {
                        "desktop": {"top": "36px", "right": "28px", "bottom": "36px", "left": "28px"},
                        "mobile": {"top": "24px", "right": "16px", "bottom": "24px", "left": "16px"},
                    }
                },
            },
            children,
        )

    header = container("style-header", [text("style-brand", name, "h2")], "12px", "header")
    footer = container(
        "style-footer",
        [text("style-note", "原生样式样张 · 本页布局为独立制作，展示来源可核对的颜色、字体与按钮样式。")],
        "12px",
        "footer",
    )
    card = container(
        "style-card",
        [
            text("style-card-title", "让设计语言成为可复用的积木", "h2"),
            text("style-card-copy", "颜色、排版、圆角与按钮沿用已提取的样式；这里的文本与布局是原生样张。"),
            node(
                "button",
                "style-card-button",
                {
                    "text": "查看样式细节",
                    "action": "anchor",
                    "value": "style-section-details",
                    "variant": "solid",
                    "size": "md",
                    "advanced": {"interaction": {"hoverEffect": "lift", "activeEffect": "press"}},
                },
            ),
        ],
    )
    card["props"]["advanced"].update(
        {
            "backgroundColor": {"desktop": "var(--sky-c-surface, #f4f4f4)"},
            "radius": {
                "desktop": {
                    corner: settings.get("surface", {}).get("radius", "0px")
                    for corner in ["topLeft", "topRight", "bottomLeft", "bottomRight"]
                }
            },
        }
    )
    detail = container(
        "style-details",
        [
            text("style-details-heading", "字体与颜色细节", "h2"),
            text("style-details-body", "正文保持可读，按钮反馈与区块结构都由现有原生组件实现。"),
        ],
    )
    detail["props"]["anchorId"] = "style-section-details"
    document = {
        "settings": {"layout": {"mode": "full"}},
        "root": [
            container(
                "style-intro",
                [
                    text("style-title", name + " · 样式样张", "h1"),
                    text("style-subtitle", "把来源中真实存在的设计值，带入原生组件。"),
                ],
            ),
            card,
            detail,
        ],
    }
    theme = deepcopy(settings)
    theme.update(headerTemplateId="header", footerTemplateId="footer")
    return {
        "format": "go-wp-site-theme-v1",
        "name": name + " · 原生样式样张",
        "settings": theme,
        "templates": [
            {
                "key": key,
                "name": name + " · " + label,
                "entityType": key,
                "draftDocument": {"settings": {"layout": {"mode": "full"}}, "root": [root]},
            }
            for key, label, root in [("header", "页眉区块", header), ("footer", "页脚区块", footer)]
        ],
        "pages": [{"key": "home", "kind": "home", "draftPath": "/style-" + slug, "draftDocument": document}],
        "media": [],
    }


def export_library(output, name, slug, settings, evidence):
    output = Path(output)
    package = style_package(name, slug, settings, evidence)
    (output / "presets").mkdir(parents=True, exist_ok=True)
    files = {
        "theme.json": package,
        "presets/" + slug + ".json": settings,
        "mapping.json": {
            "name": name,
            "evidence": evidence,
            "support": {
                "style": "纯ThemeSettings：主题设置页粘贴导入",
                "file": "theme.json：主题库的导入整站主题入口",
                "blocks": "整站包内的原生页眉/页脚和样张区块；未注册新的业务预设键",
            },
            "limits": [
                "这是原生样式样张，不代表来源演示网站页面重建",
                "未推测缺失token；组件级显式样式仍优先于站点样式",
            ],
        },
    }
    for file, value in files.items():
        (output / file).write_text(json.dumps(value, ensure_ascii=False, indent=2))
    return package


def save_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")
    temporary.replace(path)


def frontend_css_exclusion(relative):
    markers = {"admin", "backend", "editor", "editors", "customizer", "customize"}
    for part in Path(relative).parts:
        if markers.intersection(re.split(r"[-_.]+", part.lower())):
            return f"路径或文件名 {part} 明确属于后台、编辑器或定制器用途，不纳入前台主题样式"
    return None


def process_inspection(inspection_path, work):
    inspection = json.loads(Path(inspection_path).read_text())
    digest = inspection.get("sha256", "")
    if not re.fullmatch(r"[a-f0-9]{64}", digest):
        raise ValueError("inspection 缺少来源sha256")
    static = Path(inspection.get("staticDirectory", "")).resolve()
    static_root = (work / "static").resolve()
    if not static.is_dir() or not static.is_relative_to(static_root):
        raise ValueError("静态提取目录缺失或超出工作根的static目录")
    archive = Path(inspection.get("file", digest))
    title = archive.parent.name if archive.parent.name not in ("packages", "", ".") else archive.stem
    slug = re.sub(r"[^a-z0-9]+", "-", title.lower()).strip("-")[:25] or "theme"
    package_dir = work / "native" / ("static-" + slug + "-" + digest[:12])
    package_dir.mkdir(parents=True, exist_ok=True)
    result = {
        "sha256": digest,
        "toolVersion": tool_version(),
        "theme": title,
        "sourceArchive": str(archive),
        "state": "unsupported",
        "mapped": [],
        "unsupported": [],
        "errors": [],
        "presetTypes": inspection.get("presetTypes", {}),
    }
    candidates = []
    for file in sorted(static.rglob("*")):
        if file.is_symlink() or not file.is_file():
            continue
        if file.suffix.lower() == ".css" or (
            file.suffix.lower() == ".json"
            and (
                file.name in ("theme.json", "settings.json", "theme-settings.json")
                or "styles" in file.relative_to(static).parts
            )
        ):
            candidates.append(file)
    for file in candidates:
        relative = file.relative_to(static).as_posix()
        excluded = frontend_css_exclusion(relative) if file.suffix.lower() == ".css" else None
        if excluded:
            result["unsupported"].append(
                {
                    "source": relative,
                    "sha256": hashlib.sha256(file.read_bytes()).hexdigest(),
                    "reason": excluded,
                }
            )
            continue
        if file.stat().st_size > 4 * 1024 * 1024:
            result["unsupported"].append({"source": relative, "reason": "超过4MiB静态样式分析预算"})
            continue
        try:
            text = file.read_text(encoding="utf-8-sig")
        except UnicodeError:
            result["unsupported"].append({"source": relative, "reason": "非UTF-8静态文本"})
            continue
        try:
            if file.suffix.lower() == ".json":
                data = json.loads(text)
                if not isinstance(data, dict):
                    raise ValueError("不是样式对象")
                settings, evidence = tokens_from_json(data, relative, text)
            else:
                settings, evidence = tokens_from_css(text, relative)
        except json.JSONDecodeError as error:
            result["errors"].append({"source": relative, "reason": f"JSON损坏：{error.msg}"})
            continue
        except (ValueError, TypeError) as error:
            result["unsupported"].append({"source": relative, "reason": str(error)})
            continue
        key = re.sub(r"[^a-z0-9]+", "-", file.stem.lower()).strip("-")[:24] or "style"
        key += "-" + hashlib.sha256(relative.encode()).hexdigest()[:8]
        export_library(package_dir / key, title + " · " + file.stem[:30], key, settings, evidence)
        result["mapped"].append(
            {
                "source": relative,
                "sourceFile": str(file),
                "fields": len(evidence),
                "validation": "generated; 未逐套执行真实导入",
                "presetFile": str(
                    (package_dir / key / "presets" / (key + ".json")).relative_to(work / "native")
                ),
                "folder": str((package_dir / key).relative_to(work / "native")),
            }
        )
    if result["errors"]:
        result["state"] = "error"
    elif result["mapped"]:
        result["state"] = "mapped"
    if not candidates:
        result["unsupported"].append(
            {"reason": "未发现受支持的FSE theme.json/styles JSON或CSS语义变量；未执行PHP/JS/私有DSL"}
        )
    result["output"] = str(package_dir)
    result["checkedAt"] = time.strftime("%Y-%m-%dT%H:%M:%S%z")
    save_json(package_dir / "mapping.json", result)
    return result


def tool_version():
    return _LOADED_TOOL_VERSION


def write_index(work, ledger):
    native = work / "native"
    native.mkdir(exist_ok=True)
    rows = []
    for key, entry in sorted(ledger.get("entries", {}).items()):
        links = []
        for sample in entry.get("mapped", []):
            folder = sample["folder"]
            links.append(
                '<a href="'
                + escape(sample["presetFile"], quote=True)
                + '">纯样式JSON</a> · <a href="'
                + escape(folder + "/theme.json", quote=True)
                + '">整站样张JSON</a> · <a href="'
                + escape(folder + "/mapping.json", quote=True)
                + '">逐字段来源</a> · <a href="'
                + escape(Path(sample["sourceFile"]).as_uri(), quote=True)
                + '">'
                + escape(sample["source"])
                + "</a>"
            )
        details = entry.get("error") or "; ".join(row.get("reason", "") for row in entry.get("errors", []))
        if not links:
            details = details or "; ".join(row.get("reason", "") for row in entry.get("unsupported", [])[:3])
        rows.append(
            "<tr><td>"
            + escape(entry.get("theme", key[:12]))
            + "</td><td>"
            + escape(entry.get("state", "error") + (" / generated" if entry.get("mapped") else ""))
            + "</td><td>"
            + "<br>".join(links)
            + "</td><td>"
            + escape(details)
            + "</td></tr>"
        )
    page = (
        '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>原生样式提取清单</title>'
        "<style>html{box-sizing:border-box}*,*::before,*::after{box-sizing:inherit}"
        "body{font:16px/1.7 system-ui;margin:0;padding:24px 16px;color:#18231e;max-width:100%;min-width:0;overflow-wrap:anywhere}"
        "h1{font-size:clamp(1.5rem,3vw,2rem)}"
        ".table-scroll{width:100%;max-width:100%;overflow-x:auto;overscroll-behavior-x:contain}"
        "table{border-collapse:collapse;width:100%;min-width:760px;table-layout:fixed}"
        "th:nth-child(1),th:nth-child(2){width:14%}th:nth-child(3){width:49%}th:nth-child(4){width:23%}"
        "td,th{border:1px solid #ccd4cf;padding:12px;text-align:left;vertical-align:top;overflow-wrap:anywhere}"
        "a{color:#126047}code{overflow-wrap:anywhere}@media(min-width:768px){body{padding:32px}}"
        "</style><h1>原生样式提取清单</h1><p>颜色和字体来自各来源实际字段；布局是独立原生样张。纯样式在主题设置页粘贴导入，theme.json 使用既有整站文件导入。mapped 仅表示静态契约映射，不表示该来源演示网站已完整还原或逐套完成真实导入验收。</p><p>生产者状态："
        + escape(ledger.get("producerState", "未启动监测"))
        + '</p><div class="table-scroll" tabindex="0" role="region" aria-label="可横向滚动的原生样式清单"><table><thead><tr><th>主题来源</th><th>状态</th><th>样张与来源</th><th>未支持或错误</th></tr></thead><tbody>'
        + "".join(rows)
        + "</tbody></table></div></html>"
    )
    (native / "index.html").write_text(page)


def producer_state(unit):
    result = subprocess.run(
        ["systemctl", "--user", "show", unit, "--property=ActiveState", "--value"],
        capture_output=True,
        text=True,
        check=False,
    )
    state = result.stdout.strip()
    if result.returncode or state not in {"active", "activating", "deactivating", "inactive", "failed"}:
        raise RuntimeError("无法核验下载服务状态：" + unit)
    return state


def consume_once(work, ledger):
    changed = False
    for path in sorted((work / "inspections").glob("*.json")):
        digest = path.stem
        old = ledger.setdefault("entries", {}).get(digest, {})
        if old.get("toolVersion") == tool_version() and old.get("state") in {
            "mapped",
            "unsupported",
            "error",
        }:
            continue
        try:
            result = process_inspection(path, work)
        except Exception as error:
            logging.getLogger(__name__).exception("静态样式提取失败：%s", path)
            result = {
                "state": "error",
                "sha256": digest,
                "toolVersion": tool_version(),
                "error": str(error),
                "inspection": str(path),
            }
        ledger["entries"][digest] = result
        save_json(work / "native/state.json", ledger)
        write_index(work, ledger)
        print(
            json.dumps(
                {"sha256": digest, "state": result["state"], "samples": len(result.get("mapped", []))},
                ensure_ascii=False,
            ),
            flush=True,
        )
        changed = True
    return changed


def watch(work, unit, interval=5):
    work = Path(work).resolve()
    (work / "native").mkdir(parents=True, exist_ok=True)
    with (work / "native/.consumer.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        state_file = work / "native/state.json"
        ledger = json.loads(state_file.read_text()) if state_file.exists() else {"entries": {}}
        while True:
            ledger["producerState"] = producer_state(unit)
            if ledger["producerState"] in {"active", "activating"}:
                for marker in ["producerFailure", "sourceFailure", "finishedAt"]:
                    ledger.pop(marker, None)
            consume_once(work, ledger)
            save_json(state_file, ledger)
            write_index(work, ledger)
            if ledger["producerState"] in {"inactive", "failed"}:
                # 终态后再扫一遍，消费生产者在退出前刚写入的最后一份inspection。
                consume_once(work, ledger)
                break
            time.sleep(interval)
        if not ledger["entries"]:
            ledger["sourceFailure"] = "未发现静态检查结果，不能认定来源已完成"
        ledger["finishedAt"] = time.strftime("%Y-%m-%dT%H:%M:%S%z")
        if ledger["producerState"] == "failed":
            ledger["producerFailure"] = "下载服务失败；仅保留已经完成静态检查的包，不能认定全量完成"
        save_json(state_file, ledger)
        write_index(work, ledger)
        return int(
            ledger["producerState"] == "failed"
            or not ledger["entries"]
            or any(row.get("state") == "error" for row in ledger["entries"].values())
        )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path, nargs="?")
    parser.add_argument("output", type=Path, nargs="?")
    parser.add_argument("--name")
    parser.add_argument("--slug")
    parser.add_argument("--inspection", type=Path)
    parser.add_argument("--watch-work", type=Path)
    parser.add_argument("--producer-unit", default="atelier-theme-library.service")
    args = parser.parse_args()
    if args.watch_work:
        return watch(args.watch_work, args.producer_unit)
    if args.inspection:
        work = args.inspection.resolve().parent.parent
        result = process_inspection(args.inspection, work)
        print(json.dumps(result, ensure_ascii=False))
        return int(result["state"] == "error")
    if not all([args.input, args.output, args.name, args.slug]):
        parser.error("单文件需要 input output --name --slug；或使用 --inspection/--watch-work")
    raw = args.input.read_text(encoding="utf-8-sig")
    if args.input.suffix.lower() == ".json":
        settings, evidence = tokens_from_json(json.loads(raw), args.input.name, raw)
    elif args.input.suffix.lower() == ".css":
        settings, evidence = tokens_from_css(raw, args.input.name)
    else:
        parser.error("仅接受静态 .css 或 .json 来源，不执行PHP/JS")
    export_library(args.output, args.name, args.slug, settings, evidence)
    print(json.dumps({"fields": len(evidence), "output": str(args.output)}, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
