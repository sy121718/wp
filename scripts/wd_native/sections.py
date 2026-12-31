"""逐层映射来源 Elementor 树。未支持的组件包含来源 ID 报错，不能用别的章节冒充。"""

import base64
import json
import re
from collections import Counter
from urllib.parse import urlsplit

from capabilities import assess_component
from commerce_widgets import CommerceWidgets
from elementor_widgets import DisplayWidgets
from layout import WHITE, color, desk, inset, style
from source_graph import walk
from source_layout import (
    DEVICES,
    Assets,
    dim,
    edges,
    elements,
    responsive,
    safe_source_key,
    text,
)
from whb import Header
from widgets import Widgets


def fit_outer_width(node):
    """满宽盒子的正水平外距由 flex 的自动宽度扣除，窄端外距归零时恢复来源宽度。"""
    advanced = node["props"].get("advanced", {})
    widths, margins = advanced.get("width", {}), advanced.get("margin", {})
    if not widths or not margins:
        return
    fitted = {}
    width, previous = None, None
    sides = {}
    for device, _ in DEVICES:
        width = widths.get(device, width)
        sides.update(margins.get(device, {}))
        target = width
        if width == "100%" and any(
            (size := re.match(r"^[0-9.]+", sides.get(edge, ""))) and float(size[0]) > 0
            for edge in ("left", "right")
        ):
            target = "auto"
            advanced.setdefault("alignSelf", "stretch")
        if target != previous or device in widths:
            fitted[device] = target
        previous = target
    advanced["width"] = fitted


class SourceFields(dict):
    """只记录实际取值，不把遍历、透传和忽略项算作已映射。"""

    def __init__(self, values):
        super().__init__(values)
        self.used = set()

    def __getitem__(self, key):
        value = super().__getitem__(key)
        self.used.add(key)
        return value

    def get(self, key, default=None):
        if key in self:
            self.used.add(key)
        return super().get(key, default)


class SourceSections(Assets, Header, Widgets, DisplayWidgets, CommerceWidgets):
    def __init__(self, source, layout, resolved):
        self.src = source
        self.slug = source["slug"]
        self.l = layout
        self.resolved = resolved
        self.resolved_menus = {}
        self.locations = {}
        for doc in self.resolved.documents:
            if doc["active"]:
                for element in walk(doc["nodes"]):
                    if (
                        doc["kind"] == "header"
                        and self.resolved.header
                        and doc["recordId"] == self.resolved.header["id"]
                    ):
                        self.resolved_menus[element["nodeID"]] = element.get("resolvedMenus", {})
                    self.locations.setdefault(
                        (doc["kind"], doc.get("recordId"), element["nodeID"]), []
                    ).append(element["sourceField"])
        self.owner = ("header", self.resolved.header["id"]) if self.resolved.header else ("header", None)
        self.scope = source.get("conversionScope", "full")
        if self.scope not in {"structure", "full"}:
            raise ValueError("未知转换范围 " + self.scope)
        self.header = self.resolved.header
        self.home_record = self.resolved.home
        self.footer_record = self.resolved.footer
        self.menus = self.resolved.menus
        self.terms = self.resolved.terms
        self.options = self.resolved.options
        self.records = self.resolved.records
        self.block_stack = []
        if not self.header or not self.home_record:
            raise ValueError("缺少活动页眉或首页 " + str(self.resolved.issues))
        self.lookup = {(x["kind"], x["id"]): x for x in self.records}
        self.posts = [x for x in self.records if x["kind"] == "post"]
        self.products = {
            "wd-" + self.slug + "-" + r["slug"]: r for r in self.records if r["kind"] == "product"
        }
        self.navfont = self.options["navigation-font"][0]
        self.body = self.options["text-font"][0]
        self.heading = self.options["primary-font"][0]
        self.ink = color(self.heading.get("color"), "#242424")
        self.primary = color(self.options["primary-color"]["idle"])
        self.bg = self.options.get("pages-background") or {"color": WHITE}
        self.footer_bg = color((self.options.get("footer-bar-bg") or {}).get("color"), "#111111")
        self.report = {
            "sourceBindings": [],
            "bindingStatus": "pending",
            "slug": self.slug,
            "base": source["base"],
            "layoutVersion": 3,
            "conversionScope": self.scope,
            "issues": list(self.resolved.issues),
            "templateMappings": [],
            "fieldMappings": [],
            "footerMode": self.resolved.footer_mode,
            "menuResolutions": [e for e in self.resolved.references if e["role"] == "menu-resolution"],
            "aliases": self.resolved.aliases,
            "sources": self.resolved.sources,
            "header": self.header["id"],
            "pageHeaderMappings": [
                {
                    "source": source,
                    "header": key,
                    "status": "selected"
                    if source == f"{self.home_record['origin']}:{self.home_record['id']}"
                    else "same-header"
                    if key == self.header["id"]
                    else "unmapped",
                }
                for source, key in self.resolved.page_headers.items()
            ],
            "home": self.home_record["id"],
            "footer": self.footer_record["id"] if self.footer_record else None,
            "sections": [],
            "downgrades": [],
            "references": {},
            "sourceWidgetCounts": Counter(),
            "nodes": [],
            "menus": [],
            "scope": "按照来源结构映射的草稿，需对照原站另行验收。",
        }
        for mapping in self.report["pageHeaderMappings"]:
            if mapping["status"] == "unmapped":
                self.report["issues"].append(
                    {
                        "severity": "error",
                        "source": mapping["source"],
                        "field": "_woodmart_whb_header",
                        "reason": f"来源页面使用独立页眉 {mapping['header']}，尚未映射页面投放。",
                    }
                )
        self.context = "home"
        self.dark = False
        self.surface = color(self.bg.get("color"))

    def settings(self):
        def font(row):
            name = row["font-family"]
            if name == "var(--wd-text-font)":
                name = self.body["font-family"]
            if not re.fullmatch("[a-zA-Z0-9 -]+", name):
                raise ValueError("字体声明非法")
            return {"fontFamily": f"{name}, sans-serif"}

        bg = color(self.bg.get("color"))
        tools = {
            "shop": ("shopping-bag", "Shop", "products"),
            "wishlist": ("heart", "Wishlist", "wishlist"),
            "cart": ("shopping-cart", "Cart", "cart"),
            "account": ("user", "My account", "account"),
        }
        toolbar = [tools[k] for k in self.options.get("sticky_toolbar_fields", []) if k in tools]
        settings = {
            "schemaVersion": 1,
            "colors": {
                "primary": self.primary,
                "heading": self.ink,
                "text": color(self.body["color"], self.ink),
                "background": bg,
            },
            "typography": {
                "customFonts": self.fonts(),
                "heading": {
                    **font(self.heading),
                    "fontWeight": self.heading["font-weight"],
                },
                "body": {**font(self.body), "fontSize": dim(self.body["font-size"])},
            },
            "headerTemplateId": "header",
            "footerTemplateId": "footer",
            "mobileToolbar": {
                "enabled": "mobile" if self.options.get("sticky_toolbar") in ("1", 1, True) else "off",
                "items": "none",
                "showLabels": "on",
                "scheme": "light",
                "custom": [{"icon": i, "label": a, "url": self.l.url(k)} for i, a, k in toolbar],
            },
        }

        if any(f["family"] == "Tiny5" for f in settings["typography"]["customFonts"]):
            settings["typography"]["accent"] = "Tiny5, sans-serif"
        return settings

    def typography(self, group, selector):
        entries = self.options.get(group) or []
        if isinstance(entries, dict):
            entries = entries.values()
        return next(
            (entry for entry in entries if selector in (entry.get("selector") or [])),
            {},
        )

    def mapped(self, item, result, scope=None, values=None):
        kind = item.get("widgetType") or item.get("elType") or item["type"]
        label = result["props"].get("linkLabel")
        if label and len(label) > 80:
            # 仅压缩链接辅助文本，来源标题和正文原样保留。
            self.note(item["id"], "链接说明超过原生 80 字符上限，截短辅助文本并保留可见正文。")
            result["props"]["linkLabel"] = label[:79].rstrip() + "…"
        locations = self.locations.get((*self.owner, item["id"]), []) if hasattr(self, "owner") else []
        location = item.get("sourceField", locations[0] if len(locations) == 1 else "")
        allowed = set(item.get("settings") or item.get("params") or {})
        self.report.setdefault("fieldMappings", []).append(
            {
                "sourceField": location,
                "nodeID": item["id"],
                "scope": scope or self.context,
                "fields": sorted(values.used & allowed) if isinstance(values, SourceFields) else [],
                "ignoredFields": [],
                "targets": [result["id"]],
            }
        )
        self.report["nodes"].append(
            {
                "scope": scope or self.context,
                "id": item["id"],
                "nodeID": item["id"],
                "sourceField": location,
                "source": kind,
                "target": result["id"],
                "native": result["type"],
            }
        )
        self.report["sourceWidgetCounts"][kind] += 1

    def note(self, source, message):
        record = {"source": str(source), "reason": message}
        if record not in self.report["downgrades"]:
            self.report["downgrades"].append(record)

    def source_limit(self, source, field, value, adjusted):
        reason = f"来源 {field}={value} 超出原生范围，结构候选使用 {adjusted}。"
        if self.scope != "structure":
            raise ValueError(reason)
        self.report["issues"].append(
            {
                "severity": "error",
                "source": source,
                "field": field,
                "reason": reason,
                "sourceValue": value,
                "candidateValue": adjusted,
            }
        )
        self.note(source, reason)

    def label(self, value, size=16, *, tag="", weight=400, fg=None, align=None):
        content = re.sub(r"woodmart|xtemos", self.l.brand, text(value), flags=re.IGNORECASE)
        if not content:
            raise ValueError("空文本组件")
        sizes = size if isinstance(size, dict) else desk(dim(size))
        responsive_color = None
        if isinstance(fg, str) and fg.startswith("eyJ"):
            data = json.loads(base64.b64decode(fg, validate=True))
            if data.get("param_type") != "woodmart_colorpicker" or not isinstance(data.get("data"), dict):
                raise ValueError("来源颜色选择器格式无效")
            responsive_color = {
                k: v for k, v in data["data"].items() if k in ("desktop", "tablet", "mobile") and v
            }
            fg = responsive_color.get("desktop")
        node = self.l.text(content, 16, tag, fg or (WHITE if self.dark else self.ink), weight=weight)
        if responsive_color:
            node["props"]["advanced"]["color"].update(responsive_color)
        return style(
            node,
            fontSize=sizes,
            fontFamily="heading" if tag or int(weight) >= 600 else "body",
            lineHeight=desk("1.28" if tag else "1.45"),
            width=desk("auto"),
            customCss="overflow-wrap:anywhere" + (";text-align:" + align if align else ""),
        )

    def route_key(self, key):
        target = safe_source_key(key)
        if target != key:
            alias = {"sourceKey": key, "targetKey": target, "sourcePath": self.l.url(key),
                     "targetPath": self.l.url(target), "status": "stable-safe-alias"}
            if alias not in self.report.setdefault("routeAliases", []):
                self.report["routeAliases"].append(alias)
        return target

    def category_url(self, key):
        category = self.terms["product_cat"][str(key)]
        index = self.l.category(category["name"])
        if index is not None:
            return self.l.url("collection-" + str(index + 1))
        self.note("category:" + str(key), "来源分类不含商品，保留分类入口和实际空态。")
        return self.l.url(self.route_key("category-" + category["slug"]))

    def resolve(self, value, label=""):
        url = value.get("url") if isinstance(value, dict) else value
        if isinstance(url, list):
            if len(url) > 1:
                raise ValueError("链接字段含多个目标")
            url = url[0] if url else ""
        if url and re.fullmatch(r"#[a-zA-Z][a-zA-Z0-9_-]{0,63}", url):
            return url
        slug = urlsplit(url or "").path.strip("/").split("/")[-1]
        if slug in (self.slug + "-elementor", self.home_record["slug"]):
            return self.l.url("home")
        if slug == "shop":
            return self.l.url("products")
        if slug == "blog":
            return self.l.url("articles")
        if slug in self.l.pages:
            return self.l.url(slug)
        if slug and any(k == "page" and p["slug"] == slug for (k, _), p in self.lookup.items()):
            return self.l.url(slug)
        if slug and "wd-" + self.slug + "-" + slug in self.products:
            return "/products/wd-" + self.slug + "-" + slug
        for key, category in self.terms.get("product_cat", {}).items():
            if (slug and slug == category["slug"]) or (
                label and label.lower().rstrip("s") == category["name"].lower().rstrip("s")
            ):
                return self.category_url(key)
        if not url or url == "#":
            return "#"
        self.note(label or slug, "链接无可导入的站内目标，未外链。")
        return "#"

    def contents(self, record, scope):
        previous, owner = self.context, self.owner
        self.context = scope
        self.owner = (record["kind"], record["id"])
        try:
            return self.record_nodes(record, scope)
        finally:
            self.context, self.owner = previous, owner

    def record_nodes(self, record, scope):
        roots = []
        for item in elements(record):
            node = self.element(item)
            if scope == "home":
                self.report["sections"].append({"source": item["id"], "target": node["id"]})
            if (
                not scope.startswith(("slide:", "block:"))
                and (item["settings"] or {}).get("wd_section_stretch") != "stretch-content"
                and not any(child.get("widgetType") == "wd_slider" for child in item.get("elements", []))
            ):
                node = self.l.group([node], gap=0, width=self.l.frame, pad=(0, 15, 0, 15))
            roots.append(node)
        return roots

    def home(self):
        roots = self.contents(self.home_record, "home")
        # 主题 base.css 的 .wd-content-layout 全局上下内边距。首屏 -40px 外边距由来源节点自行抵消。
        surface = self.l.group(roots, gap=0, pad=(40, 0, 40, 0))
        if self.bg.get("id"):
            surface["props"]["visual"] = {
                "bgType": desk("image"),
                "bgImage": desk(self.asset(self.bg["id"])),
                "bgRepeat": self.bg["repeat"] or "repeat",
                "bgSize": "auto",
            }
        body = [surface]
        for doc in self.resolved.documents:
            if not doc["active"] or doc["role"] != "promo-popup":
                continue
            if self.options.get("popup_event") != "time":
                raise ValueError("来源促销弹窗触发方式无法等价映射 " + str(self.options.get("popup_event")))
            delay = int(self.options.get("promo_timeout") or 1000)
            if delay % 1000 or delay > 300000:
                raise ValueError("原生弹窗要求 0 至 300 秒整数延时")
            if doc["kind"] == "inline":
                content = self.map_wd_text_block({"id": doc["nodeID"]}, {"text": doc["content"]})
            else:
                content = self.block(doc["recordId"])
            modal = self.l.node(
                "dialog",
                {
                    "hideTrigger": True,
                    "overlay": True,
                    "triggerMode": "delay",
                    "triggerDelaySec": delay // 1000,
                    "frequencyMode": "once",
                    "width": dim(self.options.get("popup_width") or 800),
                },
                [content],
            )
            if self.options.get("promo_popup_hide_mobile") in (True, "1", 1):
                style(modal, hideOn={"mobile": True})
            self.note(doc["nodeID"], "促销弹窗保留来源延时和内容，频次使用原生一次显示策略。")
            body.append(modal)
        return body

    def block(self, block_id):
        key = str(block_id)
        if key in self.block_stack or len(self.block_stack) >= 24:
            raise ValueError("嵌套区块循环或过深 " + " → ".join([*self.block_stack, key]))
        self.block_stack.append(key)
        try:
            record = self.lookup["cms_block", key]
            roots = self.contents(record, "block:" + key)
            if not roots:
                raise ValueError("区块无有效内容 " + key)
            return roots[0] if len(roots) == 1 else self.l.group(roots, gap=0)
        finally:
            self.block_stack.pop()

    def sidebar_widgets(self, rows):
        widgets = []
        for widget in rows:
            kind = widget["type"]
            p = self.source_parameters(widget["settings"])
            if kind == "woodmart-html-block":
                result = self.block(p["id"])
            elif kind == "nav_menu":
                key = self.menu_key(p["nav_menu"])
                result = self.menu(key, self.nav_data(key), vertical=True)
            elif kind in ("text", "custom_html"):
                result = self.map_wd_text_block(widget, {"text": p["text" if kind == "text" else "content"]})
            elif kind in ("woodmart-author-information", "categories", "woodmart-instagram", "tag_cloud"):
                result = self.offline_sidebar(widget, p, kind)
            elif kind == "woodmart-recent-posts":
                if p.get("orderby", "date") != "date" or p.get("category", "all") != "all":
                    raise ValueError("来源侧栏文章含未映射的查询条件")
                start = int(p.get("offset") or 0)
                posts = sorted(
                    self.posts,
                    key=lambda row: row.get("postDate") or "",
                    reverse=p.get("order", "DESC") == "DESC",
                )[start : start + int(p.get("limit") or 3)]
                cards = []
                for post in posts:
                    children = []
                    if p.get("thumb"):
                        thumb = self.l.pic(
                            self.asset(post["meta"]["_thumbnail_id"]),
                            post["name"],
                            zoom=False,
                        )
                        children.append(style(thumb, width=desk(dim(p.get("thumb_width") or 65))))
                    children.append(self.label(post["name"], 15))
                    card = self.inline(children)
                    card["props"].update(linkUrl=self.l.url("post-" + post["id"]), linkLabel=post["name"])
                    cards.append(card)
                if p.get("title"):
                    cards.insert(
                        0,
                        style(
                            self.label(p["title"], 18, tag="h3", weight=600),
                            margin=desk(inset(2, 0)),
                        ),
                    )
                result = self.l.group(cards)
                self.note(widget["id"], "侧栏文章为来源日期快照，日期与评论计数需核对。")
            else:
                raise ValueError(f"{widget['sourceField']} 未适配的 WP 侧栏组件 {kind}")
            self.mapped(widget, result, "sidebar:" + widget["sidebar"], p)
            if kind != "woodmart-recent-posts" and p.get("title"):
                widgets.append(self.label(p["title"], 18, tag="h3", weight=600))
            widgets.append(result)
        return widgets

    def map_wd_sidebar(self, item, p):
        name = p.get("sidebar_name") or p.get("sidebar")
        if name not in self.resolved.sidebars:
            raise ValueError("未定位来源侧栏 " + str(name))
        widgets = self.sidebar_widgets(self.resolved.sidebars[name])
        if len(widgets) == 1 and widgets[0]["type"] == "core.container":
            return widgets[0]
        return self.l.group(widgets, gap=20)

    map_sidebar = map_wd_sidebar

    def widget_footer(self):
        columns = {}
        for widget in self.resolved.footer_widgets:
            columns.setdefault(widget["sidebar"], []).extend(self.sidebar_widgets([widget]))
        if not columns:
            raise ValueError("来源启用页脚但无可显示栏目")
        cards = [self.l.group(items, gap=14) for items in columns.values()]
        return self.l.group(
            [
                self.l.grid(
                    cards,
                    cols=len(cards),
                    mobile=1,
                    tablet=min(2, len(cards)),
                    align="start",
                )
            ],
            width=self.l.frame,
            pad=(40, 15, 30, 15),
        )

    def footer(self):
        previous, scheme = self.surface, self.dark
        self.surface = self.footer_bg
        self.dark = self.options.get("footer-style", "dark") == "light"
        roots = []
        try:
            if self.resolved.prefooter:
                self.report["prefooter"] = self.resolved.prefooter["id"]
                roots.extend(self.contents(self.resolved.prefooter, "prefooter"))
            for doc in self.resolved.documents:
                if doc["kind"] == "inline" and doc["role"] == "prefooter":
                    roots.append(self.map_wd_text_block({"id": doc["nodeID"]}, {"text": doc["content"]}))
            if self.resolved.footer_mode == "html_block":
                if not self.footer_record:
                    raise ValueError("引用的页脚区块不存在")
                roots.extend(self.contents(self.footer_record, "footer"))
            elif self.resolved.footer_mode == "widgets":
                roots.append(self.widget_footer())
            elif self.resolved.footer_mode != "hidden":
                raise ValueError("未知页脚类型 " + self.resolved.footer_mode)
            if not roots:
                return []
            result = self.l.group(roots, gap=0, bg=self.footer_bg)
            result["props"]["tag"] = "footer"
            return [result]
        finally:
            self.surface, self.dark = previous, scheme

    def source_parameters(self, values):
        return SourceFields(values)

    def element(self, item):
        p = SourceFields(item.get("settings") or {})
        key = item["id"]
        kind = item.get("widgetType") or item["elType"]
        domain = "widget" if item.get("widgetType") else "layout"
        cap = assess_component(domain, kind, dict(p))
        if cap["status"] == "blocked":
            raise ValueError(f"{self.context}/{key}/{kind} {cap['reason']}")
        parent_scheme, parent_surface = self.dark, self.surface
        scheme = p.get("wd_color_scheme") or p.get("text_color_scheme") or p.get("woodmart_color_scheme")
        if scheme in ("light", "dark"):
            self.dark = scheme == "light"
        self.surface = color(p.get("background_color") or p.get("_background_color"), self.surface)
        try:
            if kind in ("container", "section", "column"):
                if kind == "section":
                    p["flex_direction"] = "row"
                if kind == "column":
                    p["content_width"] = "full"
                    for _, suffix in DEVICES:
                        width = p.get("_inline_size" + suffix) or p.get("_column_size" + suffix)
                        if width:
                            p["width" + suffix] = {"size": width, "unit": "%"}
                node = self.container(item, p)
            else:
                handler = getattr(self, "map_" + kind.replace("-", "_"), None)
                if handler is None:
                    raise ValueError("未适配的组件")
                node = handler(item, p)
            self.spacing(node, p, kind)
            # 无装饰、无边距的单轮播外壳不影响布局，保留父子两条来源映射。
            if (
                kind == "container"
                and len(node.get("children") or []) == 1
                and node["children"][0]["type"] == "core.slider"
            ):
                props = node["props"]
                adv = props["advanced"]
                flex = props["layout"]["flex"]
                if (
                    set(props) == {"tag", "advanced", "layout"}
                    and set(adv) == {"width", "minWidth", "padding", "margin"}
                    and adv["width"] == desk("100%")
                    and adv["minWidth"] == desk("0px")
                    and adv["padding"] == adv["margin"] == desk(inset(0, 0))
                    and flex["direction"] == desk("column")
                    and flex["align"] == desk("stretch")
                    and flex["justify"] == desk("flex-start")
                ):
                    node = node["children"][0]
            self.mapped(item, node, values=p)
            return node
        except (KeyError, ValueError, TypeError, IndexError) as exc:
            raise ValueError(f"{self.context}/{key}/{kind} 映射失败 {exc}") from exc

        finally:
            self.dark, self.surface = parent_scheme, parent_surface

    def spacing(self, node, p, kind):
        if p.get("_background_color"):
            style(node, backgroundColor=desk(p["_background_color"]))
        for key in ["padding", "margin"]:
            field = key if kind in ("container", "column", "section") else "_" + key
            values = responsive(p, field, edges)
            if key == "margin":
                for device, sides in values.items():
                    for edge, value in sides.items():
                        if re.fullmatch(r"-[0-9.]+px", value) and float(value[:-2]) < -300:
                            self.source_limit(
                                node["id"],
                                field + "." + device + "." + edge,
                                value,
                                "-300px",
                            )
                            sides[edge] = "-300px"
            if values:
                style(node, **{key: values})
        sizes = responsive(p, "_element_custom_width")
        # Elementor common-base.php 的 _element_custom_width 仅在 _element_width=initial 时生效。
        choice = ""
        for device, suffix in DEVICES:
            current = p.get("_element_width" + suffix)
            if current is not None:
                choice = current
            if current in {"auto", "inherit"}:
                sizes[device] = "auto" if current == "auto" else "100%"
            elif choice != "initial":
                sizes.pop(device, None)
        if sizes:
            existing = node["props"].get("advanced", {}).get("width", {})
            style(node, width={**existing, **sizes})
        fit_outer_width(node)
        hidden = {k: True for k, _ in DEVICES if p.get("hide_" + k)}
        if hidden:
            style(node, hideOn=hidden)
        if p.get("wd_animation"):
            entrance = {
                "slide-from-top": "fade-in-down",
                "slide-from-bottom": "fade-in-up",
                "slide-from-left": "fade-in-left",
                "slide-from-right": "fade-in-right",
            }.get(p["wd_animation"])
            if entrance:
                style(
                    node,
                    interaction={
                        "entrance": entrance,
                        "entranceDuration": "normal",
                        "entranceDelay": float(p.get("wd_animation_delay") or 0) / 1000,
                    },
                )
            else:
                self.note(p["wd_animation"], "未支持的入场轨道。")

    def container(self, item, p):
        children = [self.element(x) for x in item["elements"]]
        row = p.get("flex_direction") == "row"
        node = self.l.group(children, gap=0, row=row)
        flex = node["props"]["layout"]["flex"]
        flex["direction"] = responsive(p, "flex_direction", str, "column")
        if (
            row
            and any(x["elType"] == "container" for x in item["elements"])
            and p.get("flex_wrap") != "nowrap"
        ):
            flex["direction"].setdefault("mobile", "column")
        flex["wrap"] = responsive(p, "flex_wrap", str, "nowrap")
        # Elementor frontend.css 在手机端允许横排子项换行，尤其是平板半宽、手机满宽的部件。
        if not any(p.get("flex_wrap" + suffix) for _, suffix in DEVICES):
            directions = flex["direction"]
            if directions.get("mobile", directions.get("tablet", directions["desktop"])) in (
                "row",
                "row-reverse",
            ):
                flex["wrap"]["mobile"] = "wrap"
        flex["justify"] = responsive(p, "flex_justify_content", str, "flex-start")
        flex["align"] = responsive(
            p,
            "flex_align_items",
            str,
            "center" if p.get("content_position") == "middle" else "stretch",
        )
        flex["gap"] = responsive(p, "flex_gap", lambda v: dim(v.get("column" if row else "row") or v), "20px")

        def width(value):
            # CSS width 非继承属性，明确 unset 时恢复 auto，不能删掉窄端的覆盖。
            size = value.get("size") if isinstance(value, dict) else value
            return "auto" if size in ("unset", "auto") else dim(value)

        widths = responsive(p, "width", width)
        if widths and (p.get("content_width") == "full" or "desktop" not in widths):
            widths.setdefault("mobile", "100%")
            style(node, width=widths)
        heights = responsive(p, "min_height")
        if heights:
            style(node, minHeight=heights)
        colors = responsive(p, "background_color", str)
        if colors:
            style(node, backgroundColor=colors)
        images = responsive(p, "background_image", lambda x: self.asset(x) if x.get("id") else None)
        background = p.get("background_background")
        if background in ("video", "slideshow"):
            self.source_limit(item["id"], "background_background", background, "source-static-background")
            if background == "video":
                fallback = p.get("background_video_fallback") or {}
                if fallback.get("id"):
                    images.setdefault("desktop", self.asset(fallback))
            else:
                slides = p.get("background_slideshow_gallery") or []
                if slides:
                    images.setdefault("desktop", self.asset(slides[0]))
            self.report.setdefault("backgroundSnapshots", []).append({
                "source": item["id"], "kind": background,
                "videoURL": p.get("background_video_link") or p.get("video_bg_url"),
                "slideIDs": [x.get("id") for x in p.get("background_slideshow_gallery", [])],
                "status": "static-only-pending-review", "hasSourceImage": bool(images),
            })
        if images:
            node["props"]["visual"] = {
                "bgType": {device: "image" for device in images},
                "bgImage": images,
                "bgSize": p.get("background_size") or "cover",
                "bgPosition": (p.get("background_position") or "center").replace("center center", "center"),
                "bgRepeat": p.get("background_repeat") or "no-repeat",
            }
        if p.get("border_radius"):
            style(
                node,
                customCss="border-radius:" + edges(p["border_radius"]).get("top", "0px"),
            )
        if p.get("wd_collapsible_content_switcher"):
            if not item["elements"][-1]["settings"].get("button_collapsible_content"):
                raise ValueError("缺少折叠开关")
            label = item["elements"][-1]["settings"]["text"]
            if len(children) != 2 or len(children[0].get("children", [])) < 3:
                if len(children) < 2:
                    raise ValueError("折叠容器缺少正文")
                # 标题、正文和开关为同级，缺少可单独折叠的尾段时完整展示正文。
                self.source_limit(item["id"], "wd_collapsible_content_switcher", True, "expanded-content")
                node["children"] = children[:-1]
                toggle = next(n for n in self.report["nodes"] if n["target"] == children[-1]["id"])
                toggle.update(target=node["id"], native=node["type"], omitted="expanded-content")
                return node
            self.note(
                item["id"],
                "原生文本不支持按三端高度截断并渐隐展开，先显示标题和首段，余下内容由手风琴展开。",
            )
            self.report.setdefault("pendingTruncation", []).append(
                {
                    "id": item["id"],
                    "height": responsive(p, "wd_collapsible_content_height"),
                    "fade": p.get("wd_collapsible_content_fade_out_color"),
                }
            )
            content = children[0]
            tail = self.l.group(content["children"][2:], gap=14)
            accordion = self.l.node(
                "accordion",
                {"items": [{"id": "body", "title": label}], "borderless": True},
                [tail],
            )
            content["children"] = content["children"][:2] + [accordion]
            node["children"] = [content]
            toggle = next(n for n in self.report["nodes"] if n["target"] == children[-1]["id"])
            toggle.update(target=accordion["id"], native=accordion["type"])
        return node

    def support(self):
        l = self.l
        for row in self.records:
            if row["kind"] != "page" or row is self.home_record:
                continue
            if row["meta"].get("_elementor_data"):
                key = row["slug"]
                l.page(key, row["name"], self.contents(row, key))
                self.report.setdefault("sourcePages", {})[key] = row["id"]
            else:
                self.note(row["id"], "来源页面没有 Elementor 正文。")
        for key, category in self.terms.get("product_cat", {}).items():
            if l.category(category["name"]) is None:
                l.page(
                    self.route_key("category-" + category["slug"]),
                    category["name"],
                    [
                        l.section(
                            [
                                self.label(category["name"], 36, tag="h1"),
                                self.label("No products were found in this category."),
                                l.button("Shop", "products"),
                            ]
                        )
                    ],
                )
        cards = []
        for r in self.posts:
            key = "post-" + r["id"]
            name = r["name"]
            pic = self.asset(r["meta"]["_thumbnail_id"])
            cards.append(l.group([l.pic(pic, name, key, "4/3"), self.label(name, 22, tag="h3")]))
            body = [self.label(name, 40, tag="h1"), l.pic(pic, name)]
            copy = text(r["desc"])
            if copy and len(copy) < 3000 and not re.search("https?://", copy):
                body.extend(self.label(part) for part in re.findall(r".{1,1550}(?:\s+|$)", copy))
            else:
                self.note(r["id"], "仅保留文章目录的主图、标题，不移植插件正文。")
            l.page(key, name, [l.section(body)])
        l.page(
            "articles",
            "Blog",
            [l.section([self.label("Blog", 40, tag="h1"), l.grid(cards, 3)])],
        )
