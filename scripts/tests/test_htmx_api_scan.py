#!/usr/bin/env python3
"""用临时源码驱动真实门禁，覆盖模板、控件和编辑器。"""
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class HtmxAPITest(unittest.TestCase):
    def run_on(self, path, content, gate='check-htmx-api.sh'):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            script = root / 'scripts' / gate
            script.parent.mkdir()
            shutil.copy2(ROOT / 'scripts' / gate, script)
            for shared in ('internal/templates/src', 'internal/builder/extensions', 'pkg/view/ui/templates',
                           'pkg/view/ui/src', 'pkg/builder', 'pkg/view/ui/assets/js/ui',
                           'internal/templates/static/js/ui'):
                (root / shared).mkdir(parents=True, exist_ok=True)
            fixture = root / path
            fixture.parent.mkdir(parents=True, exist_ok=True)
            fixture.write_text(content, encoding='utf-8')
            return subprocess.run(['bash', str(script)], text=True, capture_output=True)

    def reject(self, path, content, gate='check-htmx-api.sh'):
        result = self.run_on(path, content, gate)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn(Path(path).name, result.stderr)

    def test_native_markup_and_comments(self):
        result = self.run_on('internal/templates/layout.html', '''
            {* <div hx-get="/old"> *} <!-- <script src="/htmx.js"></script> -->
            <div class="request-progress" data-request-progress hidden></div>
            <form method="post" action="/save" data-write data-write-target="result" data-write-swap="innerHTML"></form>''')
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_defensive_checks_are_not_requests(self):
        result = self.run_on('pkg/view/ui/src/control.ts', '''
            // htmx.process(body)
            if (/^(hx-|data-hx-)/i.test(attr.name)) return false;
            if (root.querySelector('[hx-swap-oob],[data-hx-swap-oob]')) return null;
            if (attr.startsWith("hx-")) throw Error();
            const bar = document.querySelector('[data-request-progress]');''')
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_template_roots_and_dynamic_attributes(self):
        for path, attr in [('internal/templates/page.html', 'hx-post'),
                           ('internal/builder/extensions/buy.html', 'HX-GET'),
                           ('pkg/view/ui/templates/part.html', ':hx-ext'),
                           ('pkg/builder/components/form.html', 'data-hx-trigger'),
                           ('internal/templates/page.html', 'data-hx-progress'),
                           ('pkg/builder/components/widget.html', 'hx-imaginary-extension')]:
            with self.subTest(attr=attr):
                self.reject(path, '<form{{if active}}' + attr + '="x"{{end}}></form>')

    def test_vendor_and_inline_scripts(self):
        self.reject('pkg/view/ui/assets/js/ui/htmx.min.js', '/* vendor */')
        self.reject('internal/templates/page.html', '<script src="https://cdn.example/htmx.org@4"></script>')
        self.reject('internal/templates/page.html', '<script>window.htmx.process(document)</script>')

    def test_control_calls_events_and_injected_attributes(self):
        for source in ('htmx.defineExtension("x", {});', 'window.htmx?.ajax("GET", "/x")',
                       'const api = window["htmx"];', 'import "htmx.org";',
                       'document.addEventListener("htmx:after:swap", update);',
                       'el.setAttribute("hx-get", "/x");', 'el.innerHTML = `<a hx-get="/x">`;'):
            with self.subTest(source=source):
                self.reject('pkg/builder/editor/src/control.ts', source)

    def test_application_script(self):
        self.reject('internal/templates/src/page.ts', 'htmx.onLoad(boot);')

    def test_generated_controls_have_no_exemption(self):
        self.reject('pkg/view/ui/assets/js/ui/request.js', 'window.htmx.process(document)',
                    'check-controls-no-htmx.sh')


if __name__ == '__main__':
    unittest.main()
