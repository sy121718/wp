"""分类数量沿来源切片，非法键稳定改名且站内引用同步。"""

import json
import re
from unittest import TestCase
from unittest.mock import patch

import site_candidate_test as candidate_fixture
from mapping_test import adapter, fixture, widget
from site_candidate import build_site_candidate
from source_layout import safe_source_key


class CategoryRoutesTest(TestCase):
    def test_safe_keys_keep_bytes_and_unsafe_keys_are_stable_and_distinct(self):
        for key in ("category-gaming", "category_UPPER-8", "article-category-design"):
            self.assertEqual(safe_source_key(key), key)
        raw = "category-p%d1%81-gaming"
        key = safe_source_key(raw)
        self.assertEqual(key, safe_source_key(raw))
        self.assertRegex(key, r"^[A-Za-z0-9_-]+$")
        self.assertNotEqual(key, safe_source_key("category-p%D1%81-gaming"))
        self.assertNotEqual(key, safe_source_key("category-p-gaming"))
        for invalid in (None, ""):
            with self.assertRaises(ValueError):
                safe_source_key(invalid)

    def test_explicit_category_number_limits_after_ordering_without_node_cap_changes(self):
        a = adapter()
        a.terms["product_cat"] = {
            str(i): {"name": "Category " + str(i), "slug": "cat-" + str(i), "meta": {"thumbnail_id": "1"}}
            for i in reversed(range(239))
        }
        result = a.element(
            widget("wd_product_categories", {"number": 12, "orderby": "id", "categories_design": "alt"})
        )
        self.assertEqual(len(result["children"]), 12)
        query = a.report["categoryQuerySnapshots"][0]
        self.assertEqual(len(query["sourceIDs"]), 239)
        self.assertEqual(query["displayedIDs"], [str(i) for i in range(12)])
        self.assertEqual(query["number"], 12)
        all_categories = a.element(widget("wd_product_categories", {"number": 0, "categories_design": "alt"}))
        self.assertEqual(len(all_categories["children"]), 239)

    def test_category_url_page_key_and_existing_layout_links_share_safe_alias(self):
        raw = "category-p%d1%81-gaming"
        source, catalog, layout, seed = candidate_fixture.SiteCandidateTest().inputs()
        resolved = fixture()
        resolved.terms["product_cat"] = {"7": {"name": "PC gaming", "slug": "p%d1%81-gaming", "meta": {}}}
        old = "/wd-sample/" + raw
        layout["pages"][0]["draftDocument"]["root"][0]["props"]["link"] = old + "?sort=price#top"
        with patch("convert.index_source", return_value=resolved):
            pack, report = build_site_candidate(source, catalog, layout, seed)
        key = safe_source_key(raw)
        page = next(p for p in pack["pages"] if p["key"] == key)
        self.assertEqual(page["draftPath"], "/wd-sample/" + key)
        self.assertEqual(
            pack["pages"][1]["draftDocument"]["root"][0]["props"]["link"],
            "/wd-sample/" + key + "?sort=price#top",
        )
        self.assertEqual(report["mapping"]["routeAliases"][0]["sourceKey"], raw)
        self.assertTrue(all(re.fullmatch(r"[A-Za-z0-9_-]+", p["key"]) for p in pack["pages"]))
        self.assertNotIn(old, json.dumps(pack))
