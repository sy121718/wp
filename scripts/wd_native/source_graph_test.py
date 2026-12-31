"""隔离来源夹具：验证真实选择、活动闭包、条件及导入重写，不触数据库或网络。"""

import json
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase

from lxml import etree
from source_graph import index_source, layout_resolution
from source_scan import scan_sources

WP = "http://wordpress.org/export/1.2/"
CONTENT = "http://purl.org/rss/1.0/modules/content/"


def record(
    kind, key, name, nodes=None, meta=None, taxonomy=None, status="publish", date="2026-01-01 00:00:00"
):
    values = dict(meta or {})
    if nodes is not None:
        values["_elementor_data"] = json.dumps(nodes)
    return {
        "kind": kind,
        "id": str(key),
        "name": name,
        "meta": values,
        "taxonomy": taxonomy or [],
        "status": status,
        "date": date,
    }


def node(key, kind, settings=None):
    return {"id": key, "elType": "widget", "widgetType": kind, "settings": settings or {}, "elements": []}


def xml(path, rows, terms=()):
    channel = etree.SubElement(etree.Element("rss"), "channel")
    for key, name, slug in terms:
        term = etree.SubElement(channel, "{" + WP + "}term")
        for k, v in [
            ("term_id", key),
            ("term_name", name),
            ("term_slug", slug),
            ("term_taxonomy", "nav_menu"),
        ]:
            etree.SubElement(term, "{" + WP + "}" + k).text = str(v)
    for row in rows:
        e = etree.SubElement(channel, "item")
        etree.SubElement(e, "title").text = row["name"]
        for key, value in [
            ("post_type", row["kind"]),
            ("post_id", row["id"]),
            ("post_name", row["name"].lower().replace(" ", "-")),
            ("status", row["status"]),
            ("post_date", row["date"]),
            ("menu_order", "2"),
        ]:
            etree.SubElement(e, "{" + WP + "}" + key).text = value
        for kind, slug, name in row["taxonomy"]:
            etree.SubElement(e, "category", domain=kind, nicename=slug).text = name
        for key, value in row["meta"].items():
            m = etree.SubElement(e, "{" + WP + "}postmeta")
            etree.SubElement(m, "{" + WP + "}meta_key").text = key
            etree.SubElement(m, "{" + WP + "}meta_value").text = value
    path.write_bytes(etree.tostring(channel.getparent()))


class SourceGraphTest(TestCase):
    def test_missing_popup_content_is_precise_structure_limitation_not_generic_reference(self):
        with TemporaryDirectory() as d:
            source = self.fixture(
                Path(d), home_nodes=[node("popup", "wd_popup", {"text": "Source", "content": "1570"})]
            )
            resolved = index_source(source)
            issue = next(x for x in resolved.issues if x.get("code") == "missing-popup-content")
            self.assertEqual(issue["severity"], "error")
            self.assertEqual(issue["widgetType"], "wd_popup")
            self.assertEqual(issue["nodeID"], "popup")
            self.assertEqual(issue["targetID"], "1570")
            self.assertTrue(issue["field"].endswith(".settings.content"))

    def test_wxr_dedicated_post_taxonomies_and_modified_date_are_preserved(self):
        with TemporaryDirectory() as d:
            source = self.fixture(Path(d))
            path = Path(d) / "sample/content-elementor.xml"
            tree = etree.parse(str(path))
            channel = tree.find("channel")
            for element, fields in (
                (
                    "category",
                    {
                        "term_id": "45",
                        "category_nicename": "journal",
                        "cat_name": "Journal",
                        "category_parent": "",
                    },
                ),
                ("tag", {"term_id": "46", "tag_slug": "design", "tag_name": "Design"}),
            ):
                row = etree.SubElement(channel, "{" + WP + "}" + element)
                for key, value in fields.items():
                    etree.SubElement(row, "{" + WP + "}" + key).text = value
            etree.SubElement(channel.find("item"), "{" + WP + "}post_modified").text = "2026-02-03 00:00:00"
            path.write_bytes(etree.tostring(tree))
            resolved = index_source(source)
            self.assertEqual(resolved.terms["category"]["45"]["name"], "Journal")
            self.assertEqual(resolved.terms["post_tag"]["46"]["slug"], "design")
            self.assertEqual(resolved.home["postModified"], "2026-02-03 00:00:00")

    def fixture(
        self, root, home_nodes=None, footer_mode="html_block", header_nodes=None, extra=(), widgets=None
    ):
        for name in ["sample_base", "sample"]:
            (root / name).mkdir()
        base_rows = [
            record("page", 18, "Home base", []),
            record(
                "nav_menu_item",
                30,
                "Home",
                meta={"_menu_item_object_id": "18", "_menu_item_object": "page"},
                taxonomy=[["nav_menu", "main-navigation", "Main navigation"]],
            ),
        ]
        xml(
            root / "sample_base/content-elementor.xml", base_rows, [(1, "Main navigation", "main-navigation")]
        )
        rows = [
            record(
                "page",
                10,
                "Home sample",
                home_nodes or [node("t", "wd_title")],
                {"_woodmart_whb_header": "none"},
            ),
            record("cms_block", 42, "Footer", [node("f", "wd_text_block")]),
            record("cms_block", 99, "Unused", [node("unused", "private-library-widget")]),
            *extra,
        ]
        xml(root / "sample/content-elementor.xml", rows)
        options = {
            "default_header": "h2",
            "disable_footer": "1",
            "footer_content_type": footer_mode,
            "footer_html_block": "42",
        }
        (root / "sample/options-elementor.json").write_text(json.dumps(options))
        for key in ["h1", "h2"]:
            (root / f"sample/header-{key}-elementor.json").write_text(
                json.dumps(
                    {"id": key, "structure": {"id": "root", "type": "root", "content": header_nodes or []}}
                )
            )
        if widgets is not None:
            (root / "sample/widgets-elementor.json").write_text(json.dumps(widgets))
        return {"slug": "sample", "base": "sample_base", "data": str(root), "options": options}

    def test_default_header_home_and_inventory_are_distinct(self):
        with TemporaryDirectory() as d:
            result = index_source(self.fixture(Path(d)))
            self.assertEqual(result.header["id"], "h2")
            self.assertEqual(result.home["id"], "10")
            self.assertNotIn("private-library-widget", result.requirements["widgets"])
            library = next(x for x in result.documents if x.get("recordId") == "99")
            self.assertEqual(library["activity"], "library")
            self.assertEqual(result.menus["main-navigation"][0]["meta"]["_menu_item_object_id"], "10")
            self.assertEqual(result.aliases[0]["originalObject"][0]["id"], "18")

    def test_page_override_does_not_replace_home_header(self):
        with TemporaryDirectory() as d:
            src = self.fixture(
                Path(d), extra=[record("page", 11, "Contact", [], {"_woodmart_whb_header": "h1"})]
            )
            result = index_source(src)
            self.assertEqual(result.header["id"], "h2")
            self.assertEqual(set(result.requirements["headers"]), {"h1", "h2"})

    def test_footer_hidden_and_widget_reference(self):
        for mode in ["hidden", "widgets"]:
            with self.subTest(mode=mode), TemporaryDirectory() as d:
                src = self.fixture(
                    Path(d),
                    footer_mode=mode,
                    widgets={"footer-1": {"widgets": {"woodmart-html-block-14": {"id": 42}}}},
                )
                if mode == "hidden":
                    src["options"]["disable_footer"] = "0"
                    (Path(d) / "sample/options-elementor.json").write_text(json.dumps(src["options"]))
                r = index_source(src)
                self.assertIsNone(r.footer)
                self.assertEqual(r.footer_mode, mode)
                if mode == "widgets":
                    self.assertEqual(r.footer_widgets[0]["type"], "woodmart-html-block")
                    self.assertIn("wd_text_block", r.requirements["widgets"])

    def test_sidebar_aliases_and_empty_widget_export(self):
        with TemporaryDirectory() as d:
            src = self.fixture(
                Path(d),
                home_nodes=[node("s", "wd_sidebar", {"sidebar_name": "sidebar-shop"})],
                widgets={"sidebar-shop": {"widgets": {"text-2": {"text": "source"}}}},
            )
            r = index_source(src)
            self.assertEqual(r.sidebars["sidebar-shop"][0]["id"], "text-2")
            self.assertIn("sidebar:text", r.requirements["widgets"])
            (Path(d) / "sample/widgets-elementor.json").write_text("[]")
            self.assertEqual(index_source(src).sidebars, {})

    def test_menu_fallback_keeps_requested_and_resolved(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            src = self.fixture(
                root,
                header_nodes=[
                    {
                        "id": "b",
                        "type": "burger",
                        "params": {
                            "menu_id": {"value": "mobile-categories"},
                            "categories_menu": {"value": True},
                        },
                    }
                ],
            )
            base_rows = [
                record(
                    "nav_menu_item",
                    30,
                    "Home",
                    meta={"_menu_item_object_id": "18"},
                    taxonomy=[["nav_menu", "main-navigation", "Main navigation"]],
                ),
                record(
                    "nav_menu_item", 31, "Chair", taxonomy=[["nav_menu", "all-categories", "All categories"]]
                ),
            ]
            xml(
                root / "sample_base/content-elementor.xml",
                base_rows,
                [(1, "Main navigation", "main-navigation"), (2, "All categories", "all-categories")],
            )
            r = index_source(src)
            header = next(d for d in r.documents if d["kind"] == "header" and d["active"])
            menus = header["nodes"][0]["children"][0]["resolvedMenus"]
            self.assertEqual(menus, {"primary": "main-navigation", "secondary": "all-categories"})
            edge = next(x for x in r.references if x.get("requested") == "mobile-categories")
            self.assertIn("name ASC", edge["reason"])

    def test_hidden_header_row_does_not_activate_missing_reference(self):
        with TemporaryDirectory() as d:
            n = {
                "id": "r",
                "type": "row",
                "params": {"hide_desktop": {"value": True}, "hide_mobile": {"value": True}},
                "content": [{"id": "x", "type": "HTMLBlock", "params": {"block_id": {"value": "404"}}}],
            }
            r = index_source(self.fixture(Path(d), header_nodes=[n]))
            self.assertFalse(any("404" in i["reason"] for i in r.issues))

    def test_conditions_are_separate_from_home_not_duplicated_errors(self):
        with TemporaryDirectory() as d:
            cond = json.dumps([{"condition_comparison": "include", "condition_type": "all"}])
            layouts = [
                record(
                    "woodmart_layout",
                    70,
                    "Global",
                    [node("g", "wd_single_product_title")],
                    {"wd_layout_type": "single_product", "wd_layout_conditions": cond},
                ),
                record(
                    "woodmart_layout",
                    71,
                    "Library",
                    [node("z", "unselected")],
                    {"wd_layout_type": "single_product", "wd_layout_conditions": "a:0:{}"},
                ),
            ]
            r = index_source(self.fixture(Path(d), extra=layouts))
            doc = next(x for x in r.documents if x.get("recordId") == "70")
            self.assertEqual((doc["activity"], doc["scope"]), ("globalConditional", "template"))
            self.assertNotIn("unselected", r.requirements["widgets"])
            self.assertFalse(any("重复" in i["reason"] for i in r.issues))

    def test_scan_uses_arbitrary_slug_without_importing_widget_mapping(self):
        with TemporaryDirectory() as d:
            self.fixture(Path(d))
            out = scan_sources(Path(d), {"sample": {"base": "sample_base", "type": "version"}})
            self.assertEqual(len(out["themes"]), 1)
            self.assertTrue(out["themes"][0]["sourceHashes"])
            self.assertTrue(
                all("sourceField" in n for doc in out["themes"][0]["documents"] for n in doc["nodes"])
            )

    def test_source_entity_priority_exclusion_and_tie_are_explicit(self):
        rows = []
        docs = []

        def add(key, date, conditions):
            r = {"origin": "a", "kind": "woodmart_layout", "id": key, "postDate": date, "order": 0}
            rows.append(r)
            docs.append(
                {
                    "key": "a:woodmart_layout:" + key,
                    "kind": "woodmart_layout",
                    "activity": "globalConditional",
                    "layoutType": "single_product",
                    "conditions": conditions,
                }
            )

        add("1", "2025-01-01", [{"condition_type": "all", "condition_comparison": "include"}])
        add(
            "2",
            "2026-01-01",
            [{"condition_type": "product", "condition_query": "10", "condition_comparison": "include"}],
        )
        rows.append({"origin": "a", "kind": "product", "id": "10", "taxonomy": []})
        self.assertEqual(layout_resolution(docs, rows, {})["entities"][0]["selected"], "a:woodmart_layout:2")
        docs[1]["conditions"].append(
            {"condition_type": "product", "condition_query": "10", "condition_comparison": "exclude"}
        )
        self.assertEqual(layout_resolution(docs, rows, {})["entities"][0]["selected"], "a:woodmart_layout:1")
        docs[1]["conditions"] = [{"condition_type": "all", "condition_comparison": "include"}]
        rows[1]["postDate"] = "2025-01-01"
        self.assertEqual(layout_resolution(docs, rows, {})["entities"][0]["status"], "unknown")

    def test_missing_page_override_retains_valid_default(self):
        with TemporaryDirectory() as d:
            src = self.fixture(
                Path(d), extra=[record("page", 11, "Contact", [], {"_woodmart_whb_header": "missing"})]
            )
            result = index_source(src)
            self.assertEqual(result.page_headers["sample:11"], "h2")
            self.assertTrue(
                any(i["severity"] == "warning" and "覆盖WHB不存在" in i["reason"] for i in result.issues)
            )

    def test_import_home_automatically_attaches_unique_menu_home_block(self):
        with TemporaryDirectory() as d:
            src = self.fixture(
                Path(d),
                extra=[record("cms_block", 80, "Menu home", [node("m", "menu-content")])],
                header_nodes=[{"id": "m", "type": "mainmenu", "params": {}}],
            )
            r = index_source(src)
            self.assertEqual(r.menus["main-navigation"][0]["meta"]["_menu_item_block"], "80")
            self.assertIn("menu-content", r.requirements["widgets"])

    def test_hyphen_font_family_does_not_become_style_or_weight(self):
        with TemporaryDirectory() as d:
            src = self.fixture(Path(d))
            src["options"]["text-font"] = [
                {"font-family": "Albert Sans", "font-style": "", "font-weight": "400"}
            ]
            (Path(d) / "sample/options-elementor.json").write_text(json.dumps(src["options"]))
            req = index_source(src).requirements["fonts"][0]
            self.assertEqual(req["styles"], ["normal"])
            self.assertEqual(req["weights"], ["400"])
