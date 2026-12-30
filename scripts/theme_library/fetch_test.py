"""索引、断点和静态提取的本地回归；不访问外网。"""

import io
import json
import stat
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

import fetch


class Reply:
    def __init__(self, content, code=200, headers=None):
        self.content, self.status_code, self.headers = content, code, headers or {}

    def __enter__(self):
        return self

    def __exit__(self, *_):
        return None

    def iter_content(self, _):
        yield self.content


class FetchTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.work = Path(self.tmp.name)

    def archive(self, entries):
        result = io.BytesIO()
        with zipfile.ZipFile(result, "w", zipfile.ZIP_DEFLATED) as z:
            for name, data in entries:
                z.writestr(name, data)
        return result.getvalue()

    def test_fixed_origin_and_path(self):
        for url in [
            "http://down.cheshirex.com/WordPress/Themes/",
            "https://evil.test/WordPress/Themes/",
            "https://down.cheshirex.com/else/",
            "https://a:b@down.cheshirex.com/WordPress/Themes/",
            "https://down.cheshirex.com/WordPress/Themes/../secret",
            fetch.ROOT + "x?token=1",
        ]:
            with self.subTest(url=url), self.assertRaises(ValueError):
                fetch.allowed(url)
        self.assertEqual(fetch.ROOT, fetch.allowed(fetch.ROOT))

    def test_h5ai_fallback_keeps_listing_facts(self):
        markup = '<table><tr><td class="fb-n"><a href="..">Parent Directory</a></td></tr><tr><td class="fb-n"><a href="The7%20v15.3.1/">The7 v15.3.1</a></td><td class="fb-d">2026-12-20 10:10</td><td class="fb-s">8500 KB</td></tr><tr><td class="fb-n"><a href="https://evil.test/x.zip">evil</a></td></tr></table>'
        entries = fetch.listing(markup, fetch.ROOT)
        self.assertEqual(1, len(entries))
        self.assertEqual("2026-12-20 10:10", entries[0]["mtime"])
        self.assertEqual("8500 KB", entries[0]["size"])

    def test_numeric_version_before_date(self):
        rows = [
            {"name": "Theme v9.99", "mtime": "2026-12-30", "directory": True},
            {"name": "Theme v15.3.1", "mtime": "2026-12-20", "directory": True},
            {"name": "Theme v15.3.0", "mtime": "2026-12-29", "directory": True},
        ]
        self.assertEqual("Theme v15.3.1", fetch.latest(rows)["name"])
        for r in rows:
            r["name"] = "release-" + r["mtime"]
        self.assertEqual("2026-12-30", fetch.latest(rows)["mtime"])

    def test_recursive_zip_only(self):
        root = {"url": fetch.ROOT + "Theme/v1/", "name": "v1", "directory": True}
        plugin = {"url": root["url"] + "plugins/", "name": "plugins", "directory": True}
        package = {"url": plugin["url"] + "plugin.zip", "name": "plugin.zip", "directory": False}
        video = {"url": root["url"] + "demo.mp4", "name": "demo.mp4", "directory": False}

        def listing(url, _):
            return [plugin, video] if url == root["url"] else [package]

        with patch.object(fetch, "read_listing", side_effect=listing):
            self.assertEqual([package], fetch.walk_packages(root, self.work))

    def test_stream_resume_sha_crc_and_skip(self):
        data = self.archive([("theme/style.css", "body {color:red}")])
        package = {"url": fetch.ROOT + "The7/The7%20v15.3.1/dt-the7.zip", "name": "dt-the7.zip"}
        path = self.work / "packages/The7/dt-the7-v15.3.1.zip"
        path.parent.mkdir(parents=True)
        path.with_suffix(".zip.part").write_bytes(data[:20])
        with patch.object(
            fetch,
            "response",
            return_value=Reply(
                data[20:],
                206,
                {
                    "Content-Range": f"bytes 20-{len(data) - 1}/{len(data)}",
                    "Content-Length": str(len(data) - 20),
                },
            ),
        ) as request:
            record = fetch.download_one(package, "The7", "15.3.1", self.work, {})
        self.assertEqual({"Range": "bytes=20-"}, request.call_args.kwargs["headers"])
        self.assertEqual(data, path.read_bytes())
        self.assertEqual(fetch.sha(path), record["sha256"])
        with patch.object(fetch, "response", side_effect=AssertionError("成功包不应重复下载")):
            again = fetch.download_one(package, "The7", "15.3.1", self.work, record)
        self.assertEqual(record["sha256"], again["sha256"])

    def test_wrong_existing_sha_keeps_original(self):
        package = {"url": fetch.ROOT + "The7/v1/theme.zip", "name": "theme.zip"}
        path = self.work / "packages/The7/theme-v1.zip"
        path.parent.mkdir(parents=True)
        data = self.archive([("x.css", "x")])
        path.write_bytes(data)
        with self.assertRaisesRegex(ValueError, "SHA变化"):
            fetch.download_one(package, "The7", "1", self.work, {"sha256": "wrong"})
        self.assertEqual(data, path.read_bytes())

    def test_safe_static_and_nested_data_only(self):
        nested = self.archive([("preset.json", '{"content":[],"settings":{},"elementor":true}')])
        link = zipfile.ZipInfo("linked.php")
        link.external_attr = (stat.S_IFLNK | 0o777) << 16
        raw = self.archive(
            [
                ("../escape.php", "evil"),
                ("/absolute.php", "evil"),
                ("C:/drive.php", "evil"),
                (link, "../outside"),
                ("theme/music.mp3", "skip"),
                ("theme/movie.mp4", "skip"),
                (
                    "theme/code.php",
                    '<?php echo "not executed"; // license_key https://demo.example.test/import.json',
                ),
                (
                    "theme/data.xml",
                    '<rss xmlns:wp="http://wordpress.org/export/1.2/"><wp:post_type>page</wp:post_type></rss>',
                ),
                ("plugin.zip", nested),
            ]
        )
        archive = self.work / "source.zip"
        archive.write_bytes(raw)
        report = fetch.inspect_archive(archive, self.work, extract=True)
        self.assertEqual(4, len(report["unsafe"]))
        self.assertEqual(2, len(report["skippedAV"]))
        self.assertEqual(1, report["presetTypes"]["wxr"])
        self.assertEqual(1, report["presetTypes"]["elementor-data"])
        self.assertFalse(report["converted"])
        self.assertFalse((self.work / "escape.php").exists())
        dest = Path(report["staticDirectory"])
        self.assertTrue((dest / "plugin/preset.json").is_file())
        self.assertFalse((dest / "theme/music.mp3").exists())
        self.assertIn("theme/code.php", report["licenseMarkers"])
        self.assertEqual(["https://demo.example.test/import.json"], report["demoReferences"])

    def test_html_does_not_link_original_packages(self):
        inv = {"themes": [{"name": "The7", "version": "15.3.1", "packages": [{"url": "private-source"}]}]}
        state = {
            "entries": {
                "private-source": {
                    "state": "downloaded",
                    "bytes": 123,
                    "file": "secret.zip",
                    "inspection": {
                        "presetTypes": {"wxr": 1},
                        "dataFiles": [{}],
                        "demoReferences": ["remote"],
                    },
                }
            }
        }
        fetch.report(self.work, inv, state)
        text = (self.work / "index.html").read_text()
        self.assertIn("123", text)
        self.assertIn("尚未获取", text)
        self.assertNotIn("secret.zip", text)
        self.assertNotIn("private-source", text)

    def test_network_download_retries_are_bounded(self):
        inv = {
            "themes": [
                {
                    "name": "The7",
                    "state": "indexed",
                    "version": "15.3.1",
                    "packages": [{"url": fetch.ROOT + "The7/a.zip", "name": "a.zip"}],
                }
            ]
        }
        fetch.save(self.work / "inventory.json", inv)
        saved = {"file": str(self.work / "a.zip"), "state": "downloaded", "bytes": 123}
        with (
            patch.object(
                fetch, "download_one", side_effect=[fetch.requests.ConnectionError("temporary"), saved]
            ) as call,
            patch.object(fetch, "inspect_archive", return_value={}),
            patch.object(fetch.time, "sleep"),
        ):
            self.assertEqual(0, fetch.download(self.work))
            self.assertEqual(2, call.call_count)
        with (
            patch.object(
                fetch, "download_one", side_effect=fetch.requests.ConnectionError("offline")
            ) as call,
            patch.object(fetch.time, "sleep"),
        ):
            self.assertEqual(1, fetch.download(self.work))
            self.assertEqual(3, call.call_count)
        entry = next(iter(json.loads((self.work / "download-state.json").read_text())["entries"].values()))
        self.assertEqual("failed", entry["state"])
        self.assertEqual(3, entry["attempts"])

    def test_small_core_packages_precede_plugin_attachments(self):
        theme = {"name": "Theme"}
        small = {"name": "small.zip", "url": fetch.ROOT + "Theme/v1/small.zip", "size": "2 MB"}
        big = {"name": "big.zip", "url": fetch.ROOT + "Theme/v1/big.zip", "size": "10 MB"}
        plugin = {"name": "addon.zip", "url": fetch.ROOT + "Theme/v1/Plugins/addon.zip", "size": "1 KB"}
        self.assertEqual(
            [small, big, plugin], sorted([plugin, big, small], key=lambda p: fetch.package_priority(p, theme))
        )

    def test_crc_failure_is_not_success(self):
        archive = self.work / "bad.zip"
        archive.write_bytes(b"not zip")
        with self.assertRaises(zipfile.BadZipFile):
            fetch.checked_zip(archive)


if __name__ == "__main__":
    unittest.main()
