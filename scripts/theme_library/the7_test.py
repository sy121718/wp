"""用自造短数据验证静态转换和来源覆盖，测试不读取付费原件。"""

import json
import unittest
from hashlib import sha256
from unittest.mock import Mock

if __package__:
    from .the7 import LIST, classic, demos, fse, literal_fields
    from .the7_patterns import dim
else:
    from the7 import LIST, classic, demos, fse, literal_fields
    from the7_patterns import dim


class The7Tests(unittest.TestCase):
    def test_local_archive_does_not_infer_remote_availability(self):
        archive = Mock()
        archive.read.return_value = LIST.encode()
        self.assertEqual(demos(archive, None)["state"], "not-fetched")

    def test_only_literal_assignments(self):
        raw = """<?php
  'fonts-font_family' => getenv('SECRET'),
  'content-links_color' => '#' . '223344',
  'fonts-normal_size' =>
  array (
    'font_size' => '17px',
  ),
"""
        self.assertEqual(literal_fields(raw), {"fonts-normal_size.font_size": (6, "17px")})
        with self.assertRaises(ValueError):
            literal_fields(raw + raw)

    def test_gradient_fallback_and_padding(self):
        raw = b"""  'general-accent_color_mode' => 'gradient',
  'general-accent_bg_color_gradient' => '135deg|#234567 30%|#dddddd 100%',
  'buttons-color_mode' => 'accent',
  'buttons-color' => '#334455',
  'buttons-m_padding' => '5px 9px 12px 9px',
"""
        settings, entries = classic(raw, "skin.php")
        self.assertEqual(settings["button"], {"background": "#234567", "paddingX": "9px"})
        self.assertEqual(settings["colors"]["primary"], "#234567")
        entry = next(e for e in entries if e["target"] == "button.background")
        self.assertEqual(entry["sha256"], sha256(raw).hexdigest())
        self.assertIn("buttons-color_mode", entry["raw"])
        self.assertIn("渐变首色", entry["expression"])

    def test_fse_references(self):
        data = {
            "settings": {
                "color": {"palette": [{"slug": "bbe-primary-500", "color": "#227744"}]},
                "typography": {"fontSizes": [{"slug": "title", "size": "4rem"}]},
            },
            "styles": {
                "color": {"text": "var:preset|color|bbe-primary-500"},
                "elements": {"h1": {"typography": {"fontSize": "var(--wp--preset--font-size--title)"}}},
            },
        }
        settings, entries = fse(json.dumps(data).encode(), "style.json")
        self.assertEqual(settings["colors"], {"text": "#227744", "primary": "#227744"})
        self.assertEqual(settings["typography"]["heading"]["fontSize"], "4rem")
        self.assertEqual(len(entries), 3)
        self.assertTrue(all(e["raw"] for e in entries))

    def test_bad_css(self):
        with self.assertRaises(ValueError):
            dim("100px; color: red")
        with self.assertRaises(ValueError):
            classic(b"  'general-bg_color' => 'url(https://example.test)',", "skin.php")
