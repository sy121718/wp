"""把一个来源目录转换为原生整站主题。用法见 argparse 帮助。"""

import argparse
import json
from copy import deepcopy
from pathlib import Path

from layout import INK, WHITE, Layout, color, contrast, desk, find, inset, nodes, style
from sections import SourceSections
from source_layout import index_source


def load(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def save(path, data):
    scratch = path.with_suffix(".tmp")
    scratch.write_text(json.dumps(data, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
    scratch.replace(path)


class Theme(Layout):
    def __init__(self, source, catalog, seed, *, native_support=False, settings_snapshot=None):
        if native_support and source.get("conversionScope") != "structure":
            raise ValueError("原生配套页选项只用于独立结构候选")
        resolved = index_source(source)
        super().__init__({**source, "options": resolved.options}, catalog)
        if source.get("conversionScope") == "structure" and not native_support:
            seed = {"pages": [], "templates": [], "format": "go-wp-site-theme-v1"}
        self.source = source
        self.media = {m["url"]: m for m in catalog["media"]}
        self.pack = {
            "format": seed["format"],
            "pages": [
                x
                for x in seed["pages"]
                if x["key"]
                in {
                    "cart",
                    "checkout",
                    "login",
                    "register",
                    "forgot",
                    "reset",
                    "account",
                    "orders",
                    "404",
                    "search",
                    "faq",
                    "privacy",
                    "terms",
                    "shipping",
                    "returns",
                }
            ],
            "templates": [x for x in seed["templates"] if x["key"] not in ("header", "footer")],
        }
        for key in ("header", "footer"):
            self.pack["templates"].append({"key": key, "entityType": key, "templateRole": "detail"})
        self.seed_pages = [p["key"] for p in self.pack["pages"]]
        self.pack.update(
            name=self.brand + " · 演示商店",
            currency=catalog["currency"],
            products=self.products,
            attributes=catalog["attributes"],
        )
        if source.get("conversionScope") != "structure" or native_support:
            self.replace_seed()
        self.pages = {p["key"]: p for p in self.pack["pages"]}
        self.templates = {t["key"]: t for t in self.pack["templates"]}
        self.sections = SourceSections(source, self, resolved)
        self.pack["settings"] = deepcopy(settings_snapshot) if settings_snapshot is not None else self.sections.settings()
        self.sections.report["supportPages"] = self.seed_pages
        self.sections.report["supportTemplates"] = [
            k for k in self.templates if k not in ("header", "footer")
        ]
        self.sections.report["additionalPages"] = [
            "guide",
            "products",
            "collection-*",
            "category-*",
            "articles",
            "post-*",
        ]

    def replace_seed(self):
        brand = self.source["brand"]
        accent = self.primary if contrast(self.primary) == WHITE else INK
        changes = [
            ("/atelier-shop-chair/contact", self.base + "/contact-us"),
            ("/atelier-shop-chair/about", self.base + "/about-us"),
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
            (
                "请留下摆放位置、门洞尺寸和想搭配的木色。",
                "请注明商品名称、规格和咨询内容。",
            ),
            (
                "可以写下摆放位置、门洞尺寸和想搭配的木色。",
                "请填写商品名称与咨询内容。",
            ),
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

        for key in ("pages", "templates"):
            self.pack[key] = update(self.pack[key])

    def page(self, key, title, body):
        if key not in self.pages:
            self.pages[key] = {
                "key": key,
                "kind": "home" if key == "home" else "archive",
                "draftPath": self.url(key),
            }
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

    def source_part(self, role):
        """独立生成所选页眉或页脚。重复调用复用同一组节点和媒体，不生成首页。"""
        if role not in ("header", "footer"):
            raise ValueError("未支持的来源区域 " + str(role))
        template = self.templates.get(role)
        if template is None or "draftDocument" in template:
            return template
        body = self.sections.whb() if role == "header" else self.sections.footer()
        if not body:
            if role == "header":
                raise ValueError("来源页眉没有可用行")
            self.pack["templates"].remove(self.templates.pop(role))
            self.pack["settings"].pop("footerTemplateId", None)
            return None
        template.update(
            name=self.brand + " · " + role,
            draftDocument={"settings": {"layout": {"mode": "full"}}, "root": body},
        )
        return template

    def source_documents(self):
        self.source_part("header")
        self.source_part("footer")
        self.page("home", self.sections.home_record["name"], self.sections.home())
        self.pages["home"]["draftDocument"]["settings"]["base"]["backgroundColor"] = color(
            self.sections.bg.get("color")
        )

    def template_targets(self):
        targets = {}
        allowed = {
            "single_product": "product-detail",
            "shop_archive": "product-archive",
            "cart": "cart",
            "my_account_auth": "login",
            "my_account_page": "account",
        }
        resolution = self.sections.resolved.layout_resolution
        self.sections.report["layoutResolution"] = resolution
        for row in self.sections.resolved.template_records:
            meta = row["meta"]
            kind = meta.get("wd_layout_type") or row["kind"]
            target = allowed.get(kind)
            entry = {
                "source": row.get("source"),
                "sourceField": row.get("sourceField"),
                "id": row["id"],
                "layoutType": kind,
                "target": target,
                "status": "pending",
            }
            self.sections.report["templateMappings"].append(entry)
            if self.sections.scope == "structure":
                entry["status"] = "omitted"
                self.sections.report["issues"].append(
                    {
                        "severity": "warning",
                        "source": row.get("source"),
                        "field": row.get("sourceField"),
                        "reason": f"{kind}/{row['id']} 不在首页结构范围，未映射模板。",
                    }
                )
                continue
            if not target:
                raise ValueError(f"来源 {row['id']} 模板类型 {kind} 暂无原生对应槽位")
            if kind in targets:
                raise ValueError(
                    f"来源 {kind} 有多个条件模板，尚未支持将来源条件优先级投放到站点，不能按文件顺序覆盖"
                )
            doc = next(
                x
                for x in self.sections.resolved.documents
                if x["kind"] == row["kind"]
                and x.get("recordId") == row["id"]
                and x["origin"] == row["origin"]
            )
            conditions = doc["conditions"]
            rows = list(conditions.values()) if isinstance(conditions, dict) else conditions
            if (
                len(rows) != 1
                or rows[0].get("condition_comparison") != "include"
                or rows[0].get("condition_type") not in ("all", kind)
                or rows[0].get("condition_query")
            ):
                raise ValueError(f"来源 {row['id']} {kind} 未支持按条件分配模板")
            targets[kind] = (row, entry)
        return targets

    def source_templates(self, targets):
        for kind, (row, entry) in targets.items():
            key = entry["target"]
            body = self.sections.contents(row, "template:" + kind)
            if key in self.templates:
                document = {"settings": {"layout": {"mode": "full"}}, "root": body}
                self.templates[key]["draftDocument"] = document
                self.templates[key]["name"] = self.brand + " · " + kind
                self.sections.report["supportTemplates"].remove(key)
                if kind == "shop_archive":
                    self.page("products", row["name"], deepcopy(body))
                    self.sections.report["additionalPages"].remove("products")
            else:
                self.page(key, row["name"], body)
                self.seed_pages.remove(key)
            entry["status"] = "mapped"

    def structure(self):
        self.pack["media"] = list(self.media.values())
        self.sections.report.update(
            supportPages=[],
            supportTemplates=[],
            additionalPages=[],
            scope="只保留来源首页、页眉和页脚的布局候选。内容模板、站内链接及商品交易尚未验收。",
        )
        return self.pack, self.sections.report

    def product_detail(self):
        doc = self.templates["product-detail"]["draftDocument"]
        doc["root"][0]["children"][3] = self.group(
            [
                self.text("选购与服务", 24, "h2"),
                self.nav(
                    [
                        ("查看选购指南", "guide"),
                        ("联系商店", "contact-us"),
                        ("常见问题", "faq"),
                    ]
                ),
            ]
        )
        for n in nodes(doc):
            key = n["id"]
            if n["type"] == "core.container":
                style(
                    n,
                    padding=desk(inset(0, 0)),
                    margin=desk(inset(0, 0)),
                    minWidth=desk("0px"),
                )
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
                            {
                                "mode": "detail",
                                "text": "选择规格并收藏",
                                "currency": "$",
                                "items": [],
                            },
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
        for k in [
            "product-category-archive",
            "product-brand-archive",
            "product-tag-archive",
        ]:
            data = find(self.templates[k]["draftDocument"], "productList")["props"]
            data.update(
                cardSkin=self.card_skin,
                currency="$",
                hoverSecondImage=True,
                quickView=True,
            )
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
            contents.extend(
                [
                    self.title(group["name"]),
                    self.grid(cards, min(3, len(cards)), align="start"),
                ]
            )
            self.sections.report.setdefault("groupedProducts", []).append(
                {
                    "sourceId": group["sourceId"],
                    "page": "collections",
                    "children": group["children"],
                }
            )
        contents.append(self.button("返回全部商品", "products"))
        self.page("collections", "搭配合集", [self.section(contents)])

    def build(self):
        targets = self.template_targets()
        self.source_documents()
        if self.sections.scope == "structure":
            return self.structure()
        errors = [i for i in self.sections.report["issues"] if i.get("severity") == "error"]
        if errors:
            raise ValueError("来源引用未闭合 " + str(errors[:3]))
        self.sections.support()
        if "single_product" not in targets:
            self.product_detail()
        title = self.text("全部商品", 44, "h1", weight=600)
        if self.groups:
            self.collections()
            title = self.group(
                [title, self.button("查看搭配合集", "collections")],
                row=True,
                justify="space-between",
            )
        self.page(
            "products",
            "全部商品",
            [self.section([title, self.listing()], 32, bg=self.store_bg)],
        )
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
                        self.nav([("浏览全部", "products"), ("联系商店", "contact-us")]),
                    ]
                )
            ],
        )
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
                    (
                        "如何确认商品规格？",
                        "进入商品详情，选择可用规格并核对对应的价格和图片。",
                    ),
                    (
                        "演示订单会配送吗？",
                        "本店为本地演示，不收款、不发货。请勿提交真实信息。",
                    ),
                ]
            )
        ]
        for area, key in [("product", "products"), ("article", "articles")]:
            self.templates[area + "-archive"]["draftDocument"] = deepcopy(self.pages[key]["draftDocument"])
        self.source_templates(targets)
        self.pack["media"] = list(self.media.values())
        return self.pack, self.sections.report


def main():
    parser = argparse.ArgumentParser(description="将一套 WoodMart 来源数据映射为 go_wp 原生文档")
    parser.add_argument("directory", type=Path)
    work = parser.parse_args().directory
    source = load(work / "source.json")
    source.setdefault("fontDirectory", str(work.parents[1] / "fonts"))
    catalog = load(work / "catalog.json")
    theme, report = Theme(
        source,
        catalog,
        None if source.get("conversionScope") == "structure" else load(source["seed"]),
    ).build()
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
