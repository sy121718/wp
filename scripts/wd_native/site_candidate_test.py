"""站点候选不调用full构建，不修改输入，不继承技术或保真验收。"""

import json
from copy import deepcopy
from unittest import TestCase
from unittest.mock import patch

from layout_test import layout, scene
from mapping_test import fixture, record, widget
from sections import SourceSections
from site_candidate import build_site_candidate


class SiteCandidateTest(TestCase):
    def inputs(self):
        src = scene()
        catalog = {**layout().catalog, "media": [], "attributes": [], "currency": "USD"}
        candidate = {
            "format": "go-wp-site-theme-v1",
            "pages": [
                {
                    "key": "home",
                    "kind": "home",
                    "draftPath": "/wd-sample",
                    "draftDocument": {
                        "root": [
                            {"type": "core.text", "id": "source-home", "props": {"text": "Source homepage"}}
                        ]
                    },
                }
            ],
            "templates": [],
            "settings": {"schemaVersion": 1},
        }
        seed = {
            "format": candidate["format"],
            "pages": [
                {
                    "key": "faq",
                    "draftPath": "/atelier-shop-chair/faq",
                    "draftDocument": {
                        "root": [
                            {
                                "type": "core.text",
                                "id": "seed-faq",
                                "props": {
                                    "text": "栖木 STILL 家具",
                                    "image": "/storage/atelier/atelier-chair-old.jpg",
                                },
                            }
                        ]
                    },
                }
            ],
            "templates": [],
        }
        return src, catalog, candidate, seed

    def test_preserves_source_home_and_input_objects_without_full_or_font_resolution(self):
        inputs = self.inputs()
        before = deepcopy(inputs)
        with (
            patch("convert.index_source", return_value=fixture()),
            patch("convert.Theme.build", side_effect=AssertionError("禁止走full")),
            patch.object(SourceSections, "fonts", side_effect=AssertionError("不可写字体缓存")),
        ):
            pack, report = build_site_candidate(*inputs)
        self.assertEqual(inputs, before)
        self.assertEqual(next(p for p in pack["pages"] if p["key"] == "home"), inputs[2]["pages"][0])
        faq = next(p for p in pack["pages"] if p["key"] == "faq")
        self.assertNotIn("栖木", json.dumps(faq, ensure_ascii=False))
        self.assertNotIn("atelier-chair-old", json.dumps(faq))
        self.assertEqual(report["scope"], "source-structure-with-native-support")
        self.assertEqual(report["validation"], "not-run")
        self.assertFalse(report["technicalPassed"] or report["structurePassed"] or report["bindingsPassed"])
        self.assertTrue(
            {"products", "guide", "articles", "collection-1"}.issubset({p["key"] for p in pack["pages"]})
        )

    def test_individual_inner_page_failure_is_reported_without_stopping_other_pages(self):
        resolved = fixture()
        good = record("12", "page", [widget("heading", {"title": "About"})])
        bad = record("13", "page", [widget("unknown-widget")])
        good.update(slug="about", status="publish")
        bad.update(slug="contact", status="publish")
        resolved.records.extend([good, bad])
        with patch("convert.index_source", return_value=resolved):
            pack, report = build_site_candidate(*self.inputs())
        states = {r["key"]: r for r in report["sourcePages"]}
        self.assertEqual(states["about"]["status"], "mapped-candidate")
        self.assertEqual(states["contact"]["status"], "omitted")
        self.assertIn("unknown-widget", states["contact"]["reason"])
        self.assertIn("about", {p["key"] for p in pack["pages"]})
        self.assertNotIn("contact", {p["key"] for p in pack["pages"]})

    def test_missing_home_and_duplicate_source_slugs_are_not_replaced_by_generic_pages(self):
        inputs = list(self.inputs())
        inputs[2]["pages"] = []
        with self.assertRaisesRegex(ValueError, "缺少首页"):
            build_site_candidate(*inputs)
        resolved = fixture()
        for key in ("12", "13"):
            r = record(key, "page", [widget("heading", {"title": "About"})])
            r.update(slug="about", status="publish")
            resolved.records.append(r)
        with patch("convert.index_source", return_value=resolved):
            pack, report = build_site_candidate(*self.inputs())
        self.assertEqual(report["sourcePages"][0]["status"], "omitted")
        self.assertIn("多个页面", report["sourcePages"][0]["reason"])
        self.assertNotIn("about", {p["key"] for p in pack["pages"]})
