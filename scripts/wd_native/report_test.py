"""旧技术记录与WD原版结构还原状态分开，不改来源状态与原生包。"""

import json
import tempfile
import unittest
from pathlib import Path

from lxml import html
from report import report, snapshot


class ReportTest(unittest.TestCase):
    def test_passed_technical_fact_keeps_independent_rework_state(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            work = root / "work/keyboards"
            work.mkdir(parents=True)
            output = root / "output"
            (output / "old-result").mkdir(parents=True)
            (output / "old-result/index.html").write_text("<h1>旧技术结果</h1>")
            (work / "download.json").write_text(json.dumps({"state": "ready", "images": 4}))
            raw = json.dumps({"state": "passed", "folder": "old-result", "products": 2})
            (work / "status.json").write_text(raw)
            config = {"output": str(output), "accepted": {}}
            versions = {"keyboards": {"title": "Test <kbd>", "base": "keyboards_base"}}
            item = snapshot(root, config, versions)[0]
            self.assertEqual("passed", item["state"])
            self.assertEqual("pending-rework", item["structureState"])
            self.assertEqual("generic-layout-rebuild", item["implementation"])
            report(root, config, versions)
            state = json.loads((output / "进度.json").read_text())
            self.assertEqual({"passed": 1}, state["counts"])
            self.assertEqual({"pending-rework": 1}, state["structureCounts"])
            self.assertEqual(raw, (work / "status.json").read_text())
            doc = html.fromstring((output / "index.html").read_text())
            text = doc.text_content()
            self.assertIn("通用布局重建", text)
            self.assertIn("技术检查通过", text)
            self.assertIn("WD原版结构待重做", text)
            self.assertIn("Test <kbd>", text)
            self.assertIn("Furniture2", text)
            self.assertFalse(doc.xpath('//a[contains(@href,"wd-fidelity")]'))
            self.assertEqual("old-result/theme.zip", doc.xpath("//a[@download]/@href")[0])

    def test_accepted_sample_remains_reserved_and_requires_separate_structure_review(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            original = root / "original.json"
            original.write_text('{"source":"unchanged"}')
            config = {"output": str(root / "output"), "accepted": {"plants": str(original)}}
            before = json.dumps(config, sort_keys=True)
            versions = {"plants": {"title": "Plants", "base": "plants_base"}}
            report(root, config, versions)
            item = json.loads((root / "output/进度.json").read_text())["items"][0]
            self.assertEqual("accepted", item["state"])
            self.assertEqual("pending-review", item["structureState"])
            self.assertEqual("original-sample", item["implementation"])
            self.assertEqual(before, json.dumps(config, sort_keys=True))
            self.assertEqual('{"source":"unchanged"}', original.read_text())


if __name__ == "__main__":
    unittest.main()


class UniversalReportTest(unittest.TestCase):
    def test_three_axes_and_source_fingerprint_staleness(self):
        from batch_plan import digest
        from sources import save

        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            work = root / "work/plants"
            output = root / "output"
            config = {"pipeline": "wd-universal-v1", "sourceVersion": "test Elementor", "output": str(output)}
            versions = {"plants": {"title": "Plants <native>", "base": "plants_base"}}
            save(
                root / "plan.json",
                {
                    "codeSHA256": "code1",
                    "themes": [{"slug": "plants", "inputSHA256": "source1", "blockers": [], "partial": []}],
                },
            )
            save(
                work / "status.json",
                {
                    "state": "passed",
                    "scope": "full",
                    "sourceFingerprint": digest({"input": "source1", "scope": "full"}),
                    "fingerprint": digest({"input": "source1", "scope": "full"}),
                    "codeSHA256": "code1",
                    "technicalState": "passed",
                    "structureState": "pending-review",
                    "bindingsState": "pending",
                    "structurePassed": True,
                    "bindingsPassed": True,
                    "folder": "candidate",
                },
            )
            (output / "candidate").mkdir(parents=True)
            (output / "candidate/index.html").write_text("candidate")
            original = (work / "status.json").read_bytes()
            report(root, config, versions)
            state = json.loads((output / "进度.json").read_text())
            item = state["items"][0]
            self.assertEqual(item["technicalState"], "passed")
            self.assertFalse(item["structurePassed"])
            self.assertFalse(item["bindingsPassed"])
            self.assertEqual(item["structureState"], "pending-review")
            self.assertEqual(item["bindingsState"], "pending")
            self.assertEqual(original, (work / "status.json").read_bytes())
            save(
                root / "plan.json",
                {"codeSHA256": "code2", "themes": [{"slug": "plants", "inputSHA256": "source2"}]},
            )
            report(root, config, versions)
            item = json.loads((output / "进度.json").read_text())["items"][0]
            self.assertEqual(item["technicalState"], "stale")
            self.assertNotIn("candidate.zip", (output / "index.html").read_text())
            self.assertIn("Plants &lt;native&gt;", (output / "index.html").read_text())
