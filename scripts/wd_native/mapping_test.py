"""原生映射只验证来源语义与组件属性；不会替代真实导入、浏览器或交易验收。"""

import json
from unittest import TestCase
from unittest.mock import patch

from branding import BRANDS, brand_for
from capabilities import WIDGET_TYPES, assess_component, capability_manifest
from convert import Theme
from layout import nodes
from layout_test import layout
from sections import SourceSections
from source_graph import ResolvedSource, normalize


def widget(kind, props=None, key="n1", children=None):
    return {
        "id": key,
        "elType": "widget",
        "widgetType": kind,
        "settings": props or {},
        "elements": children or [],
    }


def record(key, kind, items):
    return {
        "id": key,
        "kind": kind,
        "origin": "sample",
        "name": "Home sample",
        "slug": "home-sample",
        "meta": {"_elementor_data": json.dumps(items)},
    }


def fixture():
    home = record(
        "11",
        "page",
        [
            widget(
                "heading",
                {"title": "Example", "typography_font_size_mobile": {"size": 19}},
            )
        ],
    )
    header = {
        "id": "whb",
        "structure": {
            "type": "root",
            "id": "root",
            "content": [
                {
                    "type": "row",
                    "id": "general",
                    "params": {"height": {"value": 66}, "hide_mobile": {"value": True}},
                    "content": [
                        {
                            "type": "column",
                            "id": "left",
                            "content": [
                                {
                                    "type": "text",
                                    "id": "headline",
                                    "params": {"content": {"value": "About us"}},
                                }
                            ],
                        }
                    ],
                }
            ],
        },
    }
    options = {
        k: [
            {
                "font-family": "Sample",
                "font-size": 16,
                "font-weight": "400",
                "color": "#123456",
            }
        ]
        for k in ("navigation-font", "primary-font", "text-font")
    }
    options.update({"primary-color": {"idle": "#112233"}})
    docs = [
        {
            "active": True,
            "kind": "page",
            "recordId": "11",
            "role": "home",
            "nodes": normalize(json.loads(home["meta"]["_elementor_data"])),
        }
    ]
    return ResolvedSource(header, home, None, {}, {}, {}, options, [home], "hidden", documents=docs)


def adapter():
    source = fixture()
    result = SourceSections({"slug": "sample", "base": "sample_base"}, layout(), source)
    result.l.pages = {}
    result.asset = lambda ref: "/storage/example.jpg"
    return result


class MappingTests(TestCase):
    def test_registry_is_serializable_and_unknowns_are_not_fallbacks(self):
        manifest = capability_manifest()
        json.dumps(manifest)
        manifest["widgets"]["wd_products"]["native"].clear()
        self.assertEqual(WIDGET_TYPES["wd_products"]["native"], ["core.productList"])
        for domain, name, p, key in (
            ("layout", "container", {"container_type": "grid"}, "container_type"),
            ("widget", "image", {"__dynamic__": {"image": "external"}}, "__dynamic__"),
            ("widget", "wd_products", {"post_type": "related"}, "post_type"),
            ("widget", "wd_products", {"taxonomies": [3, 5]}, "taxonomies"),
            ("header", "HTMLBlock", {}, "block_id"),
        ):
            status = assess_component(domain, name, p)
            self.assertEqual(status["status"], "blocked")
            self.assertIn(key, status["blockingFields"])
        self.assertEqual(assess_component("widget", "new-widget", {})["status"], "blocked")
        self.assertEqual(
            assess_component("widget", "wd_checkout_payment_methods", {})["status"],
            "blocked",
        )
        self.assertEqual(
            assess_component("widget", "wd_wc_hook", {"hook": "custom"})["status"],
            "blocked",
        )

    def test_candidate_emits_only_source_roots_without_seed(self):
        resolved = fixture()
        sale = record("13", "woodmart_layout", [widget("wd_checkout_payment_methods")])
        sale["meta"]["wd_layout_type"] = "checkout_form"
        resolved.template_records = [sale]
        resolved.page_headers = {"sample:11": "whb", "sample:12": "different"}
        src = {
            "slug": "sample",
            "base": "sample_base",
            "brand": {"name": "示例", "color": "#113355", "latin": "DEMO"},
            "conversionScope": "structure",
        }
        catalog = {
            "categories": [],
            "media": [],
            "products": [{"name": "sample", "defaultImage": "/storage/example.jpg"}],
            "attributes": [],
            "currency": "USD",
        }
        with (
            patch("convert.index_source", return_value=resolved),
            patch.object(SourceSections, "fonts", return_value=[]),
        ):
            converter = Theme(src, catalog, None)
            with patch.object(SourceSections, "home", side_effect=AssertionError("获取页眉不应构造首页")):
                selected = converter.source_part("header")
                self.assertIs(selected, converter.source_part("header"))
                self.assertIsNone(converter.source_part("footer"))
                self.assertIsNone(converter.source_part("footer"))
            self.assertFalse(converter.pack["pages"])
            theme, report = converter.build()
        self.assertEqual(report["pageHeaderMappings"][1]["status"], "unmapped")
        self.assertTrue(any(issue.get("field") == "_woodmart_whb_header" for issue in report["issues"]))
        self.assertEqual([a["key"] for a in theme["templates"]], ["header"])
        self.assertNotIn("footerTemplateId", theme["settings"])
        self.assertEqual([a["key"] for a in theme["pages"]], ["home"])
        self.assertEqual(report["templateMappings"][0]["status"], "omitted")
        self.assertEqual(report["supportPages"], [])
        self.assertEqual(report["sections"][0]["source"], "n1")
        field = next(x for x in report["fieldMappings"] if x["nodeID"] == "n1")
        self.assertEqual(field["sourceField"], "_elementor_data[0]")
        self.assertIn("typography_font_size_mobile", field["fields"])
        self.assertNotIn("showQuantity", json.dumps(theme))

    def test_responsive_elementor_standard_widgets(self):
        a = adapter()
        source = widget(
            "heading",
            {
                "title": "Large title",
                "typography_font_size_mobile": {"unit": "px", "size": 24},
                "_margin_tablet": {"top": 14},
                "hide_mobile": "hidden-mobile",
            },
        )
        header = a.element(source)["props"]
        self.assertEqual(header["advanced"]["fontSize"], {"desktop": "26px", "mobile": "24px"})
        self.assertEqual(header["advanced"]["margin"], {"tablet": {"top": "14px"}})
        self.assertEqual(header["advanced"]["hideOn"], {"mobile": True})
        self.assertEqual(
            a.element(widget("spacer", {"space_tablet": {"size": 40}}))["props"]["advanced"]["height"],
            {"desktop": "50px", "tablet": "40px"},
        )
        self.assertEqual(
            a.element(widget("menu-anchor", {"anchor": "Section2"}))["props"]["anchorId"],
            "Section2",
        )
        body = a.element(widget("text-editor", {"editor": "<script>danger()</script><p>Hello</p>"}))
        self.assertIn("Hello", json.dumps(body))
        self.assertNotIn("danger()", json.dumps(body))
        self.assertEqual(
            a.element(
                widget(
                    "image",
                    {"image": {"id": "2"}, "width_mobile": {"size": 40, "unit": "%"}},
                )
            )["props"]["advanced"]["width"],
            {"mobile": "40%"},
        )

    def test_static_desktop_toggle_uses_closed_mobile_default(self):
        a = adapter()
        child = widget("wd_counter", {"value": "1,207.4", "label": "count"}, "count")
        root = a.element(
            widget(
                "wd_toggle",
                {"element_title": "Total", "state": "static", "state_tablet": "static"},
                children=[child],
            )
        )
        first, last = root["children"]
        self.assertEqual(first["props"]["advanced"]["hideOn"], {"mobile": True})
        self.assertEqual(last["type"], "core.accordion")
        self.assertFalse(last["props"]["items"][0]["open"])
        children = list(nodes(root))
        self.assertEqual(len({x["id"] for x in children}), len(children))
        counters = [x["props"] for x in children if x["type"] == "core.counter"]
        self.assertEqual(len(counters), 2)
        self.assertEqual(
            (counters[0]["end"], counters[0]["decimals"], counters[0]["thousandsSep"]),
            (1207.4, 1, True),
        )

    def test_sidebar_cms_cycle_is_blocked(self):
        a = adapter()
        a.resolved.sidebars = {
            "sidebar-a": [
                {
                    "id": "w1",
                    "type": "woodmart-html-block",
                    "settings": {"id": "40"},
                    "sourceField": "wp.widget",
                    "sidebar": "sidebar-a",
                }
            ]
        }
        body = widget("wd_sidebar", {"sidebar_name": "sidebar-a"})
        a.lookup["cms_block", "40"] = record("40", "cms_block", [body])
        with self.assertRaisesRegex(ValueError, "嵌套区块循环"):
            a.element(body)
        self.assertEqual(a.block_stack, [])
        self.assertEqual(a.context, "home")
        a.lookup["cms_block", "40"] = record(
            "40", "cms_block", [widget("heading", {"title": "Source heading"})]
        )
        self.assertIn("Source heading", json.dumps(a.element(body)))

    def test_table_rows_are_kept_and_irregular_content_blocked(self):
        a = adapter()
        source = {
            "heading_items": [
                {"heading_content_type": "row"},
                {"heading_cell_text": "Name"},
                {"heading_cell_text": "Size"},
            ],
            "body_items": [
                {"body_content_type": "row"},
                {"body_cell_text": "A"},
                {"body_cell_text": "10"},
            ],
        }
        out = a.element(widget("wd_table", source))
        self.assertEqual(out["props"]["rows"], [["A", "10"]])
        self.assertEqual(out["props"]["headers"], ["Name", "Size"])
        source["body_items"].pop()
        with self.assertRaisesRegex(ValueError, "行列数量"):
            a.element(widget("wd_table", source))

    def test_product_bindings_use_current_entity_and_not_samples(self):
        a = adapter()
        with self.assertRaisesRegex(ValueError, "商品详情上下文"):
            a.element(widget("wd_single_product_title"))
        a.context = "template:single_product"
        name = a.element(widget("wd_single_product_title"))
        self.assertEqual(name["bindings"], {"text": {"field": "product.name"}})
        price = a.element(widget("wd_single_product_price"))
        self.assertEqual(price["bindings"]["text"]["before"], "$")
        self.assertEqual(price["bindings"]["text"]["field"], "product.priceRange")
        gallery = a.element(widget("wd_single_product_gallery"))
        self.assertEqual(gallery["props"]["dataMode"], "current")
        cta = a.element(widget("wd_single_product_add_to_cart"))
        select, cart = cta["children"]
        self.assertEqual(select["props"]["variantsField"], "product.variants")
        self.assertEqual(select["props"]["productSource"], "current")
        self.assertEqual(cart["type"], "core.addToCart")
        panel = a.element(widget("wd_single_product_tabs", {"layout": "accordion", "enable_reviews": ""}))
        content, specs = panel["children"]
        self.assertEqual(content["bindings"]["text"]["field"], "product.description")
        self.assertEqual(content["props"]["mode"], "richtext")
        self.assertEqual(specs["props"]["dataMode"], "current")
        self.assertNotIn("productId", json.dumps([gallery, cta, panel]))

    def test_native_product_columns_and_menu_panel_scope(self):
        a = adapter()
        listing = a.element(widget("wd_products_widget", {"title": "Featured", "number": {"size": 3}}))[
            "children"
        ][1]["props"]
        self.assertEqual(
            (
                listing["dataMode"],
                listing["layout"],
                listing["orderBy"],
                listing["collectionLimit"],
            ),
            ("collection", "list", "oldest", 3),
        )
        self.assertEqual(listing["collectionSource"], "content:product")
        self.assertEqual(
            a.map_wd_products_widget({"id": "r"}, {"orderby": "price", "order": "desc"})["props"]["orderBy"],
            "priceDesc",
        )
        with self.assertRaisesRegex(ValueError, "rand"):
            a.map_wd_products_widget({"id": "r"}, {"orderby": "rand"})
        a.scope = "structure"
        self.assertNotIn("orderBy", a.map_wd_products_widget({"id": "r"}, {"orderby": "rand"})["props"])
        self.assertEqual(a.report["issues"][-1]["field"], "orderby")

    def test_source_nav_panel_width_order_and_missing_reference(self):
        a = adapter()
        row = {
            "id": "item-5",
            "name": "Catalog",
            "meta": {
                "_menu_item_block": "54",
                "_menu_item_object": "custom",
                "_menu_item_url": "#",
                "_menu_item_design": "sized",
                "_menu_item_width": "840",
            },
        }
        a.menus["primary"] = [row]
        with self.assertRaisesRegex(ValueError, "native-inline-nav-panel.*item-5.*54"):
            a.nav_data("primary")
        a.lookup["cms_block", "54"] = record(
            "54", "cms_block", [widget("heading", {"title": "Category links"})]
        )
        second = {"id": "item-6", "name": "Story", "meta": {**row["meta"], "_menu_item_design": "full-width"}}
        a.menus["primary"] = [row, {**row, "origin": "duplicate"}, second]
        nav = a.menu("primary", a.nav_data("primary"))
        self.assertEqual([i["panelWidth"] for i in nav["props"]["items"]], ["840px", "full"])
        self.assertEqual(
            [i["panelKey"] for i in nav["props"]["items"]], [p["key"] for p in nav["props"]["panels"]]
        )
        self.assertEqual(len({c["id"] for c in nav["children"]}), 2)
        self.assertTrue(all(c["props"]["text"] == "Category links" for c in nav["children"]))
        self.assertEqual(a.report["menus"][-1]["panels"][0]["sourceBlock"], "54")
        row["meta"]["_menu_item_width"] = "300px;display:none"
        with self.assertRaisesRegex(ValueError, "宽度"):
            a.nav_data("primary")

    def test_source_nav_nested_and_depth(self):
        a = adapter()

        def row(rid, parent, **rest):
            return {
                "id": rid,
                "name": rid,
                "meta": {"_menu_item_object": "custom", "_menu_item_menu_item_parent": parent, **rest},
            }

        a.menus["primary"] = [row("one", "0"), row("two", "one", _menu_item_block="54")]
        a.lookup["cms_block", "54"] = record("54", "cms_block", [widget("heading", {"title": "Leaf"})])
        nav = a.menu("primary", a.nav_data("primary"))
        self.assertEqual(nav["children"][0]["type"], "core.nav")
        self.assertEqual(nav["children"][0]["props"]["items"][0]["label"], "two")
        a.menus["primary"].append(row("three", "two"))
        nested = a.menu("primary", a.nav_data("primary"))
        second = nested["children"][0]["props"]["items"][0]
        self.assertEqual(second["label"], "two")
        self.assertEqual([c["label"] for c in second["children"]], ["three"])
        a.menus["primary"].append(row("four", "three"))
        with self.assertRaisesRegex(ValueError, "超过三级"):
            a.nav_data("primary")

    def test_empty_tabs_heading_and_unset_width(self):
        a = adapter()
        node = a.element(
            widget("wd_products_tabs", {"title": "", "tabs_items": [{"title": "New", "_id": "new"}]})
        )
        self.assertEqual(node["type"], "core.tabs")
        self.assertEqual(node["props"]["activeColor"], a.primary)
        item = {
            "id": "row",
            "elType": "container",
            "settings": {
                "width": {"size": 60, "unit": "%"},
                "width_mobile": {"size": "unset"},
                "content_width": "full",
            },
            "elements": [],
        }
        self.assertEqual(a.element(item)["props"]["advanced"]["width"], {"desktop": "60%", "mobile": "auto"})

    def test_brand_configuration_is_data_and_does_not_set_layout(self):
        self.assertEqual(brand_for("pottery")[1], "TAOXU")
        self.assertEqual(brand_for("plants")[1], "ZHIJIAN")
        self.assertIn("books-2", BRANDS)
        with self.assertRaisesRegex(ValueError, "缺少品牌"):
            brand_for("future")
        self.assertEqual(
            brand_for(
                "future",
                {"future": {"name": "未来", "latin": "FUTURE", "symbol": "page"}},
            ),
            ("未来", "FUTURE", "page"),
        )
        with self.assertRaisesRegex(ValueError, "内置标志"):
            brand_for(
                "future",
                {"future": {"name": "未来", "latin": "<script>", "symbol": "page"}},
            )
