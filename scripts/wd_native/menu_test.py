"""WD 导航输入的文字、安全目标与源面板回归。"""

from unittest import TestCase

from mapping_test import adapter, widget


class MenuTests(TestCase):
    def test_menu_group_labels_and_typography(self):
        a = adapter()
        group = a.element(
            widget(
                "wd_extra_menu_list",
                {
                    "title": "Theme elements",
                    "label": "Examples",
                    "menu_items_repeater": [
                        {"title": "Post example <sup>#1</sup><script>danger()</script>"},
                        {"title": "Tea &amp; Coffee", "link": {"url": "#details"}},
                    ],
                },
            )
        )
        heading, nav = group["children"]
        self.assertIn("Theme elements", str(heading["props"]))
        props = nav["props"]
        self.assertEqual(
            props["items"],
            [{"label": "Post example #1", "url": ""}, {"label": "Tea & Coffee", "url": "#details"}],
        )
        self.assertEqual(props["advanced"]["lineHeight"]["desktop"], "1.3")
        self.assertEqual(props["fontSize"]["desktop"], "14px")
        self.assertEqual(props["fontWeight"], "400")
        self.assertEqual(props["gap"]["desktop"], "0px")
        self.assertEqual(props["itemPadding"]["desktop"], "8px 0")
        self.assertTrue(any("未指定链接" in d["reason"] for d in a.report["downgrades"]))

    def test_menu_missing_page_has_no_fabricated_target(self):
        a = adapter()
        meta = {"_menu_item_object": "page", "_menu_item_object_id": "42"}
        a.menus["main"] = [{"id": "i", "name": "", "meta": meta}]
        a.menus["mobile"] = [{"id": "j", "name": "Products", "meta": meta}]
        with self.assertRaisesRegex(ValueError, "page:42"):
            a.nav_data("main")
        a.scope = "structure"
        self.assertEqual(a.nav_data("main").items, [{"id": "mi", "label": "Products", "url": ""}])
        self.assertEqual(a.report["issues"][-1]["sourceValue"], "page:42")

    def test_sticky_menu_resolves_only_selected_source(self):
        a = adapter()
        a.scope = "structure"
        a.options["sticky_navigation_menu"] = "tools"
        a.menus["tools"] = [
            {
                "id": "tool",
                "name": "Drivers",
                "meta": {"_menu_item_object": "custom", "_menu_item_url": "#drivers"},
            }
        ]
        nav = a.whb_element({"id": "h", "type": "stickynavigation"}, "row", {"title": "Tools"})
        item = nav["props"]["items"][0]
        self.assertEqual(item["label"], "Tools")
        self.assertEqual(item["children"][0]["url"], "#drivers")
        self.assertEqual(a.report["issues"][-1]["field"], "sticky_navigation_menu")

    def test_logo_does_not_limit_mixed_column_width(self):
        a = adapter()
        col = a.header["structure"]["content"][0]["content"][0]
        logo = {"type": "logo", "id": "wordmark", "params": {"width": {"value": 210}}}
        col["content"] = [logo]
        column = a.whb()[0]["children"][0]["children"][0]["children"][0]
        self.assertEqual(column["props"]["advanced"]["width"]["desktop"], "210px")
        col["content"].append({"type": "mainmenu", "id": "main", "params": {}})
        a.resolved_menus["main"] = {"primary": "games"}
        a.menus["games"] = [
            {
                "id": "shop",
                "name": "Gaming",
                "meta": {"_menu_item_object": "custom", "_menu_item_url": "#games"},
            }
        ]
        column = a.whb()[0]["children"][0]["children"][0]["children"][0]
        self.assertEqual(column["props"]["advanced"]["width"]["desktop"], "auto")
        self.assertEqual(column["props"]["advanced"]["customCss"], "flex-shrink:0")
        self.assertEqual(column["children"][0]["props"]["advanced"]["width"]["desktop"], "210px")
        self.assertEqual(column["children"][0]["props"]["advanced"]["maxWidth"]["desktop"], "210px")
        self.assertEqual(column["children"][1]["props"]["items"][0]["label"], "Gaming")
