"""整站主题原生节点工厂。只生成构建器数据，站点逻辑由构建器交互与发布层提供。"""

import base64
import json
import re
from itertools import count

import motion

WHITE = "#FFFFFF"
INK = "#202124"
MUTED = "#57585E"


def desk(value):
    return {"desktop": value}


def inset(y, x):
    return {"top": f"{y}px", "bottom": f"{y}px", "left": f"{x}px", "right": f"{x}px"}


def style(node, **attrs):
    node["props"].setdefault("advanced", {}).update(attrs)
    return node


def nodes(doc):
    for node in doc.get("root") or doc.get("children") or []:
        yield node
        yield from nodes(node)


def find(doc, kind):
    return next(n for n in nodes(doc) if n["type"] == "core." + kind)


def color(value, default=WHITE):
    if not isinstance(value, str):
        return default
    if re.fullmatch(r"#[a-fA-F0-9]{6}", value):
        return value
    if re.fullmatch(r"#[a-fA-F0-9]{3}", value):
        return "#" + "".join(char * 2 for char in value[1:])
    rgb = re.fullmatch(r"rgba?\((\d+),\s*(\d+),\s*(\d+)(?:,\s*1)?\)", value)
    if rgb and all(int(v) < 256 for v in rgb.groups()):
        return "#" + "".join(f"{int(v):02X}" for v in rgb.groups())
    return default


def contrast(bg):
    def linear(value):
        v = int(value, 16) / 255
        return v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4

    lum = sum(w * linear(bg[i : i + 2]) for w, i in zip((0.2126, 0.7152, 0.0722), (1, 3, 5)))
    return WHITE if lum < 0.18 else "#111111"


class Layout:
    def __init__(self, src, catalog):
        self.base = "/wd-" + src["slug"]
        self.brand = src["brand"]["name"] + " " + src["brand"]["latin"]
        self.primary = color(src["brand"]["color"], INK)
        self.count = count(1)
        self.catalog = catalog
        self.categories = catalog["categories"]
        self.products = catalog["products"]
        self.cover = self.products[0]["defaultImage"]
        options = src.get("options") or {}
        self.card_skin = {
            "info": "split",
            "buttons-on-hover": "split",
            "icons": "bar",
            "standard": "centered",
            "base": "bordered",
        }.get(options.get("products_hover"), "minimal")
        cols = str(options.get("products_columns") or 4)
        self.cols = min(6, max(2, int(cols))) if cols.isdigit() else 4
        self.store_bg = color(
            (options.get("shop-background") or {}).get("color")
            if isinstance(options.get("shop-background"), dict)
            else "",
            WHITE,
        )
        rounding_mode = str(options.get("rounding_size") or "none")
        self.radius = (
            str(options.get("custom_rounding_size") or "0").removesuffix("px")
            if rounding_mode == "custom"
            else ("0" if rounding_mode == "none" else rounding_mode)
        )
        if rounding_mode == "custom" and not self.radius.isdigit():
            rounding = json.loads(base64.b64decode(self.radius, validate=True))["devices"]["desktop"]
            if rounding["unit"] != "px":
                raise ValueError("不支持的主题圆角单位")
            self.radius = str(rounding["value"])
        if not self.radius.isdigit():
            raise ValueError("无效的主题圆角")
        self.radius += "px"
        self.groups = catalog.get("groups") or []
        self.maxprice = max(1, max(float(p.get("defaultPrice") or 0) for p in self.products))
        frame = str(options.get("site_custom_width") or 1420)
        self.frame = min(1800, max(1100, int(frame))) if frame.isdigit() else 1420

    def node(self, kind, props, children=None):
        return {
            "type": "core." + kind,
            "id": "wd-node-" + str(next(self.count)),
            "props": props,
            "children": children,
            "hidden": False,
            "locked": False,
        }

    def url(self, key):
        if key.startswith("/products/"):
            return key
        return self.base + ("" if key == "home" else "/" + key)

    def text(self, value, size=16, tag="", fg=INK, mobile=None, weight=500):
        props = {"text": value}
        if tag:
            props["tag"] = tag
        else:
            props.update(mode="plaintext", plainTag="span")
        node = self.node("heading" if tag else "text", props)
        return style(
            node,
            color=desk(fg),
            fontFamily="body",
            fontWeight=desk(str(weight)),
            lineHeight=desk("1.12" if tag else "1.6"),
            fontSize={
                "desktop": f"{size}px",
                "tablet": f"{min(44, size)}px",
                "mobile": f"{mobile or min(29, size)}px",
            },
            margin=desk(inset(0, 0)),
            padding=desk(inset(0, 0)),
            customCss="overflow-wrap:anywhere",
        )

    def title(self, value, fg=INK, size=38):
        return motion.title(self.text(value, size, "h2", fg, weight=600), self.group)

    def button(self, label, key, light=False):
        bg = WHITE if light else self.primary
        node = self.node(
            "button",
            {"text": label, "action": "internal", "value": self.url(key), "size": "md"},
        )
        return motion.button(
            style(
                node,
                backgroundColor=desk(bg),
                color=desk(contrast(bg)),
                fontSize=desk("15px"),
                fontWeight=desk("600"),
                padding=desk(inset(12, 22)),
            ),
            light,
        )

    def nav(self, entries, mobile=False):
        items = [{"label": label, "url": self.url(key)} for label, key in entries]
        if mobile and self.categories:
            next(item for item in items if item["url"] == self.url("products"))["children"] = [
                {"label": cat["name"], "url": self.url("collection-" + str(i + 1))}
                for i, cat in enumerate(self.categories)
            ]
        active = self.primary if contrast(self.primary) == WHITE else INK
        return self.node(
            "nav",
            {
                "items": items,
                "orientation": "horizontal",
                "mobileCollapse": mobile,
                "color": INK,
                "hoverColor": active,
                "activeColor": active,
                "fontSize": {"desktop": "15px", "tablet": "13px", "mobile": "14px"},
                "gap": {"desktop": "20px", "tablet": "11px", "mobile": "10px"},
                "fontWeight": "500",
                "advanced": {"width": desk("auto")},
            },
        )

    def pic(self, url, alt, key="", ratio="", fit="cover", zoom=True):
        props = {
            "src": desk(url),
            "alt": alt[:135],
            "objectFit": fit,
            "advanced": {"width": desk("100%"), "minWidth": desk("0px")},
        }
        if ratio:
            props["advanced"]["aspectRatio"] = desk(ratio)
        if zoom:
            props["hover"] = {"duration": "460ms", "scale": "1.045"}
        if key:
            props.update(clickAction="link", link=self.url(key), linkTarget="self")
        return self.node("image", props)

    def group(
        self,
        children,
        gap=16,
        row=False,
        align=None,
        bg=None,
        pad=None,
        width=None,
        justify="flex-start",
    ):
        adv = {
            "width": desk("100%"),
            "minWidth": desk("0px"),
            "margin": desk(inset(0, 0)),
            "padding": desk(inset(0, 0)),
        }
        if width:
            adv.update(
                maxWidth=desk(str(width) + "px"),
                margin=desk({"left": "auto", "right": "auto"}),
            )
        if bg:
            adv["backgroundColor"] = desk(bg)
        if pad:
            adv["padding"] = {"desktop": inset(*pad[:2]), "mobile": inset(*pad[2:])}
        flex = {
            "direction": desk("row" if row else "column"),
            "align": desk(align or ("center" if row else "stretch")),
            "justify": desk(justify),
            "gap": desk(f"{gap}px"),
        }
        if row:
            flex["wrap"] = desk("wrap")
        return self.node(
            "container",
            {"tag": "div", "advanced": adv, "layout": {"engine": "flex", "flex": flex}},
            children,
        )

    def grid(self, items, cols=2, mobile=1, tablet=None, gap=22, align="center", tracks=None):
        group = self.group(items)
        grid = {
            "columns": {"desktop": cols, "tablet": tablet or cols, "mobile": mobile},
            "align": desk(align),
            "columnGap": {"desktop": f"{gap}px", "mobile": f"{min(12, gap)}px"},
            "rowGap": {"desktop": f"{gap}px", "mobile": f"{min(20, gap)}px"},
        }
        if tracks:
            grid["tracks"] = tracks
        group["props"]["layout"] = {"engine": "grid", "grid": grid}
        return group

    def section(self, items, pad=42, gap=26, bg=None):
        group = self.group(items, gap=gap, pad=(pad, 32, min(29, pad), 16), width=self.frame)
        return self.group([group], bg=bg) if bg else group

    def slider(self, slides):
        if len(slides) == 1:
            return slides[0]
        return self.node(
            "slider",
            {
                "perView": desk(1),
                "loop": True,
                "showArrows": True,
                "arrowStyle": "ghost",
                "arrowSize": 42,
                "arrowPosition": "bottom",
                "arrowColor": INK,
                "showDots": True,
                "dotStyle": "progress",
                "dotGap": 16,
                "dotSize": 4,
                "dotColor": "#E5E5E5",
                "dotActiveColor": self.primary,
                "gap": "0px",
                "advanced": {"width": desk("100%")},
            },
            slides,
        )

    def category(self, text):
        key = re.sub(r"[^a-z0-9]", "", text.lower()).rstrip("s")
        for i, c in enumerate(self.categories):
            if (
                any(
                    key == re.sub(r"[^a-z0-9]", "", value.lower()).rstrip("s")
                    for value in (c["key"], c["name"])
                )
                and key
            ):
                return i
        return None

    def link_for(self, title):
        for p in self.products:
            if p["name"].casefold() == title.casefold():
                return "/products/" + p["slug"]
        i = self.category(title)
        return "collection-" + str(i + 1) if i is not None else "products"

    def listing(self, index=None, home=False, carousel=False, columns=None, amount=8):
        # 商品集合明确绑定原生字段，不复制其他主题的卡片、样例商品或视觉配置。
        props = {
            "layout": "pagedGrid",
            "dataMode": "collection",
            "collectionSource": "content:product",
            "filterStatus": "published",
            "imageField": "item.images",
            "titleField": "item.name",
            "priceField": "item.priceRange",
            "comparePriceField": "item.comparePrice",
            "linkField": "item.slug",
            "linkPrefix": "/products/",
            "titleTag": "h3",
            "imageRatio": "1/1",
            "objectFit": "cover",
            "toolbar": "search,sort,columns",
            "filterPosition": "top",
            "filterCollapse": "closed",
            "quickViewLabel": "Quick view",
            "emptyText": "No products found.",
        }
        cols = columns or self.cols
        props.update(
            cardSkin=self.card_skin,
            columns=str(cols),
            columnsMobile="2",
            columnsTablet=str(min(3, cols)),
            cardBg=WHITE,
            cardRadius=self.radius,
            gap="20px",
            priceColor=self.primary if contrast(self.primary) == WHITE else INK,
            currency="$",
            filters="attributes",
            priceBounds="0," + str(int(self.maxprice * 1.2) + 1),
            collectionLimit=min(100, max(1, len(self.products))),
            pageSize=min(60, max(1, len(self.products))),
        )
        if index is not None:
            props["filterOptions"] = "wd-type:" + self.categories[index]["key"]
        if home or index is not None:
            for key in [
                "toolbar",
                "filters",
                "pageSize",
                "filterPosition",
                "filterCollapse",
                "priceBounds",
            ]:
                props.pop(key, None)
            props.update(layout="carousel" if carousel else "grid")
            if home:
                props["collectionLimit"] = amount
        elif len(self.products) > 60:
            # 本地原生编译时须一次渲染所有示例商品。
            props["layout"] = "grid"
            props.pop("pageSize", None)
        return motion.collection(self.node("productList", props), home)

    def categories_grid(self, limit=None, reveal=False):
        items = []
        cats = self.categories[:limit]
        for i, c in enumerate(cats):
            key = "collection-" + str(i + 1)
            picture = self.pic(c["image"] or self.cover, c["name"], key, "1/1", "contain")
            if reveal:
                motion.image(picture, i, tilt=True)
            label = self.button(c["name"][:36], key, True)
            items.append(self.group([picture, label], gap=7, align="center"))
        if not items:
            return self.listing(home=True)
        cols = min(len(items), 5 if len(items) % 5 == 0 else 4)
        return self.grid(items, cols, min(2, cols), tablet=min(3, cols), gap=16, align="start")
