"""按 WHB 声明的可见行、列和组件顺序映射页眉。"""

import re

from layout import desk, inset, style
from source_layout import dim, fields


def rgba(value, default="transparent"):
    if not value:
        return default
    return f"rgba({int(value['r'])},{int(value['g'])},{int(value['b'])},{value.get('a', 1)})"


class Header:
    def nav_data(self, menu):
        rows = self.menus[menu]

        def entries(parent):
            result = []
            for r in rows:
                m = r["meta"]
                if m.get("_menu_item_menu_item_parent", "0") != parent:
                    continue
                target = m["_menu_item_object_id"]
                obj = m["_menu_item_object"]
                title = r["name"]
                if obj == "product_cat":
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
                else:
                    raise ValueError(f"未支持的菜单类型 {obj} {r['id']}")
                item = {"id": "m" + r["id"], "label": title, "url": url}
                children = entries(r["id"])
                if children:
                    item["children"] = children
                result.append(item)
            return result

        data = entries("0")
        if not data:
            raise ValueError("空菜单 " + menu)
        return data

    def menu(self, name, items, *, mobile=False, vertical=False, fg="", size="14px", gap="18px"):
        props = {
            "items": items,
            "orientation": "vertical" if vertical else "horizontal",
            "fontWeight": str(self.navfont.get("font-weight", "500")),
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
        result = self.l.node("nav", props)
        self.report["menus"].append(
            {"source": name, "target": result["id"], "items": [i["label"] for i in items]}
        )
        return result

    def inline(self, children, gap=6, **kwargs):
        g = self.l.group(children, row=True, gap=gap, **kwargs)
        g["props"]["layout"]["flex"]["wrap"] = desk("nowrap")
        return style(g, width=desk("auto"))

    def whb_element(self, node, row_id):
        t = node["type"]
        p = fields(node)
        l = self.l
        w = lambda a: desk(str(a) + "px")
        if t == "logo":
            return style(
                l.pic(self.asset("logo"), l.brand, "home", fit="contain", zoom=False), width=w(p["width"])
            )
        if t in ("menu", "mainmenu", "burger"):
            name = p["menu_id"]
            items = self.nav_data(name)
            mobile = t == "burger"
            if mobile:
                chosen = (
                    self.nav_data("mobile-navigation")
                    if name == "main-navigation" and "mobile-navigation" in self.menus
                    else []
                )
                if p.get("categories_menu") and chosen:
                    chosen.append(
                        {
                            "label": p.get("secondary_menu_title") or "Categories",
                            "url": l.url("products"),
                            "children": items,
                        }
                    )
                    items = chosen
                self.note(node["id"], "原生抽屉使用层级菜单，不含 WP 异步搜索和独立分类页签。")
            rows = {f"m{r['id']}": r for r in self.menus[name]}
            if t == "mainmenu" and any(rows[a["id"]]["meta"].get("_thumbnail_id") for a in items):
                # 原生 nav 单条目不接收来源缩略图，整项原生卡片链接保留图标和文字。
                links = []
                for a in items:
                    if a.get("children"):
                        raise ValueError("图标菜单包含子级，需要独立映射")
                    thumb = rows[a["id"]]["meta"].get("_thumbnail_id")
                    children = []
                    if thumb:
                        children.append(
                            style(l.pic(self.asset(thumb), a["label"], fit="contain", zoom=False), width=w(18))
                        )
                    children.append(self.label(a["label"], 14, weight=600))
                    link = self.inline(children, 6)
                    link["props"].update(linkUrl=a["url"], linkLabel=a["label"])
                    links.append(link)
                group = self.inline(links, 22)
                self.report["menus"].append(
                    {"source": name, "target": group["id"], "items": [a["label"] for a in items]}
                )
                return group
            result = self.menu(name, items, mobile=mobile, size=dim(self.navfont.get("font-size") or 14))
            if t == "menu" and row_id == "top-bar":
                font = self.typography("advanced_typography", "secondary_navigation_topbar")
                if font:
                    result["props"]["fontWeight"] = font.get("font-weight") or self.navfont.get(
                        "font-weight", "500"
                    )
                    result["props"]["fontSize"] = desk(
                        dim(font.get("font-size") or self.navfont.get("font-size") or 14)
                    )
                    style(
                        result,
                        fontFamily="body" if font.get("font-family") == self.body["font-family"] else "heading",
                    )

            if not mobile and rows[items[0]["id"]]["meta"].get("_thumbnail_id"):
                icon_id = rows[items[0]["id"]]["meta"]["_thumbnail_id"]
                return self.inline(
                    [
                        style(
                            l.pic(self.asset(icon_id), items[0]["label"], fit="contain", zoom=False),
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
            img = p["image"]
            link = p.get("link", {}).get("url")
            children = [
                style(
                    l.pic(self.asset(img), p["title"], fit="contain", zoom=False),
                    width=w(p["img_size"].split("x")[0]),
                ),
                self.label(p["title"], 14, weight=400),
            ]
            g = self.inline(children, int(p.get("icon_spacing", 6)))
            if link and link.startswith("tel:"):
                g["props"].update(linkUrl="tel:" + re.sub(r"[^+0-9]", "", link), linkLabel=p["title"])
            elif link and link != "#":
                g["props"].update(linkUrl=link.replace(" ", ""), linkLabel=p["title"])
            return g
        if t == "search":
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
            if p.get("link", {}).get("url"):
                g["props"].update(linkUrl=self.resolve(p["link"]["url"]), linkLabel=p["title"])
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
            p = fields(row)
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
                        child = self.whb_element(widget, row["id"])
                        self.mapped(widget, child, "WHB")
                        children.append(child)
                    g = self.inline(
                        children,
                        10 if any(c["type"] == "account" for c in col["content"]) else 0,
                        justify="flex-start" if i == 0 else ("flex-end" if i == len(cols) - 1 else "center"),
                    )
                    logo = next((x for x in col["content"] if x["type"] == "logo"), None)
                    if logo:
                        style(
                            g, width=desk(dim(fields(logo)["width"])), minWidth=desk(dim(fields(logo)["width"]))
                        )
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
                style(wrap, hideOn={"desktop": True} if mobile else {"mobile": True, "tablet": True})
                self.mapped(row, wrap, "WHB-mobile" if mobile else "WHB-desktop")
                rows.append(wrap)
        if not rows:
            raise ValueError("无可见页眉行")
        self.note(header["id"], "按设备保留行列，未迁移插件的滚动隐藏及吸顶副本。")
        result = self.l.group(rows, gap=0)
        result["props"]["tag"] = "header"
        return [result]
