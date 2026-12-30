"""静态字面值解析不执行PHP，中文序列化长度按字节检查。"""

from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase

from source_defaults import decode_data, literal, option_defaults, source_versions


class DefaultsTest(TestCase):
    def test_serialized_values_and_objects_rejected(self):
        self.assertEqual(decode_data('a:1:{s:3:"key";s:6:"中文";}'), {"key": "中文"})
        for value in ['O:1:"X":0:{}', 'a:1:{i:0;s:7:"短";}', "i:1;tail"]:
            with self.assertRaises(ValueError):
                decode_data(value)

    def test_literal_does_not_execute_php(self):
        self.assertEqual(
            literal("array('mode'=>'widgets','enabled'=>true)"), {"mode": "widgets", "enabled": True}
        )
        with self.assertRaises(ValueError):
            literal('system("touch x")')

    def test_actual_default_and_version_fields_only(self):
        with TemporaryDirectory() as d:
            r = Path(d)
            (r / "inc/admin/settings").mkdir(parents=True)
            (r / "inc/configs").mkdir()
            (r / "inc/admin/settings/footer.php").write_text(
                "Options::add_field(array('id'=>'disable_footer','default'=>'1')); Options::add_field(array('id'=>'dynamic','default'=>get_option('x')));"
            )
            self.assertEqual(option_defaults(r)["disable_footer"]["value"], "1")
            self.assertNotIn("dynamic", option_defaults(r))
            (r / "inc/configs/versions.php").write_text(
                "return apply_filters('woodmart_get_versions_to_import',array('books-2'=>array('title'=>'Books 2','type'=>'version','base'=>'books-2_base','link'=>URL.'books/')));"
            )
            self.assertEqual(source_versions(r)["books-2"]["base"], "books-2_base")

    def test_custom_spacing_keeps_safe_units_and_auto(self):
        from source_layout import edges

        self.assertEqual(
            edges({"unit": "custom", "top": "0", "right": "auto", "left": "5%"}),
            {"top": "0", "right": "auto", "left": "5%"},
        )
        self.assertEqual(edges({"unit": "custom", "top": "40px"}), {"top": "40px"})
        for value in ["url(x)", "1evil", "calc(1px + 2%)", "8"]:
            with self.assertRaises(ValueError):
                edges({"unit": "custom", "top": value})

    def test_font_variables_follow_actual_option_chain(self):
        from source_defaults import resolve_font_family

        opts = {
            "text-font": [{"font-family": "Work Sans"}],
            "primary-font": [{"font-family": "var(--wd-text-font)"}],
        }
        self.assertEqual(resolve_font_family("var(--wd-title-font)", opts), "Work Sans")
        with self.assertRaises(ValueError):
            resolve_font_family("var(--unknown)", opts)
        opts["text-font"][0]["font-family"] = "var(--wd-title-font)"
        with self.assertRaises(ValueError):
            resolve_font_family("var(--wd-title-font)", opts)
