#!/usr/bin/env python3
"""路由对账扫描器夹具；替代 go 命令只提供路由行，不声称验证真实数据库装配。"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class EndpointTest(unittest.TestCase):
    def test_action_checks_static_and_bound_paths_in_same_template(self):
        src = ("""<form x-action method="post" :action='sprintf("/admin/place?%s", .ListQuery)'></form>"""
               '<form x-action method="post" action="/admin/delete"><button>删除</button></form>')
        routes = ['POST /admin/place', 'POST /admin/delete']
        self.assertEqual(self.scan(src, routes).returncode, 0)
        self.assertIn('POST /admin/place 没有注册', self.scan(src, routes[1:]).stderr)
        self.assertIn('POST /admin/delete 没有注册', self.scan(src, routes[:1]).stderr)
        self.assertIn('未检查动态', self.scan(src.replace('place?%s', '%s'), routes).stderr)

    def scan(self, source, routes, exit_code=0, directory='internal/templates/site'):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'scripts').mkdir()
            shutil.copy2(ROOT / 'scripts/check-write-endpoints.sh', root / 'scripts/check-write-endpoints.sh')
            shutil.copy2(ROOT / 'scripts/write_actions.py', root / 'scripts/write_actions.py')
            for path in ('internal/templates', 'internal/builder/extensions'):
                (root / path).mkdir(parents=True)
            templates = root / directory
            templates.mkdir(parents=True, exist_ok=True)
            (templates / 'page.html').write_text(source, encoding='utf-8')
            binary = root / 'bin'
            binary.mkdir()
            go = binary / 'go'
            go.write_text('#!/bin/sh\nprintf "%s\\n" ' + ' '.join("'" + line + "'" for line in routes) +
                          '\nexit ' + str(exit_code) + '\n', encoding='utf-8')
            go.chmod(0o700)
            env = dict(os.environ, PATH=str(binary) + os.pathsep + os.environ['PATH'])
            return subprocess.run(['bash', str(root / 'scripts/check-write-endpoints.sh')],
                                  text=True, capture_output=True, env=env)

    def test_write_method_and_url_must_both_match(self):
        for method, expected in [('POST', 0), ('PUT', 1)]:
            result = self.scan('<form hx-post="/api/site/save">', [method + ' /api/site/save'])
            self.assertEqual(result.returncode, expected, result.stdout + result.stderr)

    def test_component_post_covers_static_and_bound_branches(self):
        for component in ('x-write', 'x-drawer'):
            src = ('{{action := "/add"}}{{if edit}}{{action = "/edit"}}{{end}}'
                   '<form ' + component + ' :action="action"></form>'
                   '<form method="post" ' + component + ' action="/save"></form>')
            routes = ['POST /add', 'POST /save']
            self.assertIn('POST /edit 没有注册', self.scan(src, routes).stderr)
            self.assertEqual(self.scan(src, routes + ['POST /edit']).returncode, 0)
            self.assertIn('未检查动态', self.scan(src.replace('= "/edit"', '= .URL'), routes).stderr)
            self.assertIn('POST /save 没有注册', self.scan(src, ['POST /add', 'POST /edit']).stderr)

    def test_native_drawer_routes_are_checked(self):
        form = """<form data-write data-write-target="result" data-write-swap="innerHTML"
                        method="post" :action='safeURL(sprintf("/create?%s", (.ListQuery)))'>"""
        self.assertEqual(self.scan(form, ['POST /create']).returncode, 0)
        self.assertIn('POST /create 没有注册', self.scan(form, ['POST /other']).stderr)

    def test_single_quotes_and_spaces_without_api_prefix(self):
        result = self.scan("<button hx-delete = '/admin/item'>", ['DELETE /admin/item'])
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_dynamic_segments_cannot_be_verified_by_prefix(self):
        result = self.scan("<button hx-delete = '/api/item/{{id}}'>", ['DELETE /api/item/:id'])
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('未检查', result.stdout + result.stderr)

    def test_dynamic_query_does_not_change_static_path(self):
        result = self.scan('<form hx-post="/admin/save?q={{urlquery("a > b")}}">', ['POST /admin/save'])
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_comment_and_quoted_angle_do_not_break_tag_scan(self):
        result = self.scan('<!-- <form hx-post="/missing"> -->{* <form hx-post="/missing"> *}<form title="x > y" hx-post="/save">', ['POST /save'])
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_native_action_is_checked_even_alongside_registered_htmx(self):
        source = ("<form hx-post='/ok'></form><form method='POST' data-write action='/save?project={{id}}'>"
                  "</form><form action='/filter' method='get'></form>")
        self.assertEqual(self.scan(source, ['POST /ok', 'POST /save']).returncode, 0)
        missing = self.scan(source, ['POST /ok', 'PUT /save'])
        self.assertNotEqual(missing.returncode, 0)
        self.assertIn('POST /save 没有注册', missing.stderr)

    def test_both_literal_branches_are_checked(self):
        for source in (
            '<form hx-post="{{if new}}/add{{else}}/edit{{end}}">',
            '<button hx-post="/items/{{if new}}add{{else}}edit{{end}}?id={{id}}">',
            """<form data-write method="post" action='{{safeURL(new ? "/add" : "/edit")}}'>""",
        ):
            with self.subTest(source=source):
                prefix = '/items' if '/items/' in source else ''
                routes = ['POST ' + prefix + suffix for suffix in ('/add', '/edit')]
                self.assertEqual(self.scan(source, routes).returncode, 0)
                for i in (0, 1):
                    result = self.scan(source, [routes[1 - i]])
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(routes[i] + ' 没有注册', result.stderr)

    def test_button_formaction_is_checked(self):
        result = self.scan('<form method="post" data-write action="/save">'
                           '<button type="submit" formaction="/check"></button></form>', ['POST /save'])
        self.assertIn('POST /check 没有注册', result.stderr)

    def test_static_sprintf_queries_and_safe_url(self):
        for action in ('withQuery("/save", .ListQuery)', 'queryURL("/save", "project", project)',
                       'safeURL(sprintf("/save?%s", (.ListQuery)))', 'sprintf("/save?p=%s", project)',
                       'safeURL(sprintf("/save?%s", (.FilterQuery ?? "")))',
                       'safeURL("/save")'):
            source = '<form method="post" data-write action="{{ ' + action + ' }}">'
            result = self.scan(source, ['POST /save'])
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('POST /save 没有注册', self.scan(source, ['POST /other']).stderr)

    def test_unknown_path_is_not_ignored_when_other_routes_exist(self):
        for action in ('{{withQuery("//host/save", .ListQuery)}}', '{{withQuery("/save", .ListQuery) + .More}}',
                       '{{queryURL(.URL, "name", value)}}', '{{safeURL(.Action)}}', '{{sprintf("/save", id)}}', '{{sprintf("/save/%s", id)}}',
                       '{{route(name, "project", id)}}', '{{route("admin.save") + suffix}}',
                       '//external/save', '{{if x}}/save{{else}}{{.Other}}{{end}}'):
            source = '<button hx-post="/save"></button><form data-write method="post" action="' + action + '">'
            result = self.scan(source, ['POST /save', 'NAMED POST /save admin.save'])
            self.assertNotEqual(result.returncode, 0, action)
            self.assertIn('未检查', result.stderr)

    def test_named_route_uses_registered_method_and_path(self):
        source = '<form data-write method="post" action="{{ route("admin.save", "project", id) }}">'
        routes = ['POST /save', 'NAMED POST /save admin.save']
        result = self.scan(source, routes)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        for rows in (['POST /save'], ['POST /save', 'NAMED GET /save admin.save'],
                     ['POST /other', 'NAMED POST /save admin.save']):
            self.assertNotEqual(self.scan(source, rows).returncode, 0, rows)

    def test_unknown_endpoint_fails(self):
        result = self.scan('<form hx-post="/api/missing">', ['POST /api/other'])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('/api/missing', result.stderr)

    def test_app_component_requires_registered_route(self):
        result = self.scan('<form hx-post="/api/site/user/ui/login">', ['POST /api/site/user/login'],
                           directory='internal/builder/extensions/userforms')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('POST /api/site/user/ui/login 没有注册', result.stderr)

    def test_failed_route_assembly_cannot_pass_with_partial_route_output(self):
        result = self.scan('<form hx-post="/admin/save">', ['POST /admin/save'], exit_code=1)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('真实路由装配失败', result.stderr)
        self.assertNotIn('对账通过', result.stdout)

    def test_no_route_or_no_write_is_not_reported_as_verified(self):
        result = self.scan('<form hx-post="/api/x">', [])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('未检查', result.stdout + result.stderr)
        result = self.scan('<form data-write-url="/api/x">', ['POST /api/x'])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('未验证', result.stderr)


if __name__ == '__main__':
    unittest.main()
