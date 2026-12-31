"""把白名单 WD 小部件转换为可编辑节点。来源指定的商品按原顺序逐项解析。"""

import base64
import json
import re
from html import escape

from layout import WHITE, color, contrast, desk, inset, nodes, style
from lxml import html
from source_layout import DEVICES, dim, edges, number, responsive, text
from sources import SLIDE_IMAGE


class Widgets:
    def unresolved_product_list(self, item, field, value, message):
        self.source_limit(item["id"], field, value, "empty-unresolved-source")
        self.note(item["id"], message)
        return self.l.node(
            "productList",
            {
                "dataMode": "static",
                "staticItems": [],
                "layout": "grid",
                "currency": "$",
                "emptyText": "Source products unavailable.",
            },
        )

    def product(self, key):
        record = self.lookup["product", str(key)]
        slug = "wd-" + self.slug + "-" + record["slug"]
        item = next((v for v in self.l.products if v["slug"] == slug), None)
        if not item:
            raise ValueError(f"指定商品 {key} {slug} 不在导入目录")
        return {
            "title": item["name"],
            "image": item["defaultImage"],
            "hoverImage": next((s for s in item["images"] if s != item["defaultImage"]), ""),
            "price": str(item["defaultPrice"]),
            "link": "/products/" + slug,
        }

    def map_wd_products(self, item, p):
        query = p.get("post_type")
        if query in ("featured", "recently_viewed"):
            if self.scope != "structure":
                raise ValueError("来源商品查询尚无实时业务绑定 " + query)
            if query == "recently_viewed":
                # WXR 不包含当前访客的历史，不得用普通推荐商品冒充。
                self.source_limit(item["id"], "post_type", query, "empty-visitor-history")
                return self.l.node(
                    "productList",
                    {
                        "dataMode": "static",
                        "staticItems": [],
                        "layout": "grid",
                        "emptyText": "No recently viewed products.",
                        "currency": "$",
                    },
                )
            records = [
                r
                for r in self.products.values()
                if any(t[0] == "product_visibility" and t[1] == "featured" for t in r.get("taxonomy", []))
                or r.get("meta", {}).get("_featured") == "yes"
            ]
            limit = int(p.get("items_per_page") or 12)
            order = p.get("orderby") or "date"
            if order not in ("date", "modified", "menu_order", "title"):
                raise ValueError("来源推荐商品排序未映射 " + order)
            field = {"date": "postDate", "modified": "postModified", "menu_order": "order", "title": "name"}[
                order
            ]
            if field == "postModified" and any(not r.get(field) for r in records):
                raise ValueError("来源推荐商品缺少修改日期，不能伪造修改时间排序")
            records.sort(
                key=lambda r: (r.get(field, "" if field != "order" else 0), str(r["id"])),
                reverse=p.get("order", "DESC") == "DESC",
            )
            ids = [r["id"] for r in records[:limit]]
            self.source_limit(item["id"], "post_type", query, "source-featured-snapshot")
            if not ids:
                return self.l.node(
                    "productList",
                    {
                        "dataMode": "static",
                        "staticItems": [],
                        "layout": "grid",
                        "emptyText": "No featured products.",
                        "currency": "$",
                    },
                )
            return self.map_wd_products(item, {**p, "post_type": "ids", "include": ids})
        columns = "slides_per_view" if p.get("layout") == "carousel" else "columns"
        cols = responsive(p, columns, lambda v: int(number(v, 0)) or None)
        limit = int(p.get("items_per_page", 12))
        include = p.get("include")
        selected = p.get("taxonomies")
        index = None
        if selected:
            if len(selected) != 1:
                raise ValueError("组合分类需独立映射")
            category = self.terms.get("product_cat", {}).get(str(selected[0]))
            if not category:
                return self.unresolved_product_list(
                    item,
                    "taxonomies",
                    selected,
                    f"来源分类 {selected} 在 WXR 中缺失，候选仅保留空态，未替换为全部商品。",
                )
            index = self.l.category(category["name"])
            if index is None:
                return self.unresolved_product_list(
                    item,
                    "taxonomies",
                    selected,
                    f"来源分类 {selected} 不在可售目录，候选保留空态，未引入其他分类商品。",
                )
        node = self.l.listing(
            index,
            home=True,
            carousel=columns == "slides_per_view",
            columns=cols.get("desktop", min(limit, self.l.cols)),
            amount=limit,
        )
        props = node["props"]
        if include:
            missing = [key for key in include if ("product", str(key)) not in self.lookup]
            if missing:
                return self.unresolved_product_list(
                    item,
                    "include",
                    include,
                    f"来源指定商品 {missing} 在 WXR 中缺失，候选保留整组空态，未擅自替换或删项。",
                )
            if len(include) > 12:
                raise ValueError("指定商品超过原生手填卡片容量")
            advanced = props["advanced"]
            props.clear()
            props.update(
                dataMode="static",
                staticItems=[self.product(key) for key in include],
                advanced=advanced,
                currency="$",
                layout=p.get("layout", "grid"),
                cardSkin=self.l.card_skin,
                hoverSecondImage=True,
            )
            self.report["sourceBindings"].append(
                {
                    "field": "pickedIds",
                    "source": item["id"],
                    "native": node["id"],
                    "sourceIDs": include,
                    "slugs": [i["link"].split("/")[-1] for i in props["staticItems"]],
                    "binding": "static-snapshot",
                }
            )
            self.note(
                item["id"],
                "指定商品按来源顺序写入原生静态卡片和详情链接。跨工程导入禁止 pickedIds，价格及主图为转换快照。",
            )
        elif p.get("post_type") == "ids":
            return self.unresolved_product_list(
                item, "include", None, "来源指定商品列表没有ID，候选仅保留空态，待补实际来源引用。"
            )
        props.update(
            columns=str(cols.get("desktop", min(limit, self.l.cols))),
            columnsTablet=str(cols.get("tablet", min(limit, 3))),
            columnsMobile=str(cols.get("mobile", 2)),
            gap="20px",
            cardBg=p.get("products_background") or WHITE,
            cardRadius=self.l.radius,
        )
        if columns == "slides_per_view":
            # inc/functions.php woodmart_get_col_sizes 与 template-tags.php 中的断点、商品间距默认值。
            counts = responsive(p, columns, number, 3)
            desktop = int(counts["desktop"])
            counts.setdefault("tablet", min(desktop, 4))
            counts.setdefault("mobile", min(desktop, 2))
            gaps = {
                device: number(
                    p.get("spacing" + suffix),
                    number(self.options.get("products_spacing" + suffix)),
                )
                for device, suffix in DEVICES
            }
            gap = gaps["desktop"] if gaps["desktop"] is not None else 20
            tablet = gaps["tablet"] if gaps["tablet"] is not None else gap
            mobile = gaps["mobile"] if gaps["mobile"] is not None else (10 if gap in (20, 30) else tablet)
            for key in ("columns", "columnsTablet", "columnsMobile"):
                props.pop(key, None)
            props.update(
                carouselPerView=counts,
                gap=dim(gap),
                carouselGapTablet=dim(tablet),
                carouselGapMobile=dim(mobile),
            )
            if p.get("disable_overflow_carousel"):
                self.note(item["id"], "按源每屏可见数量构建，横向滚动限在原生组件内部。")
        self.report.setdefault("shelves", []).append(
            {
                "id": item["id"],
                "native": node["id"],
                "include": include,
                "taxonomies": selected,
            }
        )
        return node

    def map_wd_products_tabs(self, item, p):
        children = []
        tabs = []
        for tab in p["tabs_items"]:
            tabs.append({"label": tab["title"], "id": tab["_id"]})
            children.append(self.map_wd_products(item, {**p, **tab}))
        panel = self.l.node(
            "tabs",
            {
                "tabs": tabs,
                "navStyle": "underline",
                "navAlign": "right",
                "panelBg": "transparent",
                "panelPadding": "0px",
                "activeColor": p.get("color") or self.primary,
            },
            children,
        )
        if not text(p.get("title")):
            return panel
        label = self.label(
            p["title"],
            responsive(p, "tabs_heading_typography_font_size", default="32px"),
            tag="h2",
            weight=700,
        )
        return self.l.group([label, panel], gap=0)

    def map_wd_product_categories(self, item, p):
        categories = self.terms["product_cat"]
        ids = p.get("ids") or list(categories)
        if p.get("orderby") == "id":
            ids = sorted(ids, key=int)
        limit = number(p.get("number"), 0)
        if int(limit) != limit or limit < 0:
            raise ValueError("来源分类数量必须为非负整数")
        selected_ids = list(ids)
        if limit:
            ids = selected_ids[: int(limit)]
        self.report.setdefault("categoryQuerySnapshots", []).append(
            {
                "source": item["id"],
                "number": int(limit),
                "sourceIDs": selected_ids,
                "displayedIDs": list(ids),
                "rule": "source number slice after category ordering",
            }
        )
        cards = []
        design = p.get("categories_design")
        if design in (None, "", "inherit"):
            design = self.options.get("categories_design") or "default"
        if design not in ("zoom-out", "default", "side", "center", "alt", "mask-subcat", "replace-title"):
            raise ValueError("暂未适配的分类样式 " + design)
        counts = p.get("grid_product_count")
        show_count = counts != "disable" if counts else not self.options.get("hide_categories_product_count")
        for key in ids:
            cat = categories[str(key)]
            name = cat["name"]
            image = cat["meta"]["thumbnail_id"]
            pic = self.l.pic(self.asset(image), name, ratio="1/1")
            radius = dim(p.get("custom_rounding_size")) or self.l.radius
            style(pic, customCss="border-radius:" + radius + ";overflow:hidden")
            title = self.label(
                name,
                responsive(p, "title_typography_font_size", default="18px"),
                weight=700,
            )
            details = [title]
            if show_count:
                source_ids = [
                    record["id"]
                    for record in self.products.values()
                    if any(t[0] == "product_cat" and t[1] == cat["slug"] for t in record["taxonomy"])
                ]
                self.report.setdefault("categoryCountSnapshots", []).append(
                    {"source": item["id"], "category": key, "products": source_ids}
                )
                details.append(
                    self.label(
                        str(len(source_ids)) + (" product" if len(source_ids) == 1 else " products"),
                        14,
                        fg=color(self.body.get("color"), self.ink),
                    )
                )
            if design == "mask-subcat":
                if show_count:
                    details[-1] = style(
                        self.label(str(len(source_ids)), 11, weight=600, fg="#333333"),
                        padding=desk(inset(3, 8)),
                        backgroundColor=desk(WHITE),
                        customCss="border-radius:15px",
                    )
                heading = self.l.group(details, row=True, gap=8, align="center")
                content = [heading]
                if not (
                    p.get("hide_categories_subcategories")
                    or self.options.get("hide_categories_subcategories")
                ):
                    links = [
                        {"label": child["name"], "url": self.category_url(child_id)}
                        for child_id, child in categories.items()
                        if child.get("parent") == cat["slug"]
                        and any(
                            any(t[0] == "product_cat" and t[1] == child["slug"] for t in r["taxonomy"])
                            for r in self.products.values()
                        )
                    ]
                    if links:
                        content.append(self.menu("product_cat:" + str(key), links, vertical=True, gap="5px"))
                    if not any("parent" in c for c in categories.values()):
                        self.note(item["id"], "分类遮罩已映射，来源缺少父子分类索引，子分类链接待核对。")
                overlay = style(
                    self.l.group(content, gap=10, align="flex-start"),
                    padding=desk(inset(30, 30)),
                    position=desk("absolute"),
                    offsetYDir=desk("top"),
                    offsetY=desk("0px"),
                )
                card = self.l.group([pic, overlay], gap=0)
                style(card, customCss="overflow:hidden;border-radius:" + radius)
                if len(content) > 1:
                    pic["props"].update(clickAction="link", link=self.category_url(key))
                    cards.append(style(card, position=desk("relative")))
                    continue
            elif design == "replace-title":
                # woo-categories-loop-replace-title-old.css：标题置于图中央，悬浮切换计数。
                # 原生静态候选同时保留两项，不删去计数，也不伪造来源 hover 交互。
                label = self.l.group(details, gap=3, align="center", bg=self.primary, pad=(12, 25, 12, 25))
                for child in details:
                    child["props"]["advanced"]["color"] = desk(WHITE)
                style(label, position=desk("absolute"), offsetYDir=desk("top"), offsetY=desk("40%"))
                card = self.l.group([pic, label], gap=0, align="center")
                self.note(item["id"], "分类中央色块保留标题与数量，原版悬浮替换标题未映射。")
            elif design == "side":
                style(pic, width=desk("30%"))
                card = self.l.group(
                    [pic, self.l.group(details, gap=3, align="flex-start")],
                    row=True,
                    gap=15,
                )
                card["props"]["layout"]["flex"]["wrap"] = desk("nowrap")
            elif design == "alt":
                card = self.l.group([pic, self.l.group(details, gap=3, align="center")], gap=10)
            elif design == "default":
                label = self.l.group(details, gap=3, align="flex-start")
                style(label, padding={"desktop": inset(16, 22), "mobile": inset(10, 12)})
                style(pic, aspectRatio=desk("4/3"))
                pic["props"]["objectFit"] = "contain"
                card = self.l.group([pic, label], gap=0, bg=WHITE)
                style(card, customCss="overflow:hidden;border-radius:" + radius)
            else:
                label = self.l.group(details, gap=0, align="center")
                style(
                    label,
                    width=desk("auto"),
                    padding=desk(inset(5, 14)),
                    backgroundColor=desk(WHITE),
                    customCss="border-radius:30px;white-space:nowrap",
                    position=desk("absolute"),
                    offsetYDir=desk("top"),
                    offsetY=desk("43%"),
                )
                card = self.l.group([pic, label], gap=0, align="center")
            card["props"].update(linkUrl=self.category_url(key), linkLabel=name)
            cards.append(style(card, position=desk("relative")))
        if (p.get("style") or p.get("layout")) == "carousel":
            return self.carousel(cards, p)
        return self.l.grid(
            cards,
            int(number(p.get("columns"), 4)),
            int(number(p.get("columns_mobile"), 2)),
            int(number(p.get("columns_tablet"), 3)),
            gap=20,
        )

    def carousel(self, items, p):
        if not items:
            raise ValueError("空轮播")
        node = self.l.slider(items)
        if len(items) > 1:
            per = responsive(p, "slides_per_view", lambda v: int(number(v, 1)), min(3, len(items)))
            per.setdefault("mobile", 1)
            for device, count in per.items():
                if count > 6:
                    self.source_limit(node["id"], "slides_per_view." + device, count, 6)
                    per[device] = 6
            node["props"].update(
                perView=per,
                gap=dim(p.get("slider_spacing") or p.get("blog_spacing") or 0),
                arrowPosition="inside",
                showDots=not p.get("hide_pagination_control"),
                showArrows=not p.get("hide_prev_next_buttons"),
                dotStyle="dot",
                dotSize=9,
                dotGap=8,
            )
        return node

    def map_wd_nested_carousel(self, item, p):
        return self.carousel([self.element(x) for x in item["elements"]], p)

    def slider_dimensions(self, p, key):
        value = p.get(key)
        if isinstance(value, str) and value.startswith("ey"):
            data = json.loads(base64.b64decode(value, validate=True))
            return {
                device: dim({"size": v["value"], "unit": v["unit"]})
                for device, v in data["devices"].items()
                if device in ("desktop", "tablet", "mobile") and v.get("value") not in (None, "")
            }
        return responsive(p, key)

    def map_wd_slider(self, item, p):
        slug = p["slider"]
        meta = self.terms["woodmart_slider"][slug]["meta"]
        records = [
            r
            for r in self.records
            if r["kind"] == "woodmart_slide"
            and any(t[0] == "woodmart_slider" and t[1] == slug for t in r["taxonomy"])
        ]
        slides = []
        for r in records:
            m = r["meta"]

            def media(key, m=m):
                raw = m.get(key) or ""
                match = SLIDE_IMAGE.search(raw)
                return match[2] if match else None

            ref = media("_elementor_page_settings") or media("image") or media("bg_image_desktop")
            if not ref and not m.get("bg_color"):
                raise ValueError("幻灯片缺少主图和背景色 " + r["id"])
            h = self.slider_dimensions(meta, "height")
            layers = []
            for device, suffix in [
                ("desktop", "_desktop"),
                ("tablet", "_tablet"),
                ("mobile", "_mobile"),
            ]:
                position = (
                    m.get("bg_image_position" + suffix)
                    or m.get("image_object_position" + suffix)
                    or m.get("bg_image_position_desktop")
                    or m.get("image_object_position")
                    or "center center"
                )
                image_ref = (media("bg_image" + suffix) if device != "desktop" else None) or ref
                if not image_ref:
                    continue
                image = self.asset(image_ref)
                layer = self.l.group([], gap=0)
                style(
                    layer,
                    height=desk("100%"),
                    position=desk("absolute"),
                    offsetX=desk("0px"),
                    offsetY=desk("0px"),
                    hideOn={k: True for k, _ in DEVICES if k != device},
                )
                visual = {
                    "bgType": desk("image"),
                    "bgImage": desk(image),
                    "bgSize": m.get("bg_image_size" + suffix) or m.get("bg_image_size_desktop") or "cover",
                    "bgPosition": position.replace("center center", "center"),
                    "bgRepeat": "no-repeat",
                }
                if position == "custom":
                    # 新版 slide 的前景 image_object_position 与旧背景字段分别保存。
                    prefix = (
                        "bg_image_position_"
                        if m.get("bg_image_position" + suffix)
                        else "image_object_position_"
                    )
                    coords = []
                    for axis in ("x", "y"):
                        raw = m.get(prefix + axis + suffix)
                        if raw in (None, ""):
                            raw = m.get(prefix + axis + ("_desktop" if prefix.startswith("bg_") else ""), 0)
                        coords.append(dim(raw or 0))
                    visual["bgPositionXY"] = " ".join(coords)
                layer["props"]["visual"] = visual
                layers.append(layer)
            align = {"left": "flex-start", "center": "center", "right": "flex-end"}[
                m.get("horizontal_align") or "left"
            ]
            vertical = {"top": "flex-start", "middle": "center", "bottom": "flex-end"}[
                m.get("vertical_align") or "middle"
            ]
            roots = self.contents(r, "slide:" + r["id"])
            first = roots[0]
            adv = first["props"].get("advanced", {})
            if (
                len(roots) == 1
                and first["type"] == "core.container"
                and adv.get("width") == desk("100%")
                and not adv.get("maxWidth")
                and not adv.get("position")
            ):
                content = first
            else:
                content = self.l.group(roots, gap=0, align=align)
            style(
                content,
                maxWidth=self.slider_dimensions(m, "content_width"),
                position=desk("relative"),
            )
            inner = self.l.group([content], width=self.l.frame, pad=(0, 15, 0, 0), gap=0, align=align)
            slide = self.l.group([*layers, inner], bg=color(m.get("bg_color")), gap=0, justify=vertical)
            slides.append(style(slide, position=desk("relative"), minHeight=h))
            self.report.setdefault("slides", []).append(
                {
                    "id": r["id"],
                    "image": ref,
                    "native": slide["id"],
                    "height": h,
                    "positions": [x["props"]["visual"] for x in layers],
                }
            )
        result = self.carousel(slides, {"slides_per_view": 1})
        if meta.get("pagination_style") == "3":
            result["props"].update(
                dotPosition="inside",
                dotContainerBg=WHITE,
                dotContainerPadding="7px 10px",
                dotContainerRadius="15px",
                dotOffset="15px",
                dotSize=10,
                dotGap=7,
                dotColor="#d6d6d6",
            )
        result["props"].update(showArrows=meta.get("arrows_style") != "0", hideArrowsMobile=True)
        self.note(
            item["id"],
            "移动端隐藏左右叠加箭头以免遮住标题，保留手势和轮播圆点。此处是可用性调整。",
        )
        result["props"].update(
            autoplay=int(meta["autoplay_speed"]) / 1000 if meta.get("autoplay") == "on" else 0,
            arrowStyle="solid",
            arrowBg=WHITE,
            arrowColor=self.ink,
            arrowSize=48,
            dotActiveColor=self.ink,
        )
        return result

    def emphasis(self, item, p, font, align):
        # WD 以 <u> 标识强调词，原生富文本不允许内联颜色，改用逐词可编辑文本。
        parts = re.fullmatch(r"<u>([^<]+)</u>(.*)", p["title"], re.DOTALL)
        if not parts or "<" in parts[2]:
            raise ValueError("未支持的标题强调结构")
        raw = p["title_color"]
        accent = color(p.get("title_decoration_color"))
        if contrast(self.surface) == WHITE:
            secondary = raw[:7] + "B3" if len(raw) == 9 and int(raw[7:], 16) < 179 else raw
        else:
            accent = contrast(self.surface)
            secondary = self.ink + "CC"
        self.report.setdefault("contrastAdjustments", []).append(
            {
                "source": item["id"],
                "original": raw,
                "background": self.surface,
                "foreground": secondary,
                "accent": accent,
            }
        )
        words = []
        punctuation = re.match(r"^[.,:!?]+", parts[2])
        cut = len(punctuation[0]) if punctuation else 0
        for part, fg in [
            (parts[1] + parts[2][:cut], accent),
            (parts[2][cut:], secondary),
        ]:
            for word in part.split():
                n = self.label(
                    word,
                    font,
                    fg=fg,
                    weight=p.get("title_typography_font_weight") or self.heading["font-weight"],
                )
                style(n, lineHeight=desk("1.2"), fontFamily="heading")
                words.append(n)
        group = self.l.group(
            words,
            row=True,
            gap=0,
            justify={"left": "flex-start", "center": "center", "right": "flex-end"}[align],
        )
        group["props"]["layout"]["flex"]["gap"] = {
            d: dim(float(size.removesuffix("px")) * 0.24) for d, size in font.items()
        }
        return style(group, customCss="row-gap:0")

    def map_wd_title(self, item, p):
        nodes = []
        align = p.get("align", "center")
        foreground = p.get("title_color") or (WHITE if p.get("color") == "white" else None)
        if p.get("subtitle"):
            nodes.append(
                self.label(
                    p["subtitle"],
                    responsive(p, "subtitle_typography_font_size", default="14px"),
                    fg=p.get("subtitle_color") or foreground,
                    align=align,
                )
            )
        title = p["title"]
        font = responsive(p, "title_typography_font_size", default="26px")
        heading = (
            self.emphasis(item, p, font, align)
            if "<u>" in title and p.get("title_decoration_color")
            else self.label(
                title,
                font,
                tag="h2",
                weight=p.get("title_typography_font_weight") or self.heading["font-weight"],
                fg=foreground,
                align=align,
            )
        )
        if "<u>" in title and not p.get("title_decoration_color"):
            # 只重建纯文字与原生富文本支持的强调标签，不透传源站 HTML。
            parts = re.fullmatch(r"([^<>]*)<u>([^<>]+)</u>([^<>]*)", title)
            if not parts:
                self.note(item["id"], "复合行内强调以安全标题文字保留，嵌套装饰尚未映射。")
                return heading
            first, word, last = map(escape, parts.groups())
            rich = self.l.node(
                "text",
                {
                    "mode": "richtext",
                    "text": f"<p>{first}<u>{word}</u>{last}</p>",
                    "advanced": heading["props"]["advanced"],
                },
            )
            heading = rich
        nodes.append(heading)
        if p.get("after_title"):
            nodes.append(
                self.label(
                    p["after_title"],
                    16,
                    fg=color(self.body.get("color"), self.ink),
                    align=align,
                )
            )
        g = self.l.group(
            nodes,
            gap=12,
            align={"left": "flex-start", "right": "flex-end"}.get(align, "center"),
        )
        if limits := responsive(p, "width"):
            style(g, maxWidth=limits)
        return g

    def map_wd_text_block(self, item, p):
        sizes = responsive(p, "typography_font_size", default=dim(self.body["font-size"]))
        content = p["text"]
        doc = html.fragment_fromstring(content, create_parent="div")
        if doc.xpath("./p/img"):
            return self.inline_images(doc, p, sizes)
        blocks = []
        for child in doc.xpath("./h2|./h3|./h4|./p|./ul/li|./ol/li"):
            value = text(html.tostring(child, encoding="unicode", with_tail=False))
            if not value:
                continue
            tag = child.tag if child.tag in ("h2", "h3", "h4") else ""
            weight = p.get("typography_font_weight") or ("700" if tag else "400")
            fg = p.get("custom_text_color") or (
                WHITE
                if self.dark
                else self.ink
                if tag or p.get("text_color") == "title"
                else color(self.body["color"])
            )
            if p.get("text_color") == "primary":
                fg = self.primary
            elif (
                self.dark
                and fg == WHITE
                and contrast(self.surface) != WHITE
                and self.surface not in (WHITE, "#ffffff")
                and not p.get("_background_color")
            ):
                fg = self.ink
                self.note(item["id"], "亮色背景上的白色小字改用主题墨色以保持可读性。")
            block = self.label(
                value,
                24 if tag else sizes,
                tag=tag,
                weight=weight,
                fg=fg,
                align=p.get("align"),
            )
            if p.get("typography_line_height", {}).get("size"):
                style(block, lineHeight=desk(str(p["typography_line_height"]["size"])))
            blocks.append(block)
        if not blocks:
            return self.label(
                content,
                sizes,
                weight=p.get("typography_font_weight") or "400",
                fg=p.get("custom_text_color"),
            )
        return blocks[0] if len(blocks) == 1 else self.l.group(blocks, gap=14)

    def button_destination(self, item, button, target):
        props = button["props"]
        if target == "#":
            # 缺失目标不能改成另一个可购买页面。保留原视觉和文字，等待修复来源链接。
            self.note(item["id"], "按钮未提供可解析目标，保留静态文字与样式，不设置跳转。")
            label = self.label(props["text"], 15, fg=props["advanced"]["color"]["desktop"], weight=600)
            node = self.l.group([label], gap=0, align="center")
            node["props"]["advanced"].update(
                {k: v for k, v in props["advanced"].items() if k != "interaction"}
            )
            return node
        if target.startswith("#"):
            props.update(action="anchor", value=target[1:])
        else:
            props.update(value=target)
        return button

    def map_wd_button(self, item, p):
        label = p["text"]
        target = self.resolve(p.get("link"), label)
        if target == "#" and p.get("button_collapsible_content"):
            return self.label(label)
        kind = p.get("style") or "default"
        variant = {
            "bordered": "outline",
            "link": "ghost",
            "default": "solid",
            "3d": "solid",
            "round": "solid",
        }[kind]
        size = p.get("size") or "default"
        # 主题 base.css 和 el-button.css 的常规按钮尺寸，大号只在宽屏生效。
        native, x, height, fs = {
            "default": ("md", 20, 42, 13),
            "large": ("lg", 28, 48, 14),
            "extra-large": ("xl", 32, 56, 16),
            "small": ("sm", 14, 36, 12),
            "extra-small": ("xs", 10, 28, 11),
        }[size]
        tone = p.get("color") or "default"
        palette = {
            "primary": self.primary,
            "custom": color(p.get("bg_color"), self.primary),
            "alt": color((self.options.get("secondary-color") or {}).get("idle"), self.primary),
            "black": "#212121",
            "white": WHITE,
            "default": color((self.options.get("btns_default_bg") or {}).get("idle"), "#f3f3f3"),
        }
        fill = color(p.get("bg_color"), palette[tone])
        fg = (
            ("#333333" if tone == "black" else fill)
            if variant != "solid"
            else ("#333333" if tone in ("white", "default") else WHITE)
        )
        font = self.typography("advanced_typography_button", "all_buttons")
        button = self.l.button(label, "products", fill == WHITE)
        button["props"].update(size=native, variant=variant)
        button = self.button_destination(item, button, target)
        css = []
        if kind == "round" or (p.get("shape") or self.options.get("btns_default_style")) in (
            "round",
            "rounded",
        ):
            css.append("border-radius:40px")
        if variant == "outline":
            css.append("border:2px solid " + fill)
            button["props"].update(hoverBg=fill, hoverColor=contrast(fill))
        if font.get("text-transform") == "none":
            css.append("text-transform:none")
        padding = desk(inset(5, x))
        heights = desk(dim(height))
        sizes = desk(dim(font.get("font-size") or fs))
        if size == "large":
            padding["tablet"] = inset(5, 20)
            heights["tablet"] = "42px"
            sizes["tablet"] = "13px"
        return style(
            button,
            width=desk("auto"),
            alignSelf={"left": "start", "right": "end", "center": "center"}.get(p.get("align"), "start"),
            backgroundColor=desk(fill if variant == "solid" else "transparent"),
            color=desk(fg),
            padding=padding,
            minHeight=heights,
            fontSize=sizes,
            fontWeight=desk(font.get("font-weight") or "600"),
            fontFamily="heading" if font.get("font-family") == self.heading["font-family"] else "body",
            customCss=";".join(css),
        )

    def map_wd_image_or_svg(self, item, p):
        image = p["image"]
        is_logo = self.context == "footer" and "logo" in image.get("url", "").lower()
        limits = p.get("image_custom_dimension") or {}
        key = image
        if is_logo:
            w = number(limits.get("width"), 0)
            h = number(limits.get("height"), 0)
            key = (
                "mark"
                if w and h and 0.75 <= w / h <= 1.3
                else ("logo-light" if self.dark or "white" in image.get("url", "").lower() else "logo")
            )
            self.report.setdefault("brandRoles", []).append(
                {"source": item["id"], "role": key, "width": w, "height": h}
            )
        alt = self.l.brand if is_logo else image.get("alt") or "Image"
        node = self.l.pic(self.asset(key), alt, fit="contain", zoom=False)
        if limits.get("width"):
            style(node, maxWidth=desk(dim(limits["width"])))
        if is_logo:
            if w and h:
                style(node, width=desk(dim(w)), height=desk(dim(h)))
            node["props"].update(clickAction="link", link=self.l.url("home"), linkTarget="self")
        return node

    def map_wd_image_hotspot(self, item, p):
        spots = []
        for spot in p["items"]:
            if spot.get("hotspot_type") == "text":
                self.note(item["id"], "原生热点仅支持标题与图片，说明正文单独列入待映射。")
                self.report.setdefault("pendingHotspotText", []).append(
                    {
                        "source": item["id"],
                        "spot": spot["_id"],
                        "content": text(spot.get("content")),
                    }
                )
                spots.append(
                    {
                        "id": spot["_id"],
                        "title": text(spot["title"]),
                        "image": self.asset(spot["image"]) if (spot.get("image") or {}).get("id") else "",
                        "x": number(spot.get("hotspot_position_horizontal"), 50),
                        "y": number(spot.get("hotspot_position_vertical"), 50),
                    }
                )
                continue
            product = self.product(spot["product_id"])
            self.report["sourceBindings"].append(
                {
                    "field": "productId",
                    "source": item["id"],
                    "spot": spot["_id"],
                    "sourceIDs": [spot["product_id"]],
                    "slugs": [product["link"].split("/")[-1]],
                    "binding": "static-snapshot",
                }
            )
            spots.append(
                {
                    "id": spot["_id"],
                    "title": product["title"],
                    "image": product["image"],
                    "price": product["price"],
                    "url": product["link"],
                    "x": number(spot.get("hotspot_position_horizontal"), 50),
                    "y": number(spot.get("hotspot_position_vertical"), 50),
                }
            )
        return self.l.node(
            "productHotspot",
            {
                "sceneImage": self.asset(p["image"]),
                "sceneAlt": " / ".join(s["title"] for s in spots)[:95],
                "currency": "$",
                "spots": spots,
                "openFirst": False,
                "aspectRatio": "auto",
                "triggerType": "hover",
                "radius": self.l.radius,
                "dotColor": p.get("primary_color") or WHITE,
            },
        )

    def map_wd_infobox(self, item, p):
        icon = None
        if (p.get("image") or {}).get("id"):
            icon = self.map_wd_image_or_svg(item, p)
            if p.get("icon_style") == "with-bg":
                # 来源 info-box.php 默认空底色，未指定时保持透明，不能索引不存在的键。
                icon = self.l.group(
                    [icon], bg=p.get("icon_bg_color") or "transparent", pad=(20, 20, 20, 20), align="center"
                )
                style(
                    icon,
                    width=desk("74px"),
                    minWidth=desk("74px"),
                    customCss="border-radius:50%",
                )
        elif text(p.get("icon_text")):
            icon = self.label(p["icon_text"], 24, weight=600)
        copy = []
        fg = WHITE if self.dark or p.get("color_scheme") == "light" else self.ink
        if p.get("subtitle"):
            copy.append(self.label(p["subtitle"], 14, fg=fg))
        if text(p.get("title")):
            copy.append(
                self.label(
                    p["title"],
                    responsive(p, "title_typography_font_size", default="22px"),
                    fg=color(p.get("title_color"), fg),
                    weight=700,
                )
            )
        if text(p.get("content")):
            copy.append(
                self.label(
                    p["content"],
                    responsive(p, "content_typography_font_size", default="14px"),
                    fg=color(p.get("content_color"), fg),
                )
            )
        if not icon and not copy:
            raise ValueError("信息框缺少图文内容")
        children = [icon] if icon else []
        if copy:
            children.append(copy[0] if len(copy) == 1 else self.l.group(copy, gap=3))
        position = p.get("icon_position") or "top"
        if position == "right":
            children.reverse()
        panel = self.l.group(children, row=position in ("left", "right"), gap=12)
        panel["props"]["layout"]["flex"].update(
            wrap=desk("nowrap"),
            align=desk(
                {"left": "flex-start", "right": "flex-end", "center": "center"}.get(
                    p.get("alignment"), "flex-start"
                )
            ),
        )
        background = p.get("box_bg_image_image") or {}
        if background.get("id"):
            panel["props"]["visual"] = {
                "bgType": desk("image"),
                "bgImage": desk(self.asset(background)),
                "bgSize": p.get("box_bg_image_size") or "cover",
                "bgPosition": (p.get("box_bg_image_position") or "center").replace("center center", "center"),
            }
        if p.get("link"):
            panel["props"].update(
                linkUrl=self.resolve(p["link"]),
                linkLabel=text(p.get("title") or p.get("content")) or "Image",
            )
        return style(
            panel,
            padding=responsive(p, "padding", edges),
            customCss="border-radius:" + self.l.radius + ";overflow:hidden",
        )

    def map_wd_banner(self, item, p):
        fg = WHITE if p.get("woodmart_color_scheme") == "light" else self.ink
        content = []
        if text(p.get("subtitle")):
            subtitle = self.label(p["subtitle"], 14, fg=WHITE)
            content.append(
                style(
                    subtitle,
                    fontFamily="accent" if p.get("subtitle_typography_font_family") == "Tiny5" else "body",
                    padding=desk(inset(4, 10)),
                    customCss="border-radius:32px",
                    backgroundColor=desk(
                        self.primary
                        if p.get("subtitle_color") == "primary"
                        else color(
                            (self.options.get("secondary-color") or {}).get("idle"),
                            self.primary,
                        )
                    ),
                )
            )
        if text(p.get("title")):
            content.append(
                self.label(
                    p["title"],
                    responsive(p, "title_typography_font_size", default="32px"),
                    weight=p.get("title_typography_font_weight") or "700",
                    fg=fg,
                )
            )
        if text(p.get("content")):
            content.append(
                self.label(
                    p["content"],
                    responsive(p, "text_typography_font_size", default="16px"),
                    fg=p.get("custom_text_color") or fg,
                )
            )
        if p.get("btn_text"):
            content.append(
                self.map_wd_button(
                    item,
                    {
                        **p,
                        "text": p["btn_text"],
                        "color": p.get("btn_color"),
                        "shape": p.get("btn_shape"),
                        "style": p.get("btn_style"),
                        "size": p.get("btn_size"),
                    },
                )
            )
        if not content and not p.get("image_height"):
            return self.map_image(item, p)
        justify = {"bottom": "flex-end", "middle": "center", "top": "flex-start"}[
            p.get("vertical_alignment", "middle")
        ]
        result = self.l.group(content, pad=(30, 30, 20, 20), gap=14, align="flex-start", justify=justify)
        if p.get("source_type") == "video":
            self.source_limit(item["id"], "source_type", "video", "source-banner-text-without-video")
            self.report.setdefault("backgroundSnapshots", []).append(
                {
                    "source": item["id"],
                    "kind": "banner-video",
                    "videoURL": (p.get("video") or {}).get("url"),
                    "status": "static-only-pending-review",
                    "hasSourceImage": False,
                }
            )
            style(result, backgroundColor=desk(self.surface))
            for n in content:
                for part in [n, *list(nodes({"root": [n]}))]:
                    if part.get("type") == "core.text":
                        style(part, color=desk(contrast(self.surface)))
        else:
            result["props"]["visual"] = {
                "bgType": desk("image"),
                "bgImage": desk(self.asset(p["image"])),
                "bgSize": "cover",
                "bgPosition": "center",
            }
        return style(
            result,
            minHeight=responsive(p, "image_height", default="260px"),
            customCss="border-radius:" + self.l.radius + ";overflow:hidden",
        )

    def map_wd_list(self, item, p):
        rows = []
        for row in p["list_items"]:
            parts = []
            if (p.get("image") or {}).get("id"):
                parts.append(style(self.map_wd_image_or_svg(item, p), width=desk("6px")))
            elif p.get("list_type") == "ordered":
                parts.append(self.label(str(len(rows) + 1) + "."))
            parts.append(self.label(row["list_content"]))
            rows.append(self.inline(parts, 12))
        return self.l.group(rows, gap=9)

    def map_wd_video(self, item, p):
        self.note(item["id"], "未获取或执行外站视频，保留父级来源背景及视频标题。")
        return self.label(p.get("text") or "Video", 18, fg=WHITE, weight=600, align="center")

    def map_wd_extra_menu_list(self, item, p):
        from whb import menu_label

        label = menu_label(p.get("title"))
        badge = menu_label(p.get("label"))
        rows = []
        for row in p.get("menu_items_repeater", []):
            name = menu_label(row.get("title"))
            if not name:
                raise ValueError("来源菜单行缺少文字")
            link = row.get("link")
            if not link:
                self.note(row.get("_id") or item["id"], "来源菜单未指定链接，保留文字。")
            url = self.resolve(link, name) if link else ""
            rows.append({"label": name, "url": "" if url == "#" else url})
        children = []
        if label or badge:
            title = " · ".join(s for s in [label, badge] if s)
            heading = self.label(title, 14, weight=600, fg=WHITE if self.dark else self.ink)
            url = self.resolve(p["link"], label) if p.get("link") else ""
            if url and url != "#":
                heading = self.l.group([heading], gap=0)
                heading["props"].update(linkUrl=url, linkLabel=title)
            children.append(heading)
        if rows:
            # 对应来源 base.css 的 .wd-sub-menu li > a，不继承主菜单的字重、行高与间距。
            nav = self.menu(
                item["id"],
                rows,
                vertical=True,
                fg=color(p.get("items_idle_color"), "#ffffffaa" if self.dark else "#656565"),
                size=dim(p.get("item_typography_font_size")) or "14px",
                gap="0px",
            )
            nav["props"]["itemPadding"] = desk("8px 0")
            self.nav_weight(nav, p.get("item_typography_font_weight") or "400")
            style(nav, fontFamily="body", width=desk("100%"), lineHeight=desk("1.3"))
            children.append(nav)
        if not children:
            raise ValueError("空菜单组")
        return self.l.group(children, gap=6) if len(children) > 1 else children[0]

    def map_wd_social_buttons(self, item, p):
        icons = []
        for key, platform in [
            ("fb", "facebook"),
            ("twitter", "x"),
            ("isntagram", "instagram"),
            ("pinterest", "pinterest"),
            ("youtube", "youtube"),
        ]:
            if p.get(key + "_link"):
                icons.append({"platform": platform, "url": "#"})
        self.note(item["id"], "社交平台仅保留图标，原版未给出本地账号链接。")
        output = [
            self.l.node(
                "social_buttons",
                {
                    "items": icons,
                    "shape": "circle",
                    "size": "32px",
                    "color": "brand",
                    "variant": "solid",
                    "orientation": "horizontal",
                },
            )
        ]
        if p.get("show_label"):
            output.insert(
                0,
                self.label(
                    p["label_text"],
                    responsive(p, "title_typography_font_size", default="18px"),
                    weight=600,
                ),
            )
        return self.l.group(output, row=p.get("layout") == "inline")

    def map_wd_blog(self, item, p):
        cards = []
        for r in self.posts[: int(p.get("items_per_page") or 3)]:
            url = self.asset(r["meta"]["_thumbnail_id"])
            key = "post-" + r["id"]
            card = self.l.group(
                [
                    self.l.pic(url, r["name"], key, "4/3"),
                    self.label(r["name"], 22, tag="h3", weight=700),
                ]
            )
            cards.append(card)
        return self.carousel(cards, p)

    def map_wd_images_gallery(self, item, p):
        pics = [self.l.pic(self.asset(a), a.get("alt") or "Image") for a in p["ids"]]
        if p.get("view") == "carousel":
            return self.carousel(pics, p)
        return self.l.grid(
            pics,
            int(number(p.get("columns"), 3)),
            int(number(p.get("columns_mobile"), 1)),
            int(number(p.get("columns_tablet"), 2)),
        )

    def map_wd_team_member(self, item, p):
        return self.l.group(
            [
                self.map_wd_image_or_svg(item, p),
                self.label(p["name"], 21, weight=600),
                self.label(p["position"]),
            ],
            gap=8,
        )

    def map_wd_accordion(self, item, p):
        return self.l.node(
            "accordion",
            {"items": [{"id": "a" + str(i), "title": x["item_title"]} for i, x in enumerate(p["items"])]},
            [self.l.group([self.label(x["item_content"])]) for x in p["items"]],
        )

    def map_wd_contact_form_7(self, item, p):
        record = self.lookup["wpcf7_contact_form", str(p["form_id"])]
        form = record.get("meta", {}).get("_form") or record["desc"]
        submit = re.search(r'\[submit [^"]*"([^"]+)"', form)
        markup = form[: submit.start()] if submit else form
        fields = []
        for label, kind, required, name, attrs in re.findall(
            r"(?:<label[^>]*>([^<]*)</label>\s*)?\[([a-z0-9_]+)(\*?)\s+([\w-]+)([^\]]*)\]",
            markup,
        ):
            if kind not in (
                "text",
                "textarea",
                "email",
                "tel",
                "url",
                "number",
                "date",
            ):
                raise ValueError("未映射的来源表单字段 " + kind)
            match = re.search(r'placeholder\s*=?\s*"([^"]+)"', attrs)
            placeholder = match[1] if match else ""
            native_name = name.replace("-", "_")
            used = {f["name"] for f in fields}
            if native_name in used:
                suffix = 2
                while f"{native_name}_{suffix}" in used:
                    suffix += 1
                native_name = f"{native_name}_{suffix}"
                self.note(item["id"], f"来源表单字段名 {name} 重复，独立保存为 {native_name}。")
            fields.append(
                {
                    "name": native_name,
                    "label": text(label) or placeholder or name,
                    "placeholder": placeholder,
                    "type": kind,
                    "required": bool(required),
                }
            )
        shortcode_fields, fields = fields, []
        indices = iter(range(len(shortcode_fields)))
        markup = re.sub(
            r"(?:<label[^>]*>([^<]*)</label>\s*)?\[([a-z0-9_]+)(\*?)\s+([\w-]+)([^\]]*)\]",
            lambda _: '<span data-wd-field="' + str(next(indices)) + '"></span>',
            markup,
        )
        doc = html.fragment_fromstring(markup, create_parent="div")
        native_fields = doc.xpath(".//input|.//select|.//textarea|.//*[@data-wd-field]")
        for i, control in enumerate(native_fields):
            if control.get("data-wd-field") is not None:
                field = shortcode_fields[int(control.get("data-wd-field"))]
                if field["name"] in {v["name"] for v in fields}:
                    raise ValueError("来源混合表单字段名重复 " + field["name"])
                fields.append(field)
                continue
            kind = control.get("type", "text") if control.tag == "input" else control.tag
            if kind not in ("text", "textarea", "email", "tel", "url", "number", "date", "select"):
                raise ValueError("未映射的HTML表单字段 " + kind)
            original_name = control.get("name") or ""
            name = original_name.replace("-", "_") or "source_field_" + str(i + 1)
            if not re.fullmatch("[A-Za-z][A-Za-z0-9_]*", name):
                raise ValueError("来源HTML表单字段名不安全")
            if name in {v["name"] for v in fields}:
                raise ValueError("来源HTML表单字段名重复 " + name)
            field = {
                "name": name,
                "type": kind,
                "label": control.get("aria-label")
                or control.get("placeholder")
                or control.get("id")
                or kind.title(),
                "required": "required" in control.attrib,
            }
            if kind == "select":
                field["options"] = [
                    {"value": x.get("value", text(x.text_content())), "label": text(x.text_content())}
                    for x in control.findall("option")
                ]
                selected = next((x for x in control.findall("option") if "selected" in x.attrib), None)
                if selected is not None:
                    field["value"] = selected.get("value", text(selected.text_content()))
            else:
                field["value"] = control.get("value") or (
                    control.text_content() if kind == "textarea" else ""
                )
            fields.append(field)
            if not original_name:
                self.note(
                    item["id"], f"来源HTML表单字段 {i + 1} 无name，候选明确分配 {name}，业务字段绑定待核对。"
                )
        if not fields or not submit:
            raise ValueError("来源表单字段不全")
        self.note(item["id"], "仅映射来源表单字段，未连接原站邮件接口。")
        return self.l.node("form", {"fields": fields, "submitLabel": submit[1]})

    def map_wd_wishlist(self, item, p):
        return self.l.node(
            "productplan",
            {
                "mode": "list",
                "limit": 100,
                "text": "Wishlist",
                "currency": "$",
                "items": [],
            },
        )

    def map_wd_compare(self, item, p):
        self.note(item["id"], "使用原生购物车的商品对比视图。")
        return self.l.node("cartIcon", {"mode": "inline", "showCompare": True, "showWishlist": True})

    def map_wd_mailchimp(self, item, p):
        form = next(r for r in self.records if r["kind"] == "mc4wp-form")
        content = html.fragment_fromstring(form["desc"], create_parent="div")
        email = content.xpath('.//input[@type="email"]')[0]
        submit = content.xpath('.//input[@type="submit"]')[0]
        self.note(item["id"], "保留订阅字段，未绑定外站营销账号。")
        return self.l.node(
            "form",
            {
                "fields": [
                    {
                        "name": email.get("name"),
                        "label": email.get("placeholder"),
                        "type": "email",
                        "placeholder": email.get("placeholder"),
                        "required": "required" in email.attrib,
                    }
                ],
                "submitLabel": submit.get("value"),
                "inlineSubmit": True,
            },
        )

    def map_wd_marquee(self, item, p):
        children = []
        for row in p["marquee_contents"]:
            if row.get("text"):
                children.append(
                    self.label(
                        row["text"],
                        responsive(p, "marquee_typography_font_size", default="30px"),
                        weight=p.get("marquee_typography_font_weight") or 600,
                        fg=p.get("marquee_color"),
                    )
                )
            elif row.get("image"):
                children.append(
                    style(
                        self.map_wd_image_or_svg(item, row),
                        width=desk(dim(row.get("image_custom_dimension", {}).get("width") or 44)),
                    )
                )
            else:
                raise ValueError("无法解析跑马灯项")
        return self.l.node(
            "marquee",
            {
                "speed": float(p["speed"]),
                "direction": "left",
                "pauseOnHover": True,
                "gap": "24px",
            },
            children,
        )

    def map_wd_infobox_carousel(self, item, p):
        cards = []
        for row in p["content_repeater"]:
            cards.append(self.map_wd_infobox(item, {**p, **row}))
        return self.carousel(cards, p)

    def inline_images(self, doc, p, sizes):
        children = []

        def words(value):
            for word in (value or "").split():
                node = self.label(word, sizes, weight=p.get("typography_font_weight") or "400")
                if p.get("typography_line_height"):
                    style(node, lineHeight=desk(str(number(p["typography_line_height"]))))
                children.append(node)

        for para in doc.xpath("./p"):
            words(para.text)
            for img in para:
                if img.tag != "img":
                    raise ValueError("标题内嵌标签未映射")
                original = img.get("src").split("/")[-1]
                ids = [key for key, file in self.src["files"].items() if file.endswith("-" + original)]
                if len(ids) != 1:
                    raise ValueError(f"内联图片来源不唯一 {original}")
                pic = self.l.pic(
                    self.asset(ids[0]),
                    img.get("alt") or original,
                    fit="contain",
                    zoom=False,
                )
                children.append(
                    style(
                        pic,
                        width=desk(dim(img.get("width"))),
                        height=desk(dim(img.get("height"))),
                    )
                )
                words(img.tail)
        result = self.l.group(children, row=True, align="center", gap=14)
        result["props"]["layout"]["flex"].update(gap={"desktop": "14px", "mobile": "8px"})
        return style(result, customCss="row-gap:0")
