"""根据 Elementor 数据生成章节。仅读取白名单字段、文本和本地图片。"""

import base64
import json
import re
from collections import Counter
from html import unescape
from pathlib import Path
from urllib.parse import urlsplit

import motion
from layout import INK, WHITE, color, contrast, desk, inset, nodes, style
from PIL import Image, ImageOps


def clean(value, length=110):
    if not isinstance(value, str):
        return ""
    value = unescape(value).replace("\u200b", "")
    value = re.sub(r"(?is)<(script|style|iframe|svg)\b[^>]*>.*?</\1>", " ", value)
    value = re.sub(r"<[^>]+>|\[[^\]]+\]|https?://\S+", " ", value)
    value = re.sub(r"\s+", " ", value).strip()
    if re.search(
        r"lorem ipsum|consectetur|dolor sit|semper vulputate|quisque gravida|adipiscing|viverra|pellentesque|woodmart|xtemos|wordpress|elementor|instagram|newsletter|@|\{\{|javascript:",
        value,
        re.IGNORECASE,
    ):
        return ""
    return value[:length].rsplit(" ", 1)[0] + "…" if len(value) > length else value


def walk(elements):
    for x in elements:
        yield x
        yield from walk(x.get("elements") or [])


def config(node):
    data = node.get("settings")
    return data if isinstance(data, dict) else {}


def kind(node):
    return node.get("widgetType", "").removeprefix("wd_")


def text_fields(elements):
    values = []
    for n in walk(elements):
        props = config(n)
        for key in ["title", "title_text", "element_title", "text", "editor", "description", "content"]:
            v = clean(props.get(key), 180)
            if v and kind(n) not in ("button", "social_buttons", "marquee") and v not in values:
                values.append(v)
    return values


def entry(data, key):
    if isinstance(data, dict):
        return data.get(key)
    return None


class SourceSections:
    def __init__(self, source, layout):
        self.src = source
        self.l = layout
        self.slug = source["slug"]
        self.report = {
            "slug": self.slug,
            "base": source["base"],
            "sections": [],
            "downgrades": [],
            "references": {},
            "sourceWidgetCounts": {},
            "layoutVersion": 1,
        }
        self.records = sorted(source["records"], key=lambda r: r["origin"] != self.slug)
        self.pages = [r for r in self.records if r["kind"] == "page" and r["meta"].get("_elementor_data")]
        self.files = {
            str(i): Path(v)
            for i, v in source["files"].items()
            if Path(v).suffix.lower() in (".jpg", ".jpeg", ".webp", ".png")
        }
        self.byname = {re.sub(r"^[a-f0-9]{16,}-", "", p.name): i for i, p in self.files.items()}
        self.slides = [r for r in self.records if r["kind"] == "woodmart_slide"]
        self.posts = [r for r in self.records if r["kind"] == "post" and clean(r["name"])]
        self.font = 'Arial, "PingFang SC", "Microsoft YaHei", sans-serif'
        self.product_section = 0
        self.heading = ""
        self.first = True
        self.home_record = self.choose_home()
        self.tree = self.elements(self.home_record)
        style_fonts = Counter(
            v.lower()
            for n in walk(self.tree)
            for k, v in config(n).items()
            if "font_family" in k and isinstance(v, str)
        )
        if style_fonts and re.search(
            "serif|playfair|garamond|cormorant|baskerville|lora|prata|bodoni",
            style_fonts.most_common(1)[0][0],
        ):
            self.font = 'Georgia, "Songti SC", "Noto Serif CJK SC", serif'
        self.report.update(
            homeSource={k: self.home_record.get(k) for k in ("id", "slug", "origin")},
            sourceWidgetCounts=dict(Counter(n["widgetType"] for n in walk(self.tree) if n.get("widgetType"))),
        )
        self.report["sourceWidgetCount"] = sum(self.report["sourceWidgetCounts"].values())

        # 共享商店目录与独立服务首页分离，避免把基础包的家具作为理发、律所、建筑等项目案例。
        self.studio = source["base"] == "base" and (
            self.slug in {"barbershop", "smart-home"}
            or not set(self.report["sourceWidgetCounts"])
            & {"wd_products", "wd_products_tabs", "wd_product_categories"}
        )
        if self.studio:
            self.slides = [r for r in self.slides if r["origin"] == self.slug]
            self.pages = [r for r in self.pages if r["origin"] == self.slug]
            self.posts = [r for r in self.posts if r["origin"] == self.slug]
            self.portfolio = self.images(self.tree)
            for r in self.slides:
                for key in ["_elementor_page_settings", "bg_image_desktop", "image"]:
                    ref = self.image_id(r["meta"].get(key))
                    if ref and ref not in self.portfolio:
                        self.portfolio.append(ref)
            if layout:
                layout.cover = self.asset(self.portfolio[0]) if self.portfolio else self.asset("mark")
                for p in self.tree:
                    values = [v for v in text_fields([p]) if v not in ("Divider", "Read more") and len(v) > 5]
                    if not values or len(self.posts) >= 3:
                        continue
                    ref = next(iter(self.images([p])), next(iter(self.portfolio), ""))
                    self.posts.append(
                        {"name": values[0], "meta": {"_thumbnail_id": ref}, "desc": " · ".join(values[1:4])}
                    )
            self.report["downgrades"].append("服务与作品页仅取当前主题图文，共用示例商品保留在独立商店入口")

    def choose_home(self):
        def rank(r):
            slug = r["slug"].lower()
            home = "home" in slug or "home" in r["name"].lower()
            return (
                self.slug in slug and home,
                home and r["origin"] == self.slug,
                home,
                r["origin"] == self.slug,
                len(r["meta"].get("_elementor_data", "")),
            )

        if not self.pages:
            self.report["downgrades"].append("无 Elementor 首页，使用原始分类与商品组织橱窗")
            return {}
        return max(self.pages, key=rank)

    def elements(self, record):
        data = record.get("meta", {}).get("_elementor_data", [])
        if isinstance(data, str):
            try:
                data = json.loads(data)
            except json.JSONDecodeError as exc:
                self.report["downgrades"].append(f"来源 {record['id']} 无法读取 Elementor 文档，{exc}")
                return []
        return data if isinstance(data, list) else []

    def asset(self, i):
        path = Path(self.src["brand"][i]) if i in ("logo", "mark") else self.files[i]
        file = f"wd-{self.slug}-page-{i}{path.suffix.lower()}"
        url = "/storage/atelier/" + file
        if url not in self.l.media:
            data = path.read_bytes()
            mime = {".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".png": "image/png"}[
                path.suffix.lower()
            ]
            self.l.media[url] = {
                "url": url,
                "fileName": file,
                "mimeType": mime,
                "base64": base64.b64encode(data).decode("ascii"),
            }
            self.report["references"][url] = {"id": i, "source": path.name}
        return url

    def image_id(self, data):
        idx = str(entry(data, "id") or "")
        url = entry(data, "url") or ""
        if isinstance(data, str):
            ids = re.findall(r'"id";(?:s:\d+:"|i:)(\d+)', data)
            idx = ids[0] if ids else data
            urls = re.findall(r'https?://[^"\s]+', data)
            url = urls[0] if urls else ""
        filename = Path(urlsplit(url).path).name if isinstance(url, str) else ""
        idx = self.byname.get(filename, idx)
        if idx in self.files and not re.search(
            r"logo|favicon|payment|placeholder|social-icon|flag-|sprite|[-_]author|[-_]avatar|color-slider",
            self.files[idx].name,
            re.IGNORECASE,
        ):
            return idx
        return None

    def images(self, elements):
        ids = []
        for n in walk(elements):
            props = config(n)
            for key in [
                "background_image",
                "image",
                "bg_image",
                "poster",
                "image_overlay",
                "image_desktop",
                "gallery",
                "images",
                "ids",
                "content_repeater",
                "background_slideshow_gallery",
            ]:
                data = props.get(key)
                for item in data if isinstance(data, list) else [data]:
                    idx = self.image_id(entry(item, "image") or item)
                    if idx and idx not in ids:
                        ids.append(idx)
        return ids

    def title(self, value, fg=INK, large=False):
        if self.first:
            self.first = False
            return self.l.text(value, 64 if large else 48, "h1", fg, 34, 600)
        if large:
            return self.l.text(value, 53, "h2", fg, 31, 600)
        return self.l.title(value, fg)

    def overlay(self, idx, align):
        # 按 cover 裁剪分别对桌面和手机文案区域取样。浅底优先深字，复杂背景为文字区加渐变。
        samples = []
        with Image.open(self.files[idx]) as im:
            picture = ImageOps.exif_transpose(im).convert("RGBA").convert("RGB")
            for w, h in [(144, 54), (39, 41)]:
                img = ImageOps.fit(picture, (w, h)).convert("L")
                left = 0 if w < h or align != "right" else w // 2
                right = w if w < h or align == "right" else w // 2
                crop = img.crop((left, h // 3, right, h))
                samples.extend(list(crop.getdata()))
        samples.sort()
        dark_text = samples[len(samples) // 2] >= 149
        edge = samples[len(samples) // 9] if dark_text else samples[-len(samples) // 9]
        if dark_text:
            tint = "255,255,255"
            strength = 0.56 if edge < 110 else 0.28 if edge < 165 else 0.12
        else:
            tint = "0,0,0"
            strength = 0.7 if edge > 155 else 0.49 if edge > 95 else 0.3
        mask = (
            f"linear-gradient(0deg,rgba({tint},{strength}) 0%,rgba({tint},{strength}) 39%,rgba({tint},0) 94%)"
        )
        self.report.setdefault("heroReadability", []).append(
            {"source": idx, "foreground": INK if dark_text else WHITE, "overlay": mask}
        )
        return (INK if dark_text else WHITE), mask

    def hero(self, title, idx, sub="", label="", bg=None, align="left", full=True):
        l = self.l
        image = self.asset(idx) if idx else l.cover
        title = title or self.src["brand"]["latin"]
        if full and idx:
            fg, mask = self.overlay(idx, align)
        else:
            fg = contrast(bg or WHITE)
        copy = []
        if label:
            copy.append(l.text(label, 15, fg=fg, weight=600))
        copy.append(self.title(title, fg, True))
        if sub and len(sub) < 160:
            copy.append(l.text(sub, 17, fg=fg))
        cta = l.button("查看系列", l.link_for(title), fg == WHITE)
        if full:
            style(
                cta,
                backgroundColor=desk(WHITE if fg == WHITE else INK),
                color=desk(INK if fg == WHITE else WHITE),
            )
        copy.append(cta)
        info = style(l.group(copy, 20, align="flex-start"), maxWidth=desk("650px"))
        if full:
            if idx and self.slug == "keyboards":
                # 手机上键帽占据标题区域，保留主图的上半部分，给文字留出高对比度的衬底。
                style(
                    info,
                    backgroundColor={"mobile": "rgba(255,255,255,0.9)" if fg == INK else "rgba(0,0,0,0.78)"},
                    padding={"mobile": inset(15, 16)},
                )
                for n in copy:
                    if n["type"] == "core.text" and n["props"]["text"] == sub:
                        style(n, hideOn={"mobile": True})
            panel = l.group(
                [info],
                pad=(58, 65, 36, 23),
                bg=bg or INK,
                justify="flex-end",
                align="flex-end" if align == "right" else "flex-start",
            )
            if idx:
                panel["props"]["styleEx"] = {"overlay": mask}
            panel["props"]["visual"] = {
                "bgType": desk("image"),
                "bgImage": desk(image),
                "bgSize": "cover",
                "bgPosition": "center",
                "bgRepeat": "no-repeat",
            }
            return style(panel, minHeight={"desktop": "535px", "tablet": "445px", "mobile": "410px"})
        visual = l.pic(image, title, l.link_for(title), "4/3")
        body = l.group([info], pad=(45, 44, 23, 19))
        return l.group(
            [l.grid([visual, body] if align == "right" else [body, visual], gap=0)], bg=bg or WHITE
        )

    def wide_banner(self, idx, title, description):
        # 超宽图通常一侧留给文案。分开图、文，手机改为上下排列，避免只剩背景或截掉主角。
        l = self.l
        with Image.open(self.files[idx]) as im:
            swatch = im.convert("RGBA").convert("RGB").resize((16, 10))
            tones = [swatch.getpixel((x, y)) for x in [0, 1] for y in [2, 4, 6, 8]]
        rgb = tuple(sum(channel) // len(channel) for channel in zip(*tones))
        bg = "#{:02x}{:02x}{:02x}".format(*rgb)
        fg = contrast(bg)
        words = [self.title(title, fg, True)]
        if description:
            words.append(l.text(description, 17, fg=fg))
        button = l.button("查看系列", l.link_for(title), fg == WHITE)
        style(
            button,
            backgroundColor=desk(WHITE if fg == WHITE else INK),
            color=desk(INK if fg == WHITE else WHITE),
        )
        words.append(button)
        body = l.group(words, gap=18, pad=(44, 48, 24, 20), align="flex-start", justify="center")
        image = l.pic(self.asset(idx), title, l.link_for(title), "3/2", zoom=False)
        pos = "100% 50%" if self.slug == "pets" else "85% 50%"
        image["props"]["objectPosition"] = pos
        self.report.setdefault("heroReadability", []).append(
            {"source": idx, "foreground": fg, "background": bg, "objectPosition": pos}
        )
        return l.group([l.grid([body, image], gap=0, tracks=desk("0.92fr 1.08fr"))], bg=bg)

    def slide(self, record):
        tree = self.elements(record)
        meta = record["meta"]
        # 旧版本的 image 可能留有已替换图片。页面设置中的 wd_image 优先。
        idx = next(
            (
                i
                for key in ["_elementor_page_settings", "bg_image_desktop", "image", "bg_image_mobile"]
                if (i := self.image_id(meta.get(key)))
            ),
            None,
        )
        inline = self.images(tree)
        background = bool(idx)
        if not idx:
            for i in inline:
                with Image.open(self.files[i]) as im:
                    if im.width >= 360 and im.height >= 180:
                        idx = i
                        break
        copy = text_fields(tree)
        labels = []
        for n in walk(tree):
            p = config(n)
            if kind(n) not in ("title", "heading", "text_block", "text-editor"):
                continue
            value = clean(p.get("title") or p.get("text") or p.get("editor"))
            size = entry(p.get("title_typography_font_size") or p.get("typography_font_size"), "size")
            if value:
                labels.append(
                    (
                        float(size)
                        if re.fullmatch(r"\d+(?:\.\d+)?", str(size))
                        else 30
                        if kind(n) in ("title", "heading")
                        else 16,
                        value,
                    )
                )
        largest = max((v for v, _ in labels), default=0)
        title = " ".join(v for size, v in labels if size == largest and size >= 22)
        if not title:
            title = next((v for _, v in labels if len(v) < 60 and len(v) > 5), self.src["brand"]["latin"])
        sub = next((v for v in copy if v not in title and 24 < len(v) < 145), "")
        if self.slug == "vegetables" and copy:
            title = copy[0].replace("Frash", "Fresh").replace("Own Backed", "Own Baked")
            sub = ""
        if self.slug == "pets":
            # 这一套把最后一个名词做成独立图形，恢复完整的商品类型。
            names = {
                "dogs": "Food for Large Breed Dogs",
                "cats": "Grooming Accessories for Cats",
                "rodents": "Food and Treats for Rodents",
            }
            for k, v in names.items():
                if any("-" + k + "-" in self.files[i].name for i in inline):
                    title = v
        if not idx:
            self.report["downgrades"].append("幻灯片 " + record["id"] + " 无可用静态图，改用商品封面")
        self.report.setdefault("slides", []).append(
            {"id": record["id"], "title": title, "image": idx, "origin": record["origin"]}
        )
        if idx:
            with Image.open(self.files[idx]) as im:
                ratio = im.width / im.height
            if ratio >= 2.75 and meta.get("horizontal_align") != "right":
                return self.wide_banner(idx, title, sub)
            if ratio < 1.55 or not background:
                background = False
        return self.hero(
            title,
            idx,
            sub,
            bg=color(meta.get("bg_color"), WHITE),
            align=meta.get("horizontal_align"),
            full=background,
        )

    def slider(self, props):
        handle = props.get("slider")
        slides = [s for s in self.slides if any(handle in item for item in s["taxonomy"])]
        if not slides:
            slides = [s for s in self.slides if self.slug in s["slug"]]
        return self.l.slider([self.slide(r) for r in slides[:5]]) if slides else None

    def banners(self, items, top):
        l = self.l
        slides = []
        for i, p in enumerate(items):
            idx = self.image_id(p.get("image"))
            if not idx:
                continue
            title = clean(p.get("title")) or clean(p.get("subtitle")) or self.src["brand"]["latin"]
            if top:
                slides.append(self.hero(title, idx, clean(p.get("content")), clean(p.get("subtitle"))))
            else:
                img = motion.image(l.pic(self.asset(idx), title, l.link_for(title), "3/2"), i)
                slides.append(
                    l.group([img, l.text(title, 24, "h3"), l.nav([("查看系列", l.link_for(title))])])
                )
        if not slides:
            return None
        if top:
            return l.slider(slides)
        return l.grid(slides, min(3, len(slides)), gap=24, align="start")

    def products(self, props, title):
        l = self.l
        parent = title or self.heading
        target = l.category(parent)
        if target is None and self.product_section and l.categories:
            target = (self.product_section - 1) % len(l.categories)
        self.product_section += 1
        count = entry(props.get("slides_per_view"), "size") or props.get("columns")
        columns = min(5, max(2, round(float(count)))) if str(count).replace(".", "").isdigit() else l.cols
        carousel = props.get("layout") == "carousel"
        child = l.listing(target, True, carousel, columns, columns * 2)
        if not parent and target is not None:
            parent = l.categories[target]["name"]
        if not parent:
            parent = "精选商品"
        if re.search("recently viewed", parent, re.IGNORECASE):
            parent = l.categories[target]["name"] if target is not None else "精选商品"
            self.report["downgrades"].append("访客历史改为静态精选")
        if not self.heading or title:
            head = l.group(
                [self.title(parent), l.button("查看全部", l.link_for(parent), True)],
                row=True,
                justify="space-between",
            )
            return l.group([head, child], 22)
        return child

    def tabs(self, props):
        l = self.l
        labels = [
            clean(x.get("title") or x.get("tab_title"), 30)
            for x in (props.get("tabs") or props.get("tabs_items") or [])
        ]
        if not labels:
            labels = [c["name"] for c in l.categories[:4]]
        panels = []
        tabs = []
        seen = set()
        for i, label in enumerate(labels[:5]):
            target = l.category(label)
            if self.slug == "pets":
                target = l.category(
                    {"For Dogs": "Fresh & Prepared Meals", "For Cats": "Litter Boxes"}.get(label, label)
                )
            if target is None and label.lower() not in ("all", "all products") and l.categories:
                target = next((j for j in range(len(l.categories)) if j not in seen), None)
            if target in seen:
                continue
            seen.add(target)
            text = l.categories[target]["name"] if target is not None else "全部商品"
            panels.append(l.listing(target, True))
            tabs.append({"id": "tab-" + str(i), "label": text[:30]})
        if len(tabs) < 2:
            return l.listing(home=True)
        return l.node(
            "tabs",
            {
                "tabs": tabs,
                "navStyle": "underline",
                "activeColor": l.primary,
                "inactiveColor": INK,
                "panelBg": WHITE,
                "panelPadding": "0px",
                "panelRadius": "0px",
            },
            panels,
        )

    def block(self, section, i):
        l = self.l
        elements = [section]
        widgets = [n for n in walk(elements) if n.get("widgetType")]
        types = [kind(n) for n in widgets]
        settings = config(section)
        bg = color(settings.get("background_color"), None)
        fg = contrast(bg) if bg else INK
        headings = [
            clean(config(n).get("title") or config(n).get("element_title"))
            for n in widgets
            if kind(n) in ("title", "heading", "products", "products_tabs", "tabs")
        ]
        heading = next((h for h in headings if h), "")
        images = self.images(elements)
        copy = text_fields(elements)
        body = []
        fallbacks = []
        top = self.first or i < 2
        next_heading = ""
        slider = next((n for n in widgets if kind(n) == "slider"), None)
        if slider:
            result = self.slider(config(slider))
            if result:
                body.append(result)
            else:
                fallbacks.append("轮播无可匹配幻灯片")
        banners = [config(n) for n in widgets if kind(n) == "banner"]
        for n in widgets:
            if kind(n) == "banner_carousel":
                banners.extend(config(n).get("content_repeater") or [])
        if banners:
            result = self.banners(banners[:6], top and not body)
            if result:
                body.append(result)
        if self.studio and "menu_price" in types:
            if heading:
                body.append(self.title(heading, fg))
            for item in widgets:
                if kind(item) != "menu_price":
                    continue
                props = config(item)
                label = clean(props.get("title"))
                price = clean(props.get("price"))
                desc = clean(props.get("description"), 160)
                if not label:
                    continue
                row = [l.text(label, 23, "h3", fg)]
                if price:
                    row.append(l.text(price, 21, fg=fg, weight=600))
                body.append(l.group(row, row=True, justify="space-between"))
                if desc:
                    body.append(l.text(desc, 16, fg=fg))
        elif self.studio and set(types) & {
            "products",
            "products_tabs",
            "product_categories",
            "products_widget",
        }:
            fallbacks.append("共享商店移至导航末项")
        elif self.studio and set(types) & {"contact_form_7", "open_street_map"}:
            body.append(
                l.group(
                    [self.title(heading or "联系我们", fg), l.button("联系咨询", "contact")],
                    align="flex-start",
                )
            )
            fallbacks.append("站外地图与表单改用站内联系入口")
        elif self.studio and self.slug == "barbershop" and i == 0 and self.portfolio:
            body.append(self.hero(heading, self.portfolio[0]))
        elif self.studio and self.slug == "barbershop" and i == 1 and not widgets:
            fallbacks.append("场景图与上一段标题合并")
        elif top and heading and images and "images_gallery" in types and "marquee" in types and not body:
            body.append(l.slider([self.hero(heading, idx, full=False) for idx in images[:3]]))
            fallbacks.append("首屏图集改为可切换轮播")
        elif "product_categories" in types:
            if top and heading and images and not body:
                if self.slug == "edc" and (feature := self.byname.get("edc-bp-bag.jpg")):
                    # 来源橙色地形图是装饰底纹，与同套背包产品图并排展示。
                    words = l.group(
                        [self.title(heading, INK, True), l.button("查看背包", l.link_for("Bags"))],
                        align="flex-start",
                        justify="center",
                        pad=(40, 40, 23, 19),
                    )
                    words["props"]["visual"] = {
                        "bgType": desk("image"),
                        "bgImage": desk(self.asset(images[0])),
                        "bgSize": "cover",
                        "bgPosition": "center",
                        "bgRepeat": "no-repeat",
                    }
                    product = l.pic(self.asset(feature), "随身背包", l.link_for("Bags"), "4/3")
                    body.append(l.grid([words, product], gap=0, align="stretch"))
                else:
                    body.append(self.hero(heading, images[0]))
            elif heading:
                body.append(self.title(heading, fg))
            body.append(l.categories_grid(8, not top))
        elif "products_tabs" in types or "tabs" in types:
            if heading:
                body.append(self.title(heading, fg))
            body.append(self.tabs(config(next(n for n in widgets if kind(n) in ("products_tabs", "tabs")))))
            fallbacks.append("原站标签按本地可售品类映射")
        elif "products" in types:
            body.append(self.products(config(next(n for n in widgets if kind(n) == "products")), heading))
            if "image_hotspot" in types and images:
                body.append(self.lens(images[0], heading))
        elif "marquee" in types:
            m = config(next(n for n in widgets if kind(n) == "marquee"))
            words = [clean(c.get("text"), 80) for c in m.get("marquee_contents") or []]
            words = (
                [w for w in words if w]
                or ([] if self.studio else [c["name"] for c in l.categories])
                or [self.src["brand"]["latin"]]
            )
            loop = [l.text(w, 20, fg=fg, weight=600) for w in words[:8]]
            body.append(
                l.node("marquee", {"speed": 22, "pauseOnHover": True, "edgeFade": True, "gap": "52px"}, loop)
            )
        elif "blog" in types or "portfolio" in types:
            body.extend([self.title(heading or "品牌故事", fg), self.stories()])
        elif "image_hotspot" in types and images:
            body.append(l.grid([self.lens(idx, heading) for idx in images[:4]], min(2, len(images))))
            fallbacks.append("商品热点改为局部放大")
        elif "mailchimp" in types or "instagram" in types:
            body.append(self.community(images))
            fallbacks.append("外部订阅或社交组件改为站内联系及图集")
        elif "infobox_carousel" in types and not body:
            items = (
                config(next(n for n in widgets if kind(n) == "infobox_carousel")).get("content_repeater")
                or []
            )
            titles = [clean(x.get("title")) for x in items if clean(x.get("title"))]
            if titles:
                body.append(
                    l.grid(
                        [l.text(t, 16, fg=fg, weight=600) for t in titles[:4]],
                        min(4, len(titles)),
                        mobile=min(2, len(titles)),
                    )
                )
        elif not body and images:
            body.extend(self.feature(section, heading, images, copy, fg, top))
        elif not body and copy:
            value = heading or copy[0]
            if self.first and len(copy) > 1:
                body.append(
                    l.grid(
                        [
                            self.title(value, fg, True),
                            l.group(
                                [l.text(copy[1], 18, fg=fg), l.button("浏览商品", "products")],
                                align="flex-start",
                            ),
                        ],
                        tracks=desk("1.5fr 1fr"),
                        gap=40,
                    )
                )
            else:
                next_heading = value
                parts = [self.title(value, fg)]
                if "button" in types:
                    parts.append(l.button("查看全部", l.link_for(value), True))
                body.append(l.group(parts, row=True, justify="space-between"))
        if not body:
            fallbacks.append("无可用本地内容，保留来源索引")
        if "video" in types:
            fallbacks.append("视频仅保留静态图文")
        self.heading = next_heading
        pad = 12 if "marquee" in types else 18 if next_heading else 32
        result = l.section(body, pad=pad, bg=bg) if body else None
        if result and top and (slider or banners) and len(body) == 1:
            result = body[0]
        self.report["sections"].append(
            {
                "index": i,
                "sourceId": section.get("id"),
                "widgets": types,
                "title": heading,
                "background": bg,
                "media": images,
                "native": dict(Counter(n["type"] for n in nodes({"root": [result]}))) if result else {},
                "downgrades": fallbacks,
            }
        )
        return result

    def lens(self, idx, title):
        return self.l.node(
            "imagelens",
            {
                "src": self.asset(idx),
                "alt": title or "查看细节",
                "zoom": 210,
                "hint": "移动或轻触，放大查看细节",
            },
        )

    def feature(self, section, heading, images, copy, fg, top):
        l = self.l
        title = heading or (copy[0] if copy else self.src["brand"]["latin"])
        if top:
            sub = next((v for v in copy if v != title), "")
            return [self.hero(title, images[0], sub, full=config(section).get("flex_direction") != "row")]
        pieces = []
        if heading:
            pieces.append(self.title(heading, fg))
        cards = []
        for i, idx in enumerate(images[:6]):
            group = next(
                (child for child in section.get("elements") or [] if idx in self.images([child])), section
            )
            titles = [clean(config(n).get("title")) for n in walk([group]) if clean(config(n).get("title"))]
            label = next((v for v in titles if v != heading), "")
            src = self.asset(idx)
            image = motion.image(l.pic(src, label or title, l.link_for(label), "4/3"), i, tilt=i % 2 == 0)
            card = [image]
            if label:
                card.append(l.text(label, 24, "h3", fg))
            cards.append(l.group(card))
        if len(cards) > 1:
            pieces.append(l.grid(cards, min(3, len(cards)), align="start"))
        else:
            description = next((v for v in copy if v != title and len(v) > 16), "")
            words = [
                l.text(description or title, 20, fg=fg),
                l.button("查看系列", l.link_for(title), fg == WHITE),
            ]
            pieces.append(l.grid([cards[0], l.group(words, align="flex-start")], gap=40))
        return pieces

    def community(self, images):
        l = self.l
        words = l.group(
            [
                l.title("保持联系"),
                l.text("想进一步了解系列、规格或搭配？欢迎把喜欢的商品名称和问题告诉我们。"),
                l.button("联系商店", "contact"),
            ],
            align="flex-start",
            gap=20,
        )
        urls = [self.asset(i) for i in images[:6]] or [self.l.cover]
        gallery = [motion.drift(l.pic(url, self.l.brand, "articles", "1/1"), j) for j, url in enumerate(urls)]
        return l.grid([words, l.grid(gallery, min(len(gallery), 3), min(len(gallery), 3), gap=10)], gap=36)

    def stories(self):
        l = self.l
        rows = []
        for i, p in enumerate(self.posts[:3]):
            idx = self.image_id(p["meta"].get("_thumbnail_id"))
            title = clean(p["name"])
            key = "story" if not i else "story-" + str(i + 1)
            image = (
                self.asset(idx)
                if idx
                else l.cover
                if self.studio
                else self.l.products[i % len(self.l.products)]["defaultImage"]
            )
            rows.append(
                l.group(
                    [
                        motion.image(l.pic(image, title, key, "4/3"), i),
                        l.text(title, 22, "h3"),
                        l.nav([("阅读故事", key)]),
                    ]
                )
            )
        if self.studio and not rows:
            return l.pic(l.cover, l.brand, "about", "16/9")
        return l.grid(rows, len(rows), align="start") if rows else l.categories_grid(4, True)

    def home(self):
        l = self.l
        result = []
        for i, section in enumerate(self.tree):
            node = self.block(section, i)
            if node:
                result.append(node)
        if self.first:
            result.insert(0, l.section([self.hero(self.src["brand"]["latin"], None, full=False)]))
        if self.studio:
            for n in nodes({"root": result}):
                props = n["props"]
                if n["type"] == "core.button" and (
                    props.get("value") == l.url("products") or "/collection-" in props.get("value", "")
                ):
                    props.update(value=l.url("about"), text="了解更多")
                if n["type"] == "core.image" and props.get("link") == l.url("products"):
                    props["link"] = l.url("articles")
            return result
        if not any(n["type"] == "core.productList" for n in nodes({"root": result})):
            result.append(l.section([l.title("精选商品"), l.listing(home=True)]))
        return result

    def editorial(self):
        l = self.l
        about = next((r for r in self.pages if "about" in r["slug"]), {})
        parts = self.elements(about)
        imgs = self.images(parts)
        copy = text_fields(parts)
        intro = next(
            (s for s in copy if len(s) > 35),
            l.brand + "　/　" + " · ".join(c["name"] for c in l.categories[:5]),
        )
        if self.studio:
            imgs = imgs or self.portfolio[:4]
            intro = next((t for t in text_fields(self.tree) if len(t) > 16), l.brand)
        cover = self.asset(imgs[0]) if imgs else l.cover
        l.page(
            "about",
            "关于品牌",
            [
                l.section(
                    [
                        l.text(l.brand, 48, "h1"),
                        l.grid(
                            [
                                l.pic(cover, l.brand, "", "4/3"),
                                l.group(
                                    [l.text(intro, 20), l.button("联系商店", "contact")], align="flex-start"
                                ),
                            ]
                        ),
                        self.community(imgs[1:]),
                    ]
                )
            ],
        )
        l.page(
            "articles",
            "系列故事",
            [l.section([l.text("系列故事", 44, "h1"), self.stories(), l.button("按系列浏览", "guide")])],
        )
        for i, r in enumerate(self.posts[:3] or [{}]):
            idx = self.image_id(r.get("meta", {}).get("_thumbnail_id"))
            image = (
                self.asset(idx)
                if idx
                else l.cover
                if self.studio
                else l.products[i % len(l.products)]["defaultImage"]
            )
            title = clean(r.get("name")) or l.brand
            texts = [s for s in text_fields(self.elements(r)) if len(s) > 35][:4]
            desc = clean(r.get("desc"), 480)
            if not texts:
                texts = [desc or intro]
            l.page(
                "story" if not i else "story-" + str(i + 1),
                title,
                [
                    l.section(
                        [
                            l.text(title, 45, "h1"),
                            l.pic(image, title, "", "16/9"),
                            *[l.text(s, 18) for s in texts],
                            l.button("浏览商品", "products"),
                        ]
                    )
                ],
            )
