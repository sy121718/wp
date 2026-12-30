"""原生转换回归，不读取真实主题、站点数据库或网络。"""

import json
from collections import Counter
from pathlib import Path
from tempfile import TemporaryDirectory
from types import SimpleNamespace
from unittest import TestCase

import motion
from convert import Theme
from layout import Layout, color, nodes
from sections import SourceSections
from source_layout import dim, index_source, responsive, text


def page(origin, slug):
    return {
        "kind": "page",
        "origin": origin,
        "name": slug,
        "slug": slug,
        "id": "8",
        "meta": {"_elementor_data": "[]"},
    }


def scene(slug="sample"):
    return {
        "slug": slug,
        "base": slug + "_base",
        "brand": {"color": "#236332", "name": "示例", "latin": "SAMPLE"},
        "records": [page("base", "home-base"), page(slug, "home-" + slug)],
        "files": {
            "1": "/cached/hero.jpg",
            "2": "/cached/author-avatar.jpg",
            "3": "/cached/logo.png",
            "4": "/cached/pet-slider-dogs-min.png",
            "5": "/cached/content.jpg",
        },
    }


def layout(cls=Layout, n=4):
    products = [
        {
            "name": "商品" + str(i),
            "slug": "product-" + str(i),
            "defaultImage": "/storage/atelier/image.png",
            "defaultPrice": i + 1,
        }
        for i in range(n)
    ]
    catalog = {
        "products": products,
        "categories": [{"key": "wood", "name": "木器", "image": "/storage/atelier/image.png"}],
    }
    result = cls.__new__(cls)
    Layout.__init__(result, scene(), catalog)
    return result


class LayoutTest(TestCase):
    def test_custom_widget_width_needs_explicit_mode_and_inherits_it(self):
        node = {"props": {}}
        SourceSections.spacing(
            None,
            node,
            {
                "_element_custom_width": {"size": 16.6, "unit": "%"},
                "_element_width_tablet": "initial",
                "_element_custom_width_tablet": {"size": 50, "unit": "%"},
                "_element_custom_width_mobile": {"size": 100, "unit": "%"},
            },
            "wd_popup",
        )
        self.assertEqual(node["props"]["advanced"]["width"], {"tablet": "50%", "mobile": "100%"})

    def test_outer_margin_uses_available_width_at_each_breakpoint(self):
        for kind, field in (("container", "margin"), ("image", "_margin")):
            advanced = {"width": {"desktop": "100%"}}
            SourceSections.spacing(
                None,
                {"props": {"advanced": advanced}},
                {
                    field: {"left": "40", "right": "0"},
                    field + "_tablet": {"left": "-10"},
                    field + "_mobile": {"left": "0", "right": "1.5", "unit": "rem"},
                },
                kind,
            )
            self.assertEqual(
                advanced["width"],
                {"desktop": "auto", "tablet": "100%", "mobile": "auto"},
            )
            self.assertEqual(advanced["margin"]["tablet"]["left"], "-10px")
            self.assertEqual(advanced["alignSelf"], "stretch")
        advanced = {"width": {"desktop": "52%", "mobile": "100%"}}
        SourceSections.spacing(
            None,
            {"props": {"advanced": advanced}},
            {"margin": {"right": "-20", "top": "24"}},
            "container",
        )
        self.assertEqual(advanced["width"], {"desktop": "52%", "mobile": "100%"})
        self.assertNotIn("alignSelf", advanced)

    def test_unsupported_or_missing_source_has_no_generic_home(self):
        with self.assertRaisesRegex(ValueError, "旧来源"):
            index_source(scene("barbershop"))
        with self.assertRaisesRegex(ValueError, "旧来源"):
            index_source(scene("keyboards"))

    def test_source_selected_before_structural_render(self):
        data = scene("furniture2")
        data["records"][1]["name"] = "Home Furniture2"
        data["records"].append(page("furniture2", "not-the-home"))
        options = {
            "default_header": "real",
            "footer_content_type": "html_block",
            "disable_footer": "1",
            "footer_html_block": "688",
        }
        with TemporaryDirectory() as d:
            data.update(data=d, options=options)
            root = Path(d)
            for name in (data["base"], data["slug"]):
                folder = root / name
                folder.mkdir()
                (folder / "content-elementor.xml").write_text(
                    "<rss><channel><item><post_id>9</post_id><menu_order>2</menu_order></item><item><post_id>10</post_id><menu_order>1</menu_order></item></channel></rss>"
                )
            (folder / "options-elementor.json").write_text(json.dumps(options))
            for i, h in enumerate(("checkout", "real"), 1):
                (folder / f"header-{i}-elementor.json").write_text(json.dumps({"id": h}))
            data["records"] += [{"kind": "cms_block", "id": "688", "origin": "furniture2"}]
            data["records"] += [
                {
                    "kind": "nav_menu_item",
                    "origin": "furniture2",
                    "id": i,
                    "taxonomy": [["nav_menu", "shop", ""]],
                }
                for i in ["9", "10"]
            ]
            resolved = index_source(data)
            header, home, footer, menus, sources = (
                resolved.header,
                resolved.home,
                resolved.footer,
                resolved.menus,
                resolved.sources,
            )
            self.assertEqual(
                ("real", "home-furniture2", "688"),
                (header["id"], home["slug"], footer["id"]),
            )
            self.assertIn("furniture2/header-2-elementor.json", sources)
            self.assertEqual(["10", "9"], [x["id"] for x in menus["shop"]])
            data["records"][1]["meta"]["_woodmart_whb_header"] = "checkout"
            self.assertEqual(index_source(data).header["id"], "checkout")
            data["records"][1]["meta"]["_woodmart_whb_header"] = "none"
            self.assertEqual(index_source(data).header["id"], "real")
            data["records"][1]["meta"]["_woodmart_whb_header"] = "missing"
            bad = index_source(data)
            # WD class-frontend.php:get_current_id 只在 whb_custom 存在时应用页面覆盖。
            self.assertEqual(bad.header["id"], "real")
            self.assertTrue(
                any(
                    i["severity"] == "warning"
                    and i["field"].endswith("._woodmart_whb_header")
                    and "覆盖WHB不存在" in i["reason"]
                    for i in bad.issues
                )
            )

    def test_unmapped_widget_fails_at_actual_node(self):
        adapter = SourceSections.__new__(SourceSections)
        adapter.context = "home"
        adapter.dark = False
        adapter.surface = "#FFFFFF"
        with self.assertRaisesRegex(ValueError, "home/a132/unknown"):
            adapter.element(
                {
                    "id": "a132",
                    "elType": "widget",
                    "widgetType": "unknown",
                    "settings": {},
                }
            )

    def test_no_external_code_in_text_or_colors(self):
        self.assertEqual(text("<script>alert(1)</script><p>See <b>this</b></p>"), "See this")
        self.assertEqual(text("<p>Source <br>caption</p>"), "Source caption")
        self.assertEqual(color("url(https://external.test)"), "#FFFFFF")

    def test_device_values_and_first_slide_count(self):
        self.assertEqual(
            responsive({"height": 600, "height_mobile": 500}, "height"),
            {"desktop": "600px", "mobile": "500px"},
        )
        with self.assertRaises(ValueError):
            dim({"size": "5", "unit": "px;display:none"})
        adapter = SourceSections.__new__(SourceSections)
        adapter.l = layout()
        cards = [adapter.l.text("sample") for _ in range(3)]
        self.assertEqual(
            adapter.carousel(cards, {"slides_per_view": 1})["props"]["perView"]["desktop"],
            1,
        )
        self.assertEqual(
            adapter.carousel(cards, {"slides_per_view_tablet": 2})["props"]["perView"],
            {"desktop": 3, "tablet": 2, "mobile": 1},
        )

    def test_fractional_shelves_inherit_product_breakpoints_and_keep_scope(self):
        adapter = SourceSections.__new__(SourceSections)
        adapter.l = layout(n=14)
        adapter.options = {}
        adapter.report = {"downgrades": []}
        node = adapter.map_wd_products(
            {"id": "shelf"},
            {"layout": "carousel", "slides_per_view": {"size": 3.7}, "spacing": "20"},
        )
        props = node["props"]
        self.assertEqual(props["carouselPerView"], {"desktop": 3.7, "tablet": 3, "mobile": 2})
        self.assertEqual(
            (props["gap"], props["carouselGapTablet"], props["carouselGapMobile"]),
            ("20px", "20px", "10px"),
        )
        self.assertNotIn("filterOptions", props)
        self.assertEqual(props["collectionLimit"], 12)

    def test_surface_and_text_scheme_inheritance_stay_local(self):
        adapter = SourceSections.__new__(SourceSections)
        adapter.l = layout()
        adapter.context = "home"
        adapter.surface = "#FFFFFF"
        adapter.ink = "#242424"
        adapter.dark = False
        adapter.body = {"font-size": 16, "color": "#242424"}
        adapter.heading = {"font-weight": 700}
        adapter.report = {
            "nodes": [],
            "sourceWidgetCounts": Counter(),
            "downgrades": [],
        }
        widget = {
            "elType": "widget",
            "id": "copy",
            "widgetType": "wd_text_block",
            "settings": {"text": "<p>Test</p>"},
        }
        parent = {
            "elType": "container",
            "id": "promo",
            "settings": {"wd_color_scheme": "light", "background_color": "#242424"},
            "elements": [widget],
        }
        output = adapter.element(parent)
        self.assertEqual(output["children"][0]["props"]["advanced"]["color"]["desktop"], "#FFFFFF")
        self.assertEqual(adapter.surface, "#FFFFFF")
        self.assertFalse(adapter.dark)
        self.assertEqual(adapter.element(widget)["props"]["advanced"]["color"]["desktop"], "#242424")

    def test_device_only_settings_are_not_dropped(self):
        adapter = SourceSections.__new__(SourceSections)
        adapter.l = layout()
        adapter.asset = lambda _: "/storage/test.jpg"
        adapter.dark = False
        adapter.surface = "#FFFFFF"
        adapter.context = "home"
        adapter.report = {"nodes": [], "sourceWidgetCounts": Counter()}
        item = {
            "id": "empty-banner",
            "elType": "container",
            "elements": [],
            "settings": {
                "min_height_tablet": {"size": 220, "unit": "px"},
                "width_mobile": {"size": 85, "unit": "%"},
                "margin_mobile": {"left": "12", "unit": "px"},
                "background_image_mobile": {"id": 4},
            },
        }
        props = adapter.element(item)["props"]
        self.assertEqual(props["advanced"]["minHeight"], {"tablet": "220px"})
        self.assertEqual(props["advanced"]["width"]["mobile"], "85%")
        self.assertEqual(props["advanced"]["margin"]["mobile"]["left"], "12px")
        self.assertEqual(props["visual"]["bgImage"], {"mobile": "/storage/test.jpg"})
        self.assertEqual(props["visual"]["bgType"], {"mobile": "image"})

    def test_button_palette_and_responsive_source_size(self):
        adapter = SourceSections.__new__(SourceSections)
        adapter.l = layout()
        adapter.primary = "#fa7516"
        adapter.heading = {"font-family": "Urbanist"}
        adapter.options = {
            "secondary-color": {"idle": "rgb(101,89,245)"},
            "advanced_typography_button": {"0": {"selector": ["all_buttons"], "text-transform": "none"}},
        }
        adapter.resolve = lambda *_: "/shop"
        props = adapter.map_wd_button(
            {"id": "test"},
            {
                "text": "View all",
                "style": "bordered",
                "color": "black",
                "size": "large",
            },
        )["props"]
        self.assertEqual((props["size"], props["variant"]), ("lg", "outline"))
        self.assertEqual(props["advanced"]["backgroundColor"]["desktop"], "transparent")
        self.assertEqual(props["advanced"]["minHeight"], {"desktop": "48px", "tablet": "42px"})
        self.assertEqual(props["advanced"]["fontFamily"], "body")
        props = adapter.map_wd_button({"id": "alt"}, {"text": "Buy Now", "color": "alt"})["props"]
        self.assertEqual(props["advanced"]["backgroundColor"]["desktop"], "#6559F5")

    def test_lists_are_not_truncated_and_animate_on_scroll(self):
        for n in (4, 48, 60, 72, 100):
            l = layout(n=n)
            props = l.listing()["props"]
            self.assertEqual(props["collectionLimit"], n)
            if n > 60:
                self.assertNotIn("pageSize", props)
            self.assertEqual(props["currency"], "$")
            self.assertTrue(props["quickView"] and props["hoverSecondImage"])
            self.assertEqual(
                props["advanced"]["interaction"]["animationTracks"][0]["scroll"],
                {"once": True},
            )
            self.assertEqual(l.listing(0)["props"]["filterOptions"], "wd-type:wood")

    def test_existing_interaction_is_not_replaced(self):
        node = {"props": {"advanced": {"interaction": {"hoverEffect": "lift"}}}}
        motion.image(node)
        self.assertEqual(node["props"]["advanced"]["interaction"], {"hoverEffect": "lift"})

    def test_group_is_a_read_only_selection_of_child_links(self):
        theme = layout(Theme)
        theme.pages = {}
        theme.pack = {"pages": []}
        theme.groups = [
            {
                "slug": "set",
                "sourceId": "9",
                "name": "组合",
                "children": ["product-0", "product-1", "product-2"],
            }
        ]
        theme.sections = SimpleNamespace(report={})
        theme.collections()
        elements = list(nodes(theme.pages["collections"]["draftDocument"]))
        self.assertFalse(any(n["type"] == "core.addToCart" for n in elements))
        self.assertEqual(
            [n["props"]["link"] for n in elements if n["type"] == "core.image"],
            ["/products/product-" + str(i) for i in range(3)],
        )
