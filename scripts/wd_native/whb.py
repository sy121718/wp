"""按 WHB 声明的可见行、列和组件顺序映射页眉。"""

import re
from dataclasses import dataclass, field

from capabilities import assess_component
from layout import desk, inset, style
from source_layout import dim, fields, text


def rgba(value, default="transparent"):
    if not value:
        return default
    return f"rgba({int(value['r'])},{int(value['g'])},{int(value['b'])},{value.get('a', 1)})"


@dataclass
class NavEntries:
    items: list = field(default_factory=list)
    panels: list = field(default_factory=list)
    children: list = field(default_factory=list)
    evidence: list = field(default_factory=list)

    def panel(self, item, child, width, evidence):
        # 面板标识只在组件内生效，不保留 WP 数据库 ID 或依赖构建器节点 ID。
        key = "panel" + str(len(self.panels) + 1)
        item.update(panelKey=key, panelWidth=width)
        self.panels.append({"key": key})
        self.children.append(child)
        self.evidence.append({**evidence, "panelKey": key, "width": width, "target": child["id"]})


def menu_label(value):
    # 标签只能落为文字。编号上标与正文分隔，避免将装饰标签交给模板原样渲染。
    return text(re.sub(r"<sup(?:\s[^>]*)?>", " ", value or "", flags=re.IGNORECASE))


class Header:
    def menu_exists(self, raw):
        name = str(raw)
        term = self.terms.get("nav_menu", {}).get(name)
        return name in self.menus or bool(term and term["slug"] in self.menus)

    def menu_key(self, raw):
        name = str(raw)
        if name in self.menus:
            return name
        term = self.terms.get("nav_menu", {}).get(name)
        if term and term["slug"] in self.menus:
            return term["slug"]
        raise ValueError("无法定位来源菜单 " + name)

    def menu_item(self, row):
        m = row["meta"]
        target = m.get("_menu_item_object_id")
        obj = m.get("_menu_item_object")
        title = row.get("name")
        if (obj in ("page", "product") and (obj, target) not in self.lookup) or (
            obj == "product_cat" and target not in self.terms.get("product_cat", {})
        ):
            # 只使用源定义的标签。不同菜单对同一个对象命名一致时，可恢复空标签。
            labels = {
                menu_label(entry.get("name"))
                for rows in self.menus.values()
                for entry in rows
                if entry["meta"].get("_menu_item_object") == obj
                and entry["meta"].get("_menu_item_object_id") == target
                and menu_label(entry.get("name"))
            }
            if not title and len(labels) == 1:
                title = next(iter(labels))
            self.source_limit(
                row["id"],
                "_menu_item_object_id",
                f"{obj}:{target}",
                "text-only" if title else "unlabelled-source-omitted",
            )
            if not title:
                return None
            url = ""
        elif obj == "product_cat":
            cat = self.terms["product_cat"][target]
            title = title or cat["name"]
            url = self.category_url(target)
        elif obj == "page":
            dest = self.lookup["page", target]
            title = title or dest["name"]
            url = self.resolve("/" + dest["slug"] + "/")
        elif obj == "custom":
            url = self.resolve(m.get("_menu_item_url"), title)
        elif obj == "product":
            url = self.product(target)["link"]
            title = title or self.lookup["product", target]["name"]
        else:
            raise ValueError(f"未支持的菜单类型 {obj} {row['id']}")
        if not text(title):
            raise ValueError(f"来源菜单项 {row['id']} 无可用标签")
        item = {"id": "m" + str(row["id"]), "label": menu_label(title), "url": "" if url == "#" else url}
        if m.get("_menu_item_target") == "_blank":
            item["target"] = "blank"
        return item

    def menu_panel(self, menu, row, entries, item, block_field):
        meta = row["meta"]
        block = str(meta[block_field])
        source = f"菜单 {menu} 条目 {row['id']} 的 {block_field}={block}"
        if ("cms_block", block) not in self.lookup:
            raise ValueError(f"native-inline-nav-panel {source} 找不到来源区块")
        design = meta.get("_menu_item_design") or "default"
        width = meta.get("_menu_item_width")
        if design not in ("default", "sized", "full-width", "full-height", "aside"):
            raise ValueError(f"{source} 未知下拉面板样式 {design}")
        if design == "full-width":
            native_width = "full"
        elif design != "default" and width:
            if not str(width).isdigit() or not 1 <= int(width) <= 4096:
                raise ValueError(f"{source} 面板宽度超出范围 {width}")
            native_width = f"{int(width)}px"
        else:
            native_width = "auto"
        if design in ("full-height", "aside") or meta.get("_menu_item_height"):
            self.note(
                source,
                "保留面板内容和来源宽度，原生导航未支持独立侧栏定位及指定滚动高度。",
            )
        try:
            child = self.block(block)
        except (ValueError, KeyError) as e:
            raise ValueError(f"{source} 内嵌面板未完成: {e}") from e
        entries.panel(
            item,
            child,
            native_width,
            {
                "source": row.get("source"),
                "sourceField": row.get("sourceField", str(row["id"])) + "." + block_field,
                "sourceBlock": block,
                "design": design,
                "sourceValues": {
                    k: v
                    for k, v in meta.items()
                    if k.startswith("_menu_item_")
                    and k.removeprefix("_menu_item_")
                    in {
                        "design",
                        "width",
                        "height",
                        "padding",
                        "scroll",
                        "dropdown_ajax",
                        "style_aside",
                    }
                },
            },
        )

    def menu_branch(self, entries, item, name, nested):
        if not nested.items:
            return
        if nested.panels or any(child.get("children") for child in nested.items):
            # WHB 分类入口或移动第二菜单需额外一层触发器。保留完整导航子树及各自面板作用域。
            entries.panel(
                item,
                self.menu(name, nested, vertical=True),
                "auto",
                {"sourceMenu": name},
            )
        else:
            item["children"] = nested.items

    def nav_data(self, menu):
        unique = {}
        for row in self.menus[menu]:
            key = str(row["id"])
            other = unique.get(key)
            if other:
                fields = ("meta", "name", "taxonomy", "order", "status", "slug", "parent")
                if any(row.get(k) != other.get(k) for k in fields):
                    raise ValueError(f"菜单 {menu} 条目 {key} 有冲突定义")
                self.report.setdefault("duplicateMenuSources", []).append(
                    {"menu": menu, "item": key, "sources": [other.get("source"), row.get("source")]}
                )
                continue
            unique[key] = row
        rows = list(unique.values())
        visited = set()

        def entries(parent, depth):
            result = NavEntries()
            for row in rows:
                meta = row["meta"]
                if str(meta.get("_menu_item_menu_item_parent") or "0") != parent:
                    continue
                rid = str(row["id"])
                if depth >= 3 or rid in visited:
                    raise ValueError(f"菜单 {menu} 条目 {rid} 超过三级或引用循环")
                visited.add(rid)
                block_fields = [
                    key
                    for key in (
                        "_menu_item_block",
                        "_menu_item_html_block",
                        "_menu_item_html_block_id",
                    )
                    if meta.get(key) and str(meta[key]) not in {"0", "none"}
                ]
                if len(block_fields) > 1:
                    raise ValueError(f"菜单 {menu} 条目 {rid} 有多个内容引用 {block_fields}")
                item = self.menu_item(row)
                nested = entries(rid, depth + 1)
                if item is None:
                    if not (nested.items or block_fields):
                        continue
                    block = (
                        self.lookup.get(("cms_block", str(meta[block_fields[0]]))) if block_fields else None
                    )
                    if not block or not menu_label(block.get("name")):
                        raise ValueError(f"菜单 {menu} 条目 {rid} 无可用面板标题")
                    item = {"id": "m" + rid, "label": menu_label(block["name"]), "url": ""}
                    self.note(rid, "菜单对象缺失，使用所引用来源区块的名称以保留面板入口。")
                if nested.items:
                    if block_fields:
                        self.note(
                            f"菜单 {menu} 条目 {rid}",
                            "按厂商 Walker 的 has_children 分支优先输出普通子项，未展示的区块引用仍在来源记录中。",
                        )
                    self.menu_branch(result, item, menu, nested)
                elif block_fields:
                    self.menu_panel(menu, row, result, item, block_fields[0])
                result.items.append(item)
            return result

        result = entries("0", 0)
        if len(visited) != len(rows):
            raise ValueError(f"菜单 {menu} 存在未连接的条目 {sorted({str(r['id']) for r in rows} - visited)}")
        if not result.items:
            raise ValueError("空菜单 " + menu)
        return result

    @staticmethod
    def nav_weight(node, weight):
        value = str(weight or "500")
        props = node["props"]
        # 基础导航控件只提供 400..700，其它来源字重由原生高级排版继承。
        if value in ("400", "500", "600", "700"):
            props["fontWeight"] = value
            props["advanced"].pop("fontWeight", None)
        elif re.fullmatch("[1-9]00", value):
            props.pop("fontWeight", None)
            style(node, fontWeight=desk(value))
        else:
            raise ValueError("导航字重无效 " + value)

    def menu(
        self,
        name,
        items,
        *,
        mobile=False,
        vertical=False,
        fg="",
        size="14px",
        gap="18px",
    ):
        entries = items if isinstance(items, NavEntries) else NavEntries(items)
        props = {
            "items": entries.items,
            "orientation": "vertical" if vertical else "horizontal",
            "fontSize": desk(size),
            "gap": desk(gap),
            "color": fg or self.ink,
            "activeColor": self.primary,
            "hoverColor": self.primary,
            "align": desk("left"),
            "mobileCollapse": mobile,
            "collapseAt": "tablet",
            "mobileMode": "drawer-left",
            "advanced": {"width": desk("auto"), "fontFamily": "heading"},
        }
        if entries.panels:
            props["panels"] = entries.panels
        result = self.l.node("nav", props, entries.children or None)
        self.nav_weight(result, self.navfont.get("font-weight"))
        self.report["menus"].append(
            {
                "source": name,
                "target": result["id"],
                "items": [i["label"] for i in entries.items],
                "panels": entries.evidence,
            }
        )
        return result

    def inline(self, children, gap=6, **kwargs):
        g = self.l.group(children, row=True, gap=gap, **kwargs)
        g["props"]["layout"]["flex"]["wrap"] = desk("nowrap")
        return style(g, width=desk("auto"))

    def whb_element(self, node, row_id, p):
        t = node["type"]
        capability = assess_component("header", t, dict(p))
        if capability["status"] == "blocked":
            raise ValueError(capability["reason"])
        l = self.l
        w = lambda a: desk(str(a) + "px")
        if t == "logo":
            return style(
                l.pic(self.asset("logo"), l.brand, "home", fit="contain", zoom=False),
                width=w(p["width"]),
            )
        if t == "HTMLBlock":
            return self.block(p["block_id"])
        if t == "text":
            doc = p["content"]
            if not text(doc) or re.search(r"\[\w+", doc):
                raise ValueError("页眉富文本中包含需独立解析的短代码或非文本对象")
            fg = re.search(r"color:\s*(#[0-9a-fA-F]{3,8})", doc)
            return self.label(
                doc,
                13,
                weight=600 if "<strong" in doc else 400,
                fg=fg[1] if fg else None,
            )
        if t == "social":
            return self.map_wd_social_buttons(node, p)
        if t == "stickynavigation":
            key = self.menu_key(self.options.get("sticky_navigation_menu"))
            label = menu_label(p.get("title"))
            if not label:
                raise ValueError("缺少贴边菜单入口名称")
            self.source_limit(node["id"], "sticky_navigation_menu", key, "header-dropdown")
            trigger = {"id": "sticky", "label": label, "url": ""}
            entries = NavEntries([trigger])
            self.menu_branch(entries, trigger, key, self.nav_data(key))
            return self.menu(key, entries)
        if t in ("categories", "menu", "mainmenu", "burger"):
            resolved = self.resolved_menus[node["id"]]
            if not resolved.get("primary"):
                raise ValueError(f"WHB {node['id']} 未定位主菜单")
        if t == "categories":
            key = self.menu_key(resolved["primary"])
            trigger = {
                "id": "categories",
                "label": p.get("title") or "Browse categories",
                "url": l.url("products"),
            }
            entries = NavEntries([trigger])
            self.menu_branch(entries, trigger, key, self.nav_data(key))
            return self.menu(key, entries)
        if t in ("menu", "mainmenu", "burger"):
            mobile = t == "burger"
            name = self.menu_key(resolved["primary"])
            entries = self.nav_data(name)
            items = entries.items
            if mobile:
                secondary = resolved.get("secondary")
                if secondary and secondary != name:
                    trigger = {
                        "label": p.get("secondary_menu_title") or "Categories",
                        "url": l.url("products"),
                    }
                    key = self.menu_key(secondary)
                    self.menu_branch(entries, trigger, key, self.nav_data(key))
                    items.append(trigger)
                self.note(node["id"], "原生抽屉使用层级菜单，不含 WP 异步搜索和独立分类页签。")
            rows = {f"m{r['id']}": r for r in self.menus[name]}
            icons = t == "mainmenu" and any(rows[a["id"]]["meta"].get("_thumbnail_id") for a in items)
            if icons and (entries.panels or any(a.get("children") for a in items)):
                self.note(
                    node["id"],
                    "图标菜单保留源子项及面板，原生导航单条目尚不支持缩略图。",
                )
            elif icons:
                # 原生 nav 单条目不接收来源缩略图，整项原生卡片链接保留图标和文字。
                links = []
                for a in items:
                    thumb = rows[a["id"]]["meta"].get("_thumbnail_id")
                    children = []
                    if thumb:
                        children.append(
                            style(
                                l.pic(
                                    self.asset(thumb),
                                    a["label"],
                                    fit="contain",
                                    zoom=False,
                                ),
                                width=w(18),
                            )
                        )
                    children.append(self.label(a["label"], 14, weight=600))
                    link = self.inline(children, 6)
                    link["props"].update(linkUrl=a["url"], linkLabel=a["label"])
                    links.append(link)
                group = self.inline(links, 22)
                self.report["menus"].append(
                    {
                        "source": name,
                        "target": group["id"],
                        "items": [a["label"] for a in items],
                    }
                )
                return group
            result = self.menu(
                name,
                entries,
                mobile=mobile,
                size=dim(self.navfont.get("font-size") or 14),
            )
            if t == "menu" and row_id == "top-bar":
                font = self.typography("advanced_typography", "secondary_navigation_topbar")
                if font:
                    self.nav_weight(result, font.get("font-weight") or self.navfont.get("font-weight"))
                    result["props"]["fontSize"] = desk(
                        dim(font.get("font-size") or self.navfont.get("font-size") or 14)
                    )
                    style(
                        result,
                        fontFamily="body"
                        if font.get("font-family") == self.body["font-family"]
                        else "heading",
                    )

            if t == "menu" and rows[items[0]["id"]]["meta"].get("_thumbnail_id"):
                icon_id = rows[items[0]["id"]]["meta"]["_thumbnail_id"]
                return self.inline(
                    [
                        style(
                            l.pic(
                                self.asset(icon_id),
                                items[0]["label"],
                                fit="contain",
                                zoom=False,
                            ),
                            width=w(24),
                        ),
                        result,
                    ]
                )
            return result
        if t in ("space", "divider"):
            return style(
                l.group([]),
                width=w(p.get("width", 1) or 1),
                minHeight=w(16),
                backgroundColor=desk("#0000001A" if t == "divider" else "transparent"),
            )
        if t == "infobox":
            img = p.get("image") or {}
            link = p.get("link")
            if isinstance(link, dict):
                link = link.get("url")
            children = []
            if img.get("id"):
                icon_size = (p.get("img_size") or "").split("x")[0]
                icon = self.l.pic(
                    self.asset(img),
                    text(p.get("title")) or img.get("alt") or "Icon",
                    fit="contain",
                    zoom=False,
                )
                if icon_size.isdigit():
                    style(icon, width=w(icon_size))
                children.append(icon)
            copy = []
            for label in ("subtitle", "title", "content"):
                if text(p.get(label)):
                    copy.append(self.label(p[label], 14, weight=400))
            if copy:
                children.append(copy[0] if len(copy) == 1 else self.l.group(copy, gap=3))
            if not children:
                raise ValueError("WHB 信息框没有图文")
            g = self.inline(children, int(p.get("icon_spacing") or 6))
            label = text(p.get("title") or p.get("content")) or "Image"
            if link and link.startswith("tel:"):
                g["props"].update(linkUrl="tel:" + re.sub(r"[^+0-9]", "", link), linkLabel=label)
            elif link and link != "#":
                g["props"].update(linkUrl=self.resolve(link), linkLabel=label)
            return g
        if t in ("search", "mobilesearch"):
            inline = p.get("display") == "form"
            self.note(node["id"], "搜索采用原生站内索引，不执行 WordPress AJAX 或热搜插件。")
            return l.node(
                "searchResults",
                {
                    "mode": "inline" if inline else "modal",
                    "placeholder": "Search for products",
                    "triggerLabel": "Search",
                    "submitStyle": "icon",
                    "triggerStyle": "icon",
                    "limit": int(p.get("ajax_result_count", 8)),
                    "inputBg": "#ffffff",
                    "borderColor": "#1010101A",
                    "radius": "50px",
                    "btnBg": "#ffffff",
                    "btnColor": self.ink,
                    "advanced": {
                        "width": desk("100%" if inline else "auto"),
                        "customCss": "gap:0;height:42px" if inline else "",
                    },
                },
            )
        if t == "button":
            g = self.inline([self.label(p["title"], 12, weight=600)])
            if p.get("link"):
                g["props"].update(linkUrl=self.resolve(p["link"]), linkLabel=p["title"])
            return style(
                g,
                backgroundColor=desk(rgba(p.get("bg_color"))),
                padding=desk(inset(5, 12)),
                customCss="border-radius:30px;white-space:nowrap",
            )
        fg = rgba(p.get("color"), self.ink)
        bg = rgba(p.get("bg_color"))
        if t == "cart":
            button = l.node(
                "cartIcon",
                {
                    "mode": "drawer",
                    "drawerSide": "right",
                    "showCount": True,
                    "color": fg,
                    "badgeBg": self.primary,
                    "showWishlist": True,
                    "showCompare": True,
                },
            )
            self.note(node["id"], "购物车使用原生实时数量与抽屉，不硬编码示例金额。")
        elif t == "wishlist":
            button = l.node(
                "productplan",
                {
                    "mode": "list",
                    "limit": 100,
                    "compact": True,
                    "currency": "$",
                    "text": "Wishlist",
                    "items": [],
                },
            )
        elif t in ("account", "compare"):
            label = "Login / Register" if t == "account" else "Compare"
            icon = l.node(
                "icon",
                {
                    "iconName": "user" if t == "account" else "repeat",
                    "color": fg,
                    "advanced": {"fontSize": w(20)},
                },
            )
            parts = [icon]
            if p.get("display") == "icon_with_text":
                parts.append(self.label(label, 14, weight=500))
            button = self.inline(parts, 4)
            button["props"].update(linkUrl=l.url(t), linkLabel=label)
        else:
            raise ValueError("未映射 WHB 组件 " + t)
        return style(
            button,
            backgroundColor=desk(bg),
            width=desk("auto"),
            color=desk(fg),
            padding=desk(inset(4, 8)),
            customCss="border-radius:44px;white-space:nowrap",
        )

    def whb(self):
        header = self.header
        rows = []
        for row in header["structure"]["content"]:
            p = self.source_parameters(fields(row))
            for mobile in [False, True]:
                if p.get("hide_mobile" if mobile else "hide_desktop"):
                    continue
                cols = [x for x in row["content"] if ("_mobile" in x["id"]) == mobile]
                if not any(col["content"] for col in cols):
                    continue
                converted = []
                for i, col in enumerate(cols):
                    children = []
                    for widget in col["content"]:
                        values = self.source_parameters(fields(widget))
                        try:
                            child = self.whb_element(widget, row["id"], values)
                        except (ValueError, KeyError, TypeError, IndexError) as exc:
                            raise ValueError(f"WHB/{widget['id']}/{widget['type']} 映射失败 {exc}") from exc
                        self.mapped(widget, child, "WHB", values)
                        children.append(child)
                    if (
                        len(children) == 1
                        and children[0]["type"] == "core.nav"
                        and children[0]["props"].get("panels")
                    ):
                        # 单导航列可由导航本身承担宽度和对齐。WHB 列与菜单均保留到同一节点的映射。
                        g = children[0]
                        g["props"]["align"] = desk(
                            "left" if i == 0 else "right" if i == len(cols) - 1 else "center"
                        )
                        style(g, minWidth=desk("0px"))
                    else:
                        g = self.inline(
                            children,
                            10 if any(c["type"] == "account" for c in col["content"]) else 0,
                            justify="flex-start"
                            if i == 0
                            else ("flex-end" if i == len(cols) - 1 else "center"),
                        )
                    logo = next((x for x in col["content"] if x["type"] == "logo"), None)
                    if logo:
                        # 标志尺寸属于图片。只在独占整列时固定列宽，否则会将菜单挤进相邻搜索列。
                        logo_width = dim(fields(logo)["width"])
                        style(
                            g,
                            width=desk(logo_width if len(children) == 1 else "auto"),
                            minWidth=desk(logo_width),
                        )
                        if len(children) > 1:
                            # 自动宽列按图片的固有宽度计算；必须同时约束高清标志的最大布局宽度。
                            style(children[col["content"].index(logo)], maxWidth=desk(logo_width))
                        if any(x["type"] in ("mainmenu", "menu", "categories") for x in col["content"]):
                            style(g, customCss="flex-shrink:0")
                    if any(
                        x["type"] == "search" and fields(x).get("display") == "form" for x in col["content"]
                    ):
                        style(g, width=desk("0px"))
                    if any(x["type"] == "cart" for x in col["content"]):
                        style(g, customCss="flex-shrink:0")
                    self.mapped(col, g, "WHB")
                    converted.append(g)
                frame = self.l.group(
                    converted,
                    row=True,
                    gap=20 if not mobile else 8,
                    justify="space-between",
                    width=self.l.frame,
                    pad=(0, 15, 0, 15),
                )
                frame["props"]["layout"]["flex"]["wrap"] = desk("nowrap")
                if len(cols) == 3 and p.get("flex_layout") == "flex-middle":
                    style(converted[1], flexGrow="1")
                height = p["mobile_height" if mobile else "height"]
                style(frame, minHeight=desk(dim(height)))
                bg = rgba((p.get("background") or {}).get("background-color"))
                wrap = self.l.group([frame], gap=0, bg=bg)
                style(
                    wrap,
                    hideOn={"desktop": True} if mobile else {"mobile": True, "tablet": True},
                )
                self.mapped(row, wrap, "WHB-mobile" if mobile else "WHB-desktop", p)
                rows.append(wrap)
        if not rows:
            raise ValueError("无可见页眉行")
        self.note(header["id"], "按设备保留行列，未迁移插件的滚动隐藏及吸顶副本。")
        result = self.l.group(rows, gap=0)
        result["props"]["tag"] = "header"
        self.mapped(header["structure"], result, "WHB")
        return [result]
