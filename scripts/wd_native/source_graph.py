"""只读来源图：保留原树、选择依据及活动引用闭包，不判断原生映射能力。"""

import copy
import html
import json
import re
from dataclasses import dataclass, field
from pathlib import Path

from lxml import etree
from source_defaults import (
    decode_data,
    footer_configs,
    option_defaults,
    resolve_font_family,
    standard_fonts,
    theme_root,
)
from sources import name_ok, optional_json, sha


@dataclass
class ResolvedSource:
    header: dict | None
    home: dict | None
    footer: dict | None
    menus: dict
    terms: dict
    sources: dict
    options: dict
    records: list
    footer_mode: str
    footer_widgets: list = field(default_factory=list)
    template_records: list = field(default_factory=list)
    issues: list = field(default_factory=list)
    prefooter: dict | None = None
    documents: list = field(default_factory=list)
    requirements: dict = field(default_factory=dict)
    option_sources: dict = field(default_factory=dict)
    page_headers: dict = field(default_factory=dict)
    references: list = field(default_factory=list)
    aliases: list = field(default_factory=list)
    layout_resolution: dict = field(default_factory=dict)
    sidebars: dict = field(default_factory=dict)


def truth(value):
    return value not in (None, "", False, 0, "0", "no", "off", "false")


def walk(nodes):
    for node in nodes or []:
        yield node
        yield from walk(node.get("children") or [])


def normalize(nodes, source_field="_elementor_data", domain="widget", parent_active=True):
    result = []
    for i, row in enumerate(nodes or []):
        location = (
            source_field if domain == "header" and source_field == "$.structure" else f"{source_field}[{i}]"
        )
        settings = copy.deepcopy(row.get("settings") or {})
        if domain == "header":
            settings = {
                k: copy.deepcopy(v.get("value"))
                for k, v in (row.get("params") or {}).items()
                if isinstance(v, dict) and "value" in v
            }
        active = parent_active
        if (
            domain == "header"
            and row.get("type") == "row"
            and truth(settings.get("hide_desktop"))
            and truth(settings.get("hide_mobile"))
        ):
            active = False
        if domain == "widget" and all(
            truth(settings.get("hide_" + device)) for device in ("desktop", "tablet", "mobile")
        ):
            active = False
        result.append(
            {
                "active": active,
                "nodeID": str(row.get("id", "")),
                "elType": row.get("elType", row.get("type", "")),
                "widgetType": row.get("widgetType"),
                "type": row.get("type", row.get("elType", "")),
                "domain": domain,
                "sourceField": location,
                "settings": settings,
                "children": normalize(
                    row.get("content" if domain == "header" else "elements") or [],
                    location + (".content" if domain == "header" else ".elements"),
                    domain,
                    active,
                ),
            }
        )
    return result


class SourceGraph:
    def __init__(self, src):
        self.src = src
        self.slug = name_ok(src["slug"])
        self.base = Path(src["data"])
        self.root = theme_root(self.base)
        self.origins = list(dict.fromkeys([name_ok(src["base"]), self.slug]))
        self.issues, self.sources, self.orders, self.terms, self.menus = [], {}, {}, {}, {}
        self.records = copy.deepcopy(src.get("records") or [])
        self.by_record, self.docs, self.edges = {}, {}, []
        self.queue = []
        self.selected_menus = set()
        self.aliases = []
        self.sidebars = {}
        self.sidebar_selected = set()
        self.option_sources = {}
        self.headers = {}

    def issue(self, severity, source, field_name, reason):
        item = {"severity": severity, "source": source, "field": field_name, "reason": reason}
        if item not in self.issues:
            self.issues.append(item)

    def file(self, path):
        name = str(path.relative_to(self.base))
        self.sources[name] = sha(path)
        return name

    def load(self):
        for origin in self.origins:
            path = self.base / origin / "content-elementor.xml"
            source = self.file(path)
            channel = etree.parse(
                str(path), etree.XMLParser(no_network=True, resolve_entities=False, load_dtd=False)
            ).find("channel")
            if channel is None:
                raise ValueError("WXR 缺少 channel")
            existing = {(r["origin"], r["kind"], str(r["id"])): r for r in self.records}
            for row in channel.findall("item"):
                key = (origin, row.findtext("{*}post_type"), row.findtext("{*}post_id"))
                rec = existing.get(key)
                if rec is None and key[1]:
                    # 与现有采集记录保持同形，补齐未由旧采集器提供的记录。
                    rec = {
                        "origin": origin,
                        "kind": key[1],
                        "id": key[2],
                        "name": row.findtext("title"),
                        "slug": row.findtext("{*}post_name"),
                        "parent": row.findtext("{*}post_parent"),
                        "desc": row.findtext("{http://purl.org/rss/1.0/modules/content/}encoded"),
                        "taxonomy": [
                            [c.get("domain"), c.get("nicename"), c.text] for c in row.findall("category")
                        ],
                        "meta": {
                            m.findtext("{*}meta_key"): m.findtext("{*}meta_value")
                            for m in row.findall("{*}postmeta")
                        },
                    }
                    self.records.append(rec)
                if rec is not None:
                    rec.update(
                        postDate=row.findtext("{*}post_date") or "",
                        postModified=row.findtext("{*}post_modified") or "",
                        importOrdinal=len(self.orders),
                        status=row.findtext("{*}status") or rec.get("status", "unknown"),
                        order=int(row.findtext("{*}menu_order") or "0"),
                        source=source,
                        sourceField=f"item[wp:post_id={key[2]}]",
                    )
                    self.orders[key] = rec["order"]
            for term in channel.findall("{*}term"):
                kind = term.findtext("{*}term_taxonomy")
                key = (
                    term.findtext("{*}term_slug")
                    if kind == "woodmart_slider"
                    else term.findtext("{*}term_id")
                )
                self.terms.setdefault(kind, {})[key] = {
                    "name": term.findtext("{*}term_name"),
                    "slug": term.findtext("{*}term_slug"),
                    "parent": term.findtext("{*}term_parent"),
                    "meta": {
                        m.findtext("{*}meta_key"): m.findtext("{*}meta_value")
                        for m in term.findall("{*}termmeta")
                    },
                    "source": source,
                    "sourceField": f"wp:term[wp:term_id={term.findtext('{*}term_id')}]",
                }
            # WXR 的文章分类/标签独立于通用 wp:term，不能把它们当成缺失库存。
            for kind, element, slug_field, name_field in (
                ("category", "category", "category_nicename", "cat_name"),
                ("post_tag", "tag", "tag_slug", "tag_name"),
            ):
                for term in channel.findall("{*}" + element):
                    key = term.findtext("{*}term_id")
                    if not key:
                        continue
                    self.terms.setdefault(kind, {})[key] = {
                        "name": term.findtext("{*}" + name_field),
                        "slug": term.findtext("{*}" + slug_field),
                        "parent": term.findtext("{*}category_parent"),
                        "meta": {},
                        "source": source,
                        "sourceField": f"wp:{element}[wp:term_id={key}]",
                    }
        for rec in self.records:
            rec.setdefault("source", f"{rec['origin']}/content-elementor.xml")
            rec.setdefault("sourceField", f"item[wp:post_id={rec['id']}]")
            rec.setdefault("status", "unknown")
            rec.setdefault("order", 0)
            self.by_record.setdefault((rec["kind"], str(rec["id"])), []).append(rec)
            if rec["kind"] == "nav_menu_item":
                for kind, slug, _ in rec.get("taxonomy", []):
                    if kind == "nav_menu":
                        self.menus.setdefault(slug, []).append(rec)
        for menu in self.menus.values():
            menu.sort(key=lambda r: (r["order"], r["origin"], str(r["id"])))
        for origin in self.origins:
            for path in sorted((self.base / origin).glob("header-*-elementor.json")):
                source = self.file(path)
                h = json.loads(path.read_text(encoding="utf-8-sig"))
                self.headers.setdefault(str(h["id"]), []).append((source, h))

    def options(self):
        path = self.base / self.slug / "options-elementor.json"
        exported = optional_json(path)
        if not isinstance(exported, dict):
            raise TypeError("版本缺少可读的 Elementor 选项")
        if "options" in self.src and exported != self.src["options"]:
            raise ValueError("选项与采集版本不一致")
        source = self.file(path)
        result = {}
        if self.root:
            for key, item in option_defaults(self.root).items():
                result[key] = copy.deepcopy(item["value"])
                self.option_sources[key] = {k: v for k, v in item.items() if k != "value"}
        if self.root:
            for item in self.option_sources.values():
                self.sources["@theme/" + item["source"]] = sha(self.root / item["source"])
        result.update(exported)
        for key in exported:
            self.option_sources[key] = {"source": source, "sourceField": "$." + key}
        return result

    def record(self, kind, key, source, location, origin=None):
        rows = self.by_record.get((kind, str(key)), [])
        for preferred in [origin, self.slug, self.src["base"]]:
            local = [r for r in rows if r["origin"] == preferred]
            if local:
                rows = local
                break
        if len(rows) == 1:
            return rows[0]
        self.issue("error", source, location, f"引用 {kind}:{key} 缺失或不唯一")
        return None

    def document(self, rec):
        key = f"{rec['origin']}:{rec['kind']}:{rec['id']}"
        if key in self.docs:
            return self.docs[key]
        raw = rec.get("meta", {}).get("_elementor_data")
        nodes = []
        if raw:
            try:
                parsed = json.loads(raw)
                if not isinstance(parsed, list):
                    raise TypeError("Elementor 根不是列表")
                nodes = normalize(parsed, rec["sourceField"] + ".wp:postmeta[_elementor_data]")
            except (ValueError, TypeError) as exc:
                self.issue("error", rec["source"], rec["sourceField"], "Elementor 结构无法解析：" + str(exc))
        doc = {
            "key": key,
            "kind": rec["kind"],
            "role": "inventory",
            "selection": "inventory",
            "activity": "library",
            "active": False,
            "scope": "inventory",
            "scopes": [],
            "recordId": str(rec["id"]),
            "origin": rec["origin"],
            "title": rec.get("name"),
            "source": rec["source"],
            "sourceField": rec["sourceField"],
            "nodeID": str(rec["id"]),
            "settings": {
                k: copy.deepcopy(v) for k, v in (rec.get("meta") or {}).items() if k != "_elementor_data"
            },
            "nodes": nodes,
            "content": rec.get("desc") or "",
        }
        self.docs[key] = doc
        return doc

    def select(self, rec, role, scope, source, location):
        if rec is None:
            return
        doc = self.document(rec)
        self.edges.append(
            {"source": source, "field": location, "target": doc["key"], "role": role, "scope": scope}
        )
        if scope not in doc["scopes"]:
            doc["scopes"].append(scope)
        if not doc["active"]:
            doc.update(active=True, selection="selected", activity="selected", role=role, scope=scope)
            self.queue.append((doc, rec))
        return doc

    def header(self, selected, scope, source, location):
        matches = self.headers.get(str(selected), [])
        preferred = [x for x in matches if x[0].startswith(self.slug + "/")]
        if preferred:
            matches = preferred
        if len(matches) != 1:
            self.issue("error", source, location, f"所选 WHB {selected!r} 缺失或不唯一；未选第一个文件代替")
            return None
        filename, header = matches[0]
        key = "header:" + str(selected)
        if key not in self.docs:
            doc = {
                "key": key,
                "kind": "header",
                "role": "header",
                "selection": "selected",
                "activity": "selected",
                "active": True,
                "scope": scope,
                "scopes": [scope],
                "recordId": str(selected),
                "origin": filename.split("/")[0],
                "title": header.get("name"),
                "source": filename,
                "sourceField": "$.structure",
                "nodeID": str(selected),
                "settings": copy.deepcopy(header.get("settings") or {}),
                "nodes": normalize([header.get("structure") or {}], "$.structure", "header"),
                "content": "",
            }
            self.docs[key] = doc
            self.queue.append((doc, None))
        elif scope not in self.docs[key]["scopes"]:
            self.docs[key]["scopes"].append(scope)
        self.edges.append(
            {"source": source, "field": location, "target": key, "role": "header", "scope": scope}
        )
        return header

    def menu(self, name, doc, field_name, fallback=False):
        requested = name
        reason = "explicit source menu"
        terms = self.terms.get("nav_menu", {})
        if str(name) in terms:
            name = terms[str(name)]["slug"]
            reason = "source term ID to slug"
        elif name not in self.menus:
            named = [t["slug"] for t in terms.values() if t["name"] == name]
            if len(named) == 1:
                name = named[0]
                reason = "source term name to slug"
        if name not in self.menus and fallback:
            candidates = sorted(
                [t for t in terms.values() if self.menus.get(t["slug"])], key=lambda t: t["name"].casefold()
            )
            if candidates and all(t["name"].isascii() for t in candidates):
                name = candidates[0]["slug"]
                reason = "wp_nav_menu without theme_location: wp_get_nav_menus name ASC first nonempty"
            elif candidates:
                self.issue(
                    "warning",
                    doc["source"],
                    field_name,
                    "菜单fallback排序依赖来源数据库语言排序，未猜非ASCII顺序",
                )
        evidence = {
            "requested": requested,
            "resolved": name if name in self.menus else None,
            "reason": reason,
            "source": doc["source"],
            "field": field_name,
        }
        self.edges.append({"role": "menu-resolution", **evidence})
        if name not in self.menus:
            self.issue(
                "warning",
                doc["source"],
                field_name,
                f"来源菜单 {requested!r} 未解析；保留源空态，不造统一导航",
            )
            return None
        if name in self.selected_menus:
            return name
        self.selected_menus.add(name)
        for rec in self.menus[name]:
            for key in ("_menu_item_block", "_menu_item_html_block", "_menu_item_html_block_id"):
                value = rec.get("meta", {}).get(key)
                if value and str(value) not in ("0", "none"):
                    target = self.record(
                        "cms_block", value, rec["source"], rec["sourceField"] + "." + key, rec["origin"]
                    )
                    self.select(
                        target, "menu-block", doc["scope"], rec["source"], rec["sourceField"] + "." + key
                    )
        return name

    def references(self, doc, rec):
        for node in walk(doc["nodes"]):
            if not node.get("active", True):
                continue
            s = node["settings"]
            field_name = node["sourceField"] + ".settings"
            if node["domain"] == "header":
                if node["type"] == "burger":
                    # template-tags.php 的 burger.menu_id 只选分类页签，主菜单按导入后的位置取值。
                    primary = next(
                        (
                            t["slug"]
                            for t in self.terms.get("nav_menu", {}).values()
                            if t["name"] == "Mobile navigation"
                        ),
                        None,
                    )
                    if not primary:
                        primary = next(
                            (
                                t["slug"]
                                for t in self.terms.get("nav_menu", {}).values()
                                if t["name"] == "Main navigation"
                            ),
                            None,
                        )
                    primary = self.menu(primary, doc, field_name + ".primary_menu_location")
                    secondary = (
                        self.menu(s.get("menu_id"), doc, field_name + ".menu_id", fallback=True)
                        if truth(s.get("categories_menu"))
                        else None
                    )
                    node["resolvedMenus"] = {"primary": primary, "secondary": secondary}
                elif node["type"] in ("mainmenu", "menu", "categories"):
                    primary = s.get("menu_id")
                    if not primary and node["type"] == "mainmenu":
                        primary = next(
                            (
                                t["slug"]
                                for t in self.terms.get("nav_menu", {}).values()
                                if t["name"] == "Main navigation"
                            ),
                            None,
                        )
                    if str(primary) in self.terms.get("nav_menu", {}):
                        primary = self.terms["nav_menu"][str(primary)]["slug"]
                    resolved = self.menu(
                        primary,
                        doc,
                        field_name + ".menu_id",
                        fallback=node["type"] == "categories"
                        or (node["type"] == "mainmenu" and bool(s.get("menu_id"))),
                    )
                    node["resolvedMenus"] = {"primary": resolved, "secondary": None}
                if node["type"] == "HTMLBlock" and s.get("block_id"):
                    target = self.record("cms_block", s["block_id"], doc["source"], field_name + ".block_id")
                    self.select(target, "header-block", doc["scope"], doc["source"], field_name + ".block_id")
                if truth(s.get("search_extra_content_enabled")) and s.get("search_extra_content"):
                    target = self.record(
                        "cms_block",
                        s["search_extra_content"],
                        doc["source"],
                        field_name + ".search_extra_content",
                    )
                    self.select(
                        target,
                        "search-block",
                        doc["scope"],
                        doc["source"],
                        field_name + ".search_extra_content",
                    )
            if node.get("widgetType") == "wd_popup" and s.get("content"):
                target = self.record(
                    "cms_block", s["content"], doc["source"], field_name + ".content", doc["origin"]
                )
                if target is None and not self.by_record.get(("cms_block", str(s["content"]))):
                    for issue in self.issues:
                        if issue["source"] == doc["source"] and issue["field"] == field_name + ".content":
                            issue.update(
                                code="missing-popup-content",
                                structureCandidateAllowed=True,
                                nodeID=node["nodeID"],
                                widgetType="wd_popup",
                                targetKind="cms_block",
                                targetID=str(s["content"]),
                            )
                self.select(target, "popup-content", doc["scope"], doc["source"], field_name + ".content")
            if node.get("widgetType") in ("wd_sidebar", "sidebar"):
                name = s.get("sidebar_name") if node["widgetType"] == "wd_sidebar" else s.get("sidebar")
                node["resolvedSidebar"] = self.sidebar(name, doc["scope"], doc["source"], field_name)
            if node.get("widgetType") == "wd_slider" and s.get("slider"):
                slug = s["slider"]
                slides = [
                    r
                    for r in self.records
                    if r["kind"] == "woodmart_slide"
                    and any(t[0] == "woodmart_slider" and t[1] == slug for t in r.get("taxonomy", []))
                ]
                if not slides:
                    self.issue("error", doc["source"], field_name + ".slider", f"滑块分类 {slug} 无幻灯片")
                for slide in sorted(slides, key=lambda r: r["order"]):
                    self.select(slide, "slide", doc["scope"], doc["source"], field_name + ".slider")
            for value in s.values():
                if isinstance(value, str):
                    self.shortcodes(value, doc, field_name)
        self.shortcodes(doc.get("content", ""), doc, doc["sourceField"] + ".content:encoded")

    def shortcodes(self, text, doc, location):
        pattern = r'\[(html_block|woodmart_html_block|elementor-template)\b[^\]]*\bid\s*=\s*["\']?(\d+)'
        for match in re.finditer(pattern, text):
            kind = "elementor_library" if match[1] == "elementor-template" else "cms_block"
            target = self.record(kind, match[2], doc["source"], location, doc["origin"])
            self.select(target, "content-template", doc["scope"], doc["source"], location)

    def conditions(self, rec):
        raw = rec.get("meta", {}).get("wd_layout_conditions")
        if rec["kind"] in ("wd_popup", "wd_floating_block"):
            raw = rec.get("meta", {}).get("_elementor_page_settings")
        if not raw:
            return None
        try:
            value = json.loads(raw) if raw.lstrip().startswith(("[", "{")) else decode_data(raw)
            if isinstance(value, dict) and rec["kind"] != "woodmart_layout":
                value = value.get("wd_popup_conditions") or value.get("wd_floating_block_conditions")
            return value
        except (ValueError, TypeError, UnicodeError) as exc:
            self.issue("error", rec["source"], rec["sourceField"], "活动条件不能静态解析：" + str(exc))
            return None

    def resolve(self):
        self.load()
        options = self.options()
        self.load_widgets()
        candidates = [
            r
            for r in self.records
            if r["origin"] == self.slug
            and r["kind"] == "page"
            and (r.get("name") or "").casefold() == ("Home " + self.slug).casefold()
        ]
        if len(candidates) != 1:
            self.issue(
                "error",
                self.slug + "/content-elementor.xml",
                "Home " + self.slug,
                "不能按厂商导入标题唯一定位首页；未选第一个页面",
            )
        home = candidates[0] if len(candidates) == 1 else None
        if home:
            self.home_menu_aliases(home)
        default = options.get("default_header")
        page_headers = {}
        home_header = None
        pages = [
            r
            for r in self.records
            if r["kind"] in ("page", "post", "product", "portfolio")
            and r.get("status") not in ("trash", "draft", "auto-draft")
        ]
        if home:
            pages = [home, *[r for r in pages if r is not home]]
        for rec in pages:
            scope = "home" if rec is home else "page"
            if rec["kind"] == "page" or rec.get("meta", {}).get("_elementor_data", "").strip() not in (
                "",
                "[]",
                "null",
            ):
                self.select(rec, "home" if rec is home else "page", scope, rec["source"], rec["sourceField"])
            override = rec.get("meta", {}).get("_woodmart_whb_header")
            custom_key = {
                "product": "single_product_header",
                "post": "single_post_header",
                "portfolio": "single_portfolio_header",
            }.get(rec["kind"])
            selected = (
                options.get(custom_key)
                if custom_key and options.get(custom_key) not in (None, "", "none")
                else default
            )
            if override not in (None, "", "none"):
                if str(override) in self.headers:
                    selected = override
                else:
                    self.issue(
                        "warning",
                        rec["source"],
                        rec["sourceField"] + "._woodmart_whb_header",
                        "覆盖WHB不存在，按get_current_id保留默认/实体页眉",
                    )
            header = self.header(selected, scope, rec["source"], rec["sourceField"] + "._woodmart_whb_header")
            page_headers[f"{rec['origin']}:{rec['id']}"] = selected
            if rec is home:
                home_header = header
        footer_mode = "hidden"
        footer, prefooter, widgets = None, None, []
        home_meta = home.get("meta", {}) if home else {}
        if truth(options.get("disable_footer")) and not truth(home_meta.get("_woodmart_footer_off")):
            footer_mode = options.get("footer_content_type")
            if footer_mode == "html_block":
                footer = self.record(
                    "cms_block",
                    options.get("footer_html_block"),
                    self.slug + "/options-elementor.json",
                    "$.footer_html_block",
                )
                self.select(
                    footer, "footer", "home", self.slug + "/options-elementor.json", "$.footer_html_block"
                )
            elif footer_mode == "widgets":
                widgets = self.footer_widgets(options)
            else:
                self.issue(
                    "error",
                    self.slug + "/options-elementor.json",
                    "$.footer_content_type",
                    "页脚默认值未知或类型无效；未代用HTML区块",
                )
                footer_mode = "hidden"
        if not truth(home_meta.get("_woodmart_prefooter_off")):
            if options.get("prefooter_content_type") == "html_block" and options.get("prefooter_html_block"):
                prefooter = self.record(
                    "cms_block",
                    options["prefooter_html_block"],
                    self.slug + "/options-elementor.json",
                    "$.prefooter_html_block",
                )
                self.select(
                    prefooter,
                    "prefooter",
                    "home",
                    self.slug + "/options-elementor.json",
                    "$.prefooter_html_block",
                )
            elif options.get("prefooter_area"):
                self.inline("prefooter", options["prefooter_area"])
        if truth(options.get("promo_popup")):
            if options.get("promo_popup_content_type") == "html_block" and options.get("popup_html_block"):
                rec = self.record(
                    "cms_block",
                    options["popup_html_block"],
                    self.slug + "/options-elementor.json",
                    "$.popup_html_block",
                )
                self.select(
                    rec, "promo-popup", "home", self.slug + "/options-elementor.json", "$.popup_html_block"
                )
            elif options.get("popup_text"):
                self.inline("promo-popup", options["popup_text"])
        for rec in self.records:
            if (
                rec["kind"] not in ("woodmart_layout", "wd_popup", "wd_floating_block")
                or rec.get("status") != "publish"
            ):
                continue
            conditions = self.conditions(rec)
            rows = conditions.values() if isinstance(conditions, dict) else (conditions or [])
            if any(
                isinstance(row, dict)
                and (row.get("condition_comparison") or row.get("comparison")) == "include"
                for row in rows
            ):
                doc = self.select(
                    rec,
                    "content-template" if rec["kind"] == "woodmart_layout" else "conditional-popup",
                    "template",
                    rec["source"],
                    rec["sourceField"] + ".conditions",
                )
                doc["conditions"] = conditions
                doc["conditional"] = True
                doc["activity"] = "globalConditional"
                doc["conditionSource"] = {
                    "source": rec["source"],
                    "field": rec["sourceField"]
                    + ".wp:postmeta["
                    + (
                        "wd_layout_conditions"
                        if rec["kind"] == "woodmart_layout"
                        else "_elementor_page_settings"
                    )
                    + "]",
                }
                doc["layoutType"] = rec.get("meta", {}).get("wd_layout_type")
            elif conditions is None and rec.get("meta", {}).get("wd_layout_conditions"):
                self.document(rec)["activity"] = "unknown"
        if self.root:
            for filename in (
                "footer.php",
                "inc/admin/modules/import/class-menu.php",
                "inc/modules/header-builder/class-frontend.php",
                "inc/modules/layouts/class-main.php",
                "inc/modules/layouts/admin/class-manager.php",
                "inc/modules/layouts/admin/class-conditions-cache.php",
            ):
                path = self.root / filename
                if path.is_file():
                    self.sources["@theme/" + filename] = sha(path)
        for doc, rec in self.queue:
            self.references(doc, rec)
        for rec in self.records:
            if rec["kind"] in (
                "page",
                "cms_block",
                "woodmart_slide",
                "woodmart_layout",
                "wd_popup",
                "wd_floating_block",
                "elementor_library",
            ):
                self.document(rec)
        for header_id, rows in self.headers.items():
            key = "header:" + header_id
            if key not in self.docs:
                for source, h in rows:
                    inventory_key = key + ":" + source
                    self.docs[inventory_key] = {
                        "key": inventory_key,
                        "kind": "header",
                        "role": "inventory",
                        "selection": "inventory",
                        "activity": "library",
                        "active": False,
                        "scope": "inventory",
                        "scopes": [],
                        "recordId": header_id,
                        "origin": source.split("/")[0],
                        "source": source,
                        "sourceField": "$.structure",
                        "nodeID": header_id,
                        "settings": h.get("settings") or {},
                        "nodes": normalize([h.get("structure") or {}], "$.structure", "header"),
                    }
        requirements = self.requirements(options, footer_mode)
        templates = [rec for doc, rec in self.queue if rec is not None and doc["scope"] == "template"]
        return ResolvedSource(
            home_header,
            home,
            footer,
            self.menus,
            self.terms,
            self.sources,
            options,
            self.records,
            footer_mode,
            widgets,
            templates,
            self.issues,
            prefooter,
            list(self.docs.values()),
            requirements,
            self.option_sources,
            page_headers,
            self.edges,
            self.aliases,
            layout_resolution(list(self.docs.values()), self.records, self.terms),
            self.sidebars,
        )

    def home_menu_aliases(self, home):
        # class-menu.php 先删三种指定菜单的同名 Home，再插入当前版本首页。
        names = {"Main navigation", "Mobile navigation", "Main menu left"}
        blocks = [r for r in self.records if r["kind"] == "cms_block" and r.get("name") == "Menu home"]
        home_block = blocks[0] if len(blocks) == 1 else None
        if len(blocks) > 1:
            self.issue("warning", self.slug, "Menu home", "多个Menu home区块的WP_Query日期顺序待确认，未任取")
        for term in self.terms.get("nav_menu", {}).values():
            if term["name"] not in names or term["slug"] not in self.menus:
                continue
            if not any(r.get("name") == "Home" for r in self.menus[term["slug"]]):
                rec = {
                    "origin": home["origin"],
                    "kind": "nav_menu_item",
                    "id": "import-home-" + term["slug"],
                    "name": "Home",
                    "meta": {},
                    "taxonomy": [["nav_menu", term["slug"], term["name"]]],
                    "source": home["source"],
                    "sourceField": "import.class-menu.php:add_default_pages_to_menu",
                    "status": "publish",
                    "order": 1,
                    "syntheticImportRule": True,
                }
                self.records.append(rec)
                self.menus[term["slug"]].append(rec)
            for rec in self.menus[term["slug"]]:
                if rec.get("name") != "Home":
                    continue
                old = rec.get("meta", {}).get("_menu_item_object_id")
                rec["sourceMeta"] = copy.deepcopy(rec.get("meta") or {})
                rec.setdefault("meta", {}).update(
                    _menu_item_object_id=str(home["id"]),
                    _menu_item_object="page",
                    _menu_item_type="post_type",
                )
                if home_block:
                    rec["meta"].update(_menu_item_block=str(home_block["id"]), _menu_item_design="full-width")
                rec["resolvedObject"] = {"kind": "page", "id": str(home["id"]), "origin": home["origin"]}
                rec["order"] = 1
                self.aliases.append(
                    {
                        "kind": "menu-home-replacement",
                        "menu": term["slug"],
                        "source": rec["source"],
                        "sourceField": rec["sourceField"],
                        "originalObjectId": old,
                        "originalObject": [
                            {
                                "origin": r["origin"],
                                "id": str(r["id"]),
                                "source": r["source"],
                                "sourceField": r["sourceField"],
                            }
                            for r in self.records
                            if r["kind"] == "page" and str(r["id"]) == str(old)
                        ],
                        "target": rec["resolvedObject"],
                        "rule": "inc/admin/modules/import/class-menu.php:add_default_pages_to_menu/insert_menu_item",
                    }
                )
            self.menus[term["slug"]].sort(key=lambda r: r["order"])

    def inline(self, role, text):
        key = "options:" + role
        doc = {
            "key": key,
            "kind": "inline",
            "role": role,
            "selection": "selected",
            "activity": "selected",
            "active": True,
            "scope": "home",
            "scopes": ["home"],
            "source": self.slug + "/options-elementor.json",
            "sourceField": "$." + role,
            "origin": self.slug,
            "nodeID": key,
            "settings": {},
            "nodes": [],
            "content": text,
        }
        self.docs[key] = doc
        self.queue.append((doc, None))

    def load_widgets(self):
        for origin in self.origins:
            path = self.base / origin / "widgets-elementor.json"
            if not path.is_file():
                continue
            source = self.file(path)
            data = json.loads(path.read_text())
            if data == []:
                continue
            if not isinstance(data, dict):
                self.issue("error", source, "$", "widgets根不是对象或空数组")
                continue
            for name, value in data.items():
                rows = []
                for key, settings in ((value or {}).get("widgets") or {}).items():
                    rows.append(
                        {
                            "sidebar": name,
                            "id": key,
                            "type": re.sub(r"-\d+$", "", key),
                            "settings": settings,
                            "source": source,
                            "sourceField": f"$.{name}.widgets.{key}",
                        }
                    )
                self.sidebars[name] = rows

    def sidebar(self, name, scope, source, location):
        if not name or name not in self.sidebars:
            self.issue("warning", source, location, f"来源侧栏 {name!r} 没有widget配置，未填充其他侧栏")
            return None
        if name in self.sidebar_selected:
            return name
        self.sidebar_selected.add(name)
        key = "sidebar:" + name
        rows = self.sidebars[name]
        doc = {
            "key": key,
            "kind": "sidebar",
            "role": "sidebar",
            "selection": "selected",
            "activity": "selected",
            "active": True,
            "scope": scope,
            "scopes": [scope],
            "recordId": name,
            "origin": self.slug,
            "source": rows[0]["source"] if rows else source,
            "sourceField": "$." + name,
            "nodeID": name,
            "settings": {},
            "nodes": [
                {
                    "nodeID": r["id"],
                    "type": r["type"],
                    "widgetType": "sidebar:" + r["type"],
                    "domain": "widget",
                    "elType": "widget",
                    "active": True,
                    "sourceField": r["sourceField"],
                    "settings": r["settings"],
                    "children": [],
                }
                for r in rows
            ],
            "content": "",
        }
        self.docs[key] = doc
        self.queue.append((doc, None))
        for item in rows:
            if item["type"] == "woodmart-html-block" and item["settings"].get("id"):
                rec = self.record(
                    "cms_block", item["settings"]["id"], item["source"], item["sourceField"] + ".id"
                )
                self.select(rec, "sidebar-content", scope, item["source"], item["sourceField"] + ".id")
        return name

    def footer_widgets(self, options):
        result = []
        count = None
        if self.root:
            configs, evidence = footer_configs(self.root)
            index = int(options.get("footer-layout") or 1)
            if index > 20 or index < 1:
                index = 1
            config = configs.get(str(index))
            if config is None:
                self.issue(
                    "error", evidence["source"], evidence["sourceField"], "来源页脚布局编号没有对应列配置"
                )
                return []
            count = len(config["cols"])
            self.sources["@theme/" + evidence["source"]] = sha(self.root / evidence["source"])
        for name, rows in self.sidebars.items():
            if name.startswith("footer-") and (
                count is None or (name[7:].isdecimal() and int(name[7:]) <= count)
            ):
                self.sidebar(name, "home", self.slug, "$.footer_content_type")
                result.extend(rows)
        return result

    def requirements(self, options, footer_mode):
        widgets, headers = {}, []
        font_refs = {}

        def font(value, source, location, weight=None, characters="", style="normal"):
            if not isinstance(value, str) or not value.strip():
                return
            try:
                family = resolve_font_family(value, options).strip().strip("\"'")
            except ValueError as exc:
                self.issue("error", source, location, str(exc))
                return None
            if family not in font_refs:
                font_refs[family] = {
                    "family": family,
                    "sources": [],
                    "weights": [],
                    "characters": "",
                    "google": False,
                    "styles": [],
                }
            if style and style not in font_refs[family]["styles"]:
                font_refs[family]["styles"].append(style)
            if self.root:
                system = standard_fonts(self.root)
                if family in system or family in system.values():
                    font_refs[family]["kind"] = "system"
                    font_refs[family]["cssFamily"] = system.get(family, family)
            if weight and str(weight) not in font_refs[family]["weights"]:
                font_refs[family]["weights"].append(str(weight))
            font_refs[family]["characters"] = "".join(
                sorted(set(font_refs[family]["characters"] + characters))
            )
            entry = {"source": source, "field": location}
            if entry not in font_refs[family]["sources"]:
                font_refs[family]["sources"].append(entry)
            return family

        def values(value, source, location):
            if isinstance(value, dict):
                for key, v in value.items():
                    if key == "font-family" or key.endswith("font_family"):
                        family = font(
                            v,
                            source,
                            location + "." + key,
                            value.get("font-weight") or value.get(key.replace("family", "weight")),
                            style=value.get("font-style")
                            or value.get(key.replace("family", "style"))
                            or "normal",
                        )
                        if family and truth(value.get("google")):
                            font_refs[family]["google"] = True
                    values(v, source, location + "." + key)
            elif isinstance(value, list):
                for i, v in enumerate(value):
                    values(v, source, f"{location}[{i}]")

        for key, value in options.items():
            if key in (
                "text-font",
                "primary-font",
                "navigation-font",
                "secondary-font",
                "post-titles-font",
                "widget-titles-font",
                "advanced_typography",
            ):
                evidence = self.option_sources.get(key, {"source": self.slug, "sourceField": "$." + key})
                values(value, evidence["source"], evidence["sourceField"])
        for doc in self.docs.values():
            if not doc["active"]:
                continue
            if doc["kind"] == "header":
                headers.append(doc["recordId"])
            for node in walk(doc["nodes"]):
                if not node.get("active", True):
                    continue
                values(node["settings"], doc["source"], node["sourceField"] + ".settings")
                kind = node.get("widgetType")
                text_value = " ".join(
                    html.unescape(re.sub(r"<[^>]*>", "", v))
                    for k, v in node["settings"].items()
                    if k in ("text", "title", "subtitle", "after_title", "btn_text", "button_text")
                    and isinstance(v, str)
                )
                group = "primary-font" if kind == "wd_title" else "text-font"
                group_rows = options.get(group) or []
                inherited = group_rows[0] if isinstance(group_rows, list) and group_rows else {}
                family = (
                    node["settings"].get("typography_font_family")
                    or node["settings"].get("title_typography_font_family")
                    or inherited.get("font-family")
                )
                font(
                    family,
                    doc["source"],
                    node["sourceField"] + ".settings",
                    node["settings"].get("typography_font_weight") or inherited.get("font-weight"),
                    "".join(c for c in text_value if c.isprintable()),
                    style=node["settings"].get("typography_font_style")
                    or inherited.get("font-style")
                    or "normal",
                )
                if kind:
                    row = widgets.setdefault(kind, {"count": 0, "nodes": []})
                    row["count"] += 1
                    row["nodes"].append(
                        {
                            "document": doc["key"],
                            "nodeID": node["nodeID"],
                            "sourceField": node["sourceField"],
                            "scope": doc["scope"],
                        }
                    )
        custom_fonts = options.get("multi_custom_fonts") or {}
        custom_rows = custom_fonts.items() if isinstance(custom_fonts, dict) else enumerate(custom_fonts)
        for key, row in custom_rows:
            if not isinstance(row, dict) or row.get("font-name") not in font_refs:
                continue
            source = self.option_sources.get(
                "multi_custom_fonts", {"source": self.slug, "sourceField": "$.multi_custom_fonts"}
            )
            face = row.get("font-woff2") or {}
            if isinstance(face, dict) and face.get("url"):
                font_refs[row["font-name"]].setdefault("assets", []).append(
                    {
                        "url": face["url"],
                        "id": str(face.get("id", "")),
                        "weight": str(row.get("font-weight") or "400"),
                        "style": row.get("font-style") or "normal",
                        "source": source["source"],
                        "sourceField": source["sourceField"] + "." + str(key) + ".font-woff2",
                    }
                )
        return {
            "widgets": widgets,
            "headers": headers,
            "fonts": list(font_refs.values()),
            "footerMode": footer_mode,
        }


def condition_priority(kind):
    if kind == "all":
        return 10
    if kind == "shop_page":
        return 20
    if kind in (
        "product_cats",
        "product_tags",
        "product_attr",
        "order_total",
        "order_subtotal",
        "order_subtotal_after_discount",
    ):
        return 30
    if kind == "product_cat_children":
        return 40
    if kind == "product_search":
        return 50
    if kind in (
        "product_cat",
        "product_tag",
        "product_brand",
        "product_attr_term",
        "product_term",
        "product_shipping_class",
    ):
        return 70
    if kind in (
        "filtered_product_term",
        "filtered_product_by_term",
        "filtered_product_term_any",
        "filtered_product_stock_status",
    ):
        return 80
    if kind in ("product", "products"):
        return 90
    return 100


def condition_match(row, record, layout_type, terms):
    """只判断已知来源实体；订单/登录/筛选/第三方过滤器上下文返回未知。"""
    kind = row.get("condition_type")
    query = str(row.get("condition_query") or "")
    if kind == "all":
        return record["kind"] == {
            "single_product": "product",
            "single_post": "post",
            "single_portfolio": "portfolio",
        }.get(layout_type)
    if kind == "product" and layout_type == "single_product":
        return str(record["id"]) == query
    if kind == "product_type" and layout_type == "single_product":
        return any(t[0] == "product_type" and t[1] == query for t in record.get("taxonomy", []))
    if (
        kind in ("product_cat", "product_tag", "product_brand", "product_shipping_class")
        and layout_type == "single_product"
    ):
        expected = terms.get(kind, {}).get(query)
        if expected is None:
            return None
        return any(t[0] == kind and t[1] == expected["slug"] for t in record.get("taxonomy", []))
    return None


def layout_resolution(documents, records, terms):
    templates = [
        d for d in documents if d.get("activity") == "globalConditional" and d["kind"] == "woodmart_layout"
    ]
    rules = []
    by_key = {f"{r['origin']}:{r['kind']}:{r['id']}": r for r in records}
    for doc in templates:
        rec = by_key[doc["key"]]
        rows = doc.get("conditions") or []
        if isinstance(rows, dict):
            rows = list(rows.values())
        rules.append(
            {
                "template": doc["key"],
                "layoutType": doc.get("layoutType"),
                "postDate": rec.get("postDate"),
                "menuOrder": rec.get("order"),
                "importOrdinal": rec.get("importOrdinal"),
                "conditions": [
                    {**row, "sourceIndex": i, "priority": condition_priority(row.get("condition_type"))}
                    for i, row in enumerate(rows)
                    if isinstance(row, dict)
                ],
                "conditionSource": doc.get("conditionSource"),
            }
        )
    resolutions = []
    for record in records:
        layout_type = {
            "product": "single_product",
            "post": "single_post",
            "portfolio": "single_portfolio",
        }.get(record["kind"])
        if not layout_type:
            continue
        candidates = []
        for rule in rules:
            if rule["layoutType"] != layout_type:
                continue
            priority, excluded, unknown = None, False, False
            matches = []
            for row in rule["conditions"]:
                hit = condition_match(row, record, layout_type, terms)
                if hit is None:
                    unknown = True
                elif hit:
                    matches.append(row["sourceIndex"])
                    if row.get("condition_comparison") == "include":
                        priority = row["priority"]  # WD逐条件覆盖，不取该模板最大值。
                    elif row.get("condition_comparison") == "exclude":
                        excluded = True
            if not excluded and (priority is not None or unknown):
                candidates.append(
                    {
                        "template": rule["template"],
                        "priority": priority,
                        "postDate": rule["postDate"],
                        "state": "unknown" if unknown else "matched",
                        "matchingConditions": matches,
                    }
                )
        selected, status = None, "none"
        if candidates:
            status = "unknown"
            if all(c["state"] == "matched" for c in candidates):
                highest = max(c["priority"] for c in candidates)
                tied = [c for c in candidates if c["priority"] == highest]
                # Cache query默认post_date DESC，asort稳定；同priority的最后缓存项即最旧日期。
                if len(tied) == 1:
                    selected, status = tied[0]["template"], "resolved"
                elif all(c["postDate"] for c in tied):
                    oldest = min(c["postDate"] for c in tied)
                    last = [c for c in tied if c["postDate"] == oldest]
                    if len(last) == 1:
                        selected, status = last[0]["template"], "resolved"
        if candidates:
            resolutions.append(
                {
                    "entity": {
                        "kind": record["kind"],
                        "origin": record["origin"],
                        "id": str(record["id"]),
                        "slug": record.get("slug"),
                    },
                    "layoutType": layout_type,
                    "status": status,
                    "selected": selected,
                    "candidates": candidates,
                }
            )
    return {
        "rules": rules,
        "entities": resolutions,
        "semantics": {
            "source": "inc/modules/layouts/class-main.php:get_layout_id/get_condition_priority",
            "cacheSource": "inc/modules/layouts/admin/class-conditions-cache.php:regenerate",
            "cacheOrder": "WP_Query default post_date DESC; exact tie order not specified",
            "include": "last matching include within template sets priority",
            "exclude": "any matching exclude removes template",
            "winner": "highest priority; same priority last cache entry after stable asort/array_flip",
            "unknown": "same post_date tie, unsupported predicate, visitor/session/order/filter/WPML context",
            "assumptions": [
                "published source records",
                "WooCommerce available for commerce layouts",
                "no external runtime filter priority or ID overrides",
            ],
            "persistence": "analysis only; not a document query DSL",
        },
    }


def index_source(src):
    if not src.get("data"):
        raise ValueError("旧来源未包含原始布局根目录，请重新采集当前版本")
    return SourceGraph(src).resolve()
