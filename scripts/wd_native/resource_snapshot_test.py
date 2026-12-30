"""缓存缺口按授权获取；单站快照不受其他站缓存或字体族新增影响。"""

import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from batch_plan import CacheFirstStore, resource_snapshot, resources_current
from PIL import Image
from sources import read, save, sha
from verify import valid_license_name


class ResourceSnapshotTest(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.url = "https://dummy.xtemos.com/wd/image.png"

    def write_png(self, path, color="red"):
        path.parent.mkdir(parents=True, exist_ok=True)
        Image.new("RGB", (2, 2), color).save(path)

    def test_preheated_cache_is_used_before_fetch_and_new_url_is_fetched_once(self):
        cache = self.root / "cache"
        store = CacheFirstStore([], cache, True)
        target = store.writer.path(self.url)
        self.write_png(target)
        with patch.object(store.writer, "fetch") as network:
            result = store.fetch(self.url)
            self.assertNotIn("error", result)
            network.assert_not_called()
        target.unlink()
        count = []

        def fetch(url):
            count.append(url)
            file = store.writer.path(url)
            self.write_png(file)
            return {"url": url, "file": str(file), "sha256": sha(file), "kind": "image"}

        with patch.object(store.writer, "fetch", side_effect=fetch), ThreadPoolExecutor(4) as workers:
            result = list(workers.map(store.fetch, [self.url] * 4))
        self.assertEqual(count, [self.url])
        self.assertTrue(all("error" not in x for x in result))

    def test_missing_is_explicit_without_authorization_and_unsafe_types_never_fetch(self):
        store = CacheFirstStore([], self.root / "cache", False)
        with patch.object(store.writer, "fetch") as network:
            self.assertIn("error", store.fetch(self.url))
            for suffix in ("mp3", "mp4", "webm", "php", "js"):
                self.assertEqual(store.fetch("https://dummy.xtemos.com/media." + suffix)["kind"], "skipped")
            with self.assertRaises(ValueError):
                store.fetch("https://dummy.xtemos.com.invalid/a.png")
            network.assert_not_called()

    def test_only_theme_references_are_frozen_and_changed_used_bytes_invalidate(self):
        work = self.root / "work/theme"
        image = self.root / "cache/used.png"
        self.write_png(image)
        save(
            work / "media.json",
            {"123": {"url": self.url, "file": str(image), "sha256": sha(image), "kind": "image"}},
        )
        save(work / "source.json", {"brand": {}})
        save(work / "analysis.json", {"requirements": {"fonts": []}})
        save(work / "fonts/fonts.json", [])
        snapshot = resource_snapshot(work, read(work / "analysis.json"))
        save(work / "resources.json", snapshot)
        self.write_png(self.root / "cache/other-theme.png", "blue")
        save(
            work / "fonts/fonts.json",
            [{"fonts": [{"name": "Unrelated family", "file": "not-used.woff2", "sha256": "irrelevant"}]}],
        )
        self.assertEqual(snapshot, resource_snapshot(work, read(work / "analysis.json")))
        self.assertTrue(resources_current(work))
        self.write_png(image, "green")
        self.assertFalse(resources_current(work))
        manifest = read(work / "media.json")
        manifest["123"]["sha256"] = sha(image)
        save(work / "media.json", manifest)
        changed = resource_snapshot(work, read(work / "analysis.json"))
        self.assertNotEqual(snapshot["sha256"], changed["sha256"])

    def test_font_axis_tuples_survive_json_round_trip(self):
        work = self.root / "work/axes"
        save(work / "source.json", {"brand": {}})
        save(work / "media.json", {})
        save(work / "analysis.json", {"requirements": {"fonts": []}})
        fonts = {
            "format": "wd-font-snapshot-v1",
            "families": ["Axis font"],
            "faces": [{"axes": ("wght", "ital"), "weight": (400, 800)}],
            "files": {},
        }
        with patch("fetch_fonts.font_snapshot", return_value=fonts):
            snapshot = resource_snapshot(work, read(work / "analysis.json"))
            save(work / "resources.json", snapshot)
            self.assertNotEqual(snapshot, read(work / "resources.json"))
            self.assertTrue(resources_current(work))

    def test_license_names_accept_checked_new_format_but_reject_traversal(self):
        for name in ("urbanist-OFL.txt", "font-" + "a" * 20 + "-LICENSE.txt"):
            self.assertTrue(valid_license_name(name), name)
        for name in (
            "../urbanist-OFL.txt",
            "font-xyz-LICENSE.txt",
            "font-" + "a" * 20 + "-LICENSE.php",
            "https://a/LICENSE.txt",
        ):
            self.assertFalse(valid_license_name(name), name)


if __name__ == "__main__":
    unittest.main()
