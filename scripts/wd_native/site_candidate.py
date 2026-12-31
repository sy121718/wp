"""组合源结构与原生配套页，不执行 full 转换，不授予源结构或业务绑定验收。"""

import re
from collections import defaultdict
from copy import deepcopy

from convert import Theme
from source_layout import text


def _identity(record):
    return {k: record.get(k) for k in ("origin", "kind", "id", "slug", "source", "sourceField")}


def _initial(source, catalog, layout, seed):
    """复用原生配套页工厂，不构造或重新覆盖已经映射的源首页。"""
    source, catalog, layout, seed = map(deepcopy, (source, catalog, layout, seed))
    if layout.get("format") != "go-wp-site-theme-v1" or seed.get("format") != layout["format"]:
        raise ValueError("站点候选输入不是原生主题格式")
    if not any(p.get("key") == "home" and p.get("draftDocument") for p in layout.get("pages", [])):
        raise ValueError("源结构候选缺少首页，不能用原生配套页冒充")
    source["conversionScope"] = "structure"
    t = Theme(source, catalog, seed, native_support=True, settings_snapshot=layout.get("settings", {}))
    t.media = {m["url"]: m for m in [*catalog["media"], *layout.get("media", [])]}
    t.pack["name"] = t.brand + " · 源结构与原生配套页候选"
    t.pack["templates"] = [p for p in t.pack["templates"] if p["key"] not in ("header", "footer")]
    t.pack["pages"].extend(layout["pages"])
    t.pack["templates"].extend(layout.get("templates", []))
    t.pack["settings"] = layout.get("settings", {})
    if layout.get("fontLicenses"):
        t.pack["fontLicenses"] = layout["fontLicenses"]
    for kind in ("pages", "templates"):
        keys = [p["key"] for p in t.pack[kind]]
        if len(keys) != len(set(keys)):
            raise ValueError("站点候选重复文档键 " + kind)
    t.pages = {p["key"]: p for p in t.pack["pages"]}
    t.templates = {p["key"]: p for p in t.pack["templates"]}
    return t


def _copy_source_page(t, record, key):
    """每页独立候选，失败的半棵树和媒体不会污染其它文档。"""
    trial = deepcopy(t)
    if record.get("meta", {}).get("_elementor_data"):
        body = trial.sections.contents(record, "candidate-page:" + key)
    elif text(record.get("desc")):
        if re.search(r"\[[A-Za-z_][^\]]*\]", record["desc"]):
            raise ValueError("来源正文含未执行的短代码")
        body = [trial.sections.map_wd_text_block({"id": record["id"]}, {"text": record["desc"]})]
    else:
        raise ValueError("来源页面没有可映射正文")
    if not body:
        raise ValueError("来源页面映射后为空")
    trial.page(key, record["name"], body)
    return trial


def build_site_candidate(source, catalog, layout, seed):
    """返回新 pack/report，不修改调用方对象，不写产物、不联网或执行访客操作。"""
    t = _initial(source, catalog, layout, seed)
    report = {
        "format": "wd-site-candidate-v1",
        "slug": source["slug"],
        "scope": "source-structure-with-native-support",
        "fullSourceFidelity": False,
        "technicalPassed": False,
        "structurePassed": False,
        "bindingsPassed": False,
        "validation": "not-run",
        "sourcePages": [],
        "sourceArticles": [],
        "nativeSupportPages": [],
        "omittedSourceTemplates": [],
        "unresolved": [],
        "limitations": [
            "源首页与页眉页脚沿用结构候选；配套页不是原版页面。",
            "未执行原生导入、业务绑定或视觉保真验收。",
        ],
    }
    # 这里只补运行所需的原生模板，来源条件模板保留到单独报告，不能当作已还原。
    if "product-detail" in t.templates:
        t.product_detail()
    t.page(
        "products",
        "全部商品",
        [t.section([t.text("全部商品", 44, "h1", weight=600), t.listing()], 32, bg=t.store_bg)],
    )
    for i, category in enumerate(t.categories):
        t.page(
            "collection-" + str(i + 1),
            category["name"],
            [t.section([t.text(category["name"], 42, "h1"), t.listing(i)], 34)],
        )
    if t.groups:
        t.collections()
    t.page(
        "guide",
        "选购指南",
        [t.section([t.text("按系列选购", 44, "h1"), t.categories_grid(), t.nav([("浏览全部", "products")])])],
    )
    for category in t.sections.terms.get("product_cat", {}).values():
        if t.category(category["name"]) is None:
            t.page(
                t.sections.route_key("category-" + category["slug"]),
                category["name"],
                [
                    t.section(
                        [
                            t.text(category["name"], 36, "h1"),
                            t.text("No products were found in this category."),
                        ]
                    )
                ],
            )
    candidates = defaultdict(list)
    for record in t.sections.records:
        if record["kind"] == "page" and record is not t.sections.home_record:
            candidates[record["slug"]].append(record)
    for key, records in sorted(candidates.items()):
        status = {"key": key, "sources": [_identity(r) for r in records], "status": "omitted"}
        try:
            if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_-]*", key or ""):
                raise ValueError("来源页面slug不符合原生键规则")
            if key in ("home", "products", "guide", "collections", "articles") or key.startswith(
                ("collection-", "category-", "post-")
            ):
                raise ValueError("来源路径与配套页保留键冲突，需明确路由映射")
            if len(records) != 1:
                raise ValueError("来源同slug有多个页面，不能按文件顺序覆盖")
            record = records[0]
            if record.get("status") != "publish":
                raise ValueError("来源页面不是已发布状态")
            header = t.sections.resolved.page_headers.get(record["origin"] + ":" + str(record["id"]))
            if header and header != t.sections.header["id"]:
                raise ValueError("来源内页使用不同页眉，投放规则未映射 " + header)
            t = _copy_source_page(t, record, key)
            status["status"] = "mapped-candidate"
            if key in t.seed_pages:
                t.seed_pages.remove(key)
        except (ValueError, KeyError, TypeError, IndexError, OSError) as exc:
            status["reason"] = str(exc)
        report["sourcePages"].append(status)
    cards = []
    articles = defaultdict(list)
    for record in t.sections.posts:
        key = "post-" + str(record["id"])
        entry = {"key": key, "source": _identity(record), "status": "omitted"}
        try:
            if record.get("status") != "publish":
                raise ValueError("来源文章不是已发布状态")
            if key in t.pages:
                raise ValueError("来源文章编号重复")
            trial = _copy_source_page(t, record, key)
            children = [trial.text(record["name"], 22, "h3")]
            if record.get("meta", {}).get("_thumbnail_id"):
                image = trial.sections.asset(record["meta"]["_thumbnail_id"])
                children.insert(0, trial.pic(image, record["name"], key, "4/3"))
            children.append(trial.button("Read more", key))
            card = trial.group(children, gap=12)
            t = trial
            cards.append(card)
            for domain, slug, _ in record.get("taxonomy", []):
                if domain == "category":
                    articles[slug].append(card)
            entry["status"] = "mapped-candidate"
        except (ValueError, KeyError, TypeError, IndexError, OSError) as exc:
            entry["reason"] = str(exc)
        report["sourceArticles"].append(entry)
    t.page(
        "articles",
        "Blog",
        [
            t.section(
                [
                    t.text("Blog", 40, "h1"),
                    t.grid(cards, 3) if cards else t.text("No source articles available."),
                ]
            )
        ],
    )
    for category in t.sections.terms.get("category", {}).values():
        rows = articles.get(category["slug"], [])
        t.page(
            t.sections.route_key("article-category-" + category["slug"]),
            category["name"],
            [
                t.section(
                    [
                        t.text(category["name"], 36, "h1"),
                        t.grid(deepcopy(rows), 3) if rows else t.text("No source articles available."),
                    ]
                )
            ],
        )
    for area, key in (("product", "products"), ("article", "articles")):
        if area + "-archive" in t.templates:
            t.templates[area + "-archive"]["draftDocument"] = deepcopy(t.pages[key]["draftDocument"])
    for record in t.sections.resolved.template_records:
        report["omittedSourceTemplates"].append(
            {
                "source": _identity(record),
                "reason": "此候选使用原生业务配套模板，来源条件模板未在本阶段迁移。",
            }
        )
    report["nativeSupportPages"] = sorted(
        set(t.seed_pages)
        | {"products", "guide", "articles"}
        | {k for k in t.pages if k.startswith(("collection-", "category-", "article-category-"))}
    )
    report["unresolved"] = [
        x
        for group in (report["sourcePages"], report["sourceArticles"])
        for x in group
        if x["status"] == "omitted"
    ]
    report["mapping"] = t.sections.report
    t.pack["media"] = list(t.media.values())
    aliases = {a["sourcePath"]: a["targetPath"] for a in t.sections.report.get("routeAliases", [])}
    if aliases:

        def remap(value):
            if isinstance(value, list):
                return [remap(x) for x in value]
            if isinstance(value, dict):
                return {k: remap(v) for k, v in value.items()}
            if isinstance(value, str):
                path = re.split(r"[?#]", value, 1)[0]
                if path in aliases:
                    return aliases[path] + value[len(path) :]
            return value

        t.pack = remap(t.pack)
    return t.pack, report
