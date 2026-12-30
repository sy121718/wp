"""目录修复辅助契约，不连接网络、不生成伪站点封面。"""

import base64
import hashlib
import json
import os
import tempfile
import unittest
from pathlib import Path

import refresh
from lxml import html
from PIL import Image


class RefreshTest(unittest.TestCase):
    def test_replace_json_preserves_adjacent_script(self):
        source = (
            'before<script>const data=[{"title":"旧标题","pages":{"home":"旧页"}}];const after=42;</script>'
        )
        rows, _, _ = refresh.dataset(source, "data")
        rows[0]["title"] = "当前标题"
        result = refresh.replace_dataset(source, "data", rows)
        self.assertIn(";const after=42;", result)
        self.assertEqual("当前标题", refresh.dataset(result, "data")[0][0]["title"])

    def test_legacy_redirect_uses_exact_page_not_home(self):
        target = "https://atelier-live.skydllnb.com/atelier-shop-coffee/story"
        doc = html.fromstring(refresh.redirect_document(target, "昼火 · 文章"))
        self.assertEqual([target], doc.xpath('//link[@rel="canonical"]/@href'))
        self.assertEqual([target], doc.xpath("//a/@href"))
        self.assertIn(json.dumps(target), doc.xpath("//script")[0].text)

    def test_script_hashes_keep_exact_utf8_whitespace_and_html_bytes(self):
        text = '\nconst title="当前标题";\n'
        document = (
            '<!doctype html><meta charset="utf-8"><script>'
            + text
            + '</script><script src="self.js"></script>'
        )
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            file = root / "index.html"
            raw = document.encode("utf-8")
            file.write_bytes(raw)
            report = refresh.script_hashes(root, ["index.html"])
            expected = "sha256-" + base64.b64encode(hashlib.sha256(text.encode("utf-8")).digest()).decode(
                "ascii"
            )
            self.assertEqual([expected], report["hashes"])
            self.assertEqual(len(text.encode("utf-8")), report["pages"]["index.html"]["scripts"][0]["bytes"])
            self.assertEqual(raw, file.read_bytes())
            self.assertNotEqual(
                expected,
                "sha256-" + base64.b64encode(hashlib.sha256(text.strip().encode()).digest()).decode(),
            )

    @unittest.skipUnless(os.getenv("GOWP_JET_BROWSER") == "1", "设置GOWP_JET_BROWSER=1验收严格CSP正反例")
    def test_strict_csp_accepts_exact_hash_and_rejects_wrong_hash(self):
        import verify
        from playwright.sync_api import sync_playwright

        text = 'window.catalogCspRan="当前标题";'
        document = '<!doctype html><meta charset="utf-8"><script>' + text + "</script>"
        correct = "sha256-" + base64.b64encode(hashlib.sha256(text.encode()).digest()).decode()
        wrong = "sha256-" + base64.b64encode(bytes(32)).decode()

        def response(policy):
            def serve(route):
                route.fulfill(
                    body=document,
                    content_type="text/html;charset=utf-8",
                    headers={"Content-Security-Policy": policy},
                )

            return serve

        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path="/usr/bin/google-chrome")
            for digest, allowed in [(correct, True), (wrong, False)]:
                context = browser.new_context()
                context.add_init_script(verify.CSP_PROBE)
                page = context.new_page()
                page.route("http://csp.test/**", response(verify.strict_catalog_csp([digest])))
                page.goto("http://csp.test/")
                page.wait_for_timeout(50)
                self.assertEqual("当前标题" if allowed else None, page.evaluate("window.catalogCspRan||null"))
                if allowed:
                    verify.assert_script_policy(page)
                else:
                    with self.assertRaisesRegex(AssertionError, "CSP拒绝目录脚本"):
                        verify.assert_script_policy(page)
                context.close()
            browser.close()

    def test_picture_variants_have_content_hash_and_real_dimensions(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root / "tiles").mkdir()
            source = root / "source.png"
            Image.new("RGB", (1440, 940), "#89704d").save(source)
            versions = refresh.variants(source, root, "test-fixture")
            self.assertEqual([480, 960], [v["width"] for v in versions])
            for version in versions:
                self.assertRegex(version["url"], r"^/tiles/test-fixture-live-[a-f0-9]{12}\.webp$")
                path = root / version["url"].lstrip("/")
                self.assertTrue(path.exists())
                with Image.open(path) as image:
                    self.assertEqual((version["width"], version["height"]), image.size)
                    self.assertEqual(round(940 * version["width"] / 1440), image.height)
            self.assertEqual(2, len(refresh.image_data(versions)[2].split(",")))


if __name__ == "__main__":
    unittest.main()
