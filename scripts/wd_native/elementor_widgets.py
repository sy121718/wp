"""通用的静态展示组件和可编辑的分类、图文轮播。禁止执行来源代码。"""

import re

from layout import WHITE, color, contrast, desk, style
from source_layout import DEVICES, dim, number, responsive, text


class DisplayWidgets:
    def map_wd_open_street_map(self, item, p):
        if self.scope != "structure":
            raise ValueError("离线位置卡不能代替完整地图业务")
        markers = p.get("marker_list") or []
        coordinates = []
        for marker in markers:
            value = marker.get("marker_coords")
            if value:
                pair = str(value).split(",")
            else:
                pair = [marker.get("marker_lat"), marker.get("marker_lon")]
            if len(pair) != 2:
                raise ValueError("地图标记坐标不是经纬度对")
            lat, lon = (number(str(x).strip()) for x in pair)
            if lat is None or lon is None or not -90 <= lat <= 90 or not -180 <= lon <= 180:
                raise ValueError("地图标记坐标越界")
            coordinates.append((str(pair[0]).strip(), str(pair[1]).strip()))
        if not coordinates:
            if p.get("lat") and p.get("lon"):
                return self.map_wd_open_street_map(
                    item, {**p, "marker_list": [{"marker_lat": p["lat"], "marker_lon": p["lon"]}]}
                )
            raise ValueError("地图没有真实来源坐标")
        children = []
        if (p.get("marker_icon") or {}).get("id"):
            icon = self.l.pic(self.asset(p["marker_icon"]), "Location", zoom=False)
            style(icon, width=desk("50px"))
            children.append(icon)
        for lat, lon in coordinates:
            children.append(self.label(lat + ", " + lon, 16))
        if p.get("content_type") == "html_block" and p.get("content"):
            children.append(self.block(p["content"]))
        elif text(p.get("text")):
            children.append(self.map_wd_text_block(item, {"text": p["text"]}))
        self.source_limit(item["id"], "map", item.get("widgetType"), "source-coordinate-card")
        self.report.setdefault("mapSnapshots", []).append(
            {"source": item["id"], "coordinates": coordinates, "status": "map-unbound-static-content"}
        )
        return style(
            self.l.group(children, gap=16, align="center", justify="center", bg="#F3F3F3"),
            minHeight=responsive(p, "height", default="300px"),
        )

    map_wd_google_map = map_wd_open_street_map

    def map_wd_product_filters(self, item, p):
        if self.scope != "structure":
            raise ValueError("独立商品筛选尚未绑定商品归档，不能生成伪提交")
        titles, children = [], []
        for i, row in enumerate(p.get("items") or []):
            kind = row.get("filter_type")
            key = row.get("_id") or "filter-" + str(i)
            if kind == "attributes":
                attribute = row.get("attribute")
                values = sorted(
                    {
                        str(t[2] or t[1])
                        for r in self.products.values()
                        for t in r.get("taxonomy", [])
                        if t[0]
                        in {
                            "pa_" + str(attribute),
                            "product_brand" if attribute == "brand" else "pa_" + str(attribute),
                        }
                    }
                )
                title = row.get("attributes_title") or attribute
            elif kind == "price":
                title = row.get("price_title") or "Price"
                values = [
                    "$"
                    + str(min(float(x.get("defaultPrice") or 0) for x in self.l.products))
                    + " – $"
                    + str(self.l.maxprice)
                ]
            elif kind == "categories":
                title = row.get("categories_title") or "Categories"
                values = [v["name"] for v in self.terms.get("product_cat", {}).values()]
            else:
                raise ValueError("未映射的来源独立筛选项 " + str(kind))
            titles.append({"id": key, "title": text(title)})
            children.append(
                self.l.group(
                    [self.label(v, 14) for v in values] or [self.label("No source values.", 14)], gap=8
                )
            )
        if not titles:
            raise ValueError("来源独立筛选为空")
        self.source_limit(item["id"], "items", p.get("items"), "static-filter-values-without-submit")
        return self.l.node("accordion", {"items": titles}, children)

    def offline_sidebar(self, item, p, kind):
        if kind == "woodmart-author-information":
            nodes = []
            if p.get("image"):
                image = self.l.pic(
                    self.asset(p["image"]), text(p.get("author_name")), ratio="1/1", zoom=False
                )
                nodes.append(style(image, width=desk("120px")))
            for key in ("author_name", "content"):
                if text(p.get(key)):
                    nodes.append(self.label(p[key], 18 if key == "author_name" else 14))
            if not nodes:
                raise ValueError("作者侧栏没有来源内容")
            return self.l.group(
                nodes, gap=12, align="center" if p.get("alignment") == "center" else "flex-start"
            )
        if kind == "woodmart-instagram":
            if p.get("data_source") != "images":
                raise ValueError("来源Instagram没有本地图库")
            ids = [x.strip() for x in str(p.get("images") or "").split(",") if x.strip()]
            if not ids:
                raise ValueError("来源Instagram图库为空")
            self.note(item["id"], "保留来源图库，不生成动态点赞、评论或社交API请求。")
            return self.l.grid(
                [self.l.pic(self.asset(i), "Instagram", ratio="1/1", zoom=False) for i in ids],
                cols=3,
                mobile=3,
                tablet=3,
                gap=6,
            )
        if kind not in ("categories", "tag_cloud"):
            raise ValueError("未映射的静态侧栏 " + kind)
        taxonomy = "category" if kind == "categories" else p.get("taxonomy") or "post_tag"
        terms = self.terms.get(taxonomy, {})
        values = []
        for term in terms.values():
            count = sum(
                any(t[0] == taxonomy and t[1] == term["slug"] for t in r.get("taxonomy", []))
                for r in self.posts
            )
            values.append(self.label(term["name"] + (" (" + str(count) + ")" if p.get("count") else ""), 14))
        if self.scope != "structure":
            raise ValueError("文章分类侧栏的归档链接尚未绑定")
        self.source_limit(item["id"], "taxonomy", taxonomy, "source-terms-without-archive-links")
        return self.l.group(values or [self.label("No source terms.", 14)], gap=8)

    def map_image(self, item, p):
        image = self.map_wd_image_or_svg(item, p)
        for field in ("width", "height"):
            dimensions = responsive(p, field)
            if dimensions:
                style(image, **{field: dimensions})
        if p.get("link_to") == "custom" and p.get("link"):
            image["props"].update(link=self.resolve(p["link"]), clickAction="link", linkTarget="self")
        if p.get("align"):
            return self.l.group(
                [image],
                gap=0,
                align={"left": "flex-start", "right": "flex-end", "center": "center"}[p["align"]],
            )
        return image

    def map_text_editor(self, item, p):
        return self.map_wd_text_block(
            item, {**p, "text": p["editor"], "custom_text_color": p.get("text_color")}
        )

    def map_heading(self, item, p):
        tag = p.get("header_size") or "h2"
        node = self.label(
            p["title"],
            responsive(p, "typography_font_size", default="26px"),
            tag=tag if re.fullmatch("h[1-6]", tag) else "",
            align=p.get("align"),
            fg=p.get("title_color"),
            weight=p.get("typography_font_weight") or 700,
        )
        if (p.get("link") or {}).get("url"):
            node = self.l.group([node], gap=0)
            node["props"].update(linkUrl=self.resolve(p["link"]), linkLabel=text(p["title"]))
        return node

    def map_icon(self, item, p):
        selected = p["selected_icon"]
        if selected.get("library") == "svg":
            return self.map_image(item, {**p, "image": selected["value"], "width": p.get("size")})
        name = str(selected["value"]).split()[-1].removeprefix("fa-")
        if name in ("map-marker-alt", "map-marker"):
            self.note(item["id"], f"来源Font Awesome图标 {name} 对应原生 map-pin。")
            name = "map-pin"
        if not re.fullmatch("[a-z0-9-]+", name):
            raise ValueError("未识别的图标 " + name)
        stacked = p.get("view") == "stacked"
        props = {
            "iconName": name,
            "color": color(
                p.get("secondary_color" if stacked else "primary_color"),
                WHITE if stacked else self.primary,
            ),
        }
        if stacked:
            props.update(
                boxShape="circle" if p.get("shape") == "circle" else "rounded",
                boxBg=color(p.get("primary_color"), self.primary),
            )
        if (p.get("link") or {}).get("url"):
            props["link"] = self.resolve(p["link"])
        return style(self.l.node("icon", props), fontSize=responsive(p, "size", default="32px"))

    def map_spacer(self, item, p):
        return style(self.l.node("spacer", {}), height=responsive(p, "space", default="50px"))

    def map_divider(self, item, p):
        node = self.l.node(
            "divider",
            {
                "style": p.get("style") or "solid",
                "weight": dim(p.get("weight")) or "1px",
                "color": color(p.get("color"), self.ink),
                "align": (p.get("align") or "center").removeprefix("align_"),
            },
        )
        return style(
            node,
            width=responsive(p, "width", default="100%"),
            padding=responsive(p, "gap", lambda x: {"top": dim(x), "bottom": dim(x)}),
        )

    def map_progress(self, item, p):
        value = number(p["percent"])
        if not value.is_integer() or not 0 <= value <= 100:
            raise ValueError("进度条要求 0 到 100 的整数百分比")
        return self.l.node(
            "progress",
            {
                "max": 100,
                "value": int(value),
                "label": text(p.get("inner_text") or p.get("title")),
                "showPercent": p.get("display_percentage") != "hide",
                "color": color(p.get("bar_color"), self.primary),
                "trackColor": color(p.get("bar_bg_color"), "#eeeeee"),
            },
        )

    def map_menu_anchor(self, item, p):
        anchor = p["anchor"]
        if not re.fullmatch("[a-zA-Z][a-zA-Z0-9_-]{0,63}", anchor):
            raise ValueError("无效的页内锚点 " + anchor)
        node = self.l.group([], gap=0)
        node["props"]["anchorId"] = anchor
        return node

    map_woodmart_menu_anchor = map_menu_anchor

    def map_wd_counter(self, item, p):
        raw = str(p["value"])
        value = raw.replace(",", "")
        size = {
            "small": "28px",
            "medium": "36px",
            "large": "42px",
            "extra-large": "54px",
        }.get(p.get("size"), "36px")
        return self.l.node(
            "counter",
            {
                "end": float(value),
                "decimals": len(value.partition(".")[2]),
                "thousandsSep": "," in raw,
                "label": text(p.get("label")),
                "fontSize": dim(p.get("value_typography_font_size")) or size,
                "align": p.get("align") or "center",
                "color": color(
                    p.get("color"),
                    WHITE if self.dark or p.get("color_scheme") == "light" else self.ink,
                ),
            },
        )

    def map_wd_table(self, item, p):
        headers = [
            text(cell["heading_cell_text"])
            for cell in p.get("heading_items", [])
            if cell.get("heading_content_type") != "row"
        ]
        rows = []
        for cell in p["body_items"]:
            if cell.get("body_content_type") == "row":
                rows.append([])
                continue
            if not rows:
                rows.append([])
            if cell.get("body_cell_colspan") or cell.get("body_cell_rowspan"):
                raise ValueError("不支持表格合并单元格")
            rows[-1].append(text(cell["body_cell_text"]))
        if not rows or not rows[0] or any(len(row) != len(headers or rows[0]) for row in rows):
            raise ValueError("表格行列数量不一致")
        props = {
            "headers": headers,
            "rows": rows,
            "headerPosition": "top" if headers else "none",
        }
        for key, out in (
            ("heading_background_color", "thBg"),
            ("body_background_color", "tdBg"),
            ("heading_color", "thColor"),
            ("body_color", "tdColor"),
        ):
            if p.get(key):
                props[out] = p[key]
        return self.l.node("table", props)

    def map_wd_menu_price(self, item, p):
        row = [
            self.label(p["title"], 20, weight=600),
            self.label(p["price"], 20, weight=600, fg=self.primary),
        ]
        parts = [self.l.group(row, row=True, justify="space-between")]
        if p.get("description"):
            parts.append(self.label(p["description"], 14))
        return self.l.group(parts, gap=6)

    def map_wd_toggle(self, item, p):
        title = text(p["element_title"])
        variants = {}
        for device, suffix in DEVICES:
            state = p.get("state" + suffix) or "closed"
            if state not in {"static", "opened", "closed"}:
                raise ValueError("未支持的折叠状态 " + state)
            variants.setdefault(state, []).append(device)
        views = []
        for state, devices in variants.items():
            content = [self.element(x) for x in item["elements"]]
            if not content:
                raise ValueError("折叠容器没有正文")
            size = responsive(p, "title_typography_font_size", default="18px")
            if state == "static":
                view = self.l.group([self.label(title, size, weight=600), *content], gap=12)
            else:
                view = self.l.node(
                    "accordion",
                    {
                        "titleSize": size["desktop"],
                        "items": [{"id": "toggle", "title": title, "open": state == "opened"}],
                    },
                    content if len(content) == 1 else [self.l.group(content, gap=12)],
                )
            if len(variants) > 1:
                style(view, hideOn={d: True for d, _ in DEVICES if d not in devices})
            views.append(view)
        return self.l.group(views, gap=0) if len(views) > 1 else views[0]

    def map_wd_tabs(self, item, p):
        tabs = []
        children = []
        for tab in p["tabs"]:
            tabs.append({"id": tab["_id"], "label": text(tab["tab_title"])})
            if tab.get("content_type") == "html_block":
                children.append(self.block(tab["content_html_block"]))
            else:
                children.append(self.map_wd_text_block(item, {"text": tab["content_text"]}))
        panel = self.l.node(
            "tabs",
            {"tabs": tabs, "navStyle": "underline", "activeColor": self.primary},
            children,
        )
        if p.get("title"):
            return self.l.group([self.label(p["title"], 24, tag="h2"), panel])
        return panel

    def map_wd_banner_carousel(self, item, p):
        return self.carousel([self.map_wd_banner(item, {**p, **row}) for row in p["content_repeater"]], p)

    def track_or_grid(self, cards, p, carousel):
        if not cards:
            raise ValueError("来源列表为空")
        if carousel:
            return self.carousel(cards, p)
        return self.l.grid(
            cards,
            int(number(p.get("columns"), 3)),
            int(number(p.get("columns_mobile"), 1)),
            int(number(p.get("columns_tablet"), 2)),
            gap=int(number(p.get("spacing"), 20)),
        )

    def map_wd_testimonials(self, item, p):
        cards = []
        for row in p["items_repeater"]:
            who = [self.label(row["name"], 18, weight=600)]
            if row.get("title"):
                who.append(self.label(row["title"], 14))
            author = [self.l.group(who, gap=3)]
            if (row.get("image") or {}).get("id"):
                author.insert(
                    0,
                    style(
                        self.map_wd_image_or_svg(item, row),
                        width=desk("64px"),
                        customCss="border-radius:50%;overflow:hidden",
                    ),
                )
            cards.append(
                self.l.group(
                    [
                        self.l.group(author, row=True, align="center"),
                        self.label(row["content"]),
                    ],
                    gap=18,
                )
            )
        return self.track_or_grid(cards, p, p.get("layout", "carousel") == "carousel")

    def map_wd_products_brands(self, item, p):
        key = self.options.get("brands_attribute") or "product_brand"
        terms = self.terms[key]
        ids = list(map(str, p.get("ids") or terms))
        order = p.get("orderby") or "name"
        if order == "name":
            ids.sort(key=lambda i: terms[i]["name"].casefold())
        elif order in ("id", "term_id"):
            ids.sort(key=int)
        elif order == "menu_order":
            ids.sort(key=lambda i: int(terms[i]["meta"].get("order", 0)))
        else:
            raise ValueError("品牌目录未支持排序 " + order)
        if p.get("order") == "DESC":
            ids.reverse()
        if p.get("hide_empty") in ("yes", 1, "1"):
            used = {t[1] for r in self.products.values() for t in r["taxonomy"] if t[0] == key}
            ids = [i for i in ids if terms[i]["slug"] in used]
        cards = []
        for i in ids[: int(p.get("number") or 20)]:
            brand = terms[i]
            thumbnail = brand.get("meta", {}).get("thumbnail_id")
            card = (
                self.l.pic(self.asset(thumbnail), brand["name"], fit="contain", zoom=False)
                if thumbnail
                else self.label(brand["name"], 18, weight=600)
            )
            cards.append(card)
        self.report["sourceBindings"].append(
            {
                "source": item["id"],
                "kind": "brands",
                "terms": ids[: len(cards)],
                "status": "pending",
            }
        )
        return self.track_or_grid(cards, p, p.get("style", "carousel") == "carousel")

    def map_wd_search(self, item, p):
        self.note(item["id"], "使用原生站内搜索索引，分类选择与异步热搜未映射。")
        return self.l.node(
            "searchResults",
            {
                "mode": "inline",
                "submitStyle": "icon",
                "borderColor": color(p.get("form_brd_color"), self.primary),
                "placeholder": "Search for products",
            },
        )

    def map_wd_mega_menu(self, item, p):
        if not p.get("nav_menu") or not self.menu_exists(p["nav_menu"]):
            self.source_limit(item["id"], "nav_menu", p.get("nav_menu"), "unbound-menu")
            return self.l.group([self.label(p["title"], 20)] if text(p.get("title")) else [], gap=0)
        key = self.menu_key(p.get("nav_menu"))
        nav = self.menu(
            key,
            self.nav_data(key),
            vertical=True,
            size=dim(p.get("item_typography_font_size")) or "16px",
        )
        if p.get("title"):
            return self.l.group([self.label(p["title"], 20, weight=600), nav])
        return nav

    def map_wd_popup(self, item, p):
        trigger = text(p["text"])
        if not trigger:
            raise ValueError("弹窗缺少触发文案")
        if ("cms_block", str(p["content"])) not in self.lookup:
            self.source_limit(item["id"], "content", p["content"], "missing-popup-content")
            return self.label(trigger, 16)
        block = self.block(p["content"])
        return self.l.node(
            "dialog",
            {
                "trigger": trigger,
                "title": trigger,
                "width": dim(p.get("width")) or "800px",
                "overlay": True,
                "triggerColor": self.primary,
            },
            [block],
        )

    def map_wd_countdown_timer(self, item, p):
        from datetime import datetime

        target = datetime.fromisoformat(p["date"])
        return self.l.node(
            "countdown",
            {
                "targetDate": target.isoformat(),
                "showDays": True,
                "unitStyle": "en" if p.get("labels", "yes") == "yes" else "short-en",
                "numberSize": dim(p.get("time_typography_font_size")) or "24px",
                "numberColor": color(p.get("time_color"), WHITE if self.dark else self.ink),
                "boxRadius": self.l.radius,
            },
        )

    def map_wd_instagram(self, item, p):
        pics = [
            self.l.pic(self.asset(img), img.get("alt") or "Instagram", ratio="1/1") for img in p["images"]
        ]
        self.note(item["id"], "仅保留所选的本地图库，不生成点赞、评论或实时社交数据。")
        carousel = p.get("design") == "slider"
        props = dict(p)
        for _, suffix in DEVICES:
            if p.get("per_row" + suffix):
                props[("slides_per_view" if carousel else "columns") + suffix] = p["per_row" + suffix]
        return self.track_or_grid(pics, props, carousel)

    def map_wd_portfolio(self, item, p):
        records = [r for r in self.records if r["kind"] == "portfolio" and r.get("status") == "publish"]
        if p.get("categories") or p.get("include") or p.get("orderby") not in ("", "date", None):
            raise ValueError("作品集自定义查询尚不能完整映射")
        limit = int(p.get("posts_per_page") or 12)
        cards = []
        for r in records[: limit if limit > 0 else None]:
            image = self.l.pic(self.asset(r["meta"]["_thumbnail_id"]), r["name"])
            cards.append(self.l.group([image, self.label(r["name"], 20, tag="h3")], gap=10))
        self.report["sourceBindings"].append(
            {
                "source": item["id"],
                "kind": "portfolio",
                "binding": "static-snapshot",
                "ids": [r["id"] for r in records[: len(cards)]],
            }
        )
        return self.track_or_grid(cards, p, p.get("layout") == "carousel")

    def map_wd_compare_img(self, item, p):
        first, second = p["first_image"], p["second_image"]
        return self.l.node(
            "compareimage",
            {
                "beforeSrc": self.asset(first),
                "afterSrc": self.asset(second),
                "beforeAlt": first.get("alt") or "Before",
                "afterAlt": second.get("alt") or "After",
                "initialPos": 50,
                "radius": self.l.radius,
            },
        )

    def map_wd_3d_view(self, item, p):
        photos = [
            self.l.pic(
                self.asset(entry),
                entry.get("alt") or str(i + 1),
                fit="contain",
                zoom=False,
            )
            for i, entry in enumerate(p["images"])
        ]
        if len(photos) < 2:
            raise ValueError("多角度展示缺少本地图组")
        self.note(item["id"], "保留来源全部角度，原生滑动逐帧切换，未模拟连续旋转。")
        result = self.carousel(photos, {"slides_per_view": 1, "hide_pagination_control": "yes"})
        result["props"].update(loop=True, autoplay=0)
        return result

    def map_wd_pricing_tables(self, item, p):
        cards = []
        for plan in p["items"]:
            value = plan.get("currency", "") + str(plan["price_value"]) + plan.get("price_suffix", "")
            sections = [
                self.label(plan["name"], 24, tag="h3"),
                self.label(value, 32, weight=700),
            ]
            sections.extend(self.label(line) for line in plan["features_list"].splitlines() if line.strip())
            if plan.get("button_label"):
                button = self.l.button(plan["button_label"], "products")
                sections.append(self.button_destination(item, button, self.resolve(plan.get("link"))))
            cards.append(self.l.group(sections, gap=12, align="center"))
        return self.l.grid(cards, cols=len(cards), mobile=1, tablet=min(len(cards), 2))

    def map_wd_timeline(self, item, p):
        if any(
            e.get("item_type") == "breakpoint"
            or ((e.get("image_primary") or {}).get("id") and (e.get("image_secondary") or {}).get("id"))
            for e in p["items"]
        ):
            pairs = []
            for entry in p["items"]:
                if entry.get("item_type") == "breakpoint":
                    # class-timeline.php 的 breakpoint 分支不显示预置的双图/标题字段。
                    marker = self.label(
                        entry["title"],
                        18,
                        weight=600,
                        fg=contrast(color(entry.get("color_bg"), self.primary)),
                    )
                    pairs.append(
                        self.l.group(
                            [marker], gap=0, align="center", bg=color(entry.get("color_bg"), self.primary)
                        )
                    )
                    continue
                columns = []
                for side in ("primary", "secondary"):
                    content = []
                    image = entry.get("image_" + side) or {}
                    if image.get("id"):
                        content.append(
                            self.l.pic(self.asset(image), text(entry.get("title_" + side)), zoom=False)
                        )
                    if text(entry.get("title_" + side)):
                        content.append(self.label(entry["title_" + side], 20, tag="h3"))
                    copy = entry.get("content" if side == "primary" else "content_secondary")
                    if text(copy):
                        content.append(self.map_wd_text_block(item, {"text": copy}))
                    columns.append(self.l.group(content, gap=12))
                pairs.append(self.l.grid(columns, cols=2, tablet=2, mobile=1, gap=24))
            self.note(item["id"], "时间线双列独立图文逐行保留，连接线及交错动效待核对。")
            return self.l.group(pairs, gap=30)
        rows = []
        for entry in p["items"]:
            images = [
                v for v in [entry.get("image_primary"), entry.get("image_secondary")] if v and v.get("id")
            ]
            doc = text(entry.get("content"))
            title = text(entry.get("title_primary") or entry.get("title_secondary"))
            if not title:
                title, _, doc = doc.partition(" ")
            if entry.get("content_secondary"):
                doc = text(doc + " " + entry["content_secondary"])
            rows.append(
                {
                    "id": entry["_id"],
                    "title": title,
                    "desc": doc,
                    "image": self.asset(images[0]) if images else "",
                }
            )
        return self.l.node("timeline", {"items": rows, "mode": "tree"})
