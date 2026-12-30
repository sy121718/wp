"""原生转换回归，不读取真实主题、站点数据库或网络。"""

import json
from unittest import TestCase
from unittest.mock import patch

import motion
from convert import Theme
from layout import Layout, color, nodes
from sections import SourceSections, clean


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
    seed = {
        "pages": [
            {
                "key": "products",
                "draftDocument": {
                    "root": [
                        {
                            "type": "core.productList",
                            "props": {"layout": "pagedGrid", "toolbar": "search,sort,columns"},
                        }
                    ]
                },
            }
        ]
    }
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
    Layout.__init__(result, scene(), catalog, seed)
    return result


class LayoutTest(TestCase):
    def test_non_store_home_uses_own_service_menu(self):
        data = scene("barbershop")
        data["base"] = "base"
        data["records"][1]["meta"]["_elementor_data"] = json.dumps(
            [
                {
                    "id": "menu",
                    "elements": [
                        {"widgetType": "wd_menu_price", "settings": {"title": "Haircut", "price": "$48.00"}}
                    ],
                },
                {"id": "catalog", "elements": [{"widgetType": "wd_products", "settings": {}}]},
            ]
        )
        data["records"].append({"kind": "post", "origin": "base", "name": "Chairs"})
        with patch.object(SourceSections, "asset", return_value="/storage/atelier/logo.png"):
            src = SourceSections(data, layout())
            home = src.home()
        self.assertEqual([p["name"] for p in src.posts], ["Haircut"])
        self.assertIn("$48.00", json.dumps(home))
        self.assertNotIn("core.productList", json.dumps(home))
        self.assertNotIn("Chairs", json.dumps(home))
        self.assertNotIn("/products/", json.dumps(home))

    def test_local_home_and_source_images(self):
        src = SourceSections(scene(), None)
        self.assertEqual(src.home_record["origin"], "sample")
        self.assertIsNone(src.image_id({"id": 2}))
        self.assertIsNone(src.image_id({"id": 3}))
        self.assertEqual(src.images([{"settings": {"ids": [{"id": 1}, {"id": 5}]}}]), ["1", "5"])

    def test_no_external_code_in_text_or_colors(self):
        self.assertEqual(clean("<script>alert(1)</script><p>See <b>this</b></p>"), "See this")
        self.assertEqual(clean("WoodMart Home"), "")
        self.assertEqual(clean("Semper vulputate aliquam curae."), "")
        self.assertEqual(color("url(https://example.test/a)"), "#FFFFFF")

    def test_slide_prefers_page_background_and_recovers_words_from_sticker(self):
        src = SourceSections(scene("pets"), layout())
        blocks = [{"widgetType": "wd_title", "settings": {"title": v}} for v in ("Food for Large", "Breed")]
        blocks.append({"widgetType": "wd_image_or_svg", "settings": {"image": {"id": 4}}})
        record = {
            "origin": "pets",
            "id": "7",
            "meta": {
                "image": 's:2:"id";i:5;',
                "_elementor_page_settings": 's:2:"id";i:1;',
                "_elementor_data": json.dumps(blocks),
            },
        }
        with patch("sections.Image.open") as image, patch.object(src, "wide_banner") as banner:
            im = image.return_value.__enter__.return_value
            im.width, im.height = 1900, 500
            src.slide(record)
        self.assertEqual(banner.call_args.args[:2], ("1", "Food for Large Breed Dogs"))

    def test_lists_are_not_truncated_and_animate_on_scroll(self):
        for n in (4, 48, 60, 72, 100):
            l = layout(n=n)
            props = l.listing()["props"]
            self.assertEqual(props["collectionLimit"], n)
            if n > 60:
                self.assertNotIn("pageSize", props)
            self.assertEqual(props["currency"], "$")
            self.assertTrue(props["quickView"] and props["hoverSecondImage"])
            self.assertEqual(props["advanced"]["interaction"]["animationTracks"][0]["scroll"], {"once": True})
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
        theme.sections = SourceSections(scene(), theme)
        theme.collections()
        elements = list(nodes(theme.pages["collections"]["draftDocument"]))
        self.assertFalse(any(n["type"] == "core.addToCart" for n in elements))
        self.assertEqual(
            [n["props"]["link"] for n in elements if n["type"] == "core.image"],
            ["/products/product-" + str(i) for i in range(3)],
        )
