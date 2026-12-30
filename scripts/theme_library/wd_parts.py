"""WD页眉/页脚独立资料库：来源精确去重、保守相似分组与真实Go文档校验。"""

import argparse
import copy
import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

VERSION = "wd-parts-v1"
TEXT_KEYS = {
    "text",
    "title",
    "label",
    "description",
    "subtitle",
    "after_title",
    "placeholder",
    "alt",
    "html",
    "content",
    "name",
    "ariaLabel",
    "aria-label",
    "copyrights",
    "copyrights2",
}
LINK_KEYS = {"url", "href", "link", "linkUrl", "link_url", "button_url", "button_link", "action_url"}
ID_KEYS = {
    "id",
    "_id",
    "ID",
    "menu_id",
    "block_id",
    "panelBlockId",
    "productId",
    "pickedIds",
    "collectionId",
    "templateId",
    "formId",
    "popup_id",
    "_menu_item_block",
    "_menu_item_html_block",
    "_menu_item_html_block_id",
    "_menu_item_object_id",
}
REFERENCES = {"panelBlockId", "productId", "pickedIds", "templateId", "formId"}


def canonical(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":")).encode()


def digest(value):
    return hashlib.sha256(canonical(value)).hexdigest()


def file_sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def load(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    raw = canonical(value)
    path.write_bytes(raw)
    if canonical(load(path)) != raw:
        raise ValueError("写入后回读不一致")


def descendants(nodes):
    for node in nodes or []:
        yield node
        yield from descendants(node.get("children") or [])


def normalize(value, similar=False, ids=None, key=""):
    """仅去掉确定的内容身份；几何、三端、配色、交互和树拓扑全部保留。"""
    ids = ids or {}
    if similar and key in TEXT_KEYS and isinstance(value, str):
        return "<text>" if value else ""
    if similar and key in ID_KEYS:
        if isinstance(value, list):
            return ["<reference>" for _ in value]
        return ids.get(str(value), "<reference>") if value not in ("", None) else value
    if isinstance(value, dict):
        return {k: normalize(v, similar, ids, k) for k, v in sorted(value.items())}
    if isinstance(value, list):
        return [normalize(v, similar, ids, key) for v in value]
    if isinstance(value, str):
        if value in ids:
            return ids[value]
        if similar and (key in LINK_KEYS or re.match(r"^(?:https?://|/storage/|mailto:|tel:)", value)):
            return "<link>" if value else ""
    return value


def node_tree(nodes, similar=False, prefix="root"):
    ids = {}

    def assign(rows, path):
        for i, row in enumerate(rows or []):
            here = f"{path}[{i}]"
            identity = row.get("id", row.get("nodeID"))
            if identity:
                ids[str(identity)] = here
            for j, panel in enumerate((row.get("props") or {}).get("panels") or []):
                if panel.get("key"):
                    ids[str(panel["key"])] = here + f".panels[{j}]"
            assign(row.get("children") or [], here + ".children")

    assign(nodes, prefix)

    def convert(rows, path):
        result = []
        for i, row in enumerate(rows or []):
            here = f"{path}[{i}]"
            if "props" in row:
                item = {
                    "type": row.get("type"),
                    "id": here,
                    "props": normalize(row.get("props") or {}, similar, ids),
                    "children": convert(row.get("children") or [], here + ".children"),
                }
                for flag in ("hidden", "locked"):
                    if flag in row:
                        item[flag] = row[flag]
            else:
                item = {
                    "type": row.get("type"),
                    "elType": row.get("elType"),
                    "widgetType": row.get("widgetType"),
                    "settings": normalize(row.get("settings") or {}, similar, ids),
                    "children": convert(row.get("children") or [], here + ".children"),
                }
                if row.get("type") == "column":
                    item["device"] = (
                        "mobile" if str(row.get("nodeID", "")).startswith("column_mobile") else "desktop"
                    )
                if row.get("resolvedMenus"):
                    item["resolvedMenus"] = {
                        k: "<menu>" if similar and v else v for k, v in row["resolvedMenus"].items()
                    }
            result.append(item)
        return result

    return convert(nodes, prefix)


def local_file(root, name):
    if not isinstance(name, str) or Path(name).is_absolute():
        raise ValueError("证据必须使用相对路径")
    path = (root / name).resolve()
    if not path.is_relative_to(root.resolve()) or not path.is_file():
        raise ValueError("证据路径越界或不存在")
    return path


def checked_options(theme, data):
    if data is None:
        return None
    path = data / theme["slug"] / "options-elementor.json"
    key = str(path.relative_to(data))
    if not path.is_file() or file_sha(path) != theme["sourceHashes"].get(key):
        raise ValueError("来源选项与扫描摘要不符")
    sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "wd_native"))
    from source_defaults import option_defaults, theme_root

    root = theme_root(data.resolve())
    result = {k: r["value"] for k, r in option_defaults(root).items()} if root else {}
    result.update(load(path))
    return result


def role_options(options, role, source_hashes):
    if options is None:
        # 不知道值时保留依赖摘要，宁可不合并，也不把未知全局样式判成一致。
        return {"unresolvedGlobalStyle": {k: v for k, v in source_hashes.items() if "options-" in k}}
    common = {
        "site_width",
        "site_custom_width",
        "text-font",
        "primary-font",
        "primary-color",
        "secondary-color",
        "navigation-font",
        "advanced_typography",
        "multi_custom_fonts",
    }
    if role == "header":
        keys = common | {k for k in options if k.startswith(("header_", "header-", "single_"))}
    else:
        keys = (
            common
            | {k for k in options if k.startswith(("footer", "prefooter", "copyright"))}
            | {"disable_footer", "disable_copyrights"}
        )
    # HTML区块身份单独体现在节点与依赖，不当作样式。
    return {
        k: v
        for k, v in options.items()
        if k in keys and k not in ("footer_html_block", "prefooter_html_block", "default_header")
    }


def menu_payload(name, theme, similar=False, seen=()):
    records = theme.get("menus", {}).get(name, [])
    ids = {str(r["id"]): f"item[{i}]" for i, r in enumerate(records)}
    result = []
    for i, row in enumerate(records):
        meta = copy.deepcopy(row.get("meta") or {})
        parent = str(meta.pop("_menu_item_menu_item_parent", "0"))
        item = {
            "position": i,
            "parent": "root" if parent in ("0", "") else ids.get(parent, "unresolved:" + parent),
            "label": "<text>" if similar else row.get("name"),
            "meta": normalize(meta, similar, ids),
        }
        panels = []
        for field in ("_menu_item_block", "_menu_item_html_block", "_menu_item_html_block_id"):
            ref = meta.get(field)
            if not ref or str(ref) in ("0", "none"):
                continue
            candidates = [
                d for d in theme["documents"] if d["kind"] == "cms_block" and d.get("recordId") == str(ref)
            ]
            if len(candidates) != 1:
                panels.append({"field": field, "unresolved": True, "matches": len(candidates)})
            elif candidates[0]["key"] in seen:
                panels.append({"field": field, "cycle": True})
            else:
                d = candidates[0]
                panels.append(
                    {
                        "field": field,
                        "nodes": node_tree(d.get("nodes"), similar),
                        "settings": normalize(d.get("settings") or {}, similar),
                    }
                )
        if panels:
            item["panels"] = panels
        result.append(item)
    return result


def source_payload(document, theme, options, role, similar=False):
    content = {
        "settings": normalize(document.get("settings") or {}, similar),
        "nodes": node_tree(document.get("nodes") or [], similar),
        "globalStyle": normalize(role_options(options, role, theme["sourceHashes"]), similar),
    }
    menus = []
    for node in descendants(document.get("nodes")):
        for position, name in (node.get("resolvedMenus") or {}).items():
            if name:
                menus.append({"position": position, "items": menu_payload(name, theme, similar)})
    if menus:
        content["menus"] = menus
    content["referencedBlocks"] = referenced_blocks(document, theme, similar)
    return content


def referenced_blocks(document, theme, similar=False, seen=()):
    key = document["key"]
    if key in seen:
        return [{"cycle": True}]
    result = []
    bykey = {d["key"]: d for d in theme["documents"]}
    for edge in theme.get("references", []):
        if edge.get("source") != document.get("source") or not edge.get("field", "").startswith(
            document.get("sourceField", "")
        ):
            continue
        target = bykey.get(edge.get("target"))
        if not target or target["key"] == key or edge.get("role") in ("header", "page", "home"):
            continue
        result.append(
            {
                "role": edge.get("role"),
                "nodes": node_tree(target.get("nodes"), similar),
                "nested": referenced_blocks(target, theme, similar, (*seen, key)),
            }
        )
    return result


def visibility(settings):
    hide = settings.get("hideOn") or {}
    return {
        device: (hide.get(device) or settings.get("hide_" + device))
        not in (None, "", False, 0, "0", "false", "no", "off")
        for device in ("desktop", "tablet", "mobile")
    }


def skeleton_items(items):
    result = []
    for item in items or []:
        if not isinstance(item, dict):
            result.append({"unresolvedItemType": type(item).__name__})
            continue
        result.append(
            {
                "children": skeleton_items(item.get("children")),
                "panel": bool(item.get("panelKey") or item.get("panelBlockId")),
                "panelWidthMode": "fixed"
                if str(item.get("panelWidth", "")).endswith("px")
                else item.get("panelWidth"),
                "target": item.get("target"),
            }
        )
    return result


def skeleton_nodes(nodes):
    result = []
    for node in nodes or []:
        props = node.get("props", node.get("settings", {})) or {}
        advanced_value = props.get("advanced")
        advanced = advanced_value if isinstance(advanced_value, dict) else {}
        layout_value = props.get("layout")
        layout = layout_value if isinstance(layout_value, dict) else {}
        row = {
            "type": node.get("widgetType") or node.get("type") or node.get("elType"),
            "visibility": {device: True for device in ("desktop", "tablet", "mobile")}
            if node.get("hidden")
            else visibility(advanced if "advanced" in props else props),
            "children": skeleton_nodes(node.get("children")),
        }
        if node.get("device"):
            row["device"] = node["device"]
        for key in (
            "tag",
            "orientation",
            "mobileMode",
            "mobileCollapse",
            "collapseAt",
            "mode",
            "action",
            "full_screen",
            "search_form",
            "categories_menu",
            "position",
            "menu_layout",
            "submenu_opening_action",
        ):
            if key in props:
                row[key] = props[key]
        if isinstance(layout_value, str):
            row["layoutKind"] = layout_value
        if layout:
            row["layout"] = {
                "engine": layout.get("engine"),
                "flex": {
                    k: v
                    for k, v in (layout.get("flex") or {}).items()
                    if k in ("direction", "wrap", "align", "justify")
                },
                "grid": {k: v for k, v in (layout.get("grid") or {}).items() if k in ("columns", "align")},
            }
        for key, value in props.items():
            if key.startswith(
                ("flex_direction", "flex_wrap", "flex_justify_content", "flex_align_items", "grid_columns")
            ):
                row[key] = value
        width = advanced.get("width", props.get("width"))
        if isinstance(width, dict):
            percent = {
                k: v
                for k, v in width.items()
                if (isinstance(v, str) and v.endswith("%"))
                or (k == "unit" and v == "%")
                or (k == "size" and width.get("unit") == "%")
            }
            if percent:
                row["percentWidth"] = percent
        if props.get("items") and row["type"] == "core.nav":
            row["menuTopology"] = skeleton_items(props["items"])
        elif isinstance(props.get("items"), list):
            row["repeaterItems"] = len(props["items"])
        if row["type"] == "core.nav" and isinstance(props.get("panels"), list):
            row["inlinePanels"] = len(props["panels"])
        result.append(row)
    return result


def skeleton_payload(payload, layer):
    if layer == "native":
        return {"nodes": skeleton_nodes(payload["template"]["draftDocument"].get("root"))}
    result = {"mode": payload.get("mode"), "nodes": skeleton_nodes(payload.get("nodes"))}
    if payload.get("widgets"):
        result["widgets"] = [{"sidebar": r.get("sidebar"), "type": r.get("type")} for r in payload["widgets"]]
    if payload.get("menus"):
        result["menus"] = [
            {
                "position": m["position"],
                "items": [
                    {
                        "parent": r["parent"],
                        "type": r.get("meta", {}).get("_menu_item_type"),
                        "object": r.get("meta", {}).get("_menu_item_object"),
                        "design": r.get("meta", {}).get("_menu_item_design"),
                        "panels": [
                            {"nodes": skeleton_nodes(p.get("nodes")), "unresolved": p.get("unresolved")}
                            for p in r.get("panels", [])
                        ],
                    }
                    for r in m["items"]
                ],
            }
            for m in payload["menus"]
        ]

    def refs(items):
        return [
            {
                "role": r.get("role"),
                "nodes": skeleton_nodes(r.get("nodes")),
                "nested": refs(r.get("nested", [])),
                "cycle": r.get("cycle"),
            }
            for r in items
        ]

    result["referencedBlocks"] = refs(payload.get("referencedBlocks", []))
    return result


def source_entries(theme, data=None):
    entries = []
    options = checked_options(theme, data)
    docs = theme["documents"]
    header_docs = [d for d in docs if d["kind"] == "header"]
    for doc in header_docs:
        uses = [
            {"page": key, "resolved": value}
            for key, value in (theme.get("pageHeaders") or {}).items()
            if str(value) == doc.get("recordId")
        ]
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": "header",
                "recordId": doc.get("recordId"),
                "activity": doc.get("activity", doc.get("selection")),
                "source": {
                    "source": doc.get("source"),
                    "sourceField": doc.get("sourceField"),
                    "document": doc["key"],
                    "sourceHashes": theme["sourceHashes"],
                },
                "uses": uses,
                "payload": source_payload(doc, theme, options, "header"),
                "similarPayload": source_payload(doc, theme, options, "header", True),
            }
        )
    mode = theme["requirements"].get("footerMode")
    if mode == "hidden":
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": "footer",
                "status": "hidden",
                "source": {"sourceHashes": theme["sourceHashes"]},
                "reason": "来源首页明确隐藏页脚，不用通用页脚替补",
            }
        )
    if mode == "widgets":
        widgets = theme.get("footerWidgets", [])
        payload = {
            "mode": "widgets",
            "widgets": [
                {"sidebar": w["sidebar"], "type": w["type"], "settings": w["settings"]} for w in widgets
            ],
            "globalStyle": role_options(options, "footer", theme["sourceHashes"]),
        }
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": "footer",
                "recordId": "widgets",
                "activity": "selected",
                "source": {"sourceHashes": theme["sourceHashes"]},
                "payload": payload,
                "similarPayload": normalize(payload, True),
            }
        )
    selected = [d for d in docs if d.get("role") in ("footer", "prefooter")]
    # 隐藏的默认区块仍可作为库存预设，但不冒充当前已启用页脚。
    if options:
        for role, key in [("footer", "footer_html_block"), ("prefooter", "prefooter_html_block")]:
            ref = options.get(key)
            if ref and not any(d.get("role") == role for d in selected):
                matches = [d for d in docs if d["kind"] == "cms_block" and d.get("recordId") == str(ref)]
                if len(matches) == 1:
                    selected.append({**matches[0], "role": role})
    for doc in selected:
        role = doc["role"]
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": role,
                "recordId": doc.get("recordId"),
                "activity": doc.get("activity"),
                "source": {
                    "source": doc.get("source"),
                    "sourceField": doc.get("sourceField"),
                    "document": doc["key"],
                    "sourceHashes": theme["sourceHashes"],
                },
                "payload": source_payload(doc, theme, options, role),
                "similarPayload": source_payload(doc, theme, options, role, True),
            }
        )
    if not header_docs:
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": "header",
                "status": "blocked",
                "reason": "没有可读WHB文档，未使用统一页眉",
            }
        )
    if mode not in ("html_block", "widgets", "hidden") or (
        mode == "html_block" and not any(d["role"] == "footer" for d in selected)
    ):
        entries.append(
            {
                "slug": theme["slug"],
                "layer": "source",
                "role": "footer",
                "status": "blocked",
                "reason": "活动页脚引用/类型无法解析",
            }
        )
    return entries


def dependencies(document, settings, media):
    strings = []
    entity = []

    def walk(value, key=""):
        if isinstance(value, dict):
            for k, v in value.items():
                if k in REFERENCES and v not in (None, "", []):
                    entity.append({"field": k, "value": v})
                walk(v, k)
        elif isinstance(value, list):
            for v in value:
                walk(v, key)
        elif isinstance(value, str):
            strings.append(value)

    walk(document)
    walk(settings)
    used = [m for m in media if m.get("url") and any(m["url"] in s for s in strings)]
    missing = sorted(
        {url for s in strings for url in re.findall(r'/storage/[^\s"\'<>;)]+', s)} - {m["url"] for m in used}
    )
    return used, {"entityReferences": entity, "mediaURLs": [m["url"] for m in used], "missingMedia": missing}


def run_validator(document, validator):
    if validator is None:
        raise ValueError("原生文档必须提供实际Go --validator，不接受validated布尔代替")
    process = subprocess.run(
        [str(validator.resolve()), str(document.resolve())],
        capture_output=True,
        text=True,
        timeout=40,
        check=False,
    )
    if process.returncode:
        raise ValueError("实际Go文档校验未通过：" + (process.stderr or process.stdout)[-700:])
    return {
        "method": "builder.ValidatePage",
        "status": "passed",
        "validatorSHA256": file_sha(validator),
        "documentSHA256": file_sha(document),
    }


def validated_wrapper(path, theme, validator):
    wrapper = load(path)
    role = path.stem
    if role not in ("header", "footer"):
        raise ValueError("原生独立文件角色必须header或footer")
    template = wrapper["template"]
    proof = wrapper.get("verification") or {}
    source = wrapper.get("source") or {}
    if (
        wrapper.get("validated") is not True
        or proof.get("status") != "passed"
        or proof.get("method") != "builder.ValidatePage"
    ):
        raise ValueError("缺少明确的组件文档校验证据")
    if source.get("slug") != theme["slug"] or source.get("sourceHashes") != theme["sourceHashes"]:
        raise ValueError("来源摘要与本轮扫描不一致")
    if template.get("key") != role or not isinstance(template.get("draftDocument"), dict):
        raise ValueError("原生模板角色或文档无效")
    if digest(template) != proof.get("inputSHA256"):
        raise ValueError("template摘要与校验证据不一致")
    document = local_file(path.parent, proof.get("documentFile"))
    if file_sha(document) != proof.get("documentSHA256") or load(document) != template["draftDocument"]:
        raise ValueError("实际文档与template/校验证据不一致")
    matches = [
        d
        for d in theme["documents"]
        if d.get("recordId") == str(source.get("recordId"))
        and ((role == "header" and d["kind"] == "header") or (role == "footer" and d["kind"] == "cms_block"))
    ]
    widget_footer = (
        role == "footer"
        and source.get("recordId") == "widgets"
        and theme["requirements"].get("footerMode") == "widgets"
    )
    if widget_footer and not isinstance(theme.get("footerWidgets"), list):
        raise ValueError("widgets页脚缺少可核对的来源footerWidgets列表")
    if not matches and not widget_footer:
        raise ValueError("原生模板来源recordId无法对应源角色")
    verification = run_validator(document, validator)
    used, deps = dependencies(
        template["draftDocument"], wrapper.get("settings") or {}, wrapper.get("media") or []
    )
    return {
        "slug": theme["slug"],
        "layer": "native",
        "role": role,
        "recordId": source.get("recordId"),
        "status": "document-validated",
        "activity": matches[0].get("activity") if matches else "selected",
        "source": source,
        "verification": verification,
        "payload": {
            "template": template,
            "settings": wrapper.get("settings") or {},
            "media": used,
            "fontLicenses": wrapper.get("fontLicenses") or {},
        },
        "similarPayload": {
            "nodes": node_tree(template["draftDocument"].get("root"), True),
            "settings": normalize(wrapper.get("settings") or {}, True),
        },
        "dependencies": deps,
        "inputFile": str(path),
        "inputSHA256": file_sha(path),
    }


def candidate_entries(root, themes, validator, output):
    entries = []
    for path in sorted(root.glob("*/layout-candidate.json")):
        slug = path.parent.name
        if slug not in themes:
            continue
        mapping_path = path.with_name("mapping.json")
        if not mapping_path.is_file():
            entries.append(
                {
                    "slug": slug,
                    "layer": "native",
                    "role": "header/footer",
                    "status": "blocked",
                    "reason": "candidate没有mapping来源回指",
                }
            )
            continue
        mapping = load(mapping_path)
        theme = themes[slug]
        pack = load(path)
        if mapping.get("sources") != theme["sourceHashes"]:
            entries.append(
                {
                    "slug": slug,
                    "layer": "native",
                    "role": "header/footer",
                    "status": "blocked",
                    "reason": "candidate来源摘要与扫描不符",
                }
            )
            continue
        for template in pack.get("templates", []):
            role = template.get("key")
            if role not in ("header", "footer"):
                continue
            document = output / "validation-input" / slug / (role + "-document.json")
            save(document, template["draftDocument"])
            verification = run_validator(document, validator)
            used, deps = dependencies(
                template["draftDocument"], pack.get("settings") or {}, pack.get("media") or []
            )
            entries.append(
                {
                    "slug": slug,
                    "layer": "native",
                    "role": role,
                    "status": "document-validated",
                    "recordId": mapping.get(role),
                    "source": {
                        "slug": slug,
                        "sourceHashes": mapping["sources"],
                        "recordId": mapping.get(role),
                    },
                    "verification": verification,
                    "payload": {
                        "template": template,
                        "settings": pack.get("settings") or {},
                        "media": used,
                        "fontLicenses": pack.get("fontLicenses") or {},
                    },
                    "similarPayload": {
                        "nodes": node_tree(template["draftDocument"].get("root"), True),
                        "settings": normalize(pack.get("settings") or {}, True),
                    },
                    "dependencies": deps,
                    "inputFile": str(path),
                    "inputSHA256": file_sha(path),
                }
            )
    return entries


def html_index(index):
    public = []
    for row in index["entries"]:
        item = {
            k: row.get(k)
            for k in (
                "slug",
                "layer",
                "role",
                "recordId",
                "activity",
                "status",
                "file",
                "reason",
                "exactGroup",
                "similarGroup",
                "skeletonGroup",
            )
        }
        item["status"] = item.get("status") or "indexed"
        item["activity"] = item.get("activity") or "unknown"
        public.append(item)
    data = json.dumps(public, ensure_ascii=False).replace("<", "\\u003c")
    counts = json.dumps(index["counts"], ensure_ascii=False).replace("<", "\\u003c")
    return (
        """<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>页眉页脚结构库</title><style>*{box-sizing:border-box}body{margin:0;background:#f4f5f7;color:#17212b;font:15px/1.65 system-ui}main{max-width:1400px;padding:24px;margin:auto}h1{font-size:30px;margin-bottom:8px}p{max-width:90ch}input,select,button{font:inherit;padding:9px;border:1px solid #bdc7d3;border-radius:6px;max-width:100%;background:white;color:inherit}input{width:min(100%,360px)}.filters,.stats{display:flex;gap:10px;flex-wrap:wrap}.stats{margin:20px 0}.stat{background:#e7edf5;padding:12px;border-radius:8px}.stat b{display:block}.group{margin:14px 0;background:white;border:1px solid #dce3eb;border-radius:10px;overflow:hidden}summary{padding:16px;cursor:pointer}summary:hover{background:#edf3fa}summary .id{color:#475769;font-size:13px}.variants{padding:0 16px 16px;overflow-x:auto}.variant{padding:14px 0;border-top:1px solid #e5e8ec;overflow-wrap:anywhere}.meta{color:#475769;font-size:13px}a{color:#095eaf}.badge{display:inline-block;background:#eef2f7;padding:2px 7px;border-radius:8px;margin-right:5px}button.group-filter{font-size:12px;padding:3px 7px;margin-left:8px}#shown{font-weight:600}@media(max-width:600px){main{padding:16px}h1{font-size:25px}.filters>*{width:100%}}</style><main><h1>页眉页脚结构库</h1><p>默认按布局骨架展示一个代表，展开可看全部真实变体。骨架保留行列、组件顺序、三端显隐、菜单类型和面板拓扑；颜色、字体、间距等差异作为变体保留。精确与近似分组仍可切换，均不删除原件。</p><p>原生文档仅经过组件校验，不代表整站安装、视觉还原或业务绑定通过。来源库存与实际选中项可分别筛选。</p><div class="stats" id="stats"></div><div class="filters"><input id="query" type="search" placeholder="主题、记录ID、状态或组ID"><select id="layer"><option value="">来源与原生</option><option value="source">来源结构</option><option value="native">原生文档</option></select><select id="role"><option value="">所有角色</option><option value="header">页眉</option><option value="footer">页脚</option><option value="prefooter">前页脚</option></select><select id="activity"><option value="">选中与库存</option><option value="selected">实际选中</option><option value="library">库存未启用</option><option value="unknown">活动状态未知</option></select><select id="view"><option value="skeletonGroup">按布局骨架</option><option value="similarGroup">按近似样式</option><option value="exactGroup">按精确重复</option><option value="all">全部原件</option></select><select id="group"><option value="">所有分组</option></select></div><p id="shown"></p><section id="groups"></section><p><a href="index.json">完整来源、依赖与校验证据</a></p></main><script type="application/json" id="records">"""
        + data
        + """</script><script type="application/json" id="counts">"""
        + counts
        + """</script><script>
const records=JSON.parse(document.getElementById('records').textContent),counts=JSON.parse(document.getElementById('counts').textContent);
const fields=Object.fromEntries(['query','layer','role','activity','view','group'].map(id=>[id,document.getElementById(id)]));
const roles={header:'页眉',footer:'页脚',prefooter:'前页脚'},layers={source:'来源',native:'原生'},activities={selected:'已选中',library:'库存',unknown:'未知',globalConditional:'条件模板'};
function el(tag,text){const n=document.createElement(tag);if(text!==undefined)n.textContent=text;return n}
function label(row){return (layers[row.layer]||row.layer)+' '+(roles[row.role]||row.role)}
function groupName(id){return id?id.slice(-12):'无分组'}
Object.entries(counts.byRole||{}).forEach(([key,n])=>{const [layer,role]=key.split('.'),card=el('div');card.className='stat';card.append(el('b',(layers[layer]||layer)+' '+(roles[role]||role)),el('span',n.instances+'原件 · '+n.skeleton+'骨架 · '+n.similar+'近似 · '+n.exact+'精确'));document.getElementById('stats').append(card)});
function fillGroups(){const view=fields.view.value;fields.group.replaceChildren(new Option('所有分组',''));if(view==='all')return;const groups=new Map;records.forEach(r=>{if(r[view])groups.set(r[view],(groups.get(r[view])||0)+1)});[...groups].sort((a,b)=>a[0].localeCompare(b[0])).forEach(([key,n])=>fields.group.add(new Option(key.split('-').slice(0,2).join('/')+' · '+groupName(key)+' · '+n+'变体',key)))}
function variant(row){const card=el('article');card.className='variant';card.append(el('b',row.slug+' · '+label(row)));const meta=el('p');meta.className='meta';meta.textContent=(activities[row.activity]||row.activity)+' · '+row.status+' · 记录 '+(row.recordId||'无');card.append(meta);if(row.file){const a=el('a','查看独立文档');a.href=row.file;card.append(a)}else card.append(el('span',row.reason||'无展示文档'));const ids=el('p');ids.className='meta';ids.textContent='骨架 '+groupName(row.skeletonGroup)+' / 近似 '+groupName(row.similarGroup)+' / 精确 '+groupName(row.exactGroup);card.append(ids);return card}
function render(){const q=fields.query.value.toLowerCase(),view=fields.view.value;const visible=records.filter(r=>(!fields.layer.value||r.layer===fields.layer.value)&&(!fields.role.value||r.role===fields.role.value)&&(!fields.activity.value||r.activity===fields.activity.value)&&(!fields.group.value||r[view]===fields.group.value)&&(!q||[r.slug,r.role,r.recordId,r.status,r.activity,r.exactGroup,r.similarGroup,r.skeletonGroup].join(' ').toLowerCase().includes(q)));const groups=new Map;visible.forEach((r,i)=>{const key=view==='all'?'entry-'+i:(r[view]||'unclassified-'+i);if(!groups.has(key))groups.set(key,[]);groups.get(key).push(r)});const container=document.getElementById('groups');container.replaceChildren();groups.forEach((rows,key)=>{const d=el('details');d.className='group';const s=el('summary');s.append(el('strong',rows[0].slug+' · '+label(rows[0])+' · '+rows.length+'个变体 '));const id=el('span','组 '+groupName(rows[0][view]));id.className='id';s.append(id);if(rows[0][view]){const same=el('button','只看同组');same.type='button';same.className='group-filter';same.onclick=e=>{e.preventDefault();fields.group.value=rows[0][view];render()};s.append(same)}d.append(s);const box=el('div');box.className='variants';rows.forEach(r=>box.append(variant(r)));d.append(box);container.append(d)});document.getElementById('shown').textContent='当前 '+visible.length+' 个原件 / '+groups.size+' 个展示组（未删除独有款）'}
fields.view.onchange=()=>{fillGroups();render()};['query','layer','role','activity','group'].forEach(k=>fields[k].addEventListener('input',render));fillGroups();render();
</script></html>"""
    )


def export_parts(scan_file, output, data=None, work=None, validated_parts=None, validator=None):
    scan = load(scan_file)
    if scan.get("format") != "wd-source-scan-v1":
        raise ValueError("不支持的来源扫描格式")
    themes = {t["slug"]: t for t in scan["themes"]}
    entries = []
    issues = []
    for theme in scan["themes"]:
        try:
            entries.extend(source_entries(theme, data))
        except (ValueError, OSError, KeyError, TypeError) as exc:
            issues.append({"slug": theme["slug"], "stage": "source", "reason": str(exc)})
        for issue in theme.get("issues", []):
            issues.append({"slug": theme["slug"], "stage": "source-scan", **issue})
    if validated_parts:
        for path in sorted(validated_parts.glob("*/*.json")):
            if path.stem not in ("header", "footer"):
                continue
            try:
                theme = themes[path.parent.name]
                entries.append(validated_wrapper(path, theme, validator))
            except (ValueError, OSError, KeyError, TypeError, subprocess.SubprocessError) as exc:
                entries.append(
                    {
                        "slug": path.parent.name,
                        "role": path.stem,
                        "layer": "native",
                        "status": "blocked",
                        "inputFile": str(path),
                        "reason": str(exc),
                    }
                )
    if work:
        entries.extend(candidate_entries(work, themes, validator, output))
    exact_groups = {}
    similar_groups = {}
    skeleton_groups = {}
    for entry in entries:
        if "payload" not in entry:
            continue
        role = entry["role"]
        layer = entry["layer"]
        if layer == "native" and not entry.get("activity"):
            source_matches = [
                d
                for d in themes[entry["slug"]]["documents"]
                if d.get("recordId") == str(entry.get("recordId"))
                and (
                    (role == "header" and d["kind"] == "header")
                    or (role == "footer" and d["kind"] == "cms_block")
                )
            ]
            entry["activity"] = source_matches[0].get("activity", "unknown") if source_matches else "unknown"
        payload = entry.pop("payload")
        similar = entry.pop("similarPayload")
        if layer == "native":
            exact_payload = {
                **payload,
                "template": {k: v for k, v in payload["template"].items() if k not in ("name", "key")},
            }
            exact_payload["template"]["draftDocument"] = {
                **payload["template"]["draftDocument"],
                "root": node_tree(payload["template"]["draftDocument"].get("root")),
            }
            # 媒体内容按实际字节/URL参与精确组；不同模板不因名字相同合并。
        else:
            exact_payload = payload
        exact = layer + "-" + role + "-" + digest(exact_payload)
        group = layer + "-" + role + "-" + digest(similar)
        bone = layer + "-" + role + "-" + digest(skeleton_payload(payload, layer))
        filename = f"{layer}/{role}/{digest(exact_payload)}.json"
        if exact not in exact_groups:
            save(output / filename, payload)
            exact_groups[exact] = {"layer": layer, "role": role, "file": filename, "members": []}
        similar_groups.setdefault(group, {"layer": layer, "role": role, "exactGroups": [], "members": []})
        if exact not in similar_groups[group]["exactGroups"]:
            similar_groups[group]["exactGroups"].append(exact)
        skeleton_groups.setdefault(bone, {"layer": layer, "role": role, "exactGroups": [], "members": []})
        if exact not in skeleton_groups[bone]["exactGroups"]:
            skeleton_groups[bone]["exactGroups"].append(exact)
        member = {k: entry.get(k) for k in ("slug", "role", "recordId", "activity", "status")}
        exact_groups[exact]["members"].append(member)
        similar_groups[group]["members"].append(member)
        skeleton_groups[bone]["members"].append(member)
        entry.update(
            exactGroup=exact, similarGroup=group, skeletonGroup=bone, file=filename, readbackVerified=True
        )
    index = {
        "format": VERSION,
        "sourceVersion": scan.get("sourceVersion"),
        "sourceScanSHA256": file_sha(scan_file),
        "entries": entries,
        "exactGroups": exact_groups,
        "similarGroups": similar_groups,
        "skeletonGroups": skeleton_groups,
        "issues": issues,
        "counts": {
            "themes": len(themes),
            "entries": len(entries),
            "source": sum(e["layer"] == "source" for e in entries),
            "nativeValidated": sum(e.get("status") == "document-validated" for e in entries),
            "hidden": sum(e.get("status") == "hidden" for e in entries),
            "blocked": sum(e.get("status") == "blocked" for e in entries),
            "uniqueDocuments": len(exact_groups),
            "similarGroups": len(similar_groups),
            "skeletonGroups": len(skeleton_groups),
        },
    }
    roles = {}
    for layer in ("source", "native"):
        for role in ("header", "footer", "prefooter"):
            rows = [e for e in entries if e["layer"] == layer and e["role"] == role]
            if rows:
                roles[layer + "." + role] = {
                    "instances": len(rows),
                    "exact": len({e["exactGroup"] for e in rows if e.get("exactGroup")}),
                    "similar": len({e["similarGroup"] for e in rows if e.get("similarGroup")}),
                    "skeleton": len({e["skeletonGroup"] for e in rows if e.get("skeletonGroup")}),
                }
    index["counts"]["byRole"] = roles
    save(output / "index.json", index)
    (output / "index.html").write_text(html_index(index))
    return index


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-scan", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--source-data", type=Path)
    parser.add_argument("--work", type=Path)
    parser.add_argument("--validated-parts", type=Path)
    parser.add_argument("--validator", type=Path)
    args = parser.parse_args()
    index = export_parts(
        args.source_scan, args.output, args.source_data, args.work, args.validated_parts, args.validator
    )
    print(json.dumps(index["counts"], ensure_ascii=False))


if __name__ == "__main__":
    main()
