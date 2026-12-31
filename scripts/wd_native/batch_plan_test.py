"""验证活动闭包、指纹失效、阶段重试与候选边界，不下载或连接数据库。"""

import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

import batch_plan
import run
from sources import read, save


def document(kind="heading", scope="home", role="home", selected=True):
    return {
        "key": role,
        "scope": scope,
        "role": role,
        "kind": "page",
        "selection": "selected" if selected else "inventory",
        "nodes": [
            {
                "nodeID": role + "1",
                "elType": "widget",
                "widgetType": kind,
                "sourceField": role + ".nodes[0]",
                "settings": {"title": "来源标题"},
            }
        ],
    }


def assess(domain, kind, settings):
    return {
        "type": kind,
        "domain": domain,
        "status": "mapped" if kind == "heading" else "blocked",
        "reason": "未注册" if kind != "heading" else "",
        "native": ["core.heading"] if kind == "heading" else [],
        "limits": [],
        "blockingFields": [],
    }


class BatchPlanTest(unittest.TestCase):
    def test_only_source_matched_missing_popup_can_be_a_structure_limitation(self):
        from capabilities import assess_component

        doc = document("wd_popup")
        doc["nodes"][0]["settings"] = {"content": "1570", "text": "Source trigger"}
        issue = {
            "severity": "error",
            "source": "wine/content-elementor.xml",
            "field": "home.nodes[0].settings.content",
            "code": "missing-popup-content",
            "structureCandidateAllowed": True,
            "nodeID": "home1",
            "widgetType": "wd_popup",
            "targetKind": "cms_block",
            "targetID": "1570",
            "reason": "missing source",
        }
        theme = {"slug": "wine", "documents": [doc], "issues": [issue]}
        result = batch_plan.analyze_theme(theme, assess_component)
        self.assertEqual(result["blockers"], [issue])
        self.assertEqual(result["structureBlockers"], [])
        self.assertEqual(result["structureLimitations"], [issue])
        for changes in (
            {"targetID": "999"},
            {"widgetType": "wd_text_block"},
            {"code": "other-reference"},
            {"field": "elsewhere.content"},
        ):
            with self.subTest(changes=changes):
                theme["issues"] = [{**issue, **changes}]
                self.assertTrue(batch_plan.analyze_theme(theme, assess_component)["structureBlockers"])

    def test_inventory_is_not_activity_and_conditional_template_is_separate(self):
        theme = {"slug": "test", "documents": [document(), document("unknown", selected=False)]}
        result = batch_plan.analyze_theme(theme, assess)
        self.assertTrue(result["candidate"])
        self.assertEqual(result["coverage"]["activeComponents"], 1)
        conditional = document("unknown", "template", "content-template", False)
        conditional["activity"] = "globalConditional"
        theme["documents"].append(conditional)
        result = batch_plan.analyze_theme(theme, assess)
        self.assertFalse(result["candidate"])
        self.assertFalse(result["structureBlockers"])
        self.assertEqual(result["blockers"][0]["sourceField"], "content-template.nodes[0]")
        theme["documents"][0]["nodes"][0]["widgetType"] = "unknown"
        self.assertTrue(batch_plan.analyze_theme(theme, assess)["structureBlockers"])

    def test_content_fingerprint_not_mtime(self):
        with TemporaryDirectory() as directory:
            root = Path(directory)
            path = root / "scripts/wd_native/test.py"
            path.parent.mkdir(parents=True)
            path.write_text("source1")
            first = batch_plan.code_fingerprint(root)
            path.touch()
            self.assertEqual(first, batch_plan.code_fingerprint(root))
            path.write_text("source2")
            self.assertNotEqual(first, batch_plan.code_fingerprint(root))

    def test_runtime_inputs_invalidate_but_test_report_and_mtime_do_not(self):
        with TemporaryDirectory() as directory:
            root = Path(directory)
            css = root / "pkg/builder/components/nav/nav.css"
            css.parent.mkdir(parents=True)
            css.write_text("native-input-one")
            source = root / "scripts/wd_native"
            source.mkdir(parents=True)
            first = batch_plan.code_fingerprint(root)
            (source / "report.py").write_text("report-only")
            (source / "pipeline_test.py").write_text("test-only")
            css.touch()
            self.assertEqual(first, batch_plan.code_fingerprint(root))
            css.write_text("native-input-two")
            self.assertNotEqual(first, batch_plan.code_fingerprint(root))
            second = batch_plan.code_fingerprint(root)
            runtime = root / "internal/templates/static/js/enhance.js"
            runtime.parent.mkdir(parents=True)
            runtime.write_text("shared-runtime")
            self.assertNotEqual(second, batch_plan.code_fingerprint(root))

    def test_old_config_rejected_without_legacy_fallback(self):
        with TemporaryDirectory() as directory:
            path = Path(directory) / "config.json"
            save(path, {"output": directory})
            with self.assertRaisesRegex(ValueError, "旧批次"):
                batch_plan.configuration(path)

    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        seed = self.root / "seed.json"
        save(seed, {"format": "test"})
        self.config = {
            "pipeline": batch_plan.PIPELINE,
            "sourceVersion": "test Elementor",
            "seed": str(seed),
            "output": str(self.root / "output"),
        }
        self.versions = {"new-theme": {"title": "新主题", "base": "base"}}
        self.theme = {"slug": "new-theme", "sourceHashes": {"home.xml": "input1"}, "documents": [document()]}
        self.analysis = batch_plan.analyze_theme(self.theme, assess)
        self.store = type("Store", (), {"allow_fetch": False})()
        self.calls = []
        self.fail_catalog = False

    def prepare(self, work, config, version, store, scope):
        self.calls.append("prepare")
        save(work / "source.json", {"run": len(self.calls)})
        save(work / "media.json", {})
        save(work / "fonts/fonts.json", [])
        save(work / "resources.json", batch_plan.resource_snapshot(work, read(work / "analysis.json")))
        return ["source.json", "media.json", "resources.json"]

    def execute(self, work, stage, attempt):
        self.calls.append(stage)
        if stage == "catalog":
            if self.fail_catalog:
                raise ValueError("真实阶段错误")
            save(work / "catalog.json", {"groups": [], "input": read(work / "source.json")})
            save(
                work / "catalog-report.json",
                {
                    "errors": [],
                    "coverage": {"sourceProducts": 0, "sourceVariations": 0, "convertedSourceVariations": 0},
                },
            )
        elif stage == "convert":
            save(
                work / "theme.json",
                {
                    "products": [],
                    "pages": [],
                    "templates": [],
                    "media": [],
                    "input": read(work / "catalog.json"),
                },
            )
            save(work / "mapping.json", {})

    def process(self, code="code1", retry=False, scope="full"):
        with (
            patch.object(run, "prepare", side_effect=self.prepare),
            patch.object(run, "execute", side_effect=self.execute),
            patch.object(run, "report"),
            patch.object(run, "code_fingerprint", return_value=code),
            patch.object(
                run,
                "validate_candidate",
                side_effect=lambda work: (
                    save(work / "layout-validation.json", {"passed": True}),
                    ["layout-validation.json"],
                )[1],
            ),
        ):
            run.process(
                self.root,
                self.config,
                self.versions,
                self.theme,
                self.analysis,
                code,
                "convert",
                scope,
                self.store,
                retry,
            )
        return read(self.root / "work/new-theme/status.json")

    def test_stage_resume_and_code_change_invalidate_old_success(self):
        result = self.process()
        self.assertEqual(result["state"], "converted")
        self.assertFalse(result["structurePassed"])
        self.assertFalse(result["bindingsPassed"])
        self.process()
        self.assertEqual(self.calls, ["prepare", "catalog", "convert"])
        save(self.root / "work/new-theme/source.json", {"tampered": True})
        self.process()
        self.assertEqual(self.calls, ["prepare", "catalog", "convert"] * 2)
        self.process(code="code2")
        self.assertEqual(self.calls, ["prepare", "catalog", "convert"] * 3)
        self.assertEqual(read(self.root / "work/new-theme/status.json")["codeSHA256"], "code2")

    def test_failed_stage_requires_retry_and_preserves_successful_dependencies(self):
        self.fail_catalog = True
        self.assertEqual(self.process()["state"], "failed")
        self.fail_catalog = False
        self.assertEqual(self.process()["state"], "failed")
        self.assertEqual(self.calls, ["prepare", "catalog"])
        self.assertEqual(self.process(retry=True)["state"], "converted")
        self.assertEqual(self.calls, ["prepare", "catalog", "catalog", "convert"])

    def test_changed_code_during_stage_is_stale_not_passed(self):
        with (
            patch.object(run, "prepare", side_effect=self.prepare),
            patch.object(run, "execute", side_effect=self.execute),
            patch.object(run, "report"),
            patch.object(run, "code_fingerprint", return_value="new-code"),
        ):
            run.process(
                self.root,
                self.config,
                self.versions,
                self.theme,
                self.analysis,
                "old-code",
                "convert",
                "full",
                self.store,
            )
        result = read(self.root / "work/new-theme/status.json")
        self.assertEqual(result["state"], "stale")
        self.assertEqual(result["technicalState"], "stale")
        self.assertEqual(result["observedCodeSHA256"], "new-code")
        self.assertEqual(self.calls, [])
        self.assertFalse(result["structurePassed"])

    def test_structure_candidate_cannot_be_published_or_inherit_binding_pass(self):
        state = self.process(scope="structure")
        work = self.root / "work/new-theme"
        self.assertTrue((work / "layout-candidate.json").is_file())
        self.assertFalse((work / "theme.json").exists())
        self.assertEqual(state["templateState"], "incomplete")
        self.assertEqual(state["technicalState"], "not-run")


if __name__ == "__main__":
    unittest.main()
