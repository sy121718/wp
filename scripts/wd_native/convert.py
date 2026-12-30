"""把一个来源目录转换为原生整站主题。用法见 argparse 帮助。"""

import argparse
import json
from copy import deepcopy
from pathlib import Path

from layout import INK, WHITE, Layout, contrast, desk, find, inset, nodes, style
from sections import SourceSections


def load(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def save(path, data):
    scratch = path.with_suffix(".tmp")
    scratch.write_text(json.dumps(data, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
    scratch.replace(path)


class Theme(Layout):
    def __init__(self, source, catalog, seed):
        super().__init__(source, catalog, seed)
        self.source = source
        self.media = {m["url"]: m for m in catalog["media"]}
        self.pack = {k: seed[k] for k in ("format", "settings", "templates", "pages")}
        self.pack.update(
            name=self.brand + " · 演示商店",
            currency=catalog["currency"],
            products=self.products,
            attributes=catalog["attributes"],
        )
        self.replace_seed()
        self.pages = {p["key"]: p for p in self.pack["pages"]}
        self.templates = {t["key"]: t for t in self.pack["templates"]}
        self.sections = SourceSections(source, self)
        self.pack["settings"]["typography"]["heading"].update(fontWeight="600", fontFamily=self.sections.font)

    def replace_seed(self):
        brand = self.source["brand"]
        accent = self.primary if contrast(self.primary) == WHITE else INK
        changes = [
            ("/atelier-shop-chair", self.base),
            ("#715135", accent),
            ("#30261E", INK),
            ("#F9F7F1", WHITE),
            ("#EDE6D8", "#F5F5F6"),
            ("#CBC7C0", "#CACACB"),
            ("家具家居", "商店"),
            ("栖木", brand["name"]),
            ("STILL", brand["latin"]),
            ("看看家具", "浏览商品"),
            ("家具", "商品"),
            ("空间", "选购"),
            ("¥", "$"),
            ("请留下摆放位置、门洞尺寸和想搭配的木色。", "请注明商品名称、规格和咨询内容。"),
            ("可以写下摆放位置、门洞尺寸和想搭配的木色。", "请填写商品名称与咨询内容。"),
            ("木框护角、藤面和五金袋", "外包装、商品和附件"),
            ("浅色橡木椅框与交错藤编的连接细节", self.products[0]["name"]),
            ("试试回弧休闲椅、白蜡木边几", "输入商品名称"),
            ("shopdemo-plan-chair", "wd-plan"),
            ("shopdemo-chair-", "wd-seed-"),
        ]

        def update(value):
            if isinstance(value, list):
                return [update(v) for v in value]
            if isinstance(value, dict):
                return {k: update(v) for k, v in value.items()}
            if not isinstance(value, str):
                return value
            if value.startswith("/storage/atelier/atelier-chair"):
                return self.cover
            for old, new in changes:
                value = value.replace(old, new)
            return value

        for key in ("settings", "pages", "templates"):
            self.pack[key] = update(self.pack[key])

    def page(self, key, title, body):
        if key not in self.pages:
            self.pages[key] = {"key": key, "kind": "archive", "draftPath": self.url(key)}
            self.pack["pages"].append(self.pages[key])
        self.pages[key]["draftDocument"] = {
            "root": body,
            "settings": {
                "layout": {"mode": "full"},
                "base": {"backgroundColor": WHITE},
                "seo": {
                    "title": title[:66] + " · " + self.brand,
                    "description": title[:110] + " · " + self.brand,
                },
            },
        }

    def header_footer(self):
        header = self.templates["header"]["draftDocument"]
        plan = find(header, "productplan")
        plan["props"].update(limit=100, compact=True, text="我的收藏", advanced={"color": desk(INK)})
        cart = find(header, "cartIcon")
        cart["props"].update(color=INK, showCount=False, advanced={"hideOn": {"mobile": True}})
        notice = style(
            self.text(self.source["brand"]["latin"] + "　·　演示商店，暂不发货", 13, fg=WHITE, mobile=12),
            customCss="text-align:center",
        )
        menu = self.nav(
            [
                ("首页", "home"),
                ("商店", "products"),
                ("选购", "guide"),
                ("故事", "articles"),
                ("关于", "about"),
            ],
            True,
        )
        if self.sections.studio:
            notice["props"]["text"] = self.source["brand"]["latin"] + "　·　演示站点"
            menu = self.nav(
                [
                    ("首页", "home"),
                    ("关于", "about"),
                    ("故事", "articles"),
                    ("联系", "contact"),
                    ("商店", "products"),
                ],
                True,
            )
            self.pack["settings"]["mobileToolbar"]["custom"] = [
                {"icon": icon, "label": label, "url": self.url(key)}
                for icon, label, key in [
                    ("compass", "首页", "home"),
                    ("tag", "关于", "about"),
                    ("user", "联系", "contact"),
                    ("shopping-bag", "商店", "products"),
                ]
            ]
        logo = style(
            self.pic(self.sections.asset("logo"), self.brand + " 首页", "home", "54/11", "contain", False),
            width={"desktop": "212px", "tablet": "154px", "mobile": "118px"},
        )
        right = self.group(
            [
                style(
                    self.nav([("账户", "account"), ("搜索", "search")]),
                    hideOn={"mobile": True, "tablet": True},
                ),
                plan,
                cart,
            ],
            row=True,
            justify="flex-end",
        )
        right["props"]["layout"]["flex"].update(wrap=desk("nowrap"), gap={"desktop": "14px", "mobile": "3px"})
        mast = self.grid(
            [menu, self.group([logo], align="center"), right],
            3,
            3,
            gap=0,
            tracks={
                "desktop": "1fr 226px 1fr",
                "tablet": "1fr 166px 1fr",
                "mobile": "minmax(0,1fr) 122px minmax(0,1fr)",
            },
        )
        header["root"] = [
            self.group([notice], bg=INK, align="center", pad=(8, 10, 7, 8)),
            style(
                mast,
                padding={"desktop": inset(18, 28), "tablet": inset(14, 17), "mobile": inset(11, 10)},
                customCss="border-bottom:1px solid #DDD",
            ),
        ]
        mark = style(
            self.pic(self.sections.asset("mark"), self.brand, "home", "1/1", "contain", False),
            width=desk("58px"),
        )
        area = self.grid(
            [
                mark,
                self.nav([("商店", "products"), ("指南", "guide"), ("故事", "articles")]),
                self.nav([("品牌", "about"), ("联系", "contact"), ("帮助", "faq")]),
                self.nav([("配送", "shipping"), ("退换", "returns"), ("订单", "orders")]),
            ],
            4,
            1,
            tablet=2,
        )
        credit = self.group(
            [self.text(self.brand + "　/　演示商店", 14), self.nav([("隐私", "privacy"), ("条款", "terms")])],
            row=True,
            justify="space-between",
        )
        self.templates["footer"]["draftDocument"]["root"] = [
            style(self.section([area, credit], 36), customCss="border-top:1px solid #DDD")
        ]

    def product_detail(self):
        doc = self.templates["product-detail"]["draftDocument"]
        doc["root"][0]["children"][3] = self.group(
            [
                self.text("选购与服务", 24, "h2"),
                self.nav([("查看选购指南", "guide"), ("联系商店", "contact"), ("常见问题", "faq")]),
            ]
        )
        for n in nodes(doc):
            key = n["id"]
            if n["type"] == "core.container":
                style(n, padding=desk(inset(0, 0)), margin=desk(inset(0, 0)), minWidth=desk("0px"))
                adv = n["props"]["advanced"]
                for attr in ["border", "radius"]:
                    adv.pop(attr, None)
                if key == "pd-page":
                    style(
                        n,
                        padding={"desktop": inset(38, 32), "mobile": inset(19, 16)},
                        margin=desk({"left": "auto", "right": "auto"}),
                        maxWidth=desk("1360px"),
                    )
                if key == "pd-buy-col":
                    n["props"]["layout"]["flex"].update(gap=desk("15px"))
                    n["children"] = [c for c in n["children"] if c["id"] != "pd-tax-row"]
                    n["children"].insert(
                        -2,
                        self.node(
                            "productplan",
                            {"mode": "detail", "text": "选择规格并收藏", "currency": "$", "items": []},
                        ),
                    )
                if key == "pd-detail-card":
                    n["children"] = [
                        c for c in n["children"] if c["id"] not in ("pd-specs-title", "pd-specs")
                    ]
                if key == "pd-main-grid":
                    n["props"]["layout"]["grid"].update(columnGap=desk("48px"), rowGap=desk("15px"))
            if key == "pd-title":
                style(
                    n,
                    fontSize={"desktop": "38px", "mobile": "26px"},
                    fontWeight=desk("500"),
                    customCss="overflow-wrap:anywhere",
                )
        for k in ["product-category-archive", "product-brand-archive", "product-tag-archive"]:
            data = find(self.templates[k]["draftDocument"], "productList")["props"]
            data.update(cardSkin=self.card_skin, currency="$", hoverSecondImage=True, quickView=True)
            data["advanced"] = self.listing(home=True)["props"]["advanced"]

    def collections(self):
        products = {p["slug"]: p for p in self.products}
        contents = [
            self.text("搭配合集", 44, "h1"),
            self.text("合集展示商品之间的搭配关系，各件商品单独查看和选购。"),
        ]
        for group in self.groups:
            cards = []
            for slug in group["children"]:
                p = products[slug]
                key = "/products/" + slug
                cards.append(
                    self.group(
                        [
                            self.pic(p["defaultImage"], p["name"], key, "1/1"),
                            self.text(p["name"], 23, "h3"),
                            self.button("查看详情", key),
                        ]
                    )
                )
            if not cards:
                raise ValueError("合集缺少关联商品 " + group["slug"])
            contents.extend([self.title(group["name"]), self.grid(cards, min(3, len(cards)), align="start")])
            self.sections.report.setdefault("groupedProducts", []).append(
                {"sourceId": group["sourceId"], "page": "collections", "children": group["children"]}
            )
        contents.append(self.button("返回全部商品", "products"))
        self.page("collections", "搭配合集", [self.section(contents)])

    def build(self):
        self.header_footer()
        self.product_detail()
        self.page(
            "home",
            self.source["brand"]["name"] + ("主页" if self.sections.studio else "商店"),
            self.sections.home(),
        )
        title = self.text("全部商品", 44, "h1", weight=600)
        if self.groups:
            self.collections()
            title = self.group(
                [title, self.button("查看搭配合集", "collections")], row=True, justify="space-between"
            )
        self.page("products", "全部商品", [self.section([title, self.listing()], 32, bg=self.store_bg)])
        for i, c in enumerate(self.categories):
            self.page(
                "collection-" + str(i + 1),
                c["name"],
                [
                    self.section(
                        [
                            self.nav([("全部商品", "products"), ("选购指南", "guide")]),
                            self.text(c["name"], 42, "h1"),
                            self.listing(i),
                        ],
                        34,
                    )
                ],
            )
        self.page(
            "guide",
            "选购指南",
            [
                self.section(
                    [
                        self.text("按系列选购", 44, "h1"),
                        self.categories_grid(reveal=True),
                        self.nav([("浏览全部", "products"), ("联系商店", "contact")]),
                    ]
                )
            ],
        )
        self.sections.editorial()
        faq = find(self.pages["faq"]["draftDocument"], "faq")["props"]
        faq["items"] = [
            {"id": "question-" + str(i), "open": i == 0, "question": q, "answer": a}
            for i, (q, a) in enumerate(
                [
                    (
                        "如何挑选商品？",
                        "在选购指南里浏览不同系列，或在商店里搜索商品名称。点商品图打开快览，点商品名查看详情。",
                    ),
                    (
                        "如何收藏喜欢的款式？",
                        "在快览中选好规格并加入收藏，再从页眉书签处打开清单。收藏仅保留在本次会话中。",
                    ),
                    ("如何确认商品规格？", "进入商品详情，选择可用规格并核对对应的价格和图片。"),
                    ("演示订单会配送吗？", "本店为本地演示，不收款、不发货。请勿提交真实信息。"),
                ]
            )
        ]
        for area, key in [("product", "products"), ("article", "articles")]:
            self.templates[area + "-archive"]["draftDocument"] = deepcopy(self.pages[key]["draftDocument"])
        self.pack["media"] = list(self.media.values())
        return self.pack, self.sections.report


def main():
    parser = argparse.ArgumentParser(description="将一套 WoodMart 来源数据映射为 go_wp 原生文档")
    parser.add_argument("directory", type=Path)
    work = parser.parse_args().directory
    source = load(work / "source.json")
    catalog = load(work / "catalog.json")
    theme, report = Theme(source, catalog, load(source["seed"])).build()
    save(work / "theme.json", theme)
    save(work / "mapping.json", report)
    print(
        source["slug"],
        "页面",
        len(theme["pages"]),
        "模板",
        len(theme["templates"]),
        "商品",
        len(theme["products"]),
        "媒体",
        len(theme["media"]),
    )


if __name__ == "__main__":
    main()
