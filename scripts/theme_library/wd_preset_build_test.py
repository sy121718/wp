"""独立预设的可移植化与依赖拒绝回归；真实Go集成另跑构建命令。"""

import base64
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase

from wd_preset_build import (
    ASSET_PREFIX,
    checked_local,
    image_asset,
    local_link,
    portable_document,
)


class PresetBuildTest(TestCase):
    def test_media_bytes_are_hashed_and_missing_or_wrong_mime_rejected(self):
        png = b"\x89PNG\r\n\x1a\n" + b"fixture"
        media = {
            "url": "/storage/logo.png",
            "base64": base64.b64encode(png).decode(),
            "mimeType": "image/png",
        }
        doc = {"root": [{"id": "x", "type": "core.image", "props": {"src": {"desktop": media["url"]}}}]}
        result, assets, _ = portable_document(doc, "test", [media], {})
        self.assertEqual(next(iter(assets.values()))[0], png)
        self.assertTrue(result["root"][0]["props"]["src"]["desktop"].startswith(ASSET_PREFIX))
        media["mimeType"] = "image/jpeg"
        with self.assertRaisesRegex(ValueError, "MIME"):
            image_asset(media)
        with self.assertRaisesRegex(ValueError, "storage"):
            portable_document(doc, "test", [], {})

    def test_fonts_inherit_target_and_source_theme_does_not_overwrite(self):
        doc = {
            "settings": {
                "themeOverride": {"colors": {"text": "red"}},
                "structure": {"headerTemplateId": "a"},
            },
            "root": [
                {
                    "id": "x",
                    "props": {
                        "advanced": {
                            "typography": {
                                "fontFamily": {"desktop": "Source"},
                                "fontSize": {"desktop": "18px"},
                            }
                        }
                    },
                }
            ],
        }
        out, _, _ = portable_document(doc, "test", [], {})
        self.assertNotIn("themeOverride", out["settings"])
        self.assertNotIn("structure", out["settings"])
        typo = out["root"][0]["props"]["advanced"]["typography"]
        self.assertNotIn("fontFamily", typo)
        self.assertEqual(typo["fontSize"]["desktop"], "18px")
        self.assertIn("themeOverride", doc["settings"])

    def test_node_ids_and_actions_stay_linked_without_cross_role_collision(self):
        doc = {"root": [{"id": "x", "props": {"targetNodeId": "y"}, "children": [{"id": "y", "props": {}}]}]}
        header, _, _ = portable_document(doc, "demo", [], {}, "header")
        footer, _, _ = portable_document(doc, "demo", [], {}, "footer")
        self.assertEqual(header["root"][0]["props"]["targetNodeId"], header["root"][0]["children"][0]["id"])
        self.assertNotEqual(header["root"][0]["id"], footer["root"][0]["id"])

    def test_demo_links_are_portable_and_target_mapping_stays_safe(self):
        for value, expected in [
            ("/wd-demo", "/"),
            ("/wd-demo/cart", "/cart"),
            ("/products/wd-demo-chair", "/products"),
            ("#menu", "#menu"),
        ]:
            self.assertEqual(local_link(value, "demo", {}), expected)
        self.assertEqual(local_link("/wd-demo/cart", "demo", {"/wd-demo/cart": "/basket"}), "/basket")
        for value in (
            "javascript:alert(1)",
            "//evil.test",
            "https://user:secret@example.com",
            "/wd-other/cart",
        ):
            with self.assertRaises(ValueError):
                local_link(value, "demo", {})

    def test_entity_references_and_remote_media_and_scripts_are_rejected(self):
        for props in (
            {"panelBlockId": "source-id"},
            {"src": "https://example.test/image.png"},
            {"html": "<script>alert(1)</script>"},
        ):
            with self.assertRaises(ValueError):
                portable_document({"root": [{"id": "x", "props": props}]}, "test", [], {})

    def test_dependency_path_must_not_escape_root(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "document.json").write_text("{}")
            self.assertEqual(checked_local(root, "document.json"), root / "document.json")
            for value in ("../document.json", str(root / "document.json"), "missing.json"):
                with self.assertRaises(ValueError):
                    checked_local(root, value)
