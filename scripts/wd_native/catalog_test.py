"""原生目录转换的来源覆盖、安全输出与导入边界回归。"""

import base64
import json
import tempfile
import unittest
from copy import deepcopy
from pathlib import Path

from catalog import CatalogError, convert, main, money, php_attributes
from PIL import Image


def php(value):
    if isinstance(value, dict):
        return "a:" + str(len(value)) + ":{" + "".join(php(k) + php(v) for k, v in value.items()) + "}"
    if isinstance(value, int):
        return "i:" + str(value) + ";"
    return "s:" + str(len(value.encode())) + ':"' + value + '";'


class CatalogTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        image = self.root / "wrong.jpg"
        Image.new("RGB", (16, 16), "#37aa55").save(image, format="PNG")
        self.source = {
            "slug": "keyboards",
            "title": "Keyboards",
            "base": "keyboards_base",
            "brand": {"name": "键序"},
            "files": {"1": str(image)},
            "images": {},
            "records": [
                {
                    "id": "10",
                    "parent": "0",
                    "origin": "base",
                    "kind": "product",
                    "slug": "the-keyboard",
                    "name": "Keyboard",
                    "desc": "<p>Mechanical keyboard</p>",
                    "taxonomy": [
                        ["product_cat", "keyboards", "Keyboards"],
                        ["product_type", "simple", "simple"],
                    ],
                    "meta": {"_thumbnail_id": "1", "_price": "19.99", "_sku": "old-1"},
                }
            ],
        }

    def convert_ok(self):
        out, report = convert(self.source)
        self.assertEqual([], report["errors"])
        return out, report

    def variable(self):
        p = self.source["records"][0]
        p["taxonomy"] = [
            ["product_cat", "keyboards", "Keyboards"],
            ["product_type", "variable", "variable"],
            ["pa_color", "black", "Black"],
            ["pa_color", "white", "White"],
        ]
        p["meta"]["_product_attributes"] = php({"pa_color": {"name": "pa_color", "is_variation": 1}})
        for i, color in enumerate(["black", "white"]):
            self.source["records"].append(
                {
                    "id": str(20 + i),
                    "parent": "10",
                    "origin": "base",
                    "kind": "product_variation",
                    "slug": "variant-" + color,
                    "name": color,
                    "taxonomy": [],
                    "meta": {
                        "attribute_pa_color": color,
                        "_price": str(25 + i),
                        "_stock_status": "outofstock" if i else "instock",
                    },
                }
            )

    def test_simple_full_coverage_and_actual_media_format(self):
        out, report = self.convert_ok()
        p = out["products"][0]
        self.assertEqual("USD", out["currency"])
        self.assertEqual("wd-keyboards-the-keyboard", p["slug"])
        self.assertEqual(19.99, p["defaultPrice"])
        self.assertEqual({"wd-type": "keyboards"}, p["variants"][0]["optionValues"])
        self.assertEqual(1, report["coverage"]["sourceProducts"])
        self.assertEqual(1, report["coverage"]["convertedProducts"])
        media = out["media"][0]
        self.assertTrue(media["url"].startswith("/storage/atelier/wd-keyboards-product-"))
        self.assertTrue(media["url"].endswith(".png"))
        self.assertEqual("image/png", media["mimeType"])
        self.assertEqual(
            Path(self.source["files"]["1"]).read_bytes(),
            base64.b64decode(media["base64"]),
        )
        self.assertEqual(media["url"], out["categories"][0]["image"])

    def test_true_variants_options_price_and_sold_out_limit(self):
        self.variable()
        out, report = self.convert_ok()
        variants = out["products"][0]["variants"]
        self.assertEqual([25, 26], [x["price"] for x in variants])
        self.assertEqual([True, True], [x["enabled"] for x in variants])
        self.assertNotIn("stockLimit", variants[0])
        self.assertEqual(0, variants[1]["stockLimit"])
        self.assertEqual(["black", "white"], [x["optionValues"]["wd-color"] for x in variants])
        self.assertEqual(2, report["coverage"]["convertedSourceVariations"])
        self.assertEqual(["20", "21"], report["products"][0]["sourceVariationIds"])

    def test_wildcard_expands_only_declared_choices(self):
        self.variable()
        self.source["records"] = self.source["records"][:2]
        self.source["records"][1]["meta"]["attribute_pa_color"] = ""
        out, report = self.convert_ok()
        self.assertEqual(2, len(out["products"][0]["variants"]))
        self.assertEqual(1, report["coverage"]["sourceVariations"])
        self.assertIn("wildcard-expanded", [x["code"] for x in report["warnings"]])

    def test_missing_variable_rows_are_error(self):
        self.variable()
        self.source["records"] = self.source["records"][:1]
        _, report = convert(self.source)
        self.assertTrue(any("缺少变体" in x["message"] for x in report["errors"]))

    def test_duplicate_variant_choices_preserve_sources_with_style(self):
        self.variable()
        self.source["records"][1]["meta"]["_sku"] = "COAT-A"
        self.source["records"][2]["meta"]["_sku"] = "COAT-B"
        self.source["records"][2]["meta"]["attribute_pa_color"] = "black"
        out, report = self.convert_ok()
        product = out["products"][0]
        self.assertEqual(2, len(product["variants"]))
        self.assertEqual([25, 26], [v["price"] for v in product["variants"]])
        self.assertEqual([True, True], [v["enabled"] for v in product["variants"]])
        self.assertEqual([None, 0], [v.get("stockLimit") for v in product["variants"]])
        self.assertIn("wd-style", product["attributeKeys"])
        self.assertEqual(
            ["black", "black"],
            [v["optionValues"]["wd-color"] for v in product["variants"]],
        )
        attr = next(a for a in out["attributes"] if a["key"] == "wd-style")
        self.assertEqual(["COAT-A", "COAT-B"], [v["label"] for v in attr["values"]])
        self.assertEqual(2, report["coverage"]["convertedSourceVariations"])
        self.assertIn("duplicate-options-distinguished", [w["code"] for w in report["warnings"]])

    def test_duplicate_style_missing_or_repeated_sku_uses_source_id(self):
        self.variable()
        self.source["records"][2]["meta"]["attribute_pa_color"] = "black"
        for sku in ("", "DUPLICATE"):
            with self.subTest(sku=sku):
                for v in self.source["records"][1:]:
                    v["meta"]["_sku"] = sku
                out, report = self.convert_ok()
                attr = next(a for a in out["attributes"] if a["key"] == "wd-style")
                self.assertEqual(
                    ["来源编号 base/20", "来源编号 base/21"],
                    [v["label"] for v in attr["values"]],
                )
                self.assertEqual(
                    2,
                    len({v["optionValues"]["wd-style"] for v in out["products"][0]["variants"]}),
                )
                self.assertEqual(2, report["coverage"]["convertedSourceVariations"])

    def test_rebrand_names_slugs_descriptions_case_insensitively(self):
        p = self.source["records"][0]
        p.update(
            name="Woodmart Genesi",
            slug="WOODMART-genesi",
            desc="<p>woodMART handmade bag</p>",
        )
        self.source["brand"] = {"name": "手迹", "latin": "ATELIER"}
        out, report = self.convert_ok()
        product = out["products"][0]
        self.assertEqual("手迹 Genesi", product["name"])
        self.assertEqual("wd-keyboards-atelier-genesi", product["slug"])
        self.assertEqual("<p>手迹 handmade bag</p>", product["description"]["html"])
        self.assertEqual({"name", "slug", "description"}, {m["field"] for m in report["branding"]})
        self.assertNotIn("woodmart", json.dumps(out, ensure_ascii=False).lower())

    def test_orphan_and_repeated_product_are_error(self):
        self.variable()
        self.source["records"][1]["parent"] = "999"
        self.source["records"].append(deepcopy(self.source["records"][0]))
        _, report = convert(self.source)
        self.assertIn("orphan-variation", [x["code"] for x in report["errors"]])
        self.assertIn("duplicate-source-id", [x["code"] for x in report["errors"]])

    def test_other_origin_parent_is_not_matched(self):
        self.variable()
        self.source["records"][1]["origin"] = "other"
        _, report = convert(self.source)
        self.assertIn("orphan-variation", [x["code"] for x in report["errors"]])

    def test_source_sku_collision_is_diagnosed_without_losing_products(self):
        other = deepcopy(self.source["records"][0])
        other.update(id="11", slug="another-keyboard")
        self.source["records"].append(other)
        out, report = self.convert_ok()
        self.assertEqual(2, len(out["products"]))
        self.assertEqual(2, len({x["sku"] for x in out["products"]}))
        self.assertIn("duplicate-source-sku", [x["code"] for x in report["warnings"]])

    def test_actual_theme_replacement_omits_base_gallery(self):
        self.source["images"] = {"products": {"the-keyboard": "1"}}
        self.source["records"][0]["meta"]["_thumbnail_id"] = "missing"
        self.source["records"][0]["meta"]["_product_image_gallery"] = "old-chair-image"
        out, report = self.convert_ok()
        self.assertEqual(1, len(out["media"]))
        self.assertIn("replaced-gallery", [x["code"] for x in report["warnings"]])

    def test_missing_variant_picture_is_explicit_parent_gallery_fallback(self):
        self.variable()
        self.source["records"][1]["meta"]["_thumbnail_id"] = "402"
        out, report = self.convert_ok()
        self.assertEqual(2, len(out["products"][0]["variants"]))
        self.assertTrue(any(x.get("imageId") == "402" for x in report["warnings"]))

    def test_missing_parent_image_still_fails(self):
        self.source["records"][0]["meta"]["_thumbnail_id"] = "missing"
        _, report = convert(self.source)
        self.assertTrue(any("缺少图片映射" in x["message"] for x in report["errors"]))

    def test_group_is_not_purchasable_and_children_are_real_products(self):
        group = deepcopy(self.source["records"][0])
        group.update(id="100", slug="keyboard-set", name="Keyboard set")
        group["taxonomy"] = [["product_type", "grouped", "grouped"]]
        group["meta"]["_children"] = php({0: 10})
        self.source["records"].append(group)
        out, report = self.convert_ok()
        self.assertEqual(1, len(out["products"]))
        self.assertEqual([out["products"][0]["slug"]], out["groups"][0]["children"])
        self.assertEqual("wd-keyboards-keyboard-set", out["groups"][0]["slug"])
        self.assertEqual(1, report["coverage"]["sourceGroups"])
        self.assertEqual(1, report["coverage"]["convertedGroups"])
        group["meta"]["_children"] = php({0: 999})
        _, report = convert(self.source)
        self.assertIn("group-conversion", [x["code"] for x in report["errors"]])

    def test_unicode_option_uses_importable_ascii_key_without_losing_label(self):
        self.variable()
        p = self.source["records"][0]
        p["taxonomy"] = [
            ["product_cat", "keyboards", "Keyboards"],
            ["product_type", "variable", "variable"],
            ["pa_color", "黑色", "黑色"],
            ["pa_color", "白色", "白色"],
        ]
        for row, color in zip(self.source["records"][1:], ["黑色", "白色"]):
            row["meta"]["attribute_pa_color"] = color
        out, _ = self.convert_ok()
        attribute = next(a for a in out["attributes"] if a["key"] == "wd-color")
        self.assertEqual(["黑色", "白色"], [v["label"] for v in attribute["values"]])
        for value in attribute["values"]:
            self.assertRegex(value["key"], "^[a-z0-9-]+$")

    def test_normalized_option_collision_does_not_merge_variants(self):
        self.variable()
        self.source["records"][1]["meta"]["attribute_pa_color"] = "bright blue"
        self.source["records"][2]["meta"]["attribute_pa_color"] = "bright-blue"
        _, report = convert(self.source)
        self.assertTrue(any("归一化重码" in x["message"] for x in report["errors"]))

    def test_executable_description_never_reaches_native_html(self):
        self.source["records"][0]["desc"] = (
            '<script>fetch("secret")</script><style>@import"evil";</style><p onclick="evil()">Good &amp; safe</p><iframe src="evil">bad</iframe><audio>song</audio>'
        )
        out, _ = self.convert_ok()
        self.assertEqual("<p>Good &amp; safe</p>", out["products"][0]["description"]["html"])

    def test_svg_script_or_external_content_is_rejected(self):
        svg = self.root / "hostile.svg"
        svg.write_text('<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>')
        self.source["files"]["1"] = str(svg)
        _, report = convert(self.source)
        self.assertTrue(any("SVG含禁用" in x["message"] for x in report["errors"]))
        svg.write_text('<svg xmlns="http://www.w3.org/2000/svg"><style>@import "https://evil";</style></svg>')
        _, report = convert(self.source)
        self.assertTrue(any("SVG样式" in x["message"] for x in report["errors"]))

    def test_all_out_of_stock_keeps_enabled_variants_and_explicit_zero_limits(self):
        self.variable()
        for i, row in enumerate(self.source["records"][1:]):
            row["meta"].update(_stock_status="outofstock", _sku="SOURCE-" + str(i))
        out, report = self.convert_ok()
        self.assertEqual(2, len(out["products"][0]["variants"]))
        self.assertTrue(all(v["enabled"] and v["stockLimit"] == 0 for v in out["products"][0]["variants"]))
        self.assertFalse(report["blockers"])
        self.assertEqual(["20", "21"], report["products"][0]["sourceVariationIds"])
        (self.root / "source.json").write_text(json.dumps(self.source))
        self.assertEqual(0, main([str(self.root)]))
        saved = json.loads((self.root / "catalog.json").read_text())
        self.assertEqual([0, 0], [v["stockLimit"] for v in saved["products"][0]["variants"]])

    def test_backorder_is_not_sold_out_and_no_stock_amount_is_invented(self):
        self.variable()
        self.source["records"][0]["meta"]["_stock_status"] = "outofstock"
        self.source["records"][1]["meta"].pop("_stock_status")
        self.source["records"][2]["meta"]["_stock_status"] = "onbackorder"
        out, _ = self.convert_ok()
        pending, backorder = out["products"][0]["variants"]
        self.assertEqual(0, pending["stockLimit"])
        self.assertNotIn("stockLimit", backorder)

    def test_structure_omits_only_unrepresentable_variant_and_preserves_price_evidence(self):
        self.variable()
        self.source["conversionScope"] = "structure"
        self.source["records"][1]["meta"].update(_price="9.999", _regular_price="19.99")
        out, report = self.convert_ok()
        self.assertEqual([26], [v["price"] for v in out["products"][0]["variants"]])
        self.assertEqual(1, report["coverage"]["excludedPriceVariations"])
        self.assertEqual(2, report["coverage"]["sourceVariations"])
        info = next(i for i in report["warnings"] if i["code"] == "structure-excluded-variant-price")
        self.assertEqual(("20", "9.999"), (info["id"], info["sourcePrice"]))
        self.source["records"][2]["meta"].pop("_price")
        _, report = convert(self.source)
        self.assertTrue(report["errors"])
        self.assertEqual(2, report["coverage"]["excludedPriceVariations"])

    def test_three_decimal_source_price_remains_exact_blocker_not_regular_price(self):
        self.variable()
        self.source["records"][1]["meta"].update(_price="9.999", _sale_price="9.999", _regular_price="19.99")
        _, report = convert(self.source)
        blocker = next(b for b in report["blockers"] if b["code"] == "unsupported-source-price")
        self.assertEqual("20", blocker["id"])
        self.assertEqual("9.999", blocker["sourcePrice"])
        self.assertEqual("19.99", blocker["sourcePrices"]["_regular_price"])
        self.assertEqual("9.999", self.source["records"][1]["meta"]["_price"])
        self.assertTrue(report["errors"])

    def test_invalid_prices_do_not_become_zero(self):
        for value in [
            "garbage",
            "",
            None,
            "-1",
            "NaN",
            "Infinity",
            "0.001",
            "10000000000",
        ]:
            with self.subTest(value=value), self.assertRaises(CatalogError):
                money(value)
        self.assertEqual(0, money("0"))
        self.assertEqual(9999999999.99, money("9999999999.99"))

    def test_php_unicode_length_and_object_rejection(self):
        value = {"尺寸": {"name": "尺寸", "value": "小号 | 大号", "is_variation": 1}}
        self.assertEqual(value, php_attributes(php(value)))
        with self.assertRaises(CatalogError):
            php_attributes('O:8:"Exploit":0:{}')

    def test_catalog_progress_preserves_error_and_blocker_source_messages(self):
        from types import SimpleNamespace
        from unittest.mock import patch

        import run

        for errors, blockers in (
            ([], [{"origin": "kids_base", "id": "279", "message": "全部规格不可售"}]),
            ([{"origin": "games_base", "id": "911", "message": "三位小数金额"}], []),
            (
                [{"origin": "games_base", "id": "911", "message": "三位小数金额"}],
                [{"origin": "games_base", "id": "556", "message": "来源缺少金额"}],
            ),
        ):
            with self.subTest(errors=errors, blockers=blockers):
                (self.root / "catalog-report.json").write_text(
                    json.dumps({"errors": errors, "blockers": blockers})
                )
                with (
                    patch.object(
                        run.subprocess,
                        "run",
                        return_value=SimpleNamespace(returncode=1),
                    ),
                    self.assertRaises(RuntimeError) as failed,
                ):
                    run.execute(self.root, "catalog", 1)
                text = str(failed.exception)
                for message in errors + blockers:
                    self.assertIn(message["origin"] + " / " + message["id"], text)
                    self.assertIn(message["message"], text)

    def test_cli_failure_removes_stale_catalog_and_writes_report(self):
        (self.root / "source.json").write_text(json.dumps(self.source))
        self.assertEqual(0, main([str(self.root)]))
        self.source["records"][0]["meta"]["_price"] = "NaN"
        (self.root / "source.json").write_text(json.dumps(self.source))
        self.assertEqual(1, main([str(self.root)]))
        self.assertFalse((self.root / "catalog.json").exists())
        self.assertTrue(json.loads((self.root / "catalog-report.json").read_text())["errors"])


if __name__ == "__main__":
    unittest.main()
