"""独立部件不依赖首页通过；验证回执、媒体闭包、隐藏与旧结果隔离。"""

import base64
import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from types import SimpleNamespace
from unittest.mock import patch

import wd_part_export as tool
from sources import read, save, sha


class FakeTheme:
    def __init__(self, source, catalog, seed):
        if seed is not None or source["conversionScope"] != "structure":
            raise ValueError("不能使用种子首页")
        self.catalog = catalog
        self.sections = SimpleNamespace(
            resolved=SimpleNamespace(sources={"source.xml": "sha"}),
            report={"header": "head-1", "footer": None, "nodes": [], "sourceBindings": []},
        )
        self.pack = {"settings": {"colors": {"primary": "#123456"}}, "fontLicenses": {}}
        self.media = {
            "/storage/atelier/logo.png": {
                "url": "/storage/atelier/logo.png",
                "mimeType": "image/png",
                "fileName": "logo.png",
                "base64": base64.b64encode(b"provided-image").decode(),
            }
        }

    def source_part(self, role):
        if role == "footer":
            if self.catalog.get("widgets"):
                return {
                    "key": "footer",
                    "draftDocument": {
                        "root": [{"id": "foot", "type": "core.text", "props": {"text": "来源widget内容"}}]
                    },
                }
            return None
        return {
            "key": "header",
            "draftDocument": {
                "root": [
                    {"id": "logo", "type": "core.image", "props": {"url": "/storage/atelier/logo.png"}},
                    {
                        "id": "nav",
                        "type": "core.nav",
                        "props": {"items": [{"label": "Shop", "link": "/shop"}]},
                    },
                ]
            },
        }

    def source_documents(self):
        raise AssertionError("不得调用首页构造")


class PartExportTest(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.work = self.root / "work/theme"
        save(self.work / "source.json", {"slug": "theme"})
        save(self.work / "catalog.json", {})
        self.output = tool.protect_output(self.root / "parts", [self.root / "work"])
        self.source = {
            "sourceHashes": {"source.xml": "sha"},
            "documents": [
                {
                    "role": "header",
                    "selection": "selected",
                    "recordId": "head-1",
                    "sourceField": "actual-header",
                },
                {
                    "role": "header",
                    "selection": "selected",
                    "recordId": "other-header",
                    "sourceField": "other-page-header",
                },
            ],
        }

    def check(self, file):
        return {"status": "passed", "documentSHA256": sha(file), "method": "builder.ValidatePage"}

    def export(self, checker=None):
        with patch.object(tool, "code_fingerprint", return_value="code"):
            return tool.export_theme(
                self.work,
                self.source,
                "8.6.11 Elementor",
                self.output,
                checker or self.check,
                FakeTheme,
                "code",
            )

    def test_home_not_constructed_and_wrapper_matches_consumers(self):
        before = {p.name: sha(p) for p in self.work.glob("*.json")}
        result = self.export()
        self.assertEqual([r["status"] for r in result], ["validated-document", "hidden"])
        item = read(self.output / "theme/header.json")
        self.assertTrue(item["validated"])
        self.assertEqual(item["source"]["sourceFields"], ["actual-header"])
        self.assertEqual(item["verification"]["inputSHA256"], tool.digest(item["template"]))
        self.assertEqual(
            item["verification"]["documentSHA256"], sha(self.output / "theme/header-document.json")
        )
        self.assertEqual(len(item["media"]), 1)
        self.assertTrue(any(d.get("value") == "/shop" for d in item["dependencies"]))
        self.assertFalse(item["verification"]["technicalPassed"])
        self.assertFalse((self.output / "theme/footer.json").exists())
        self.assertEqual(before, {p.name: sha(p) for p in self.work.glob("*.json")})

    def test_widgets_footer_identity_is_explicit_and_not_a_fake_cms_block(self):
        save(self.work / "catalog.json", {"widgets": True})
        self.source["requirements"] = {"footerMode": "widgets"}
        self.source["footerWidgets"] = [
            {"sidebar": "footer-1", "sourceField": "$.footer-1.widgets.text-1", "type": "text"}
        ]
        self.export()
        item = read(self.output / "theme/footer.json")
        self.assertEqual(item["source"]["recordId"], "widgets")
        self.assertEqual(item["source"]["footerMode"], "widgets")
        self.assertEqual(item["source"]["footerWidgets"], self.source["footerWidgets"])
        self.source["footerWidgets"] = None
        result = self.export()
        self.assertEqual(result[1]["status"], "failed")
        self.assertFalse((self.output / "theme/footer.json").exists())

    def test_hidden_footer_does_not_export_prefooter_returned_by_mapper(self):
        save(self.work / "catalog.json", {"widgets": True})
        self.source["requirements"] = {"footerMode": "widgets"}
        self.source["footerWidgets"] = []
        self.export()
        self.assertTrue((self.output / "theme/footer.json").exists())
        self.source["requirements"]["footerMode"] = "hidden"
        self.source["documents"].append(
            {
                "key": "prefooter",
                "role": "prefooter",
                "selection": "selected",
                "recordId": "pre1",
                "sourceField": "source.prefooter",
            }
        )
        result = self.export()
        self.assertEqual(result[1]["status"], "hidden")
        self.assertEqual(result[1]["prefooter"][0]["recordId"], "pre1")
        self.assertFalse((self.output / "theme/footer.json").exists())
        self.assertFalse((self.output / "theme/footer-document.json").exists())
        self.assertEqual(len(list((self.output / "history/theme/footer").glob("*/footer.json"))), 1)

    def test_failed_new_validation_removes_old_active_wrapper_and_keeps_history(self):
        self.export()

        def failure(_):
            raise ValueError("真实原生节点不合法")

        result = self.export(failure)
        self.assertEqual(result[0]["status"], "failed")
        self.assertFalse((self.output / "theme/header.json").exists())
        self.assertEqual(len(list((self.output / "history/theme/header").glob("*/header.json"))), 1)

    def test_partial_rerun_manifest_preserves_other_stations_and_unselected_role(self):
        before = [
            {"slug": slug, "role": role, "status": "validated-document"}
            for slug in ("a", "b")
            for role in ("header", "footer")
        ]
        changed = {"slug": "a", "role": "footer", "status": "hidden"}
        merged = tool.merge_manifest_items(before, [changed], ["a"], ["footer"])
        by_key = {(x["slug"], x["role"]): x for x in merged}
        self.assertEqual(len(by_key), 4)
        self.assertEqual(by_key["a", "footer"], changed)
        for item in before:
            if (item["slug"], item["role"]) != ("a", "footer"):
                self.assertEqual(by_key[item["slug"], item["role"]], item)

    def test_output_protection_rejects_input_and_non_owned_directory(self):
        with self.assertRaises(ValueError):
            tool.protect_output(self.work, [self.root / "work"])
        unowned = self.root / "unowned"
        unowned.mkdir()
        (unowned / "original").write_text("retain")
        with self.assertRaises(ValueError):
            tool.protect_output(unowned, [self.root / "work"])
        self.assertEqual((unowned / "original").read_text(), "retain")

    def test_missing_media_or_false_check_receipt_cannot_claim_validated(self):
        with self.assertRaisesRegex(ValueError, "媒体依赖缺失"):
            tool.media_closure({"root": [{"props": {"url": "/storage/atelier/missing.png"}}]}, {}, {})
        result = self.export(lambda _: {"status": "passed", "documentSHA256": "different"})
        self.assertEqual(result[0]["status"], "failed")
        self.assertFalse((self.output / "theme/header.json").exists())


if __name__ == "__main__":
    unittest.main()
