#!/usr/bin/env python3
"""驱动真实 HTML 写属性门禁；夹具不复制扫描器判据。"""

import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
GATE = ROOT / 'scripts/check-write-attributes.sh'
FORM = '<form data-write hx-post="/admin/x" hx-target="#result" hx-swap="innerHTML"'


def judge(kind, tag):
    return subprocess.run(['bash', str(GATE), 'judge'], input=kind + '\t' + tag + '\n',
                          text=True, capture_output=True, cwd=ROOT)


class AttributeTest(unittest.TestCase):
    def test_native_write_address_binding(self):
        form = '<form data-write method="post" data-write-target="result" data-write-swap="innerHTML" '
        self.assert_ok('form', form + ':action="endpoint">')
        self.assert_bad('form', form + ':action="endpoint" action="/save">', 'E2')
        self.assert_bad('form', form + ':action="  ">', 'E2')
        self.assert_bad('form', form + """:action='"//external"'>""", 'E3b')
        button = '<button type="submit" data-write-target="#result" data-write-swap="innerHTML" '
        self.assert_ok('button', button + ':formaction="endpoint">')
        self.assert_bad('button', button + ':formaction="first" :formaction="second">', 'E2')

    def test_action_keeps_explicit_post_and_supplies_feedback(self):
        form = '<form x-action method="post" action="/save">'
        self.assert_ok('form', form)
        self.assert_ok('form', """<form x-action method="post" :action='sprintf("/save?%s", .ListQuery)'>""")
        self.assert_bad('form', form.replace('method="post"', ''), 'E2')
        self.assert_bad('form', form.replace('post', 'get'), 'E2')
        self.assert_bad('form', form.replace('action="/save"', ''), 'E2')
        self.assert_bad('form', form.replace('/save', '//external'), 'E3b')
        self.assert_bad('form', form.replace('>', ' target="bad">'), 'E2')

    def test_action_external_form_and_static_swap(self):
        form = '<form x-action method="post" action="/save" id="row-form" '
        for swap in ('outerHTML', 'delete', 'morph'):
            self.assert_ok('form', form + f'target="#row" swap="{swap}">')
            self.assert_bad('form', form + f'swap="{swap}">', 'E2')
        self.assert_ok('form', form + ':target=".Row" swap="outerHTML">')
        for attr in (':swap=".Swap"', 'swap="bad"', 'swap="delete" target="result"'):
            self.assert_bad('form', form + attr + '>', 'E2')

    def assert_ok(self, kind, tag):
        result = judge(kind, tag)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def assert_bad(self, kind, tag, code):
        result = judge(kind, tag)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn(code + '\t', result.stdout, result.stdout + result.stderr)

    def test_implicit_post_is_limited_to_write_components(self):
        for component in ('x-write', 'x-drawer'):
            tag = f'<form {component} action="/save"'
            self.assert_ok('form', tag + '>')
            self.assert_ok('form', f'<form {component} :action="saveURL">')
            self.assert_bad('form', tag + ' method="get">', 'E2')
            self.assert_bad('form', tag + ' :method="value">', 'E2')
            self.assert_bad('form', tag + ' swap="bogus">', 'E2')
            self.assert_bad('form', tag.replace('/save', '//elsewhere') + '>', 'E3b')
        self.assert_bad('form', '<form data-write action="/save" data-write-target="result" data-write-swap="innerHTML">', 'E2')

    def test_action_feedback_is_a_static_choice(self):
        for base in ('<form x-write action="/save"', '<form x-drawer action="/save"', NATIVE):
            for mode in ('inline', 'silent', 'toast'):
                self.assert_ok('form', base + f' data-write-feedback="{mode}">')
            self.assert_bad('form', base + ' data-write-feedback="html">', 'E4')
            self.assert_bad('form', base + ' :data-write-feedback="value">', 'E4')
            self.assert_bad('form', base + ' data-write-feedback="silent" data-write-feedback="toast">', 'E2')

    def test_panel_write_attributes(self):
        panel = NATIVE.replace('innerHTML', 'morph') + ' data-write-sync="replace"'
        self.assert_ok('form', panel + '>')
        self.assert_bad('form', panel.replace('replace', 'queue') + '>', 'E2')
        self.assert_ok('form', NATIVE + ' data-write-snapshot>')
        self.assert_bad('form', NATIVE + ' data-write-snapshot="false">', 'E5a')

    def test_html_form_needs_no_json_extension(self):
        self.assert_ok('form', FORM + '>')
        self.assert_ok('form', FORM + ' hx-confirm="a > b" hx-sync="this:drop" '
                       'hx-disable="findAll button:not(:disabled)">')
        for method in ('hx-put', 'hx-patch', 'hx-delete'):
            self.assert_ok('form', FORM.replace('hx-post', method) + '>')
        for swap in ('outerHTML', 'beforeend', 'none'):
            self.assert_ok('form', FORM.replace('innerHTML', swap) + '>')

    def test_drawer_has_only_one_request_owner(self):
        self.assert_ok('button', '<button data-drawer-open="#template">')
        self.assert_ok('button', '<button type="button" data-drawer-open data-drawer-src="/edit">')
        self.assert_ok('button', '<button type="button" x-drawer-trigger :src="url">')
        self.assert_ok('button', '<button type="button" data-drawer-src="/choose">')
        self.assert_ok('form', '<form data-drawer-step method="get" action="/preview">')
        for tag in ('<button data-drawer-open hx-get="/edit">',
                    '<button data-drawer-open data-drawer-src="//external">',
                    '<button data-drawer-open="#template" data-drawer-src="/edit">',
                    '<button data-drawer-src="/choose" :hx-get="url">',
                    '<button x-drawer-trigger hx-get="/edit">',
                    '<button data-drawer-open>',
                    '<button data-drawer-src="/a" data-drawer-src="/b">'):
            self.assert_bad('button', tag, 'E9')
        self.assert_bad('form', '<form data-drawer-step method="post" action="/save">', 'E9')

    def test_local_read_protocol(self):
        target = 'data-read-target="#rows" data-read-swap="innerHTML"'
        self.assert_ok('form', f'<form method="get" action="/rows" {target}>')
        self.assert_ok('a', f'<a href="/rows" {target}>')
        self.assert_ok('a', f'<a href="/page" :data-read-src="fragment" {target}>')
        source = f'<button data-read-src="/rows" {target}>'
        self.assert_ok('button', source)
        for change in ('hx-get="/rows"', 'data-read-delay="bad"', 'data-read-trigger="every 1s"',
                       'data-read-trigger="poll"', 'data-read-include="body"', 'data-read-targt="#rows"'):
            self.assert_bad('button', source.replace('>', f' {change}>'), 'E10')
        self.assert_bad('button', source.replace('/rows', '//other'), 'E10')
        self.assert_bad('form', f'<form method="post" action="/save" {target}>', 'E10')
        self.assert_bad('div', '<div x-widget src="/x" trigger="intersect once">', 'E10')

    def test_widget_read_props(self):
        for key in ('include', 'includeSel', 'include-sel'):
            with self.subTest(key=key):
                self.assert_ok('div', f'<div x-widget src="/x" {key}="#filters">')
                self.assert_bad('div', f'<div x-widget src="/x" {key}="body">', 'E10')
        self.assert_bad('div', '<div x-widget src="/x" trigger="poll" interval="2000">', 'E10')
        self.assert_bad('div', '<div x-widget src="/x" trigger="load" interval="2000">', 'E10')

        self.assert_ok('div', '<div id="slot" x-widget :src="url" trigger="tab">')
        for tag in ('<div x-widget>', '<div x-widget src="//example.org">',
                    '<div x-widget src="/x" :src="other">', '<div x-widget="false" src="/x">',
                    '<div x-widget src="/x" data-read-target="this">'):
            self.assert_bad('div', tag, 'E10')
        self.assert_bad('section', '<section x-widget src="/x">', 'E10')
        self.assert_bad('x-widget', '<x-widget src="/x" />', 'E10')

    def test_native_csrf_and_row_hosts(self):
        self.assert_ok('input', '<input x-csrf type="hidden">')
        self.assert_ok('td', '<td x-row-check :value="row.ID" :selectable="canBulk">')
        self.assert_ok('td', '<td x-row-check :value="row.ID" form="external">')
        self.assert_bad('td', '<td x-row-check-for :value="row.ID" form="external">', 'E8')
        for kind, tag in [('x-csrf', '<x-csrf />'), ('input', '<input x-csrf>'),
                          ('input', '<input x-csrf type="text">'), ('div', '<div x-csrf type="hidden">'),
                          ('x-row-check', '<x-row-check :value="row.ID" />'),
                          ('div', '<div x-row-check>'), ('td', '<td x-row-check-for x-row-check>')]:
            self.assert_bad(kind, tag, 'E8')

    def test_native_action_button_and_regions(self):
        button = '<button type="submit" formaction="/score" data-write-target="#score" data-write-swap="innerHTML">'
        self.assert_ok('button', button)
        self.assert_ok('button', button.replace('>', ' formmethod="post">'))
        for bad in (button.replace('>', ' formmethod="get">'), button.replace('>', ' formmethod="{{method}}">'),
                    button.replace('submit', 'button'), button.replace('/score', '//other'),
                    button.replace(' data-write-target="#score"', '')):
            self.assert_bad('button', bad, 'E2')
        native = '<form data-write method="post" action="/save" data-write-target="#host" data-write-swap="innerHTML"'
        self.assert_ok('form', native + ' data-write-auto data-write-include="list:ids note" data-write-regions="a b">')
        self.assert_ok('form', native.replace('innerHTML', 'delete') + '>')
        self.assert_ok('div', '<div id="a" data-write-oob="outerHTML">')
        self.assert_bad('div', '<div data-write-oob="outerHTML">', 'E2')
        self.assert_bad('div', '<div id="a" data-write-oob="delete">', 'E2')
        self.assert_bad('form', native + ' data-write-include="#list">', 'E2')

    def test_native_post_has_one_owner(self):
        native = '<form data-write method="post" action="/save" data-write-target="result" data-write-swap="innerHTML">'
        self.assert_ok('form', native)
        self.assert_bad('form', native.replace('method="post"', 'method="get"'), 'E2')
        self.assert_bad('form', native.replace('/save', '//host/save'), 'E3b')
        self.assert_bad('form', native.replace('>', ' hx-post="/save">'), 'E2')
        for attr in ('hx-disable', 'hx-sync', 'hx-include', 'hx-trigger', 'data-hx-post', ':hx-post'):
            self.assert_bad('form', native.replace('>', f' {attr}="x">'), 'E2')
        self.assert_bad('form', native.replace(' data-write-target="result"', ''), 'E2')

        self.assert_bad('form', native.replace('result', 'body'), 'E2')
        self.assert_bad('form', native.replace('innerHTML', 'beforeend'), 'E2')
        self.assert_bad('form', native.replace('>', ' action="/second">'), 'E2')

    def test_missing_executor_target_or_swap_is_rejected(self):
        for declaration in (' hx-post="/admin/x"', ' hx-target="#result"', ' hx-swap="innerHTML"'):
            with self.subTest(declaration=declaration):
                self.assert_bad('form', FORM.replace(declaration, '') + '>', 'E2')
        self.assert_bad('form', FORM + ' hx-delete="/admin/x">', 'E2')

    def test_explicit_multipart_uses_native_encoding(self):
        self.assert_ok('form', FORM + ' hx-encoding="multipart/form-data">')
        self.assert_ok('form', FORM + ' enctype="multipart/form-data">')

    def test_marker_does_not_select_a_protocol_or_action(self):
        for marker in ('data-write', 'data-write=""', 'data-write="create"', 'data-write="update"'):
            self.assert_ok('form', FORM.replace('data-write', marker) + '>')
        self.assert_ok('form', FORM.replace('/admin/x', '/api/x') + '>')
        for endpoint in ('//remote.test/api/x', 'https://remote.test/api/x', '/\\remote.test/x', 'relative/x'):
            self.assert_bad('form', FORM.replace('/admin/x', endpoint) + '>', 'E3b')

    def test_removed_shaping_and_result_attributes_always_fail(self):
        for attr in ('url', 'confirm', 'extra', 'outcome', 'json', 'json-single', 'json-wrap',
                     'lines', 'keep-empty', 'ids-scope', 'rows', 'object', 'number', 'float',
                     'bool', 'array', 'skip-empty', 'api', 'mode', 'html', 'flash', 'flash-target',
                     'items', 'latest', 'handler'):
            for value in ('', '="old"'):
                with self.subTest(attr=attr, value=value):
                    self.assert_bad('button', '<button data-write-' + attr + value + '>', 'E1')
        self.assert_bad('input', '<input data-write-number="1">', 'E1')

    def test_unknown_names_fail_with_or_without_values(self):
        for attr in ('data-write-item', 'data-write-lastest', 'data-write-frobnicate'):
            for value in ('', '="1"'):
                self.assert_bad('button', '<button ' + attr + value + '>', 'E4')

    def test_flags_and_template_result_hook_are_bare(self):
        for attr in ('reload', 'host', 'status', 'result'):
            self.assert_ok('div', '<div data-write-' + attr + '>')
            for value in ('"1"', '"0"', '""'):
                self.assert_bad('div', '<div data-write-' + attr + '=' + value + '>', 'E5a')

    def test_value_attributes_require_values(self):
        for attr in ('nav', 'close', 'builder'):
            self.assert_bad('button', '<button data-write-' + attr + '>', 'E4')
            self.assert_bad('button', '<button data-write-' + attr + '="">', 'E4')
            self.assert_ok('button', '<button data-write-' + attr + '="value">')
        self.assert_ok('form', FORM + ' data-write-session="visitor">')
        for session in ('', 'admin', 'unknown'):
            self.assert_bad('form', FORM + ' data-write-session="' + session + '">', 'E4')

    def test_button_overrides_do_not_repeat_form_declarations(self):
        self.assert_ok('button', '<button type="submit" data-write>')
        self.assert_ok('button', '<button type="button" hx-post="/admin/other" data-write>')
        self.assert_bad('button', '<button type="submit" hx-post="/admin/other" data-write>', 'E2')
        self.assert_bad('button', '<button hx-post="/admin/other" data-write>', 'E2')

    def test_retired_form_json_is_rejected(self):
        for value in ('number', 'boolean', '', 'object'):
            self.assert_bad('input', '<input data-json-type="' + value + '">', 'E7')
        self.assert_bad('input', '<input data-json-type>', 'E7')
        for extensions in ('form-json', 'other, form-json', 'other form-json'):
            self.assert_bad('form', FORM + ' hx-ext="' + extensions + '">', 'E7')

    def test_quotes_spaces_and_non_write_forms(self):
        self.assert_ok('form', FORM.replace('="', ' = "') + ' hx-confirm="a > b">')
        self.assert_ok('form', "<form data-write='update' hx-post='/admin/x' hx-target='#result' hx-swap='innerHTML'>")
        self.assert_ok('form', '<form action="/api/site/login" method="post">')
        self.assert_ok('form', '<form hx-get="/admin/search">')
        self.assert_bad('form', FORM + ' hx-confirm="a > b" data-write-item>', 'E4')


NATIVE = '<form data-write method="post" action="/save" data-write-target="result" data-write-swap="innerHTML"'


class FullScriptTest(unittest.TestCase):
    def run_on(self, body, mutate=None, scope=''):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            scripts = root / 'scripts'
            scripts.mkdir()
            shutil.copy2(GATE, scripts / GATE.name)
            # 只复制当前基座；门禁不依赖已经退役的编码器。
            relative = 'pkg/view/ui/assets/js/ui/request.js'
            dest = root / relative
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(ROOT / relative, dest)
            shutil.copy2((ROOT / relative).with_name("native-form.js"), dest.with_name("native-form.js"))
            fixture = root / 'internal/templates/admin/fixture.html'
            fixture.parent.mkdir(parents=True)
            fixture.write_text(body, encoding='utf-8')
            # 门禁现在同时扫公共 UI 与工具模板属主；夹具必须镜像真实布局，
            # 否则「扫描根缺失」这条护栏会把夹具判红（护栏本身是对的）。
            for shared in ('internal/builder/extensions', 'pkg/view/ui/templates', 'pkg/builder'):
                (root / shared).mkdir(parents=True)
            if mutate:
                mutate(root)
            return subprocess.run(['bash', str(scripts / GATE.name), scope], text=True, capture_output=True)

    def test_app_component_scope_cannot_pass_empty_or_with_retired_attributes(self):
        scope = 'internal/builder/extensions/userforms'
        def add_component(root):
            path = root / scope / 'widget.html'
            path.parent.mkdir()
            path.write_text('<form data-write-url="/old">', encoding='utf-8')
        for mutate, message in [(None, '没有模板'), (add_component, 'data-write-url')]:
            result = self.run_on(NATIVE + '>', mutate, scope)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(message, result.stderr)

    def test_admin_write_defaults_require_a_complete_pair_or_neither(self):
        form = '<form data-write data-write-auto method="post" action="/save"'
        result = self.run_on(form + '>')
        self.assertEqual(result.returncode, 0, result.stderr)
        for invalid in (form + ' data-write-target="result"', form + ' data-write-swap="innerHTML"',
                        form + ' data-write-target="" data-write-swap="innerHTML"', form.replace('method="post"', '')):
            with self.subTest(invalid=invalid):
                self.assertNotEqual(self.run_on(invalid + '>').returncode, 0)

    def test_admin_get_requires_native_protocol(self):
        for attr in ('hx-get', ':hx-get', 'data-hx-get'):
            result = self.run_on(f'<button {attr}="/read">')
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('E10', result.stderr)

    def test_independent_button_inside_native_form(self):
        form = (NATIVE + '><button type="submit" formaction="/check" data-write-target="result" '
                'data-write-swap="innerHTML">检查</button><div data-write-result></div></form>')
        result = self.run_on(form)
        self.assertEqual(result.returncode, 0, result.stderr)
        for change in ('type="button"', ''):
            result = self.run_on(form.replace('type="submit"', change))
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('E2', result.stderr)

    def test_workbench_cannot_restart_htmx(self):
        def add_panel(root):
            for folder in ('internal/templates/workbench', 'internal/templates/fragments', 'pkg/builder/editor/templates'):
                path = root / folder / 'panel.html'
                path.parent.mkdir(parents=True)
                path.write_text('<div hx-trigger="load"></div>', encoding='utf-8')
        result = self.run_on(NATIVE + '>', add_panel)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stderr.count('E2 hx-trigger'), 3, result.stderr)

    def test_admin_cannot_restart_htmx(self):
        for attr in ('hx-post', 'hx-trigger', 'hx-include', 'hx-headers', 'data-hx-target'):
            self.assertNotEqual(self.run_on(f'<div {attr}="x"></div>').returncode, 0)

    def test_legal_fixture_and_inherited_button(self):
        result = self.run_on(NATIVE + '>\n<button type="submit">保存</button>\n'
                             '<div data-write-status></div><div data-write-result></div></form>')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_quoted_gt_and_multiline_keep_later_attributes(self):
        result = self.run_on(NATIVE + '\n hx-confirm="a > b"\n data-write-item>')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('data-write-item', result.stderr)

    def test_non_form_tag_is_scanned_and_jet_comments_are_ignored(self):
        result = self.run_on('{* <input data-write-number> *}' + NATIVE + '>')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        result = self.run_on(NATIVE + '><input data-write-number></form>')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('data-write-number', result.stderr)

    def test_reverse_registry_failure_changes_exit_code(self):
        for attr in ('data-write-builder', 'data-write-session', 'data-write-close'):
            def remove_consumer(root):
                path = root / 'pkg/view/ui/assets/js/ui/request.js'
                path.write_text(path.read_text(encoding='utf-8').replace(attr, 'removed-consumer'), encoding='utf-8')
            with self.subTest(attr=attr):
                result = self.run_on(NATIVE + '>', remove_consumer)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertIn(attr, result.stderr)

    def test_scope_includes_non_admin_templates(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'scripts').mkdir()
            shutil.copy2(GATE, root / 'scripts' / GATE.name)
            (root / 'internal/templates/site').mkdir(parents=True)
            (root / 'internal/templates/site/write.html').write_text('<form data-write-url="/api/site/x">', encoding='utf-8')
            result = subprocess.run(['bash', str(root / 'scripts' / GATE.name)], text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('data-write-url', result.stderr)


if __name__ == '__main__':
    unittest.main()
