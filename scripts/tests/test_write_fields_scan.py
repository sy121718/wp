#!/usr/bin/env python3
"""真实 METHOD+PATH、原生字段名与确定输入协议的字段门禁回归。"""
import hashlib
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

SCANNER = pathlib.Path(__file__).resolve().parents[1] / 'write-fields-scan.py'


def contract(*fields, protocol='form'):
    return {'dto': 'Request', 'protocol': protocol,
            'fields': [{'name': field, 'required': True} for field in fields]}


class WriteFieldsScanTest(unittest.TestCase):
    def run_fixture(self, contracts, templates, *, from_fixture=False, roots=('.',)):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(json.dumps(contracts), encoding='utf-8')
            for name, source in templates.items():
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding='utf-8')
            return subprocess.run([sys.executable, str(SCANNER), str(root / 'contracts.json'), *(str(root / r) for r in roots)],
                                  cwd=root if from_fixture else None, text=True, capture_output=True)

    def test_external_row_submitter_ownership(self):
        form = """<form x-action method="post" action="/move" :id='sprintf("move-%v", row.ID)'></form>"""
        button = """<button type="submit" :form='sprintf("move-%v", row.ID)' name="dir" value="up"></button>"""
        for markup, valid in [
            ('<template x-switch="v">' + button.replace('<button', '<button x-case="up"') + '</template>' + form, True),
            ('<template>' + button + '</template>' + form, False),
            (button.replace('row.ID', 'other.ID') + form, False),
            (button + form + form, False),
            (button.replace('name="dir"', 'name="wrong"') + form, False),
        ]:
            with self.subTest(markup=markup):
                result = self.run_fixture({'POST /move': contract('dir')}, {'row.html': markup})
                self.assertEqual(result.returncode == 0, valid, result.stdout + result.stderr)

    def test_named_write_route_with_success_message(self):
        contracts = {'POST /admin/demo/save': contract('id')}
        route = 'internal/module/demo/http/demo_router.go'
        form = '<form method="post" action="{{ route("admin.demo.save", "project", pid) }}"><input name="id"></form>'
        for tail, allowed in [
            ('.OnSuccess(label(key, nested(")")), "已保存 (示例)")', True),
            ('.OnSuccess(\n    words.Label(key),\n    `已保存 )`,\n)', True),
            ('.Unknown(label(key))', False),
            ('.OnSuccess(key).Unknown()', False),
            ('.OnSuccess(label(key)', False),
        ]:
            with self.subTest(tail=tail):
                source = ('pages.SuccessFragment().POST("/demo/save", guard(")"), h.Save)'
                          + tail + '.Name("admin.demo.save")')
                result = self.run_fixture(contracts, {route: source, 'templates/demo.html': form},
                                          from_fixture=True, roots=('templates',))
                output = result.stdout + result.stderr
                if allowed:
                    self.assertEqual(result.returncode, 0, output)
                else:
                    self.assertNotEqual(result.returncode, 0, output)
                    self.assertIn('未检查动态或非本站端点', output)

    def assert_ok(self, contracts, templates):
        result = self.run_fixture(contracts, templates)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def assert_bad(self, contracts, templates, message):
        result = self.run_fixture(contracts, templates)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn(message, result.stdout + result.stderr)

    def test_empty_contract_fails(self):
        # 空契约不能当作「全部对账」：没有任何端点可核对时门禁必须失败。
        self.assert_bad({}, {'a.html': '<form hx-post="/save"><input name="id"></form>'},
                        '写端点契约为空')

    def test_json_provider_ledger_requires_matching_dto(self):
        # 台账存在但 DTO 与当前契约不一致（生成物过期）：不能摘出该端点。
        self.assert_bad({'POST /save': contract('id', protocol='json')},
                        {'a.html': '<form data-write-builder="x" hx-post="/save"><input name="id"></form>'},
                        'JSON 对象提供器字段')

    def test_json_provider_requires_ledger(self):
        templates = {'a.html': '<form data-write-builder="x" hx-post="/save"><input name="id"></form>'}
        contracts = {'POST /save': contract('id', protocol='json')}
        self.assert_bad(contracts, templates, 'JSON 对象提供器字段')

    def test_json_provider_ledger_with_matching_dto_passes(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(
                json.dumps({'POST /save': contract('id', protocol='json')}), encoding='utf-8')
            # 台账必须带契约字段表与 provider 源码指纹；缺任一项都视为过期证据。
            (root / 'provider.js').write_text('// provider', encoding='utf-8')
            import hashlib
            fingerprint = hashlib.sha256(b'// provider').hexdigest()[:16]
            # 台账必须带字段契约指纹与场景形状指纹：缺任一项都视为过期证据。
            import hashlib
            fields_payload = [['id', True]]
            fields_hash = hashlib.sha256(
                json.dumps(fields_payload, ensure_ascii=False, separators=(',', ':')).encode()).hexdigest()[:16]
            cases = [{'name': 'case', 'keys': ['id'], 'endpoint': 'POST /save'}]
            case_payload = sorted([['case', ['id']]], key=lambda p: json.dumps(p, ensure_ascii=False))
            case_hash = hashlib.sha256(
                json.dumps(case_payload, ensure_ascii=False, separators=(',', ':')).encode()).hexdigest()[:16]
            # 台账还必须登记产出它的驱动脚本指纹：驱动改过而台账没重跑时证据过期。
            driver = root / 'scripts' / 'write-object-keys.js'
            driver.parent.mkdir(parents=True, exist_ok=True)
            driver.write_text('// driver', encoding='utf-8')
            driver_hash = hashlib.sha256(b'// driver').hexdigest()[:16]
            (root / 'write-object-providers.json').write_text(
                json.dumps({'POST /save': {'dto': 'Request', 'provider': 'x', 'source': 'provider.js',
                                           'sourceHash': fingerprint, 'fields': ['id'], 'keys': ['id'],
                                           'fieldsHash': fields_hash, 'caseShape': case_hash,
                                           'driver': 'scripts/write-object-keys.js',
                                           'driverHash': driver_hash,
                                           'cases': cases}}),
                encoding='utf-8')
            (root / 'a.html').write_text('<form data-write-builder="x" hx-post="/save"><input name="id"></form>', encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def _ledger_root(self, root):
        """与 test_json_provider_ledger_with_matching_dto_passes 同构的可用台账夹具。"""
        import hashlib
        (root / 'contracts.json').write_text(
            json.dumps({'POST /save': contract('id', protocol='json')}), encoding='utf-8')
        (root / 'provider.js').write_text('// provider', encoding='utf-8')
        (root / 'a.html').write_text('<form data-write-builder="x" hx-post="/save"><input name="id"></form>', encoding='utf-8')
        fields_hash = hashlib.sha256(
            json.dumps([['id', True]], ensure_ascii=False, separators=(',', ':')).encode()).hexdigest()[:16]
        cases = [{'name': 'case', 'keys': ['id'], 'endpoint': 'POST /save'}]
        case_hash = hashlib.sha256(
            json.dumps([['case', ['id']]], ensure_ascii=False, separators=(',', ':')).encode()).hexdigest()[:16]
        driver = root / 'scripts' / 'write-object-keys.js'
        driver.parent.mkdir(parents=True, exist_ok=True)
        driver.write_text('// driver', encoding='utf-8')
        return fields_hash, cases, case_hash

    def test_changed_driver_invalidates_old_ledger(self):
        # 核心反例：驱动改了（场景/预期值/嵌套断言），台账没重跑。
        # 台账里的 cases 与它自己的 caseShape 依然自洽 —— 只比 caseShape 会放过旧证据。
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            fields_hash, cases, case_hash = self._ledger_root(root)
            old_hash = hashlib.sha256(b'// driver').hexdigest()[:16]
            (root / 'write-object-providers.json').write_text(json.dumps({
                'POST /save': {'dto': 'Request', 'provider': 'x', 'source': 'provider.js',
                               'sourceHash': hashlib.sha256(b'// provider').hexdigest()[:16],
                               'fields': ['id'], 'keys': ['id'], 'fieldsHash': fields_hash,
                               'caseShape': case_hash, 'cases': cases,
                               'driver': 'scripts/write-object-keys.js', 'driverHash': old_hash},
            }), encoding='utf-8')
            # 驱动被编辑：预期值/嵌套断言变化不影响台账自身自洽，但驱动指纹必须对不上。
            (root / 'scripts' / 'write-object-keys.js').write_text(
                '// driver edited: expect 1 -> 2', encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('JSON 对象提供器字段', result.stdout + result.stderr)

    def test_ledger_without_driver_fingerprint_fails(self):
        # 没有驱动指纹的旧台账不能继续自证：按过期证据处理。
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            fields_hash, cases, case_hash = self._ledger_root(root)
            (root / 'write-object-providers.json').write_text(json.dumps({
                'POST /save': {'dto': 'Request', 'provider': 'x', 'source': 'provider.js',
                               'sourceHash': hashlib.sha256(b'// provider').hexdigest()[:16],
                               'fields': ['id'], 'keys': ['id'], 'fieldsHash': fields_hash,
                               'caseShape': case_hash, 'cases': cases},
            }), encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('JSON 对象提供器字段', result.stdout + result.stderr)

    def test_json_provider_ledger_with_wrong_dto_fails(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(
                json.dumps({'POST /save': contract('id', protocol='json')}), encoding='utf-8')
            (root / 'write-object-providers.json').write_text(
                json.dumps({'POST /save': {'dto': 'Other', 'provider': 'x', 'keys': ['id']}}),
                encoding='utf-8')
            (root / 'a.html').write_text('<form data-write-builder="x" hx-post="/save"><input name="id"></form>', encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_stale_provider_ledger_fails(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(
                json.dumps({'POST /save': contract('id')}), encoding='utf-8')
            (root / 'write-object-providers.json').write_text(
                json.dumps({'POST /gone': {'dto': 'Request'}}), encoding='utf-8')
            (root / 'a.html').write_text('<form hx-post="/save"><input name="id"></form>', encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('已退役端点', result.stdout + result.stderr)

    def test_generic_form_shell_action_placeholder_is_not_reported(self):
        # 公共壳的 action 是 Jet 块参数占位（:action="action"），调用点会展开真实地址并接受对账；
        # 壳文件本身不能按「动态端点未检查」报错。契约非空才进入扫描阶段。
        shell = ('<form data-write id="{{id}}" method="post" :action="action" data-write-target="result" data-write-swap="innerHTML">'
                 '<input name="title"></form>')
        result = self.run_fixture({'POST /save': contract('title')},
                                  {'pkg/view/ui/templates/admin/partials/form_shell.html': shell},
                                  from_fixture=True, roots=('pkg/view/ui/templates/admin/partials',))
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_business_template_dynamic_action_is_still_reported(self):
        # 普通业务模板的动态 action 没有任何调用点证据，仍必须失败。
        source = '<form method="post" :action="action"><input name="title"></form>'
        result = self.run_fixture({'POST /save': contract('title')},
                                  {'internal/templates/admin/product/edit.html': source},
                                  from_fixture=True, roots=('internal/templates',))
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('未检查动态或非本站端点', result.stdout + result.stderr)

    def test_missing_or_empty_scan_scope_is_not_verified(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            contracts = root / 'contracts.json'
            contracts.write_text('{}', encoding='utf-8')
            for scope in (root, root / 'missing'):
                result = subprocess.run([sys.executable, str(SCANNER), str(contracts), str(scope)], text=True, capture_output=True)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertIn('未检查', result.stdout + result.stderr)

    def test_override_consumes_its_own_fields(self):
        contracts = {'POST /preview': contract('project', 'note'), 'POST /apply': contract('project', 'note')}
        source = '<form hx-post="/preview"><input name="project"><input name="note"><button type="button" hx-post="/apply">应用</button></form>'
        self.assert_ok(contracts, {'form.html': source})
        self.assert_bad({'POST /preview': contract('project'), 'POST /apply': contract('project', 'note')},
                        {'form.html': source}, 'name="note" 不在 POST /preview')

    def test_override_required_and_unknown_endpoint_are_checked(self):
        source = '<form hx-post="/preview"><input name="project"><button type="button" hx-post="/apply">应用</button></form>'
        self.assert_bad({'POST /preview': contract('project'), 'POST /apply': contract('project', 'note')},
                        {'form.html': source}, '必填字段 "note"')
        self.assert_bad({'POST /preview': contract('project')}, {'form.html': source}, 'POST /apply 不在')

    def test_called_import_block_supplies_ids_after_nested_condition(self):
        self.assert_ok({'POST /delete': contract('ids')}, {
            'page.html': '{{import "parts/rows.html"}}<form hx-post="/delete">{{range _, item := items}}{{yield row(item)}}{{end}}</form>',
            'parts/rows.html': '{{block row(item)}}{{if item.Visible}}<span>行</span>{{end}}<input name="ids">{{end}}',
        })

    def test_unused_import_block_cannot_supply_required_field(self):
        self.assert_bad({'POST /delete': contract('ids')}, {
            'page.html': '{{import "rows.html"}}<form hx-post="/delete">{{yield summary()}}</form>',
            'rows.html': '{{block row()}}<input name="ids">{{end}}{{block summary()}}<span>数量</span>{{end}}',
        }, '必填字段 "ids"')

    def test_called_block_resolves_its_own_relative_include(self):
        self.assert_ok({'POST /delete': contract('ids')}, {
            'page.html': '{{import "parts/rows.html"}}<form hx-post="/delete">{{yield row()}}</form>',
            'parts/rows.html': '{{block row()}}{{include "checkbox.html"}}{{end}}',
            'parts/checkbox.html': '<input name="ids">',
        })

    def test_shared_control_checks_its_named_argument_across_template_roots(self):
        page = '{{import "/ui/controls.html"}}<form hx-post="/save">{{yield choice(name="target") content}}{{end}}</form>'
        blocks = '{{block option(label)}}<option>{{label}}</option>{{end}}{{block choice(name)}}<select name="{{name}}">{{yield content}}</select>{{end}}'
        sources = {'app/nav.html': page, 'shared/ui/controls.html': blocks}
        contracts = {'POST /save': contract('target')}
        for arg, expected in [('"target"', ''), ('"targte"', 'name="targte"'), ('"target" + suffix', '动态字段名')]:
            with self.subTest(arg=arg):
                files = {**sources, 'app/nav.html': page.replace('"target"', arg)}
                run = self.run_fixture(contracts, files, roots=('app', 'shared'))
                if expected:
                    self.assertNotEqual(run.returncode, 0)
                    self.assertIn(expected, run.stdout + run.stderr)
                else:
                    self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        duplicate = self.run_fixture(contracts, {**sources, 'app/ui/controls.html': blocks}, roots=('app', 'shared'))
        self.assertNotEqual(duplicate.returncode, 0)
        self.assertIn('唯一属主', duplicate.stdout + duplicate.stderr)

    def test_only_a_rendered_content_slot_can_supply_a_field(self):
        page = '{{import "ui.html"}}<form hx-post="/save">{{yield box() content}}{{if visible}}<input name="target">{{end}}{{end}}</form>'
        self.assert_ok({'POST /save': contract('target')}, {'page.html': page, 'ui.html': '{{block box()}}{{yield content}}{{end}}'})
        self.assert_bad({'POST /save': contract('target')}, {'page.html': page, 'ui.html': '{{block box()}}<p>无字段</p>{{end}}'}, '必填字段 "target"')

    def test_include_typo_is_not_silently_ignored(self):
        self.assert_bad({'POST /preview': contract('amount')}, {
            'page.html': '<form hx-post="/preview">{{include "fields.html"}}</form>',
            'fields.html': '<input name="amout">',
        }, 'name="amout"')

    def test_native_form_names_are_not_json_paths(self):
        for name in ('ids[]', 'ids[0]', 'ids.value'):
            self.assert_bad({'POST /save': contract('ids')}, {
                'page.html': '<form hx-post="/save"><input name="' + name + '"></form>',
            }, 'name="' + name + '"')
        self.assert_ok({'POST /save': contract('ids')}, {
            'page.html': '<form hx-post="/save"><input name="ids"><input name="ids"></form>',
        })

    def test_inert_or_commented_controls_do_not_supply_required_fields(self):
        for controls in ('<template><input name="ids"></template>', '{* <input name="ids"> *}',
                         '<!-- <input name="ids"> -->', '<input name="ids" disabled>'):
            self.assert_bad({'POST /save': contract('ids')}, {
                'page.html': '<form hx-post="/save">' + controls + '</form>',
            }, '必填字段 "ids"')

    def test_form_inside_template_is_checked_itself(self):
        self.assert_ok({'POST /save': contract('ids')}, {
            'page.html': '<template><form hx-post="/save"><input name="ids"></form></template>',
        })

    def test_native_submitter_value_and_other_submitter_are_separate(self):
        source = '<form hx-post="/activate"><button type="submit" name="id" value="one">启用</button></form>'
        self.assert_ok({'POST /activate': contract('id')}, {'page.html': source})
        self.assert_bad({'POST /activate': contract('id')}, {
            'page.html': source.replace('</form>', '<button type="submit">遗漏入口</button></form>'),
        }, '必填字段 "id"')

    def test_external_form_controls_do_not_mix_bulk_and_single_delete(self):
        source = '<form id="bulk" hx-post="/bulk"><input name="ids"><button type="submit" form="single" name="key" value="one">单删</button></form><form id="single" hx-post="/single"></form>'
        self.assert_ok({'POST /bulk': contract('ids'), 'POST /single': contract('key')}, {'page.html': source})

    def test_external_dynamic_form_ids_keep_identical_expression_identity(self):
        self.assert_ok({'POST /save': contract('key')}, {
            'page.html': '<form id="delete-{{i}}" hx-post="/save"></form><button form="delete-{{i}}" name="key" value="{{item.Key}}">删除</button>',
        })

    def test_method_is_part_of_identity(self):
        self.assert_ok({'POST /same': contract('title'), 'DELETE /same': contract('id')}, {
            'page.html': '<form hx-post="/same"><input name="title"></form><form hx-delete="/same"><input name="id"></form>',
        })
        self.assert_bad({'POST /same': contract('id')}, {
            'page.html': '<form hx-delete="/same"><input name="id"></form>',
        }, 'DELETE /same 不在')
        self.assert_bad({'/same': contract('id')}, {
            'page.html': '<form hx-post="/same"><input name="id"></form>',
        }, 'POST /same 不在')

    def test_protocol_mismatch_and_unknown_contract_cannot_pass(self):
        for protocol in ('json', 'multipart'):
            self.assert_bad({'POST /save': contract('id', protocol=protocol)}, {
                'page.html': '<form hx-post="/save"><input name="id"></form>',
            }, '输入协议不匹配')
        self.assert_ok({'POST /upload': contract('file', protocol='multipart')}, {
            'page.html': '<form hx-post="/upload" hx-encoding="multipart/form-data"><input type="file" name="file"></form>',
        })
        # 显式表单入口同时接受两种表单编码：契约声明 encodings 后 multipart 提交成立。
        dual = contract('id')
        dual['encodings'] = ['urlencoded', 'multipart']
        self.assert_ok({'POST /save': dual}, {
            'page.html': '<form hx-post="/save" hx-encoding="multipart/form-data"><input name="id"></form>',
        })
        # 只声明 urlencoded 的原生 FormPost 端点不接受 multipart，不能借同名字段放过。
        self.assert_bad({'POST /save': contract('id')}, {
            'page.html': '<form hx-post="/save" hx-encoding="multipart/form-data"><input name="id"></form>',
        }, '输入协议不匹配')
        self.assert_bad({'POST /save': {'protocol': 'unknown', 'reason': '未知 binder', 'fields': []}}, {
            'page.html': '<form hx-post="/save"></form>',
        }, '未检查 POST /save：未知 binder')

    def test_native_conditional_action_checks_both_branches(self):
        markup = ('''<form method="post" action='{{safeURL(edit ? "/edit" : "/create")}}'>'''
                  '{{if edit}}<input name="id">{{end}}<input name="title"></form>')
        contracts = {'POST /edit': contract('id', 'title'), 'POST /create': contract('title')}
        self.assert_ok(contracts, {'page.html': markup})
        dotted = markup.replace('edit ?', '.Edit ?').replace('if edit', 'if .Edit')
        self.assert_ok(contracts, {'page.html': dotted})
        self.assert_bad(contracts, {'page.html': dotted.replace('/create', '/unknown')}, '/unknown')
        self.assert_bad(contracts, {'page.html': markup.replace('/create', '/unknown')}, '/unknown')
        self.assert_bad(contracts, {'page.html': markup.replace('/edit', '/unknown')}, '/unknown')

    def test_native_form_includes_only_static_fields_of_other_forms(self):
        page = ('<form id="list"><input name="ids"><input name="ignored"></form>'
                '<form id="note"></form><input form="note" name="remark">'
                '<form data-write id="save" method="post" action="/save" data-write-include="list:ids note">'
                '<input name="status"></form>')
        contracts = {'POST /save': contract('ids', 'remark', 'status')}
        self.assert_ok(contracts, {'page.html': page})
        self.assert_bad({'POST /save': contract('ids', 'status')}, {'page.html': page}, 'remark')
        for value in ('list:absent', 'list:ids unknown', 'list:ids list:ids note', 'list:ids save',
                      '#list', 'list:{{key}}', 'list:ids note:ignored', 'list:ids note:csrf_token'):
            self.assert_bad(contracts, {'page.html': page.replace('list:ids note', value)}, 'data-write-include')
        self.assert_bad(contracts, {'page.html': page.replace('name="ids"', 'form="note" name="ids"')}, 'data-write-include')

    def test_native_include_uses_single_source_before_action_branches(self):
        page = ('''<form id="main" method="post" action='{{safeURL(edit ? "/edit" : "/new")}}'>'''
                '{{if edit}}<input name="id">{{end}}<input name="title"></form>'
                '<form method="post" action="/score" data-write-include="main"></form>')
        contracts = {'POST /edit': contract('id', 'title'), 'POST /new': contract('title'),
                     'POST /score': contract('title', 'id')}
        self.assert_ok(contracts, {'page.html': page})
        self.assert_bad(contracts, {'page.html': page + '<form id="main"></form>'}, 'data-write-include')
        self.assert_bad(contracts, {'page.html': page.replace('include="main"', 'include="main:missing"')},
                        'data-write-include')

    def test_native_button_does_not_inherit_action_fields(self):
        page = ('<form id="extra"><td x-row-check :value="row.ID" :selectable="true"></td></form>'
                '<form method="post" action="/save" data-write-include="extra:ids">'
                '<input name="title"><button type="submit">保存</button>'
                '<button type="submit" formmethod="post" formaction="/score" name="action" value="score">评分</button>'
                '</form>')
        contracts = {'POST /save': contract('title', 'ids'), 'POST /score': contract('title', 'action')}
        self.assert_ok(contracts, {'page.html': page})
        self.assert_bad(contracts, {'page.html': page.replace('/score', '/unknown')}, '/unknown')

    def test_native_row_check_owner_and_selectable(self):
        form = '<form id="save" method="post" action="/save"><input x-csrf type="hidden">'
        row = '<td x-row-check :value="row.ID" :selectable="canBulk"></td>'
        other = '<td x-row-check form="save" :value="row.ID"></td>'
        contracts = {'POST /save': contract('ids')}
        self.assert_ok(contracts, {'list.html': form + row + '</form>'})
        self.assert_ok(contracts, {'list.html': form + '</form>' + other})
        for markup in (row.replace('canBulk', 'false'), row.replace(' :selectable="canBulk"', ''),
                       row.replace('td', 'div'), other.replace('save', 'wrong'),
                       other.replace('form="save"', ':form="dynamic"'),
                       other.replace('form="save"', 'form="save" :selectable="false"'),
                       '<x-row-check :value="row.ID" :selectable="true" />'):
            self.assert_bad(contracts, {'list.html': form + markup + '</form>'}, 'ids')

    def test_external_row_checkbox_supplies_included_ids(self):
        source = '<form id="inbox"></form>'
        table = ('<table x-table :selectable="canBulk" check-form="inbox"><tr>'
                 '<td x-row-check form="inbox" name="ids" :value="row.ID"></td></tr></table>')
        submit = '<form method="post" action="/remove" data-write-include="inbox:ids"></form>'
        contracts = {'POST /remove': contract('ids')}
        self.assert_ok(contracts, {'list.html': source + table + submit})
        for invalid in (table.replace('x-row-check ', 'x-row-check-for '),
                        table.replace(' form="inbox"', ' form="elsewhere"'),
                        table.replace(':selectable="canBulk"', ':selectable="false"')):
            self.assert_bad(contracts, {'list.html': source + invalid + submit}, 'data-write-include')

    def test_row_checkbox_name_and_disabled(self):
        form = '<form id="save" method="post" action="/save">'
        row = '<td x-row-check :value="row.Path" name="paths" selectable></td>'
        external = '<td x-row-check :value="row.Path" name="paths" form="save"></td>'
        contracts = {'POST /save': contract('paths')}
        for page in (form + row + '</form>', form + '</form>' + external):
            for flags in ('', 'disabled="false"', ':disabled="row.Locked"', ':disabled="false"'):
                self.assert_ok(contracts, {'list.html': page.replace('<td ', f'<td {flags} ')})
            for flags in ('disabled', 'disabled="true"', ':disabled="true"'):
                self.assert_bad(contracts, {'list.html': page.replace('<td ', f'<td {flags} ')}, 'paths')
            self.assert_bad({'POST /save': contract('ids')}, {'list.html': page}, 'paths')
            self.assert_bad(contracts, {'list.html': page.replace('name="paths"', ':name=".Key"')}, 'name')
        self.assert_bad(contracts, {'list.html': form + '</form>' + external.replace('form="save"', 'form="other"')}, 'paths')
        source = '<form id="source">' + row + '</form>'
        submit = '<form method="post" action="/save" data-write-include="source:paths"></form>'
        self.assert_ok(contracts, {'list.html': source + submit})
        self.assert_bad(contracts, {'list.html': source.replace('<td ', '<td disabled ') + submit}, 'data-write-include')

    def test_table_check_inherits_nearest_table_and_preserves_form_owner(self):
        contracts = {'POST /save': contract('ids')}
        form = '<form id="save" method="post" action="/save">'
        row = '<td x-row-check :value="row.ID"></td>'
        other = '<td x-row-check form="save" :value="row.ID"></td>'

        def table(flags, *rows):
            body = ''.join(f'<tr x-for="row in .Rows">{cells}<td>内容</td></tr>' for cells in rows)
            return (f'<table x-table {flags}><template x-slot="head"><th>名称</th></template>'
                    f'{body}</table>')

        dynamic = ':selectable="canBulk"'
        disabled = ':selectable="false"'
        for flags in ('selectable', dynamic):
            self.assert_ok(contracts, {'list.html': form + table(flags, row) + '</form>'})
            self.assert_ok(contracts, {'list.html': form + '</form>' + table(flags, other)})
        nested = table(disabled, '<td>' + table(dynamic, row) + '</td>')
        self.assert_ok(contracts, {'list.html': form + nested + '</form>'})
        sibling = table(dynamic, '<td>' + table(disabled, row) + '</td>', row)
        self.assert_ok(contracts, {'list.html': form + sibling + '</form>'})
        eligible = row.replace('x-row-check', 'x-row-check :selectable="row.Eligible"')
        self.assert_ok(contracts, {'list.html': form + table(dynamic, eligible) + '</form>'})
        wrong_owner = other.replace('save', 'wrong')
        # 外部控件不能使同一内表后续行丢失作用域，进而误用独立组件默认值。
        inner = table(dynamic, wrong_owner, row)
        self.assert_ok(contracts, {'list.html': form + table(disabled, '<td>' + inner + '</td>') + '</form>'})
        for markup in (table('', eligible), table(disabled, eligible),
                       table(dynamic, eligible.replace('row.Eligible', 'false')),
                       table(dynamic, '<td><table><tr>' + row + '</tr></table></td>'),
                       table(dynamic, '<td>' + table(disabled, row) + '</td>')):
            self.assert_bad(contracts, {'list.html': form + markup + '</form>'}, 'ids')
        for markup in (table(disabled, other), table(dynamic, wrong_owner),
                       table(dynamic, other.replace('x-row-check', 'x-row-check :selectable="false"'))):
            self.assert_bad(contracts, {'list.html': form + '</form>' + markup}, 'ids')

    def test_shell_parameters_are_checked_at_each_call(self):
        for name in ('form_shell', 'drawer_shell'):
            path = 'pkg/view/ui/templates/admin/partials/' + name + '.html'
            shell = ('{{block demo(action)}}<form method="post" :action="action">'
                     '<input name="id"></form>{{end}}')
            page = '{{import "../' + path + '"}}{{yield demo(action="/save")}}'
            for source, ok in ((page, True), (page.replace('/save', '/unknown'), False),
                               (page.replace('"/save"', 'unknown'), False)):
                result = self.run_fixture({'POST /save': contract('id')}, {path: shell, 'app/page.html': source},
                                          from_fixture=True, roots=('pkg/view', 'app'))
                self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)

    def test_resource_action_placeholder_and_native_children(self):
        path = 'pkg/view/ui/templates/admin/partials/resource.html'
        shell = (SCANNER.parents[1] / path).read_text(encoding='utf-8')
        form = ('<form x-action method="post" action="/save">'
                '<input type="hidden" name="id" :value=".ID">'
                '<button type="submit" name="intent" value="edit">保存</button></form>')

        def check(definition, page, error=None):
            result = self.run_fixture({'POST /save': contract('id', 'intent')},
                                      {path: definition, 'app/page.html': page},
                                      from_fixture=True, roots=('pkg/view', 'app'))
            log = result.stdout + result.stderr
            self.assertEqual(result.returncode == 0, error is None, log)
            if error:
                self.assertIn(error, log)
            else:
                self.assertIn('1 个提交入口', log)

        check(shell, form)
        for name in ('id', 'intent'):
            check(shell, form.replace('name="' + name + '"', 'name="typo"'), 'typo')
        unknown = '未检查动态或非本站端点'
        check(shell, form.replace('/save', '{{safeURL((action.URL))}}'), unknown)
        check(shell.replace('action.URL', 'other.URL'), form, unknown)
        check(shell.replace('action.URL', 'action.URL + suffix'), form, unknown)
        check(shell + form.replace('/save', '/unknown'), form, 'POST /unknown')

    def test_resource_action_short_form_params(self):
        source = """{{orderParams := map("projectId", selectedProject, "id", o.ID)}}
          <form x-action method="post" :action='sprintf("/save?%s", .ListQuery)' :params="orderParams"></form>"""
        contracts = {'POST /save': contract('projectId', 'id')}
        self.assert_ok(contracts, {'app/page.html': source})
        self.assert_ok(contracts, {'app/page.html': source.replace('"orderParams"', """'map("projectId", .Project, "id", 7)'""")})
        self.assert_bad(contracts, {'app/page.html': source.replace('<form', '{{orderParams = .Other}}<form')}, ':params')
        self.assert_bad(contracts, {'app/page.html': source.replace('"id"', '"typo"')}, 'typo')
        self.assert_bad(contracts, {'app/page.html': source.replace('"orderParams"', '".Params"')}, ':params')

    def test_real_inventory_reason_drawers_have_checked_actions(self):
        repo = SCANNER.parents[1]
        contracts = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        for name, action in [('new', 'create'), ('edit', 'update')]:
            path = f'internal/templates/admin/inventory/drawers/inventory_reason_{name}.html'
            markup = (repo / path).read_text(encoding='utf-8')
            with self.subTest(name=name):
                result = self.run_fixture(contracts, {path: markup})
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertIn('1 个提交入口', result.stdout)
                drift = markup.replace('name="projectId"', 'name="projectTypo"')
                self.assert_bad(contracts, {path: drift}, 'projectTypo')
                self.assert_bad(contracts, {path: markup.replace('/reason/' + action, '/reason/missing')}, 'POST /admin/inventory/reason/missing 不在')

    def test_component_post_without_method_still_checks_fields(self):
        contracts = {'POST /save': contract('id')}
        for component in ('x-write', 'x-drawer'):
            markup = f'<form {component} action="/save"><input name="id"></form>'
            self.assert_ok(contracts, {'form.html': markup})
            self.assert_bad(contracts, {'form.html': markup.replace('name="id"', 'name="typo"')}, 'typo')

    def test_dynamic_action_only_resolves_proven_paths(self):
        contracts = {'POST /save': contract('id')}
        markup = """<form x-drawer method="post" :action='sprintf("/save?q=%s", .Query)'><input name="id"></form>"""
        for tag in ('x-drawer', 'x-write', 'x-action', 'data-write'):
            source = markup.replace('x-drawer', tag)
            self.assert_ok(contracts, {'page.html': source})
            self.assert_bad(contracts, {'page.html': source.replace('name="id"', 'name="typo"')}, 'typo')
        for expr in ('sprintf("/save/%s", .ID)', 'sprintf("/save?q=%s", .Query) + .Extra',
                     'sprintf("/save", .ID)', 'sprintf("//bad/save?q=%s", .ID)', '.URL', 'url'):
            with self.subTest(expr=expr):
                self.assert_bad(contracts, {'page.html': markup.replace('sprintf("/save?q=%s", .Query)', expr)},
                                '未检查动态或非本站端点')

    def test_query_helpers_require_literal_local_paths_and_validate_fields(self):
        contracts = {'POST /save': contract('id')}
        markup = """<form x-drawer method="post" :action='EXPR'><input name="id"></form>"""
        for expr in ('withQuery("/save", .ListQuery)', 'withQuery("/save", .FilterQuery ?? "")', 'safeURL(withQuery("/save", (.FilterQuery ?? "")))',
                     'queryURL("/save", "id", .ID, "project", project)'):
            form = markup.replace('EXPR', expr)
            self.assert_ok(contracts, {'page.html': form})
            self.assert_bad(contracts, {'page.html': form.replace('name="id"', 'name="typo"')}, 'typo')
        for expr in ('withQuery(.URL, .ListQuery)', 'withQuery("//host/save", .ListQuery)',
                     'withQuery("/save", .ListQuery) + .More', 'queryURL("/save", "id")',
                     'queryURL("/save" + .Suffix, "id", .ID)', 'withQuery("/save", .ListQuery, .Extra)'):
            self.assert_bad(contracts, {'page.html': markup.replace('EXPR', expr)}, '未检查动态或非本站端点')

    def test_bound_query_branch_keeps_both_contracts(self):
        contracts = {'POST /create': contract('name'), 'POST /update': contract('id')}
        source = """<form data-write method="post"
          :action='edit ? queryURL("/update", "project", project) : queryURL("/create", "project", project)'>
          {{if edit}}<input name="id">{{else}}<input name="name">{{end}}</form>"""
        self.assert_ok(contracts, {'page.html': source})
        for field in ('id', 'name'):
            self.assert_bad(contracts, {'page.html': source.replace('name="' + field + '"', 'name="typo"')}, 'typo')

    def test_conditional_query_paths_require_two_known_targets(self):
        contracts = {'POST /create': contract('name'), 'POST /update': contract('id')}
        source = """<form data-write method="post"
          action='{{safeURL(edit ? sprintf("/update?project=%s", project) : sprintf("/create?project=%s", project))}}'>
          {{if edit}}<input name="id">{{else}}<input name="name">{{end}}</form>"""
        self.assert_ok(contracts, {'page.html': source})
        for field in ('id', 'name'):
            self.assert_bad(contracts, {'page.html': source.replace('name="' + field + '"', 'name="typo"')}, 'typo')
        for bad in ('//outside', '/%s', 'https://outside', '/create" + extra + "'):
            self.assert_bad(contracts, {'page.html': source.replace('/create', bad)}, '未检查动态或非本站端点')

    def test_bound_action_checks_each_reachable_branch(self):
        contracts = {'POST /create': contract('name'), 'POST /update': contract('id', 'name')}
        markup = """{{action := "/create"}}{{if isEdit}}{{action = "/update"}}{{end}}
            <form x-drawer method="post" :action='action'>
            {{if isEdit}}<input name="id">{{end}}<input name="name"></form>"""
        result = self.run_fixture(contracts, {'page.html': markup})
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('2 个提交入口', result.stdout)
        self.assert_bad(contracts, {'page.html': markup.replace('name="id"', 'name="typo"')}, 'typo')
        self.assert_bad(contracts, {'page.html': markup.replace('= "/update"', '= .URL')}, '未检查动态或非本站端点')
        self.assert_bad(contracts, {'page.html': markup.replace('<form', '{{action = .URL}}<form')}, '未检查动态或非本站端点')

    def test_bound_action_splits_nested_edit_and_create_fields(self):
        contracts = {'POST /create': contract('code'), 'POST /update': contract('id')}
        markup = """<form x-write method="post" :action='sprintf("/%s", edit ? "update" : "create")'>
          {{if edit}}<input name="id">{{if detail}}<span>详情</span>{{end}}
          {{else}}<input name="code">{{end}}</form>"""
        self.assert_ok(contracts, {'page.html': markup})
        self.assert_bad(contracts, {'page.html': markup.replace('name="code"', 'name="id"')}, 'code')
        self.assert_bad(contracts, {'page.html': markup.replace('"update"', '.ID')}, '未检查动态或非本站端点')

    def test_bound_action_checks_x_if_controls_for_each_endpoint(self):
        contracts = {'POST /create': contract('code'), 'POST /update': contract('id')}
        source = """<form x-drawer :action='item ? "/update" : "/create"'>
            <input :value='item.ID ?? ""' name="id" x-if="item">
            <select x-if='!item' name="code"><option>默认</option></select></form>"""
        self.assert_ok(contracts, {'page.html': source})
        for field in ('id', 'code'):
            self.assert_bad(contracts, {'page.html': source.replace('name="' + field + '"', 'name="typo"')}, 'typo')
        for condition in ('', 'x-if="other"', 'x-if="item || other"', 'x-if="!item"', 'data-x-if="item"',
                          'x-for="item in items" x-if="item"'):
            with self.subTest(condition=condition):
                self.assert_bad(contracts, {'page.html': source.replace('x-if="item"', condition)},
                                'name="id" 不在 POST /create')

    def test_negated_action_assignment_matches_x_if(self):
        contracts = {'POST /create': contract('name'), 'POST /update': contract('name', 'oldName')}
        source = """{{action := "/create"}}{{if !.IsNew}}{{action = "/update"}}{{end}}
            <form x-drawer :action="action">
              <input name="name"><input x-if="!.IsNew" type="hidden" name="oldName"></form>"""
        self.assert_ok(contracts, {'page.html': source})
        self.assert_bad(contracts, {'page.html': source.replace('x-if="!.IsNew"', 'x-if=".IsNew"')},
                        'name="oldName" 不在 POST /create')

    def test_form_component_builder_selects_json(self):
        for component in ('x-write', 'x-drawer'):
            body = f'<form {component} method="post" action="/save" builder="rows"><input name="id"></form>'
            self.assert_bad({'POST /save': contract('id', protocol='json')}, {'page.html': body}, 'JSON 对象提供器字段')
            self.assert_bad({'POST /save': contract('id')}, {'page.html': body}, '模板 json，真实 binder form')
            self.assert_ok({'POST /save': contract('id')}, {'page.html': body.replace(component, '')})

    def test_json_builder_is_reported_unchecked_not_silently_skipped(self):
        self.assert_bad({'POST /save': contract('rows', protocol='json')}, {
            'page.html': '<form hx-post="/save" data-write-builder="rows"><input name="localField"></form>',
        }, 'JSON 对象提供器字段')

    def test_old_exemption_does_not_hide_missing_contract(self):
        # 空契约现在会先被「契约为空」拦下；用一条无关契约证明「不在契约里」仍会报。
        self.assert_bad({'POST /other': contract('id')},
                        {'page.html': '<form hx-post="/api/order/status"></form>'},
                        'POST /api/order/status 不在')

    def test_dynamic_path_not_accepted_by_prefix_but_query_does_not_change_route(self):
        self.assert_bad({'POST /save/:id': contract('id')}, {
            'page.html': '<form hx-post="/save/{{id}}"><input name="id"></form>',
        }, '未检查动态或非本站端点')
        self.assert_ok({'POST /save': contract('id')}, {
            'page.html': '<form hx-post="/save?q={{urlquery("a > b")}}"><input name="id"></form>',
        })

    def test_native_post_form_is_checked_without_htmx(self):
        self.assert_ok({'POST /account': contract('email')}, {
            'page.html': '<form method="post" action="/account"><input name="email"></form>',
        })

    def test_disabled_fieldsets_do_not_supply_required_fields(self):
        self.assert_bad({'POST /save': contract('id')}, {
            'page.html': '<form hx-post="/save"><fieldset disabled><input name="id"></fieldset></form>',
        }, '必填字段 "id"')
        self.assert_ok({'POST /save': contract('id')}, {
            'page.html': '<form hx-post="/save"><fieldset disabled><legend><input name="id"></legend><input name="ignored"></fieldset></form>',
        })
        self.assert_bad({'POST /save': contract('id')}, {
            'page.html': '<form hx-post="/save"><fieldset disabled><legend>第一项</legend><legend><input name="id"></legend></fieldset></form>',
        }, '必填字段 "id"')

    def test_disabled_standalone_request_is_not_a_submission_entry(self):
        # 空契约本身会让门禁失败，因此给一条无关契约，只验证「禁用的独立入口不是提交入口」。
        self.assert_ok({'POST /other': contract('id')},
                       {'page.html': '<button disabled hx-post="/missing">禁用</button>'})

    def test_template_form_does_not_steal_outer_form_controls(self):
        self.assert_ok({'POST /outer': contract('id'), 'POST /inner': contract('title')}, {
            'page.html': '<form hx-post="/outer"><template><form hx-post="/inner"><input name="title"></form></template><input name="id"></form>',
        })

    def test_native_submit_override_uses_its_method_and_action(self):
        self.assert_ok({'POST /save': contract('id'), 'POST /remove': contract('id')}, {
            'page.html': '<form method="post" action="/save"><input name="id"><button>保存</button><button formmethod="post" formaction="/remove">删除</button></form>',
        })
        self.assert_bad({'POST /save': contract('id')}, {
            'page.html': '<form method="post" action="/save"><input name="id"><button formaction="/missing">另存</button></form>',
        }, 'POST /missing 不在')

    def test_additional_htmx_parameters_cannot_be_claimed_checked(self):
        self.assert_bad({'POST /save': contract('id')}, {
            'page.html': '<section hx-include="#extra"><form hx-post="/save"><input name="id"></form></section>',
        }, '未检查')

    def test_legacy_shaping_does_not_supply_required_keys(self):
        for legacy in ('data-transfer-lines-name="rows"', 'data-write-rows=".row;name,value"'):
            self.assert_bad({'POST /save': contract('rows')}, {
                'page.html': '<form hx-post="/save"><div ' + legacy + '></div></form>',
            }, '必填字段 "rows"')

    def test_account_fields_are_checked_even_before_session_enables_them(self):
        repo = SCANNER.parents[1]
        template = 'pkg/builder/components/userforms/user_forms_widget.html'
        shared = 'pkg/view/ui/templates/ui/checkbox.html'
        source = (repo / template).read_text(encoding='utf-8')
        contracts = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        pieces = {shared: (repo / shared).read_text(encoding='utf-8')}
        cases = [
            (source, ''),
            (source.replace('data-user-challenge="challenge_token"', 'data-user-challenge="other"', 1), '验证控件'),
            (source.replace('name="account"', 'name="accuont"'), 'accuont'),
            (source.replace('name="smsNotify"', 'name="smsNofity"'), 'smsNofity'),
            (source.replace('action="/api/site/user/ui/forgot"', 'action="/api/site/user/forgot"'), '原生 method/action'),
            (source.replace('action="/api/site/user/ui/logout"', ''), '缺少账号原生提交入口'),
            ('<p>没有表单</p>', '缺少账号原生提交入口'),
            (source.replace('data-write-session="visitor"', 'data-write-session="admin"', 1), '原生 method/action'),
            (source.replace('data-write-result', '', 1), '原生 method/action'),
            (source.replace('data-write-target="result"', 'data-write-target="this"', 1), '原生 method/action'),
            (source.replace('data-write-target=', 'hx-post="/api/site/user/ui/login" data-write-target=', 1), '原生 method/action'),
            (source.replace('type="submit"', 'type="submit" formaction="/other"', 1), '原生 method/action'),
        ]
        for markup, error in cases:
            with self.subTest(error=error):
                run = self.run_fixture(contracts, {**pieces, template: markup}, from_fixture=True,
                                       roots=('pkg/builder/components/userforms', 'pkg/view/ui/templates'))
                if error:
                    self.assertNotEqual(run.returncode, 0)
                else:
                    self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertIn(error or '12 个提交入口', run.stdout + run.stderr)
        key = 'POST /api/site/user/ui/login'
        drift = {**contracts, key: {**contracts[key], 'handler': 'Other.Login'}}
        run = self.run_fixture(drift, {**pieces, template: source}, from_fixture=True,
                               roots=('pkg/builder/components/userforms', 'pkg/view/ui/templates'))
        self.assertNotEqual(run.returncode, 0)
        self.assertIn('handler 或输入契约不一致', run.stdout + run.stderr)

    def test_site_form_requires_its_provider_headers_and_exact_dynamic_name(self):
        endpoint = 'POST /api/site/form/submit'
        template = 'pkg/builder/components/form/form.html'
        spec = json.loads((SCANNER.parents[1] / 'internal/templates/static/js/ui/write-contracts.json')
                          .read_text(encoding='utf-8'))[endpoint]
        source = ('<form method="post" action="/api/site/form/submit" data-write data-write-session="visitor" data-write-target="this" data-write-swap="outerHTML"><input name="project"><input name="page_path">'
                  '<input name="_form"><input name="_hp">{{range _, f := .V.Fields}}<input name="{{ f.Name }}">{{end}}</form>')
        cases = [
            (template, source.replace(f'<input name="{head}">', ''), spec, '缺少必需绑定头：' + head)
            for head in ('project', 'page_path', '_form', '_hp')
        ] + [
            (template, source.replace('data-write-target="this"', 'data-write-target="result"'), spec, '不属于发布字段证据'),
            (template, source.replace('</form>', '<input name="extra"></form>'), spec, 'name="extra" 不在'),
            (template, source.replace('</form>', '<input name="csrf_token"></form>'), spec, 'name="csrf_token" 不在'),
            (template, source.replace('</form>', '<input name="{{ f.Label }}"></form>'), spec, '只覆盖完整的'),
            (template, source.replace('{{ f.Name }}', 'custom_{{ f.Name }}'), spec, '只覆盖完整的'),
            (template, source.replace('.V.Fields', '.V.Options'), spec, '只覆盖完整的'),
            (template, '{{block choice(name)}}<select name="{{name}}"></select>{{end}}'
             + source.replace('{{end}}</form>', '{{yield choice(name=f.Label)}}{{end}}</form>'), spec, '只覆盖完整的'),
            (template, source.replace('</form>', '<input name="{{ f.Name }}"></form>'), spec, '只覆盖完整的'),
            (template, source.replace('{{end}}</form>', '{{- end -}}<input name="{{ f.Name }}"></form>'), spec, '只覆盖完整的'),
            (template, source.replace('<input name="{{ f.Name }}">', ''), spec, '只覆盖完整的'),
            (template, '<p>联系表单</p>', spec, '没有对应提交入口'),
            ('pkg/builder/components/form/part.html', '<label>姓名</label>', spec, '没有对应提交入口'),
            ('copy/form.html', source, spec, '不属于发布字段证据'),
            (template, source, {**spec, 'handler': 'Other.Submit'}, '不属于发布字段证据'),
            (template, source, {**spec, 'dto': 'OtherForm'}, '不属于发布字段证据'),
        ]
        for path, body, contract_spec, message in cases:
            with self.subTest(message=message, path=path, body=body):
                result = self.run_fixture({endpoint: contract_spec}, {path: body}, from_fixture=True)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertIn(message, result.stdout + result.stderr)

    def test_site_form_gate_requires_executed_render_comparison(self):
        repo = SCANNER.parents[1]

        def gate(flag=''):
            env = {**os.environ, 'GOFLAGS': (os.environ.get('GOFLAGS', '') + ' ' + flag).strip()}
            return subprocess.run(['bash', 'scripts/check-write-fields.sh', 'components/form'], cwd=repo,
                                  env=env, text=True, capture_output=True)

        passed = gate()
        self.assertEqual(passed.returncode, 0, passed.stdout + passed.stderr)
        # 包级成功但目标用例没跑，不能当成对账成功。
        skipped = gate('-skip=^TestPublishedFormFieldNames$')
        self.assertNotEqual(skipped.returncode, 0, skipped.stdout + skipped.stderr)
        self.assertIn('真实渲染与发布字段对账证据', skipped.stdout + skipped.stderr)
        # 静态扫描仍读原模板，仅让 Go 编译嵌入字段多一项的模板；必须由实际产物对账报错。
        with tempfile.TemporaryDirectory() as temp:
            src = repo / 'pkg/builder/components/form/form.html'
            changed = pathlib.Path(temp) / 'form.html'
            changed.write_text(src.read_text(encoding='utf-8').replace(
                '</form>', '<input type="hidden" name="feedback_channel" value="web"></form>'), encoding='utf-8')
            overlay = pathlib.Path(temp) / 'overlay.json'
            overlay.write_text(json.dumps({'Replace': {str(src): str(changed)}}), encoding='utf-8')
            drift = gate(f'-overlay={overlay}')
            self.assertNotEqual(drift.returncode, 0, drift.stdout + drift.stderr)
            self.assertIn('feedback_channel', drift.stdout + drift.stderr)
            self.assertIn('真实渲染与发布字段对账证据', drift.stdout + drift.stderr)

    def test_checkout_and_returns_require_current_published_field_evidence(self):
        repo = SCANNER.parents[1]
        cases = [
            # 只改备注字段，确保其余必填项能完成核价，再由真实字段目录发现提交偏差。
            ('internal/builder/extensions/checkoutform/checkoutform.html', 'checkout',
             'name="{{ f.Key }}"', 'name="{{ if f.Key == "remark" }}unexpectedRemark{{ else }}{{ f.Key }}{{ end }}"', '作者字段目录'),
            ('pkg/builder/components/orderlist/orders_widget.html', 'returns', 'name="quantity"', 'form="neighbor" name="quantity"', '未按所选明细配对绑定'),
        ]
        for rel, case, before, after, why in cases:
            src = repo / rel
            def gate(flag=''):
                env = {**os.environ, 'GOFLAGS': (os.environ.get('GOFLAGS', '') + ' ' + flag).strip()}
                return subprocess.run(['bash', 'scripts/check-write-fields.sh', rel], cwd=repo,
                                      text=True, capture_output=True, env=env)
            with self.subTest(case=case):
                good = gate()
                self.assertEqual(good.returncode, 0, good.stdout + good.stderr)
                self.assertIn('3 种提交样本', good.stdout)
                skipped = gate(f'-skip=^TestPublishedCommerceWriteFields$/^{case}$')
                self.assertNotEqual(skipped.returncode, 0)
                self.assertIn('缺少 TestPublishedCommerceWriteFields', skipped.stdout)
                # 只改编译进去的源：原始 Jet 扫描仍无变化，必须由真实浏览器/原生绑定判红。
                with tempfile.TemporaryDirectory() as tmp:
                    changed = pathlib.Path(tmp) / src.name
                    original = src.read_text(encoding='utf-8')
                    self.assertIn(before, original)
                    changed.write_text(original.replace(before, after), encoding='utf-8')
                    overlay = pathlib.Path(tmp) / 'overlay.json'
                    overlay.write_text(json.dumps({'Replace': {str(src): str(changed)}}), encoding='utf-8')
                    drift = gate(f'-overlay={overlay}')
                    self.assertNotEqual(drift.returncode, 0)
                    self.assertIn(why, drift.stdout + drift.stderr)
                    if case == 'checkout':
                        # 字段相同但执行了别的版本，也不能用来证明本次扫描的模板。
                        changed.write_text(original + '{* 另一版本 *}', encoding='utf-8')
                        stale = gate(f'-overlay={overlay}')
                        self.assertNotEqual(stale.returncode, 0)
                        self.assertIn('浏览器证据不是当前模板', stale.stdout)

    def test_cart_remove_form_cannot_borrow_quantity_from_the_neighbor(self):
        repo = SCANNER.parents[1]
        component = 'internal/templates/site/components/cart_rows.html'
        form = (repo / component).read_text(encoding='utf-8')
        corpus = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        remove = '<input type="hidden" name="quantity" value="0">'
        self.assertIn(remove, form)
        self.assert_ok(corpus, {'cart_rows.html': form})
        self.assert_bad(corpus, {'cart_rows.html': form.replace(remove, '')}, '必填字段 "quantity"')

    def test_commerce_forms_cannot_borrow_evidence_with_different_protocol(self):
        repo = SCANNER.parents[1]
        contracts = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        for path in ('internal/builder/extensions/checkoutform/checkoutform.html',
                     'pkg/builder/components/orderlist/orders_widget.html'):
            source = (repo / path).read_text(encoding='utf-8')
            action = source.split('<form ', 1)[1].split(' action="', 1)[1].split('"', 1)[0]
            for change in ('data-write-builder="alt"', f'hx-post="{action}"', 'data-write-include="other"', ''):
                with self.subTest(path=path, change=change):
                    changed = source.replace('data-write-result', '', 1) if not change else source.replace('data-write-target=', change + ' data-write-target=', 1)
                    result = self.run_fixture(contracts, {path: changed}, from_fixture=True,
                                              roots=(str(pathlib.Path(path).parent),))
                    self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                    expected = '参数选择/继承声明：data-write-include' if 'include' in change else '真实 handler/binder 与发布证据不符'
                    self.assertIn(expected, result.stdout + result.stderr)

    def test_checkout_quote_cannot_redirect_or_change_submission(self):
        repo = SCANNER.parents[1]
        path = 'internal/builder/extensions/checkoutform/checkoutform.html'
        source = (repo / path).read_text(encoding='utf-8')
        contracts = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        for changed in (source.replace('/ui/checkout/quote', '/ui/checkout'),
                        source.replace('#checkout-quote-{{ .NodeID }}', '#checkout-quote-other'),
                        source.replace('data-cart-checkout-quote', 'data-cart-checkout-quote formenctype="multipart/form-data"'),
                        source.replace('data-cart-checkout-quote', 'data-cart-checkout-quote data-write-builder="other"'),
                        source.replace('data-cart-checkout-quote', 'data-cart-checkout-quote name="other"'),
                        source.replace('data-cart-checkout-quote', 'data-cart-checkout-quote formmethod="get"')):
            self.assertNotEqual(source, changed)
            result = self.run_fixture(contracts, {path: changed}, from_fixture=True, roots=(str(pathlib.Path(path).parent),))
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('真实 handler/binder 与发布证据不符', result.stdout + result.stderr)

    def test_checkout_quote_requires_its_own_handler_and_same_fields(self):
        repo = SCANNER.parents[1]
        for drift in ('handler', 'fields'):
            with self.subTest(drift=drift), tempfile.TemporaryDirectory() as tmp:
                corpus = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
                checkout = 'POST /api/site/cart/ui/checkout'
                quote = corpus[checkout + '/quote']
                if drift == 'handler':
                    quote['handler'] = corpus[checkout]['handler']
                else:
                    quote['fields'].append({'name': 'onlyAtQuote'})
                contracts = pathlib.Path(tmp) / 'contracts.json'
                contracts.write_text(json.dumps(corpus), encoding='utf-8')
                run = subprocess.run([sys.executable, str(SCANNER), str(contracts), '--module', 'extensions/checkoutform'],
                                     cwd=repo, text=True, capture_output=True)
                self.assertNotEqual(run.returncode, 0)
                self.assertIn('核价与下单必须分别绑定处理器并使用相同的表单契约', run.stdout + run.stderr)

    def test_checkout_contract_cannot_gain_an_unrendered_optional_field(self):
        repo = SCANNER.parents[1]
        corpus = json.loads((repo / 'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        for path in ('/api/site/cart/checkout', '/api/site/cart/ui/checkout'):
            corpus['POST ' + path]['fields'].append({'name': 'notRendered'})
        with tempfile.TemporaryDirectory() as tmp:
            contracts = pathlib.Path(tmp) / 'contracts.json'
            contracts.write_text(json.dumps(corpus), encoding='utf-8')
            run = subprocess.run([sys.executable, str(SCANNER), str(contracts), '--module', 'extensions/checkoutform'],
                                 cwd=repo, text=True, capture_output=True)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("发布表单缺 ['notRendered']", run.stdout + run.stderr)

    def test_static_field_source_registration_must_match_dto(self):
        # 登记了静态字段来源，但 DTO 已删字段：登记过期必须红。
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            contracts = {'POST /save': {'dto': 'Request', 'protocol': 'form',
                                        'fields': [{'name': 'kept'}]}}
            (root / 'contracts.json').write_text(json.dumps(contracts), encoding='utf-8')
            (root / 'a.html').write_text(
                '<form hx-post="/save">{{for f := .Fields}}<input name="{{f.Name}}">{{end}}</form>',
                encoding='utf-8')
            result = subprocess.run(
                [sys.executable, str(SCANNER), str(root / 'contracts.json'), str(root)],
                text=True, capture_output=True)
            # 没有登记时如实报未检查，不会静默通过。
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('动态字段名', result.stdout + result.stderr)




    # —— 新增协议：nobody / raw / query 的反例 ——

    def test_nobody_endpoint_rejects_business_fields(self):
        # 处理器完全不读 body：表单带业务字段会被静默丢弃，门禁必须报出来。
        self.assert_bad({'POST /logout': {'protocol': 'nobody', 'fields': []}},
                        {'a.html': '<form hx-post="/logout"><input name="id"></form>'},
                        '不读请求体')

    def test_nobody_endpoint_allows_csrf_only(self):
        # 只带 CSRF 的登出表单是合法形态。
        self.assert_ok({'POST /logout': {'protocol': 'nobody', 'fields': []}},
                       {'a.html': '<form hx-post="/logout"><input name="csrf_token"></form>'})

    def test_raw_endpoint_rejects_template_submission(self):
        # 原始字节协议由外部定义，界面模板不能提交。
        self.assert_bad({'POST /callback': {'protocol': 'raw', 'fields': []}},
                        {'a.html': '<form hx-post="/callback"><input name="csrf_token"></form>'},
                        '原始字节协议端点')

    def test_query_endpoint_rejects_body_fields(self):
        # 查询串端点：body 字段不会生效，必须报出来。
        self.assert_bad({'POST /list': {'dto': 'ListReq', 'protocol': 'query',
                                        'fields': [{'name': 'page'}]}},
                        {'a.html': '<form hx-post="/list"><input name="page"></form>'},
                        '查询串端点')

    def test_query_endpoint_accepts_keys_on_action_url(self):
        # 键在 action URL 的 query 上、且落在 DTO 字段表里时通过。
        self.assert_ok({'POST /list': {'dto': 'ListReq', 'protocol': 'query',
                                       'fields': [{'name': 'page'}]}},
                       {'a.html': '<form hx-post="/list?page=1"><input name="csrf_token"></form>'})

    def test_query_endpoint_rejects_unknown_query_key(self):
        self.assert_bad({'POST /list': {'dto': 'ListReq', 'protocol': 'query',
                                        'fields': [{'name': 'page'}]}},
                        {'a.html': '<form hx-post="/list?pgae=1"><input name="csrf_token"></form>'},
                        '不在')


class StaticSourceAndVariantTest(unittest.TestCase):
    """静态来源 / 变体分支的漏检反例：这些形状以前会被放过。"""

    SCANNER = SCANNER

    def run_fixture(self, contracts, templates):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(json.dumps(contracts), encoding='utf-8')
            for name, source in templates.items():
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding='utf-8')
            return subprocess.run([sys.executable, str(self.SCANNER), str(root / 'contracts.json'), str(root)],
                                  text=True, capture_output=True)

    def test_variant_with_all_branches_missing_required_fails(self):
        contracts = {
            'POST /save': {
                'dto': 'MainReq', 'protocol': 'form',
                'fields': [{'name': 'id', 'required': True}],
                'variants': [{'dto': 'AltReq', 'protocol': 'form',
                              'fields': [{'name': 'ids', 'required': True}]}],
            }
        }
        source = '<form hx-post="/save"><input name="other"></form>'
        result = self.run_fixture(contracts, {'a.html': source})
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('每个输入分支都缺必填字段', result.stdout + result.stderr)

    def test_variant_with_one_complete_branch_passes(self):
        contracts = {
            'POST /save': {
                'dto': 'MainReq', 'protocol': 'form',
                'fields': [{'name': 'id', 'required': True}],
                'variants': [{'dto': 'AltReq', 'protocol': 'form',
                              'fields': [{'name': 'ids', 'required': True}]}],
            }
        }
        # 只提交 ids：主分支缺 id，但变体分支齐备 —— 真实提交可能走变体，应通过。
        result = self.run_fixture(contracts, {'a.html': '<form hx-post="/save"><input name="ids"></form>'})
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_static_typo_fails_even_when_dynamic_names_present(self):
        # 用一个显式登记的端点做真实扫描：动态名之外再拼错一个静态名。
        contracts = json.loads(pathlib.Path(
            'internal/templates/static/js/ui/write-contracts.json').read_text(encoding='utf-8'))
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / 'contracts.json').write_text(json.dumps(contracts), encoding='utf-8')
            rel = 'internal/templates/admin/project'
            (root / rel).mkdir(parents=True)
            # 与真实模板同一端点，但静态字段拼错一个字符。
            (root / rel / 'bad.html').write_text(
                '<form hx-post="/admin/themes/settings/save">'
                '<input name="motion.eeasing"><input name="{{f.Name}}">'
                '</form>', encoding='utf-8')
            result = subprocess.run([sys.executable, str(self.SCANNER), str(root / 'contracts.json'), str(root)],
                                    text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('motion.eeasing', result.stdout + result.stderr)

    def test_route_and_static_sprintf_endpoints_are_field_checked(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            tpl_root = root / 'templates'
            tpl_root.mkdir(parents=True)
            contracts = {'POST /admin/demo/save': contract('id', protocol='form')}
            (root / 'contracts.json').write_text(json.dumps(contracts), encoding='utf-8')
            router_dir = root / 'internal/module/demo/http'
            router_dir.mkdir(parents=True)
            (router_dir / 'demo_router.go').write_text(
                'package demohttp\nfunc setup(pages *web.Router) {\n'
                '\tpages.Fragment().POST("/demo/save", h.Save).Name("admin.demo.save")\n'
                '}\n',
                encoding='utf-8',
            )
            (tpl_root / 'ok_route.html').write_text(
                '<form method="post" action="{{ route("admin.demo.save", "project", pid) }}"><input name="id"></form>',
                encoding='utf-8',
            )
            (tpl_root / 'ok_sprintf.html').write_text(
                '<form method="post" action="{{ safeURL(sprintf("/admin/demo/save?project=%s", (pid))) }}"><input name="id"></form>',
                encoding='utf-8',
            )
            res = subprocess.run([sys.executable, str(self.SCANNER), str(root / 'contracts.json'), str(tpl_root)],
                                 cwd=root, text=True, capture_output=True)
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

            # 路径段本身含占位符仍必须报未检查，不得放水。
            (tpl_root / 'bad_sprintf.html').write_text(
                '<form method="post" action="{{ safeURL(sprintf("/admin/demo/%s", (id))) }}"><input name="id"></form>',
                encoding='utf-8',
            )
            bad = subprocess.run([sys.executable, str(self.SCANNER), str(root / 'contracts.json'), str(tpl_root)],
                                 cwd=root, text=True, capture_output=True)
            self.assertNotEqual(bad.returncode, 0, bad.stdout + bad.stderr)
            self.assertIn('未检查动态或非本站端点', bad.stdout + bad.stderr)

if __name__ == '__main__':
    unittest.main()
