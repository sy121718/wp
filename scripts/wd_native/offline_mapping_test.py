"""有限结构候选保留真实来源与缺口，不把静态快照当成业务绑定。"""

import json
from unittest import TestCase

from capabilities import assess_component
from layout import nodes
from mapping_test import adapter, widget
from source_layout import dim


class OfflineMappingTest(TestCase):
    def test_typed_source_dimensions_remain_safe(self):
        self.assertEqual(dim("420px"), "420px")
        self.assertEqual(dim("-290px"), "-290px")
        with self.assertRaises(ValueError):
            dim("420px;display:none")

    def subject(self):
        a = adapter()
        a.scope = "structure"
        return a

    def test_video_keeps_source_color_content_and_never_loads_video(self):
        a = self.subject()
        p = {
            "background_background": "video",
            "background_color": "#123456",
            "background_video_link": "https://example.test/source.webm",
        }
        self.assertEqual(assess_component("layout", "container", p)["status"], "partial")
        result = a.element(
            {
                "id": "video",
                "elType": "container",
                "settings": p,
                "elements": [widget("heading", {"title": "Source title"})],
            }
        )
        self.assertIn("Source title", json.dumps(result))
        self.assertNotIn("source.webm", json.dumps(result))
        self.assertEqual(result["props"]["advanced"]["backgroundColor"], {"desktop": "#123456"})
        self.assertEqual(a.report["backgroundSnapshots"][0]["videoURL"], p["background_video_link"])
        self.assertFalse(a.report["backgroundSnapshots"][0]["hasSourceImage"])
        a.scope = "full"
        with self.assertRaisesRegex(ValueError, "background_background"):
            a.element({"id": "video", "elType": "container", "settings": p, "elements": []})

    def test_map_preserves_exact_coordinates_and_text_without_remote_tiles(self):
        a = self.subject()
        p = {
            "marker_list": [{"marker_coords": "51.50735, -0.12776"}],
            "text": "Source address",
            "height": {"size": 500},
            "geoapify_custom_tile": "https://example.test/tiles",
        }
        result = a.element(widget("wd_open_street_map", p))
        data = json.dumps(result)
        self.assertIn("51.50735, -0.12776", data)
        self.assertIn("Source address", data)
        self.assertNotIn("tiles", data)
        self.assertEqual(result["props"]["advanced"]["minHeight"], {"desktop": "500px"})
        with self.assertRaisesRegex(ValueError, "越界"):
            a.element(widget("wd_google_map", {"marker_list": [{"marker_lat": 91, "marker_lon": 0}]}))
        a.scope = "full"
        with self.assertRaisesRegex(ValueError, "完整地图"):
            a.element(widget("wd_open_street_map", p))

    def test_recent_history_and_unresolved_ids_do_not_fabricate_products(self):
        a = self.subject()
        for p in ({"post_type": "recently_viewed"}, {"post_type": "ids"}, {"taxonomies": ["missing"]}):
            with self.subTest(p=p):
                result = a.element(widget("wd_products", p))
                self.assertEqual(result["props"]["dataMode"], "static")
                self.assertEqual(result["props"]["staticItems"], [])
                self.assertNotIn("collectionSource", result["props"])
        self.assertEqual(len(a.report["issues"]), 3)
        a.scope = "full"
        with self.assertRaises(ValueError):
            a.element(widget("wd_products", {"post_type": "recently_viewed"}))

    def test_featured_uses_visibility_and_modified_date_not_all_products(self):
        a = self.subject()
        a.products = {
            "featured": {
                "id": "2",
                "taxonomy": [["product_visibility", "featured", "featured"]],
                "meta": {},
                "postModified": "2020-01-02",
            },
            "ordinary": {"id": "1", "taxonomy": [], "meta": {}},
        }
        a.lookup["product", "2"] = a.products["featured"]
        seen = []
        a.product = lambda key: seen.append(key) or {"title": "Featured", "link": "/products/featured"}
        result = a.element(widget("wd_products", {"post_type": "featured", "orderby": "modified"}))
        self.assertEqual(seen, ["2"])
        self.assertEqual(result["props"]["staticItems"][0]["title"], "Featured")

    def test_double_sided_timeline_keeps_both_images_titles_and_text(self):
        a = self.subject()
        a.asset = lambda ref: "/storage/atelier/" + ref["id"] + ".jpg"
        result = a.element(
            widget(
                "wd_timeline",
                {
                    "items": [
                        {
                            "_id": "step",
                            "image_primary": {"id": "first"},
                            "image_secondary": {"id": "second"},
                            "title_primary": "First side",
                            "title_secondary": "Second side",
                            "content": "First copy",
                            "content_secondary": "Second copy",
                        }
                    ]
                },
            )
        )
        data = json.dumps(result)
        for value in ("first.jpg", "second.jpg", "First side", "Second side", "First copy", "Second copy"):
            self.assertIn(value, data)
        self.assertEqual(sum(n["type"] == "core.image" for n in nodes({"root": [result]})), 2)

    def test_timeline_breakpoint_does_not_read_inactive_default_images(self):
        a = self.subject()
        a.asset = lambda ref: self.fail("分隔项不得读取隐藏的默认占位图")
        result = a.element(
            widget(
                "wd_timeline",
                {
                    "items": [
                        {
                            "_id": "marker",
                            "item_type": "breakpoint",
                            "title": "1",
                            "color_bg": "#df575a",
                            "image_primary": {"id": "2702"},
                            "image_secondary": {"id": "2703"},
                            "title_primary": "Default placeholder",
                        }
                    ]
                },
            )
        )
        self.assertNotIn("Default placeholder", json.dumps(result))
        self.assertIn("#df575a", json.dumps(result))

    def test_infobox_unspecified_background_is_transparent(self):
        a = self.subject()
        result = a.element(widget("wd_infobox", {"image": {"id": "1"}, "icon_style": "with-bg"}))
        self.assertIn("transparent", json.dumps(result))

    def test_divider_source_enum_is_normalized(self):
        a = self.subject()
        self.assertEqual(a.element(widget("divider", {"align": "align_left"}))["props"]["align"], "left")

    def test_banner_video_records_url_without_image_or_video_fetch(self):
        a = self.subject()
        result = a.element(
            widget(
                "wd_banner",
                {
                    "title": "Real source",
                    "subtitle": " ",
                    "source_type": "video",
                    "video": {"id": "5", "url": "https://example.test/video.mp4"},
                    "image_height": {"size": 600},
                },
            )
        )
        self.assertNotIn("video.mp4", json.dumps(result))
        self.assertIn("Real source", json.dumps(result))
        self.assertEqual(a.report["backgroundSnapshots"][0]["videoURL"], "https://example.test/video.mp4")

    def test_raw_cf7_form_metadata_preserves_html_fields_and_values(self):
        a = self.subject()
        a.lookup["wpcf7_contact_form", "7"] = {
            "desc": "stripped",
            "meta": {
                "_form": '<input type="date" value="2025-08-20"><select><option>1 Person</option>'
                '<option>2 People</option></select>[submit "Find a table"]'
            },
        }
        result = a.element(widget("wd_contact_form_7", {"form_id": "7"}))
        self.assertEqual(result["props"]["fields"][0]["value"], "2025-08-20")
        self.assertEqual(
            result["props"]["fields"][1]["options"][1], {"value": "2 People", "label": "2 People"}
        )
        self.assertEqual(result["props"]["submitLabel"], "Find a table")

    def test_mixed_cf7_and_html_controls_preserve_document_order(self):
        a = self.subject()
        a.lookup["wpcf7_contact_form", "7"] = {
            "desc": "stripped",
            "meta": {
                "_form": '[text* first placeholder "Name"]<select><option>Service</option></select>'
                '[tel phone placeholder "Phone"][submit "Book"]'
            },
        }
        result = a.element(widget("wd_contact_form_7", {"form_id": "7"}))
        self.assertEqual([f["type"] for f in result["props"]["fields"]], ["text", "select", "tel"])
        self.assertEqual([f["label"] for f in result["props"]["fields"]], ["Name", "Select", "Phone"])

    def test_font_awesome_location_icon_maps_to_available_native_icon(self):
        a = self.subject()
        result = a.element(
            widget("icon", {"selected_icon": {"value": "fas fa-map-marker-alt", "library": "fa-solid"}})
        )
        self.assertEqual(result["props"]["iconName"], "map-pin")
        self.assertIn("map-marker-alt", a.report["downgrades"][0]["reason"])

    def test_slide_image_object_custom_coordinates_use_source_fields(self):
        a = self.subject()
        a.terms["woodmart_slider"] = {"hero": {"meta": {"height": "420px"}}}
        a.records.append(
            {
                "kind": "woodmart_slide",
                "id": "90",
                "taxonomy": [["woodmart_slider", "hero", "Hero"]],
                "meta": {
                    "image": '"url";s:1:"x";s:2:"id";i:1',
                    "image_object_position": "left center",
                    "image_object_position_mobile": "custom",
                    "image_object_position_x_mobile": "-290",
                },
            }
        )
        a.contents = lambda r, scope: [a.l.group([a.label("Source slide")])]
        a.element(widget("wd_slider", {"slider": "hero"}))
        positions = a.report["slides"][0]["positions"]
        self.assertEqual(positions[2]["bgPositionXY"], "-290px 0px")
        self.assertEqual(a.report["slides"][0]["height"], {"desktop": "420px"})

    def test_missing_menu_popup_and_product_references_are_explicit_not_guessed(self):
        a = self.subject()
        menu = a.element(widget("wd_mega_menu", {}))
        self.assertFalse(menu["children"])
        popup = a.element(widget("wd_popup", {"text": "Source trigger", "content": "777"}))
        self.assertEqual(popup["type"], "core.text")
        listing = a.element(widget("wd_products", {"include": ["777"]}))
        self.assertEqual(listing["props"]["staticItems"], [])
        self.assertEqual(len(a.report["issues"]), 3)

    def test_replace_title_category_keeps_real_title_and_count(self):
        a = self.subject()
        a.terms = {"product_cat": {"1": {"name": "Wood", "slug": "wood", "meta": {"thumbnail_id": "5"}}}}
        a.category_url = lambda key: "/category/wood"
        result = a.element(
            widget("wd_product_categories", {"ids": ["1"], "categories_design": "replace-title"})
        )
        self.assertIn("Wood", json.dumps(result))
        self.assertIn("0 products", json.dumps(result))

    def test_standalone_filters_do_not_create_fake_form_or_default_values(self):
        a = self.subject()
        a.products = {"one": {"taxonomy": [["pa_color", "red", "Red"]]}}
        result = a.element(
            widget(
                "wd_product_filters",
                {
                    "items": [
                        {
                            "_id": "color",
                            "filter_type": "attributes",
                            "attribute": "color",
                            "attributes_title": "Color",
                        }
                    ]
                },
            )
        )
        data = json.dumps(result)
        self.assertEqual(result["type"], "core.accordion")
        self.assertIn("Red", data)
        self.assertNotIn("core.form", data)
        a.scope = "full"
        with self.assertRaisesRegex(ValueError, "伪提交"):
            a.element(widget("wd_product_filters", {"items": []}))
