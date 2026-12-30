"""The7 FSE v5 版式适配。静态读取 Gutenberg 注释里的安全属性，所有结构均用原生节点生成。"""

import json
import re
from hashlib import sha256
from itertools import count

BASE = "dt-the7/fse/versions/v5/"
PAGES = {
    "bakery": "手作烘焙",
    "brewery": "精酿工坊",
    "business": "品牌商务",
    "life-coach": "生活顾问",
    "corporate": "企业服务",
    "business-classic": "经典商务",
}


def desk(value):
    return {"desktop": value}


def inset(y, x):
    return {"top": y, "right": x, "bottom": y, "left": x}


def dim(s):
    if not re.fullmatch(r"\d+(?:\.\d+)?(?:px|vh|rem|em)", s):
        raise ValueError(f"非法尺寸 {s}")
    return s


def route(key):
    return "/seven" + ("" if key == "home" else "/" + key)


def page(key, title, root):
    return {
        "key": key,
        "kind": {"home": "home", "missing": "notFound"}.get(key, "archive"),
        "draftPath": route(key),
        "draftDocument": {"root": root, "settings": {"layout": {"mode": "full"}, "seo": {"title": title}}},
    }


def template(key, title, root):
    return {
        "key": key,
        "entityType": key,
        "name": title,
        "templateRole": "detail",
        "draftDocument": {"root": [root], "settings": {"layout": {"mode": "full"}}},
    }


def sample(archive, styles):
    source = archive.read(BASE + "theme.json")
    tokens = json.loads(source)["settings"]
    palette = {p["slug"]: p["color"] for p in tokens["color"]["palette"]}
    fonts = {p["slug"]: p for p in tokens["typography"]["fontSizes"]}
    spaces = {p["slug"]: p["size"] for p in tokens["spacing"]["spacingSizes"]}
    evidence = {
        "source": BASE + "theme.json",
        "sha256": sha256(source).hexdigest(),
        "blocks": {},
        "resolved": {},
        "adaptation": [
            "导航指向原生样式索引和样板页，未迁移站点标志、吸顶插件、社交与搜索。",
            "文章循环改成六份实际皮肤的静态样张，封面用原生几何排版，日期与分类改成版本和字体。",
            "单篇正文替换为字号和色板样张，保留上一篇和下一篇浏览，不含评论、作者和动态查询。",
            "受控布局把流体间距拆成桌面和移动端，色板构图、动效和中文文案为新增。",
        ],
    }

    def blocks(key, path, required):
        raw = archive.read(BASE + path)
        items = [
            (k, json.loads(v or "{}"))
            for k, v in re.findall(r"<!-- wp:([\w-]+)(?: (\{.*?\}))? /?-->", raw.decode())
        ]
        names = [k for k, _ in items]
        if any(k not in names for k in required):
            raise ValueError(f"{path} 源布局发生变化")
        evidence["blocks"][key] = {"source": BASE + path, "sha256": sha256(raw).hexdigest(), "order": names}

        def lookup(kind, index=0):
            return [b for k, b in items if k == kind or b.get("metadata", {}).get("name") == kind][index]

        return lookup

    header = blocks("header", "parts/header.html", ["site-title", "navigation"])
    footer = blocks(
        "footer", "patterns/hidden-footer.php", ["site-title", "navigation", "social-links", "search"]
    )
    index = blocks(
        "index", "patterns/hidden-index.php", ["query", "post-template", "post-featured-image", "post-title"]
    )
    single = blocks("single", "patterns/hidden-single.php", ["post-title", "post-content"])
    missing = blocks("404", "patterns/hidden-404.php", ["heading", "button"])

    def color(slug):
        slug = slug.split("|")[-1]
        value = palette[slug]
        if not re.fullmatch("#[a-fA-F0-9]{6}", value):
            raise ValueError(f"未知颜色 {slug}")
        evidence["resolved"][slug] = value
        return value

    def space(key):
        slug = key.split("|")[-1]
        s = spaces[slug]
        evidence["resolved"][slug] = s
        m = re.fullmatch(r"clamp\((\d+px), [\d.]+px \+ [\d.]+vw, (\d+px)\);?", s)
        return (m[2], m[1]) if m else (dim(s), dim(s))

    def font(slug):
        row = fonts[slug]
        evidence["resolved"][slug] = row["size"]
        return dim(row["size"])

    wide = dim(tokens["layout"]["wideSize"])
    content = dim(single("Post Heading")["layout"]["contentSize"])
    card_gap = space(index("Post Layout")["style"]["spacing"]["blockGap"])[0]
    grid_gap = space(index("post-template")["style"]["spacing"]["blockGap"])
    minimum = dim(index("post-template")["layout"]["minimumColumnWidth"])
    cols = (int(wide[:-2]) + int(grid_gap[0][:-2])) // (int(minimum[:-2]) + int(grid_gap[0][:-2]))
    evidence["resolved"].update(wide=wide, content=content, minColumn=minimum, columns=cols)
    counter = count(1)

    def node(kind, props, children=None, **advanced):
        props["advanced"] = advanced
        return {
            "type": "core." + kind,
            "id": "seven-" + str(next(counter)),
            "props": props,
            "children": children,
        }

    def text(value, fg, size, tag="", weight="500", mobile=None, center=False):
        props = {"text": value, "tag": tag} if tag else {"text": value, "mode": "plaintext", "plainTag": "span"}
        fontsize = desk(size)
        if mobile:
            fontsize.update(mobile=mobile)
        return node(
            "heading" if tag else "text",
            props,
            color=desk(fg),
            fontWeight=desk(weight),
            lineHeight=desk("1.18" if tag else "1.52"),
            fontSize=fontsize,
            margin=desk(inset("0px", "0px")),
            customCss="overflow-wrap:anywhere" + (";text-align:center" if center else ""),
        )

    def group(
        items,
        *,
        bg="",
        gap="0px",
        align="stretch",
        axis="column",
        justify="flex-start",
        tag="div",
        pad=None,
        width=None,
        grid=None,
        link=None,
        **advanced,
    ):
        flex = {"direction": desk(axis), "align": desk(align), "justify": desk(justify), "gap": desk(gap)}
        if axis == "row":
            flex["wrap"] = desk("wrap")
        layout = {"engine": "grid", "grid": grid} if grid else {"engine": "flex", "flex": flex}
        props = {"layout": layout, "tag": tag}
        if link:
            props.update(linkUrl=route(link), linkLabel=PAGES.get(link, "样式索引"))
        advanced.setdefault("width", desk("100%"))
        advanced.update(minWidth=desk("0px"), margin=desk(inset("0px", "0px")))
        advanced.setdefault("padding", desk(inset("0px", "0px")))
        if pad:
            advanced.update(padding={"desktop": inset(pad[0], "32px"), "mobile": inset(pad[1], "20px")})
        if width:
            advanced.update(maxWidth=desk(width), margin=desk({"left": "auto", "right": "auto"}))
        if bg:
            advanced.update(backgroundColor=desk(bg))
        return node("container", props, items, **advanced)

    def grid(n, gap, mobile=1):
        return {
            "columns": {"desktop": n, "tablet": 2, "mobile": mobile},
            "align": desk("stretch"),
            "columnGap": {"desktop": gap[0], "mobile": gap[1]},
            "rowGap": {"desktop": gap[0], "mobile": gap[1]},
        }

    def button(label, key, bg, fg):
        return node(
            "button",
            {"text": label, "action": "internal", "value": route(key), "size": "md"},
            color=desk(fg),
            backgroundColor=desk(bg),
            fontWeight=desk("600"),
            padding=desk(inset("13px", "20px")),
            interaction={"hoverEffect": "shine", "activeEffect": "press"},
        )

    title = index("Blog Title")
    ink = color(header("site-title")["textColor"])
    base = color(header("group")["backgroundColor"])
    dark = color(title["backgroundColor"])
    white = color(title["style"]["elements"]["heading"]["color"]["text"])
    muted = color(title["textColor"])
    bg = color(footer("Footer")["backgroundColor"])

    def brand():
        return group(
            [text("◒  色谱集", ink, font(header("site-title")["fontSize"]), weight="600")],
            width=None,
            link="home",
        )

    def nav():
        nav = header("navigation")
        return node(
            "nav",
            {
                "items": [
                    {"label": "样式索引", "url": route("home")},
                    {"label": "浏览样张", "url": route("bakery")},
                ],
                "orientation": "horizontal",
                "mobileCollapse": False,
                "color": ink,
                "hoverColor": dark,
                "activeColor": dark,
                "fontSize": {"desktop": font(nav["fontSize"]), "mobile": "14px"},
                "gap": {"desktop": space(nav["style"]["spacing"]["blockGap"])[0], "mobile": "14px"},
                "fontWeight": "500",
            },
            width=desk("auto"),
        )

    def bar(pad, minimum):
        logo = brand()
        logo["props"]["advanced"].update(width=desk("auto"), margin=desk(inset("0px", "0px")))
        return group(
            [logo, nav()],
            align="center",
            axis="row",
            justify=header("group", 1)["layout"]["justifyContent"],
            width=wide,
            pad=pad,
            minHeight=desk(minimum),
        )

    templates = [
        template(
            "header",
            "色谱集 · 页眉",
            group(
                [bar(("0px", "0px"), dim(header("group", 1)["style"]["dimensions"]["minHeight"]))],
                tag="header",
                bg=base,
            ),
        ),
        template(
            "footer",
            "色谱集 · 页脚",
            group(
                [bar(space(footer("Footer Content")["style"]["spacing"]["padding"]["top"]), "0px")],
                tag="footer",
                bg=bg,
            ),
        ),
    ]

    def intro(heading, meta, detail=False):
        pad = space(
            (single("group", 1) if detail else index("Title Min Width + Vertical Paddings"))["style"][
                "spacing"
            ]["padding"]["top"]
        )
        bg = color(single("Post Heading")["backgroundColor"]) if detail else dark
        return group(
            [
                group(
                    [
                        text(meta, muted, "14px", center=True),
                        text(heading, white, font(index("heading")["fontSize"]), "h1", "600", "34px", True),
                    ],
                    align="center",
                    gap="14px",
                    width=content if detail else wide,
                    pad=pad,
                )
            ],
            bg=bg,
        )

    cards = []
    pages = []
    keys = list(PAGES)
    for i, (key, name) in enumerate(PAGES.items()):
        src = ("v3" if key == "business-classic" else "v4") + "-fse-" + key
        style = styles[src]
        c = style["colors"]
        t = style["typography"]
        family = t["body"]["fontFamily"].split(",")[0].strip('"')
        en = key.replace("-", " ").title()
        label = f"{i + 1:02d}   /   {en}"

        def tile(value, fg, bg, shape):
            return group(
                [text(value, fg, "54px", "div", "600", "43px", True)],
                bg=bg,
                align="center",
                justify="center",
                minHeight=desk("166px"),
                customCss="border-radius:" + shape,
            )

        art = group(
            [
                tile("Aa", c["background"], c["heading"], "0 100% 0 0" if i % 2 else "100% 100% 0 0"),
                tile(
                    str(i + 1).zfill(2),
                    c["heading"],
                    c["surface"],
                    "0 0 100% 100%" if i % 2 == 0 else "100% 0 0 0",
                ),
            ],
            bg=c["primary"],
            grid=grid(2, ("0px", "0px"), 2),
            padding=desk(inset("32px", "26px")),
        )
        if i >= cols:
            art["props"]["advanced"]["interaction"] = {
                "entrance": "mask-in",
                "entranceDuration": "normal",
                "entranceEasing": "circ-out",
                "entranceDelay": 0.1 * (i % cols),
                "scrollReveal": "reveal",
            }
        cards.append(
            group(
                [
                    art,
                    text(label, c["text"], "14px"),
                    text(
                        name + "  ↗", c["heading"], font(index("post-title")["fontSize"]), "h3", "600", "24px"
                    ),
                    text(family + "   ·   " + c["primary"], c["text"], "15px"),
                ],
                gap=card_gap,
                tag="article",
                link=key,
                interaction={"hoverEffect": "lift", "activeEffect": "press"},
            )
        )
        swatches = []
        for title, role in [
            ("主色", "primary"),
            ("辅助色", "secondary"),
            ("强调色", "accent"),
            ("标题", "heading"),
            ("正文", "text"),
            ("底色", "surface"),
        ]:
            swatches.append(
                group(
                    [
                        group([], bg=c[role], minHeight=desk("111px")),
                        text(title + "  " + c[role], c["heading"], "15px"),
                    ],
                    gap="9px",
                )
            )
        heading = t["heading"].get("fontFamily", "").split(",")[0].strip('"')
        body = group(
            [
                text(en, c["heading"], t["heading"]["fontSize"], "h2", t["heading"]["fontWeight"], "36px"),
                text(
                    "标题  "
                    + (heading or "继承站点")
                    + "   /   "
                    + t["heading"]["fontSize"]
                    + "     ·     正文  "
                    + family
                    + "   /   "
                    + t["body"]["fontSize"],
                    c["text"],
                    "17px",
                ),
                group(swatches, grid=grid(3, ("20px", "15px"), 2)),
                group(
                    [
                        button("←  " + PAGES[keys[i - 1]], keys[i - 1], c["surface"], c["heading"]),
                        button(
                            PAGES[keys[(i + 1) % len(keys)]] + "  →",
                            keys[(i + 1) % len(keys)],
                            c["heading"],
                            c["background"],
                        ),
                    ],
                    axis="row",
                    align="center",
                    gap="12px",
                    justify="space-between",
                ),
            ],
            width=content,
            pad=space(single("Post Content")["style"]["spacing"]["margin"]["top"]),
            gap="32px",
        )
        pages.append(page(key, name, [intro(name, label + "    ·    FSE " + src[:2], True), body]))
    pages.insert(
        0,
        page(
            "home",
            "色谱集 · 样式样板",
            [
                intro("六种品牌色谱", "FSE    /    样式样板    01 — 06"),
                group(
                    cards,
                    grid=grid(cols, grid_gap),
                    width=wide,
                    pad=space(index("Posts")["style"]["spacing"]["padding"]["top"]),
                ),
            ],
        ),
    )
    box = missing("Min Height + Vert Position")["style"]
    pages.append(
        page(
            "missing",
            "未找到页面",
            [
                group(
                    [
                        text("404", dark, "70px", "h1"),
                        text("找不到这一页", ink, "32px", "h2"),
                        button("回到样式索引", "home", dark, white),
                    ],
                    gap="20px",
                    align="center",
                    justify="center",
                    minHeight=desk(dim(box["dimensions"]["minHeight"])),
                    pad=space(box["spacing"]["padding"]["top"]),
                )
            ],
        )
    )
    return {
        "format": "go-wp-site-theme-v1",
        "name": "色谱集 · The7 FSE 样式样板",
        "settings": {**styles["v5-theme"], "headerTemplateId": "header", "footerTemplateId": "footer"},
        "templates": templates,
        "pages": pages,
        "media": [],
        "products": [],
        "attributes": [],
    }, evidence
