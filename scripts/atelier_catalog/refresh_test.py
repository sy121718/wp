"""目录修复辅助契约，不连接网络、不生成伪站点封面。"""

import json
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
