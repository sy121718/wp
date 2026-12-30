"""通用样式提取和消费者回归；不联网、不执行来源代码、不访问业务库。"""

import hashlib
import importlib.util
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import presets


class TestPresets(unittest.TestCase):
    def test_tool_version_is_bound_to_loaded_module(self):
        source = self.root / "presets_probe.py"
        source.write_bytes(Path(presets.__file__).read_bytes())

        def load_module():
            spec = importlib.util.spec_from_file_location("presets_probe", source)
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            return module

        old_module = load_module()
        old_hash = old_module.tool_version()
        source.write_text(source.read_text() + "\n# 模拟磁盘上的新版本\n")
        new_hash = hashlib.sha256(source.read_bytes()).hexdigest()
        self.assertNotEqual(old_hash, new_hash)
        self.assertEqual(old_module.tool_version(), old_hash)
        self.assertEqual(load_module().tool_version(), new_hash)

    def test_wrong_input_type_is_explicit(self):
        with self.assertRaises(TypeError):
            presets.validate_settings([])
        with self.assertRaises(TypeError):
            presets.tokens_from_json({"settings": []}, "theme.json")

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)

    def inspection(self, content, suffix="css"):
        digest = hashlib.sha256(content.encode()).hexdigest()
        source = self.root / "static" / digest[:16]
        source.mkdir(parents=True, exist_ok=True)
        file = source / ("theme." + suffix)
        file.write_text(content)
        inspection = self.root / "inspections" / (digest + ".json")
        presets.save_json(
            inspection,
            {
                "sha256": digest,
                "staticDirectory": str(source),
                "file": str(self.root / "packages/Example/example.zip"),
                "presetTypes": {"css": 1},
            },
        )
        return inspection

    def test_css_reads_actual_root_values_and_references(self):
        raw = ":root {--real:#123456;--primary-color:var(--real);--body-font-family:Inter, sans-serif;--button-padding-x:20px} .other{--text-color:#ffffff}"
        settings, evidence = presets.tokens_from_css(raw, "theme/style.css")
        self.assertEqual(settings["colors"], {"primary": "#123456"})
        self.assertEqual(settings["button"]["paddingX"], "20px")
        self.assertTrue(all(row["sha256"] == hashlib.sha256(raw.encode()).hexdigest() for row in evidence))
        self.assertNotIn("text", settings["colors"])

    def test_css_unknown_cycles_and_urls_do_not_become_tokens(self):
        for raw in [
            ":root{--unrelated:red}",
            ":root{--primary-color:var(--primary-color)}",
            ":root{--primary-color:url(https://example.test/a)}",
        ]:
            with self.assertRaises(ValueError):
                presets.tokens_from_css(raw, "theme.css")

    def test_invalid_hex_never_produces_a_style(self):
        for color in ["#12345", "#1234567", "#12", "#123456789"]:
            with self.assertRaises(ValueError):
                presets.tokens_from_css(":root{--primary-color:" + color + "}", "theme.css")
        for color in ["#123", "#1234", "#123456", "#12345678"]:
            self.assertEqual(
                presets.tokens_from_css(":root{--primary-color:" + color + "}", "theme.css")[0]["colors"][
                    "primary"
                ],
                color,
            )

    def test_fse_palette_fonts_button_padding_and_hover(self):
        source = {
            "settings": {
                "color": {"palette": [{"slug": "brand", "color": "#123456"}]},
                "typography": {"fontFamilies": [{"slug": "body", "fontFamily": "Inter, sans-serif"}]},
            },
            "styles": {
                "color": {"text": "var:preset|color|brand"},
                "typography": {"fontFamily": "var(--wp--preset--font-family--body)"},
                "elements": {"link": {":hover": {"color": {"text": "#654321"}}}},
                "blocks": {
                    "core/button": {
                        "spacing": {
                            "padding": {"left": "20px", "right": "20px", "top": "10px", "bottom": "10px"}
                        },
                        "border": {"radius": "8px"},
                    }
                },
            },
        }
        settings, evidence = presets.tokens_from_json(source, "theme.json")
        self.assertEqual(settings["colors"]["text"], "#123456")
        self.assertEqual(settings["typography"]["body"]["fontFamily"], "Inter, sans-serif")
        self.assertEqual(settings["typography"]["link"]["hoverColor"], "#654321")
        self.assertEqual(settings["button"], {"radius": "8px", "paddingX": "20px", "paddingY": "10px"})
        self.assertTrue(any(" -> settings.color.palette" in row["expression"] for row in evidence))
        source["styles"]["blocks"]["core/button"]["spacing"]["padding"]["right"] = "40px"
        self.assertNotIn("paddingX", presets.tokens_from_json(source, "theme.json")[0]["button"])

    def test_export_uses_existing_import_shapes_and_requires_evidence(self):
        settings, evidence = presets.tokens_from_css(":root{--primary-color:#123456}", "theme.css")
        package = presets.export_library(self.root, "Example", "example", settings, evidence)
        self.assertEqual(package["format"], "go-wp-site-theme-v1")
        self.assertEqual(len(package["pages"]), 1)
        self.assertEqual({row["entityType"] for row in package["templates"]}, {"header", "footer"})
        self.assertEqual(json.loads((self.root / "presets/example.json").read_text()), settings)
        self.assertNotIn("theme.css", json.dumps(package))
        self.assertNotIn("evidence", package)
        with self.assertRaises(ValueError):
            presets.style_package("Example", "example", settings, [])
        with self.assertRaises(ValueError):
            presets.validate_settings({"schemaVersion": 1, "tokens": {"spacing": "20px"}})

    def test_inspection_generated_and_idempotent_ledger(self):
        path = self.inspection(":root{--primary-color:#123456}")
        ledger = {"entries": {}}
        self.assertTrue(presets.consume_once(self.root, ledger))
        self.assertFalse(presets.consume_once(self.root, ledger))
        row = ledger["entries"][path.stem]
        self.assertEqual(row["state"], "mapped")
        self.assertIn("generated", row["mapped"][0]["validation"])
        self.assertTrue((self.root / "native/index.html").exists())

    def test_backend_css_is_excluded_but_frontend_and_fse_remain(self):
        text = ":root{--primary-color:#123456}"
        path = self.inspection(text)
        static = Path(json.loads(path.read_text())["staticDirectory"])
        (static / "theme.css").unlink()
        frontend = {
            "rey/assets/css/theme.css",
            "rey/assets/css/theme-rtl.css",
            "plugins/front-plugin/assets/css/theme.css",
            "theme/assets/css/editorial.css",
        }
        backend = {
            "rey/assets/css/editor.css",
            "rey/assets/css/rey-admin.css",
            "rey-plugins/rey-core/rey-core/assets/css/admin.css",
            "rey-plugins/rey-core/rey-core/assets/css/admin-rtl.css",
            "theme/inc/customizer/styles.css",
            "theme/assets/css/customizer-controls.min.css",
            "theme/admin/assets/styles.css",
            "theme/block-editor/styles.css",
        }
        for relative in frontend | backend:
            file = static / relative
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(text)
        fse = "xstore/templates-gutenberg/theme.json"
        presets.save_json(static / fse, {"styles": {"color": {"text": "#123456"}}})
        result = presets.process_inspection(path, self.root)
        self.assertEqual({sample["source"] for sample in result["mapped"]}, frontend | {fse})
        excluded = {row["source"]: row for row in result["unsupported"]}
        self.assertEqual(excluded.keys(), backend)
        for row in excluded.values():
            self.assertIn("前台", row["reason"])
            self.assertEqual(row["sha256"], hashlib.sha256(text.encode()).hexdigest())
        self.assertEqual(result["state"], "mapped")

    def test_unsupported_and_broken_json_are_not_mapped(self):
        path = self.inspection(".card{background:#fff}")
        self.assertEqual(presets.process_inspection(path, self.root)["state"], "unsupported")
        path = self.inspection("{broken", "json")
        self.assertEqual(presets.process_inspection(path, self.root)["state"], "error")
        raw = json.loads(path.read_text())
        raw["staticDirectory"] = str(self.root.parent)
        presets.save_json(path, raw)
        with self.assertRaises(ValueError):
            presets.process_inspection(path, self.root)

    def test_watch_drains_then_stops_and_preserves_producer_failure(self):
        self.inspection(":root{--primary-color:#123456}")
        with (
            patch.object(presets, "producer_state", side_effect=["active", "inactive"]),
            patch.object(presets.time, "sleep"),
        ):
            self.assertEqual(presets.watch(self.root, "producer.service"), 0)
        with patch.object(presets, "producer_state", return_value="failed"):
            self.assertEqual(presets.watch(self.root, "producer.service"), 1)
        state = json.loads((self.root / "native/state.json").read_text())
        self.assertIn("producerFailure", state)
        self.assertEqual(state["producerState"], "failed")

    def test_watch_restart_clears_old_terminal_markers_but_preserves_errors(self):
        entries = {"previous-source": {"state": "error", "error": "保留来源错误"}}
        state_file = self.root / "native/state.json"
        for terminal in ["inactive", "failed"]:
            with self.subTest(terminal=terminal):
                presets.save_json(
                    state_file,
                    {
                        "entries": entries,
                        "producerState": "failed",
                        "producerFailure": "上轮下载失败",
                        "sourceFailure": "上轮来源为空",
                        "finishedAt": "上轮结束时间",
                    },
                )

                def assert_current_round_running(_interval):
                    running = json.loads(state_file.read_text())
                    self.assertEqual(running["producerState"], "active")
                    self.assertEqual(running["entries"], entries)
                    for marker in ["producerFailure", "sourceFailure", "finishedAt"]:
                        self.assertNotIn(marker, running)

                with (
                    patch.object(presets, "producer_state", side_effect=["active", terminal]),
                    patch.object(presets.time, "sleep", side_effect=assert_current_round_running),
                ):
                    self.assertEqual(presets.watch(self.root, "producer.service"), 1)
                state = json.loads(state_file.read_text())
                self.assertEqual(state["entries"], entries)
                self.assertNotIn("sourceFailure", state)
                self.assertEqual("producerFailure" in state, terminal == "failed")
                self.assertNotEqual(state["finishedAt"], "上轮结束时间")

    def test_empty_producer_does_not_look_complete(self):
        with patch.object(presets, "producer_state", return_value="inactive"):
            self.assertEqual(presets.watch(self.root, "producer.service"), 1)
        self.assertIn("sourceFailure", json.loads((self.root / "native/state.json").read_text()))

    def test_unexpected_package_failure_is_logged_and_recorded(self):
        path = self.inspection(":root{--primary-color:#123456}")
        ledger = {"entries": {}}
        with (
            patch.object(presets, "process_inspection", side_effect=RuntimeError("检查失败")),
            self.assertLogs(presets.__name__, level="ERROR") as logs,
        ):
            self.assertTrue(presets.consume_once(self.root, ledger))
        self.assertIn("静态样式提取失败", logs.output[0])
        self.assertEqual(ledger["entries"][path.stem]["state"], "error")
        self.assertEqual(ledger["entries"][path.stem]["error"], "检查失败")


if __name__ == "__main__":
    unittest.main()
