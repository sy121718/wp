"""用最小来源验证队列、替换图和发布条件，不连接网络或业务库。"""

import json
import os
import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
from zipfile import ZipFile

import run
import sources
import verify
from branding import BRANDS, SYMBOLS
from report import report
from sources import fill_missing, media_kind, name_ok, save, sha, slide_refs


class TestPipeline(unittest.TestCase):
    def browser_probe(self, exit_code=0):
        tools = self.root / "browser-tools"
        tools.mkdir()
        (tools / "verify_browser.py").write_text(
            "import json, os, sys\n"
            "from pathlib import Path\n"
            "scratch = Path(os.environ['TMPDIR'])\n"
            "(scratch / 'profile').mkdir()\n"
            "print(json.dumps({'tmpdir': str(scratch), "
            "'child': os.environ['WD_NATIVE_VERIFY_CHILD']}), flush=True)\n"
            f"sys.exit({exit_code})\n"
        )
        return tools

    def test_browser_temp_is_short_independent_and_cleaned(self):
        tools = self.browser_probe()
        parent_tmp = self.root / ("long-theme-" + "a" * 90) / ".verify"
        parent_tmp.mkdir(parents=True)
        env = dict(os.environ, TMPDIR=str(parent_tmp), WD_NATIVE_VERIFY_CHILD="parent")
        scratch_paths = []
        with patch.object(verify, "TOOLS", tools):
            for _ in range(2):
                log = verify.run_browser(self.work, env)
                state = json.loads(log.read_text())
                scratch = Path(state["tmpdir"])
                self.assertEqual(scratch.parent, Path("/tmp"))
                self.assertLess(len(str(scratch)), 30)
                self.assertEqual(state["child"], "1")
                self.assertFalse(scratch.exists())
                scratch_paths.append(scratch)
        self.assertNotEqual(*scratch_paths)
        self.assertEqual(env["TMPDIR"], str(parent_tmp))
        self.assertEqual(env["WD_NATIVE_VERIFY_CHILD"], "parent")
        self.assertTrue(parent_tmp.exists())

    def test_failed_browser_keeps_log_and_cleans_short_temp(self):
        tools = self.browser_probe(exit_code=23)
        with (
            patch.object(verify, "TOOLS", tools),
            self.assertRaisesRegex(RuntimeError, "browser 失败，退出码 23"),
        ):
            verify.run_browser(self.work, dict(os.environ))
        log = self.work / "browser.log"
        self.assertTrue(log.exists())
        self.assertFalse(Path(json.loads(log.read_text())["tmpdir"]).exists())

    def test_document_validator_is_built_once_per_code_for_sibling_workers(self):
        calls = []

        def build(cmd, work, name, *args, **kwargs):
            calls.append(cmd)
            target = Path(cmd[cmd.index("-o") + 1])
            target.write_bytes(b"isolated-validator")
            log = work / (name + ".log")
            log.write_text("built")
            return log

        other = self.root / "work/another"
        other.mkdir(parents=True)
        with (
            patch.object(verify, "code_fingerprint", return_value="same-code"),
            patch.object(verify, "run", side_effect=build),
        ):
            first, info = verify.validation_binary(self.work)
            second, again = verify.validation_binary(other)
        self.assertEqual(first, second)
        self.assertEqual(info, again)
        self.assertEqual(len(calls), 1)
        self.assertEqual(info["sha256"], sha(first))

    def test_empty_optional_media_map(self):
        with TemporaryDirectory() as folder:
            source = Path(folder) / "images-elementor.json"
            self.assertEqual(sources.optional_json(source), {})
            for data in ("", "[]", "{}"):
                source.write_text(data)
                self.assertEqual(sources.optional_json(source), {})
            source.write_text("{")
            with self.assertRaises(ValueError):
                sources.optional_json(source)

    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.config = self.root / "config.json"
        self.work = self.root / "work/keyboards"
        self.out = self.root / "out"
        save(self.config, {"versions": str(self.root / "versions.json"), "output": str(self.out)})
        save(
            self.root / "versions.json",
            {"keyboards": {"title": "Test <kbd>", "base": "base", "type": "version"}},
        )
        save(self.work / "download.json", {"state": "ready", "images": 2})
        save(self.work / "raw.json", {})

    def test_brand_catalog(self):
        self.assertEqual(len(BRANDS), len({n for n, _, _ in BRANDS.values()}))
        self.assertTrue(all(symbol in SYMBOLS for _, _, symbol in BRANDS.values()))

    def test_only_whitelisted_static_files(self):
        for url in [
            "http://dummy.xtemos.com/i.png",
            "https://dummy.xtemos.com.example/i.png",
            "https://user@dummy.xtemos.com/i.jpg",
        ]:
            with self.assertRaises(ValueError):
                media_kind(url)
        for suffix in ["mp3", "mp4", "webm", "php", "js", "css", "txt"]:
            self.assertEqual("skipped", media_kind("https://dummy.xtemos.com/a." + suffix))
        for name in ["..", "/etc", "x/y", "a.b", ""]:
            with self.assertRaises(ValueError):
                name_ok(name)

    def test_slide_image_priority(self):
        slide = {
            "kind": "woodmart_slide",
            "meta": {
                "_elementor_page_settings": '"url";s:33:"http://dummy.xtemos.com/image.jpg";s:2:"id";i:58;',
                "image": '"url";s:30:"https://dummy.xtemos.com/old.jpg";s:2:"id";s:1:"8";',
            },
        }
        self.assertEqual(list(slide_refs([slide])), [("58", "https://dummy.xtemos.com/image.jpg")])

    def test_fallback_needs_matching_parent_and_options(self):
        (self.root / "base").mkdir()
        (self.root / "base/content.xml").touch()
        parent = {"kind": "product", "slug": "arbour", "origin": "base", "meta": {}, "id": "265"}
        red = {
            "kind": "product_variation",
            "parent": "265",
            "id": "3",
            "name": "Red",
            "origin": "base",
            "slug": "arbour-a",
            "meta": {"_thumbnail_id": "402", "attribute_color": "red"},
        }
        for color, parent_slug, expected in [
            ("blue", "arbour", False),
            ("red", "other", False),
            ("red", "arbour", True),
        ]:
            candidate = dict(
                red, slug="arbour-red", parent="283", meta={"_thumbnail_id": "287", "attribute_color": color}
            )
            media = {"287": "https://dummy.xtemos.com/sofa.jpg"}
            with patch.object(
                sources, "parse", return_value=([dict(parent, slug=parent_slug, id="283"), candidate], media)
            ):
                refs = {}
                fill_missing(self.root, [parent, red], refs)
                self.assertEqual("402" in refs, expected)

    def test_old_queue_configuration_is_rejected(self):
        with self.assertRaisesRegex(ValueError, "旧批次"):
            run.run(self.config)

    def test_pending_not_shipped_and_escaped_report(self):
        report(self.root, *sources.settings(self.config))
        page = (self.out / "index.html").read_text()
        self.assertIn("Test &lt;kbd&gt;", page)
        self.assertNotIn("theme.zip", page)

    def test_proof_binds_theme_pages_and_widths(self):
        site = self.work / "site"
        site.mkdir()
        (self.work / "branding").mkdir()
        for filename in ["index.html", "products.html"]:
            (site / filename).write_text("ok")
        save(self.work / "theme.json", {"pages": [{}, {}], "products": [], "templates": [], "media": []})
        save(self.work / "mapping.json", {})
        for width in (390, 768, 1440):
            (self.work / f"home-{width}.jpg").touch()
        save(
            self.work / "status.json",
            {"pipeline": "wd-universal-v1", "scope": "full", "fingerprint": "current", "codeSHA256": "code"},
        )
        save(self.work / "catalog.json", {"groups": []})
        save(
            self.work / "catalog-report.json",
            {
                "coverage": {"sourceProducts": 0, "sourceVariations": 0, "convertedSourceVariations": 0},
                "errors": [],
            },
        )
        proof = {
            "fingerprint": "current",
            "codeSHA256": "code",
            "status": "passed",
            "sha256": "other",
            "browser": {"passed": True, "overflow": []},
            "stages": {
                k: {"passed": True}
                for k in [
                    "validateDocuments",
                    "isolatedImport",
                    "readback",
                    "publishCompile",
                    "offlineExport",
                    "browser",
                ]
            },
        }
        save(self.work / "proof.json", proof)
        with self.assertRaisesRegex(ValueError, "验收"):
            run.publish(self.work, self.out)
        proof["sha256"] = sha(self.work / "theme.json")
        for width in (390, 768, 1440):
            save(self.work / "proof.json", proof)
            with self.assertRaisesRegex(ValueError, "漏检"):
                run.publish(self.work, self.out)
            proof["browser"]["overflow"].extend(
                {"width": width, "file": f.name, "passed": True} for f in site.glob("*.html")
            )
        save(self.work / "proof.json", proof)
        path = run.publish(self.work, self.out)
        with ZipFile(self.out / path / "candidate.zip") as z:
            self.assertEqual(z.read("theme.json"), (self.work / "theme.json").read_bytes())


if __name__ == "__main__":
    unittest.main()
