"""逐层映射来源 Elementor 树。未支持的组件包含来源 ID 报错，不能用别的章节冒充。"""

import re
from collections import Counter
from urllib.parse import urlsplit

from layout import WHITE, color, desk, style
from source_layout import (
    DEVICES,
    Assets,
    dim,
    edges,
    elements,
    index_source,
    responsive,
    text,
)
from whb import Header
from widgets import Widgets


class SourceSections(Assets, Header, Widgets):
    def __init__(self, source, layout):
        self.src = source
        self.slug = source["slug"]
        self.l = layout
        self.header, self.home_record, self.footer_record, self.menus, self.terms, sources = index_source(
            source
        )
        self.options = source["options"]
        self.records = source["records"]
        self.lookup = {(x["kind"], x["id"]): x for x in self.records}
        self.posts = [x for x in self.records if x["kind"] == "post"]
        self.products = {"wd-" + self.slug + "-" + r["slug"]: r for r in self.records if r["kind"] == "product"}
        self.navfont = self.options["navigation-font"][0]
        self.body = self.options["text-font"][0]
        self.heading = self.options["primary-font"][0]
        self.ink = color(self.heading.get("color"), "#242424")
        self.primary = color(self.options["primary-color"]["idle"])
        self.bg = self.options["pages-background"]
        self.footer_bg = color(self.options["footer-bar-bg"].get("color"), "#111111")
        self.report = {
            "sourceBindings": [],
            "bindingStatus": "pending",
            "slug": self.slug,
            "base": source["base"],
            "layoutVersion": 2,
            "sources": sources,
            "header": self.header["id"],
            "home": self.home_record["id"],
            "footer": self.footer_record["id"],
            "sections": [],
            "downgrades": [],
            "references": {},
            "sourceWidgetCounts": Counter(),
            "nodes": [],
            "menus": [],
            "scope": "按照来源结构映射的草稿，需对照原站另行验收。",
        }
        self.context = "home"
        self.dark = False
        self.surface = color(self.bg["color"])

    def settings(self):
        def font(row):
            name = row["font-family"]
            if not re.fullmatch("[a-zA-Z0-9 -]+", name):
                raise ValueError("字体声明非法")
            return {"fontFamily": f"{name}, sans-serif"}

        bg = color(self.bg["color"])
        tools = {
            "shop": ("shopping-bag", "Shop", "products"),
            "wishlist": ("heart", "Wishlist", "wishlist"),
            "cart": ("shopping-cart", "Cart", "cart"),
            "account": ("user", "My account", "account"),
        }
        toolbar = [tools[k] for k in self.options["sticky_toolbar_fields"] if k in tools]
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
                "heading": {**font(self.heading), "fontWeight": self.heading["font-weight"]},
                "body": {**font(self.body), "fontSize": dim(self.body["font-size"])},
            },
            "headerTemplateId": "header",
            "footerTemplateId": "footer",
            "mobileToolbar": {
                "enabled": "mobile",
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
        return next((entry for entry in entries if selector in (entry.get("selector") or [])), {})

    def mapped(self, item, result, scope=None):
        kind = item.get("widgetType") or item.get("elType") or item["type"]
        self.report["nodes"].append(
            {
                "scope": scope or self.context,
                "id": item["id"],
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

    def label(self, value, size=16, *, tag="", weight=400, fg=None, align=None):
        content = re.sub(r"woodmart|xtemos", self.l.brand, text(value), flags=re.IGNORECASE)
        if not content:
            raise ValueError("空文本组件")
        sizes = size if isinstance(size, dict) else desk(dim(size))
        node = self.l.text(content, 16, tag, fg or (WHITE if self.dark else self.ink), weight=weight)
        return style(
            node,
            fontSize=sizes,
            fontFamily="heading" if tag or int(weight) >= 600 else "body",
            lineHeight=desk("1.28" if tag else "1.45"),
            width=desk("auto"),
            customCss="overflow-wrap:anywhere" + (";text-align:" + align if align else ""),
        )

    def category_url(self, key):
        category = self.terms["product_cat"][str(key)]
        index = self.l.category(category["name"])
        if index is not None:
            return self.l.url("collection-" + str(index + 1))
        self.note("category:" + str(key), "来源分类不含商品，保留分类入口和实际空态。")
        return self.l.url("category-" + category["slug"])

    def resolve(self, value, label=""):
        url = value.get("url") if isinstance(value, dict) else value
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
        previous = self.context
        self.context = scope
        roots = []
        for item in elements(record):
            node = self.element(item)
            if scope == "home":
                self.report["sections"].append({"source": item["id"], "target": node["id"]})
            if (
                not scope.startswith("slide:")
                and (item["settings"] or {}).get("wd_section_stretch") != "stretch-content"
                and not any(child.get("widgetType") == "wd_slider" for child in item.get("elements", []))
            ):
                node = self.l.group([node], gap=0, width=self.l.frame, pad=(0, 15, 0, 15))
            roots.append(node)
        self.context = previous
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
        return [surface]

    def footer(self):
        previous = self.surface
        self.surface = self.footer_bg
        self.dark = self.options.get("footer-style", "dark") == "light"
        roots = []
        if self.options.get("prefooter_content_type") == "html_block" and self.home_record["meta"].get(
            "_woodmart_prefooter_off"
        ) in (None, "", "0", 0):
            key = str(self.options["prefooter_html_block"])
            self.report["prefooter"] = key
            roots.extend(self.contents(self.lookup["cms_block", key], "prefooter"))
        roots.extend(self.contents(self.footer_record, "footer"))
        result = self.l.group(roots, gap=0, bg=self.footer_bg)
        result["props"]["tag"] = "footer"
        self.dark = False
        self.surface = previous
        return [result]

    def element(self, item):
        p = item.get("settings") or {}
        key = item["id"]
        kind = item.get("widgetType", item["elType"])
        parent_scheme, parent_surface = self.dark, self.surface
        scheme = p.get("wd_color_scheme") or p.get("text_color_scheme") or p.get("woodmart_color_scheme")
        if scheme in ("light", "dark"):
            self.dark = scheme == "light"
        self.surface = color(p.get("background_color") or p.get("_background_color"), self.surface)
        try:
            if kind in ("container", "section", "column"):
                if kind == "section":
                    p = {**p, "flex_direction": "row"}
                if kind == "column":
                    p = {
                        **p,
                        "content_width": "full",
                        "width": {"size": p.get("_inline_size") or p["_column_size"], "unit": "%"},
                    }
                node = self.container(item, p)
            else:
                handler = getattr(self, "map_" + kind, None)
                if handler is None:
                    raise ValueError("未适配的组件")
                node = handler(item, p)
            self.spacing(node, p, kind)
            self.mapped(item, node)
            return node
        except (KeyError, ValueError, TypeError, IndexError) as exc:
            raise ValueError(f"{self.context}/{key}/{kind} 映射失败 {exc}") from exc

        finally:
            self.dark, self.surface = parent_scheme, parent_surface

    def spacing(self, node, p, kind):
        if p.get("_background_color"):
            style(node, backgroundColor=desk(p["_background_color"]))
        for key in ["padding", "margin"]:
            field = key if kind == "container" else "_" + key
            values = responsive(p, field, edges)
            if values:
                style(node, **{key: values})
        sizes = responsive(p, "_element_custom_width")
        for device, suffix in DEVICES:
            choice = p.get("_element_width" + suffix)
            if choice in {"auto", "inherit"}:
                sizes[device] = "auto" if choice == "auto" else "100%"
            elif choice not in ("initial", "", None):
                sizes.pop(device, None)
        if sizes:
            existing = node["props"].get("advanced", {}).get("width", {})
            style(node, width={**existing, **sizes})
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
        if row and any(x["elType"] == "container" for x in item["elements"]) and p.get("flex_wrap") != "nowrap":
            flex["direction"].setdefault("mobile", "column")
        flex["wrap"] = responsive(p, "flex_wrap", str, "nowrap")
        flex["justify"] = responsive(p, "flex_justify_content", str, "flex-start")
        flex["align"] = responsive(
            p, "flex_align_items", str, "center" if p.get("content_position") == "middle" else "stretch"
        )
        flex["gap"] = responsive(p, "flex_gap", lambda v: dim(v.get("column" if row else "row") or v), "20px")
        widths = responsive(p, "width")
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
        if images:
            node["props"]["visual"] = {
                "bgType": {device: "image" for device in images},
                "bgImage": images,
                "bgSize": p.get("background_size") or "cover",
                "bgPosition": (p.get("background_position") or "center").replace("center center", "center"),
                "bgRepeat": p.get("background_repeat") or "no-repeat",
            }
        if p.get("border_radius"):
            style(node, customCss="border-radius:" + edges(p["border_radius"]).get("top", "0px"))
        if p.get("wd_collapsible_content_switcher"):
            if not item["elements"][-1]["settings"].get("button_collapsible_content"):
                raise ValueError("缺少折叠开关")
            label = item["elements"][-1]["settings"]["text"]
            if len(children) != 2 or len(children[0].get("children", [])) < 3:
                raise ValueError("折叠正文缺少独立首段")
            self.note(
                item["id"], "原生文本不支持按三端高度截断并渐隐展开，先显示标题和首段，余下内容由手风琴展开。"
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
                "accordion", {"items": [{"id": "body", "title": label}], "borderless": True}, [tail]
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
        for key, category in self.terms["product_cat"].items():
            if l.category(category["name"]) is None:
                l.page(
                    "category-" + category["slug"],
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
        l.page("articles", "Blog", [l.section([self.label("Blog", 40, tag="h1"), l.grid(cards, 3)])])
