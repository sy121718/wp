"""验证定向门禁不会因缺项、截断或仅有包级通过而误绿。"""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / 'quality-report.py'


class QualityReportTest(unittest.TestCase):
    def test_gate(self):
        events = [dict(Action='start'), dict(Action='run', Test='TestDemo'),
                  dict(Action='output', Test='TestDemo', Output='private fixture information'),
                  dict(Action='pass', Test='TestDemo'), dict(Action='pass')]
        for name, rows, expected in [
            ('完整', events, True), ('空跑', [], False), ('只有包', events[-1:], False),
            ('中断', events[:-1], False), ('只有结束事件', events[-2:], False),
            ('包未开始', events[1:], False), ('用例未开始', events[:1] + events[2:], False),
            ('重复结束', events + events[-1:], False), ('少一个场景', events[:1] + events[-1:], False),
            ('跳过', events[:3] + [dict(Action='skip', Test='TestDemo'), events[-1]], False),
            ('失败', events[:3] + [dict(Action='fail', Test='TestDemo'), events[-1]], False),
        ]:
            with self.subTest(name), tempfile.TemporaryDirectory() as d:
                path = Path(d) / 'suite.jsonl'
                path.write_text(''.join(json.dumps(dict(Package='demo', **r)) + '\n' for r in rows), encoding='utf-8')
                run = subprocess.run([sys.executable, str(SCRIPT), str(path), '--require', 'TestDemo'],
                                     capture_output=True, text=True, timeout=10)
                self.assertEqual(run.returncode, 0 if expected else 1, run.stderr)
                self.assertEqual(json.loads(run.stdout)['ok'], expected)
                self.assertNotIn('private fixture information', run.stdout)


if __name__ == '__main__':
    unittest.main()
