#!/usr/bin/env python3
"""验证短词条门禁会因真实缺词、拼接和单侧语言变红。

词条默认源是 public/lang/{zh-CN,en-US}/<module>.json（结构快照不再承载词条），
所以夹具直接写词库 JSON，而不是往 sys_i18n.sql 里塞 INSERT。
"""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).with_name('check-i18n-keys-seeded.sh')


class ShortKeyGateTest(unittest.TestCase):
    def run_gate(self, source, seeds=None, registration=''):
        """seeds 形如 {'key': {'zh-CN': '值', 'en-US': 'Value'}}；None 表示词库里没有该 key。"""
        with tempfile.TemporaryDirectory(prefix='wp-short-key-gate-') as temp:
            root = Path(temp)
            (root / 'internal/templates').mkdir(parents=True)
            (root / 'public/schema/tables').mkdir(parents=True)
            (root / 'internal/templates/probe.html').write_text(source, encoding='utf-8')
            (root / 'public/schema/tables/register_probe.go').write_text(registration, encoding='utf-8')
            self.write_lang_files(root, seeds or {})
            result = subprocess.run(['bash', str(SCRIPT)], env={
                **os.environ, 'GOWP_ROOT': str(root),
                'I18N_KEYS_LIST': str(root / 'missing'),
                'I18N_KEYS_UNPAIRED': str(root / 'unpaired'),
            }, capture_output=True, text=True, timeout=10)
            return result.returncode, result.stdout + result.stderr

    @staticmethod
    def write_lang_files(root, seeds):
        """按语言落到 public/lang/<lang>/probe.json；lang 字段必须与目录同名。"""
        by_lang = {}
        for key, langs in seeds.items():
            for lang, value in langs.items():
                by_lang.setdefault(lang, []).append({'key': key, 'value': value})
        for lang, entries in by_lang.items():
            lang_dir = root / 'public/lang' / lang
            lang_dir.mkdir(parents=True, exist_ok=True)
            (lang_dir / 'probe.json').write_text(
                json.dumps({'module': 'probe', 'lang': lang, 'entries': entries}, ensure_ascii=False),
                encoding='utf-8',
            )

    def test_short_key_without_seed_is_rejected(self):
        code, output = self.run_gate('{{t("shortMissing", "缺词")}}')
        self.assertNotEqual(code, 0, output)
        self.assertIn('shortMissing', output)

    def test_comment_and_condition_are_not_seed(self):
        code, output = self.run_gate('{{t("onlyInComment", "缺词")}}',
                                     registration='-- onlyInComment\nConditionSQL: "onlyInComment"')
        self.assertNotEqual(code, 0, output)

    def test_single_language_is_rejected(self):
        code, output = self.run_gate("{{tn('oneSide', '单侧', map())}}",
                                     {'oneSide': {'zh-CN': '单侧'}})
        self.assertNotEqual(code, 0, output)
        self.assertIn('oneSide', output)

    def test_both_languages_and_literal_quotes(self):
        for quote in ('"', "'"):
            with self.subTest(quote=quote):
                code, output = self.run_gate('{{.[' + quote + 't' + quote + '](' + quote + 'shortReady' + quote + ', "可用")}}',
                                             {'shortReady': {'zh-CN': '可用', 'en-US': 'Ready'}})
                self.assertEqual(code, 0, output)

    def test_lang_entries_are_the_only_seed(self):
        # 两语言都在 public/lang 里才算 seed；只写一侧仍按单侧语言失败。
        code, output = self.run_gate('{{t("langReady", "可用")}}',
                                     {'langReady': {'zh-CN': '可用', 'en-US': 'Ready'}})
        self.assertEqual(code, 0, output)
        code, output = self.run_gate('{{t("langReady", "可用")}}',
                                     {'langReady': {'zh-CN': '可用'}})
        self.assertNotEqual(code, 0, output)

    def test_dynamic_concatenation_is_rejected(self):
        code, output = self.run_gate('{{t("short" + "Tail", "拼接")}}')
        self.assertNotEqual(code, 0, output)
        self.assertIn('动态拼接', output)

    def test_commented_out_call_and_non_translation_literal_are_ignored(self):
        code, output = self.run_gate('{* {{t("unusedKey", "注释")}} *}<div data-id="notAWord"></div>')
        self.assertEqual(code, 0, output)

    def test_local_translation_alias_cannot_hide_missing_short_key(self):
        for source in (
            '{{gfTr := .["t"]}}{{gfTr("aliasMissing", "缺词")}}',
            "{{vfTr := .['t']}}{{local := vfTr}}{{local('aliasMissing', '缺词')}}",
        ):
            with self.subTest(source=source):
                code, output = self.run_gate(source)
                self.assertNotEqual(code, 0, output)
                self.assertIn('aliasMissing', output)

    def test_local_translation_alias_cannot_hide_dynamic_concatenation(self):
        code, output = self.run_gate('{{gfTr := .["t"]}}{{gfTr("short" + suffix, "拼接")}}')
        self.assertNotEqual(code, 0, output)
        self.assertIn('动态拼接', output)

    def test_local_translation_alias_with_both_languages_is_valid(self):
        code, output = self.run_gate('{{tr := .["t"]}}{{gfTr := tr}}{{gfTr("aliasReady", "可用")}}',
                                     {'aliasReady': {'zh-CN': '可用', 'en-US': 'Ready'}})
        self.assertEqual(code, 0, output)

    def test_pkg_builder_component_jet_is_scanned(self):
        with tempfile.TemporaryDirectory(prefix='wp-short-key-pkg-') as temp:
            root = Path(temp)
            (root / 'internal/templates').mkdir(parents=True)
            (root / 'pkg/builder/components/x').mkdir(parents=True)
            (root / 'public').mkdir(parents=True)
            (root / 'pkg/builder/components/x/x.jet').write_text('{{t("pkgMissing", "缺词")}}', encoding='utf-8')
            result = subprocess.run(['bash', str(SCRIPT)], env={
                **os.environ, 'GOWP_ROOT': str(root),
                'I18N_KEYS_LIST': str(root / 'missing'),
                'I18N_KEYS_UNPAIRED': str(root / 'unpaired'),
            }, capture_output=True, text=True, timeout=10)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('pkgMissing', result.stdout + result.stderr)

    def test_non_translation_alias_is_ignored(self):
        code, output = self.run_gate('{{format := .["format"]}}{{format("notAWord")}}')
        self.assertEqual(code, 0, output)

    def test_non_flat_keys_are_rejected_even_when_seeded(self):
        for key in ('admin.probe.old', 'site.probe.old', 'MsgOverFifteenChars',
                    'legacy_key', 'legacy-key', '4startsDigit', ''):
            with self.subTest(key=key):
                code, output = self.run_gate('{{t("' + key + '", "旧词")}}',
                                             {key: {'zh-CN': '旧词', 'en-US': 'Old word'}})
                self.assertNotEqual(code, 0, output)
                self.assertIn('非法扁平 key', output)
                self.assertIn('非法种子 key', output)

    def test_unreferenced_non_flat_seed_is_rejected(self):
        code, output = self.run_gate('', {'old.unused.key': {'zh-CN': '旧词'}})
        self.assertNotEqual(code, 0, output)
        self.assertIn('非法种子 key', output)

    def test_legacy_site_prefix_cannot_hide_dynamic_concatenation(self):
        code, output = self.run_gate('{{t("site.probe." + suffix, "拼接")}}')
        self.assertNotEqual(code, 0, output)
        self.assertIn('动态拼接', output)


if __name__ == '__main__':
    unittest.main()
