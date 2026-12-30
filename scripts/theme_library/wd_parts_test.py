"""结构去重与验证边界；原生正例另用实际Go校验器集成验证。"""

import copy
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase
from unittest.mock import patch

from wd_parts import (
    canonical,
    digest,
    export_parts,
    file_sha,
    node_tree,
    normalize,
    skeleton_payload,
    validated_wrapper,
)


def native_node(color="#111", text="Alpha", identity="n1"):
    return {
        "type": "core.container",
        "id": identity,
        "props": {
            "layout": {
                "engine": "flex",
                "flex": {"direction": {"desktop": "row", "mobile": "column"}, "gap": {"desktop": "20px"}},
            },
            "advanced": {"backgroundColor": {"desktop": color}},
        },
        "children": [{"type": "core.text", "id": identity + "t", "props": {"text": text}, "children": []}],
    }


def source_theme(slug="a"):
    return {
        "slug": slug,
        "sourceHashes": {},
        "requirements": {"footerMode": "hidden"},
        "documents": [
            {
                "key": "header:h",
                "kind": "header",
                "recordId": "h",
                "role": "header",
                "activity": "selected",
                "source": "a/header.json",
                "sourceField": "$.structure",
                "settings": {},
                "nodes": [{"nodeID": "r", "type": "row", "settings": {"height": 60}, "children": []}],
            }
        ],
        "pageHeaders": {"a:1": "h"},
        "issues": [],
    }


def wrapper(root, theme, role="header"):
    doc = {"root": [native_node()], "settings": {}}
    template = {"key": role, "draftDocument": doc, "entityType": "block", "templateRole": "detail"}
    file = root / (role + "-document.json")
    file.write_bytes(canonical(doc))
    data = {
        "source": {"slug": theme["slug"], "recordId": "h", "sourceHashes": theme["sourceHashes"]},
        "template": template,
        "settings": {},
        "media": [],
        "validated": True,
        "verification": {
            "status": "passed",
            "method": "builder.ValidatePage",
            "inputSHA256": digest(template),
            "documentFile": file.name,
            "documentSHA256": file_sha(file),
        },
    }
    path = root / (role + ".json")
    path.write_bytes(canonical(data))
    return path, data


class PartsTest(TestCase):
    def test_content_similarity_preserves_style_and_device_structure(self):
        a = native_node()
        b = native_node(text="Beta", identity="other")
        self.assertEqual(node_tree([a], True), node_tree([b], True))
        b["props"]["advanced"]["backgroundColor"]["desktop"] = "#fff"
        self.assertNotEqual(node_tree([a], True), node_tree([b], True))
        self.assertEqual(
            skeleton_payload({"template": {"draftDocument": {"root": [a]}}}, "native"),
            skeleton_payload({"template": {"draftDocument": {"root": [b]}}}, "native"),
        )
        b["props"]["advanced"]["hideOn"] = {"mobile": True}
        self.assertNotEqual(
            skeleton_payload({"template": {"draftDocument": {"root": [a]}}}, "native"),
            skeleton_payload({"template": {"draftDocument": {"root": [b]}}}, "native"),
        )

    def test_hex_colors_are_not_mistaken_for_anchor_links(self):
        self.assertEqual(
            normalize({"color": "#fff", "url": "#part"}, True), {"color": "#fff", "url": "<link>"}
        )

    def test_panel_keys_are_identity_but_panel_topology_is_preserved(self):
        a = {
            "id": "a",
            "type": "core.nav",
            "props": {"items": [{"label": "A", "panelKey": "one"}], "panels": [{"key": "one"}]},
            "children": [native_node()],
        }
        b = copy.deepcopy(a)
        b["id"] = "b"
        b["props"]["panels"][0]["key"] = "two"
        b["props"]["items"][0]["panelKey"] = "two"
        self.assertEqual(node_tree([a], True), node_tree([b], True))
        b["children"].append(native_node())
        self.assertNotEqual(
            skeleton_payload({"template": {"draftDocument": {"root": [a]}}}, "native"),
            skeleton_payload({"template": {"draftDocument": {"root": [b]}}}, "native"),
        )

    def test_string_layout_and_non_menu_items_are_supported(self):
        rows = [
            {
                "id": "s",
                "type": "core.slider",
                "props": {"layout": "carousel", "items": ["one", "two"]},
                "children": [],
            }
        ]
        sk = skeleton_payload({"template": {"draftDocument": {"root": rows}}}, "native")
        self.assertEqual(sk["nodes"][0]["layoutKind"], "carousel")
        self.assertNotIn("menuTopology", sk["nodes"][0])
        self.assertEqual(sk["nodes"][0]["repeaterItems"], 2)

    def test_validated_boolean_cannot_replace_evidence_or_go_call(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            theme = source_theme()
            path, data = wrapper(root, theme)
            with patch(
                "wd_parts.run_validator", return_value={"status": "passed", "method": "builder.ValidatePage"}
            ) as check:
                entry = validated_wrapper(path, theme, root / "go-validator")
                self.assertEqual(entry["status"], "document-validated")
                check.assert_called_once()
            data["verification"]["inputSHA256"] = "0" * 64
            path.write_bytes(canonical(data))
            with self.assertRaisesRegex(ValueError, "摘要"):
                validated_wrapper(path, theme, None)
            data["verification"] = {}
            path.write_bytes(canonical(data))
            with self.assertRaises(ValueError):
                validated_wrapper(path, theme, None)

    def test_tampered_document_and_traversal_and_unknown_record_rejected(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            theme = source_theme()
            path, data = wrapper(root, theme)
            data["source"]["recordId"] = "not-source"
            path.write_bytes(canonical(data))
            with self.assertRaisesRegex(ValueError, "recordId"):
                validated_wrapper(path, theme, None)
            data["source"]["recordId"] = "h"
            data["verification"]["documentFile"] = "../outside.json"
            path.write_bytes(canonical(data))
            with self.assertRaises(ValueError):
                validated_wrapper(path, theme, None)

    def test_widget_footer_has_explicit_source_mode_and_list(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            theme = source_theme()
            theme["requirements"]["footerMode"] = "widgets"
            theme["footerWidgets"] = []
            path, data = wrapper(root, theme, "footer")
            data["source"]["recordId"] = "widgets"
            path.write_bytes(canonical(data))
            with patch("wd_parts.run_validator", return_value={"status": "passed"}):
                self.assertEqual(validated_wrapper(path, theme, root / "go")["recordId"], "widgets")
            theme["requirements"]["footerMode"] = "html_block"
            with self.assertRaises(ValueError):
                validated_wrapper(path, theme, None)

    def test_export_keeps_inventory_hidden_and_unique_variants(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            a = source_theme()
            b = copy.deepcopy(a)
            b["slug"] = "b"
            b["documents"][0]["activity"] = "library"
            b["documents"][0]["nodes"][0]["settings"]["background_color"] = "#fff"
            path = root / "scan.json"
            path.write_bytes(canonical({"format": "wd-source-scan-v1", "themes": [a, b]}))
            result = export_parts(path, root / "parts")
            headers = [e for e in result["entries"] if e["role"] == "header"]
            self.assertEqual(len(headers), 2)
            self.assertEqual(len({h["skeletonGroup"] for h in headers}), 1)
            self.assertEqual(len({h["exactGroup"] for h in headers}), 2)
            self.assertEqual(result["counts"]["hidden"], 2)
            self.assertEqual({h["activity"] for h in headers}, {"selected", "library"})
            self.assertIn("只看同组", (root / "parts/index.html").read_text())
            for e in headers:
                self.assertTrue((root / "parts" / e["file"]).is_file())
