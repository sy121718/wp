"""用自建WOFF2验证任意family、本地优先、缺字/权重及固定摘要，不访问网络。"""

import json
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase
from unittest.mock import patch

from fetch_fonts import (
    font_snapshot,
    inspect_font,
    merge_records,
    resolve_fonts,
    to_woff2,
)
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from sources import sha


def make_font(path, family="Independent Fixture"):
    font = FontBuilder(1000, isTTF=True)
    font.setupGlyphOrder([".notdef", "A", "space"])
    font.setupCharacterMap({65: "A", 32: "space"})
    glyphs = {}
    for name in [".notdef", "A", "space"]:
        pen = TTGlyphPen(None)
        if name == "A":
            pen.moveTo((20, 0))
            pen.lineTo((250, 700))
            pen.lineTo((480, 0))
            pen.closePath()
        glyphs[name] = pen.glyph()
    font.setupGlyf(glyphs)
    font.setupHorizontalMetrics({k: (500, 0) for k in glyphs})
    font.setupHorizontalHeader(ascent=800, descent=-200)
    font.setupNameTable(
        {
            "familyName": family,
            "styleName": "Regular",
            "uniqueFontIdentifier": "fixture",
            "fullName": family + " Regular",
            "psName": "IndependentFixture-Regular",
            "version": "Version 1.0",
            "licenseDescription": "Only this generated test fixture.",
        }
    )
    font.setupOS2(
        sTypoAscender=800, sTypoDescender=-200, usWinAscent=800, usWinDescent=200, usWeightClass=400
    )
    font.setupPost()
    font.font.flavor = "woff2"
    font.save(path)


class FontSourceTest(TestCase):
    def test_only_explicit_punctuation_and_emoji_can_use_system_glyph_fallback(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/local.woff2")
            text = "AA \u2011\u2033\u2764\ufe0f"
            req = {"family": "Independent Fixture", "weights": ["400"], "characters": text}
            fonts, evidence = resolve_fonts([req], root / "cache", [root / "source"])
            self.assertEqual(fonts[0]["family"], req["family"])
            self.assertEqual(req["characters"], text)
            self.assertEqual(evidence[0]["charactersVerified"], 2)
            self.assertEqual(
                evidence[0]["glyphFallback"]["missingCodepoints"], ["U+2011", "U+2033", "U+2764", "U+FE0F"]
            )
            self.assertFalse(evidence[0]["glyphFallback"]["verified"])
            self.assertEqual(evidence[0]["precision"], "degraded-pending-review")
            self.assertEqual(
                font_snapshot([req], root / "cache")["faces"][0]["glyphFallback"],
                evidence[0]["glyphFallback"],
            )
            with self.assertRaisesRegex(ValueError, "U\\+005A"):
                resolve_fonts([{**req, "characters": text + "Z"}], root / "cache")

    def test_arbitrary_local_family_verified_without_network(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/local.woff2")
            with patch("fetch_fonts.request_bytes", side_effect=AssertionError("禁止联网")):
                result, evidence = resolve_fonts(
                    [{"family": "Independent Fixture", "weights": ["400"], "characters": "A "}],
                    root / "cache",
                    [root / "source"],
                )
            self.assertEqual(result[0]["family"], "Independent Fixture")
            self.assertEqual(evidence[0]["status"], "embedded")
            self.assertEqual(evidence[0]["charactersVerified"], 2)

    def test_missing_glyph_weight_or_family_explicitly_fails(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/local.woff2")
            for req in [
                {"family": "Independent Fixture", "characters": "Z"},
                {"family": "Independent Fixture", "styles": ["italic"]},
                {"family": "Unavailable Source"},
            ]:
                with self.subTest(req=req), self.assertRaises(ValueError):
                    resolve_fonts([req], root / "cache", [root / "source"])

    def test_system_font_never_claimed_embedded(self):
        with TemporaryDirectory() as d:
            result, evidence = resolve_fonts([{"family": "Arial"}], Path(d))
            self.assertEqual(result, [])
            self.assertFalse(evidence[0]["embedded"])

    def test_cached_sha_change_and_binary_family_mismatch_fail(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            make_font(root / "font.woff2")
            (root / "permit.txt").write_text("Fixture license")
            face = {
                "name": "Other",
                "file": "font.woff2",
                "sha256": sha(root / "font.woff2"),
                "weight": "400",
            }
            manifest = [
                {"fonts": [face], "licenseFile": "permit.txt", "licenseSHA256": sha(root / "permit.txt")}
            ]
            (root / "fonts.json").write_text(json.dumps(manifest))
            with self.assertRaises(ValueError):
                resolve_fonts([{"family": "Other"}], root)
            face.update(name="Independent Fixture", sha256="0" * 64)
            (root / "fonts.json").write_text(json.dumps(manifest))
            with self.assertRaises(ValueError):
                resolve_fonts([{"family": "Independent Fixture"}], root)

    def test_font_file_actually_contains_claimed_family(self):
        with TemporaryDirectory() as d:
            p = Path(d) / "font.woff2"
            make_font(p)
            self.assertEqual(inspect_font(p)["family"], "Independent Fixture")

    def test_missing_weight_is_explicit_css_fallback_not_changed_binary(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/font.woff2")
            _, proof = resolve_fonts(
                [{"family": "Independent Fixture", "weights": ["500", "600"]}],
                root / "cache",
                [root / "source"],
            )
            self.assertEqual(proof[0]["binaryWeight"], (400, 400))
            self.assertEqual(proof[0]["precision"], "degraded-pending-review")
            self.assertEqual(
                [(x["requested"], x["matchedDeclaredWeight"]) for x in proof[0]["weightFallbacks"]],
                [(500, 400), (600, 400)],
            )

    def test_sfnt_conversion_is_deterministic_and_keeps_binary_family(self):
        from io import BytesIO

        from fontTools.ttLib import TTFont

        with TemporaryDirectory() as d:
            p = Path(d) / "font.woff2"
            make_font(p)
            with TTFont(p, recalcTimestamp=False) as font:
                font.flavor = None
                buf = BytesIO()
                font.save(buf)
            raw = buf.getvalue()
            a, proof = to_woff2(raw)
            b, _ = to_woff2(raw)
            self.assertEqual(a, b)
            self.assertEqual(proof["targetFormat"], "woff2")
            p.write_bytes(a)
            self.assertEqual(inspect_font(p)["family"], "Independent Fixture")

    def test_snapshot_ignores_unrelated_family_addition(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/font.woff2")
            req = [{"family": "Independent Fixture", "characters": "A", "weights": ["400"]}]
            resolve_fonts(req, root / "cache", [root / "source"])
            before = font_snapshot(req, root / "cache")
            merge_records(
                root / "cache",
                [
                    {
                        "authorization": "user-provided-source",
                        "fonts": [
                            {
                                "name": "Unrelated",
                                "file": "not-needed.woff2",
                                "sha256": "0" * 64,
                                "weight": "400",
                            }
                        ],
                    }
                ],
            )
            self.assertEqual(before, font_snapshot(req, root / "cache"))

    def test_weight_fallback_does_not_replace_next_family_manifest(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            (root / "source").mkdir()
            make_font(root / "source/a.woff2")
            make_font(root / "source/b.woff2", "Second Fixture")
            fonts, _ = resolve_fonts(
                [
                    {"family": "Independent Fixture", "weights": ["600"]},
                    {"family": "Second Fixture", "weights": ["400"]},
                ],
                root / "cache",
                [root / "source"],
            )
            self.assertEqual({f["family"] for f in fonts}, {"Independent Fixture", "Second Fixture"})
