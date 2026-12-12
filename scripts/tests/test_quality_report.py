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

    def test_visual(self):
        sample = dict(page='/shop', width=375, theme='site', sample='shop.png', count=1,
                      coverage=dict(space=2, hierarchy=0, consistency=1, content=6, balance=1))
        for level in ('review', 'error', 'truncated'):
            with self.subTest(level), tempfile.TemporaryDirectory() as d:
                events = [dict(Action='start'), dict(Action='run', Test='TestDemo')]
                def emit(label, data):
                    events.append(dict(Action='output', Test='TestDemo',
                                       Output=f'demo_test.go:2: VISUAL-{label} {json.dumps(data)}'))
                emit('SAMPLE', sample)
                if level != 'truncated':
                    emit('FINDING', dict(sample='shop.png', finding=dict(category='space', rule='empty-card',
                          level=level, target='article[0]', detail='内容稀疏')))
                events.extend([dict(Action='pass', Test='TestDemo'), dict(Action='pass')])
                path = Path(d) / 'visual.jsonl'
                path.write_text(''.join(json.dumps(dict(Package='demo', **r)) + '\n' for r in events), encoding='utf-8')
                run = subprocess.run([sys.executable, str(SCRIPT), str(path)], capture_output=True, text=True, timeout=10)
                self.assertEqual(run.returncode, 0 if level == 'review' else 1, run.stderr)
                if level == 'review':
                    report = json.loads(run.stdout)
                    self.assertEqual(report['tests'][0]['visualSamples'], 1)
                    data = report['visual']
                    self.assertEqual(data['coverage']['hierarchy']['unchecked'], ['shop.png'])
                    self.assertEqual(data['coverage']['content']['measured'], 1)
                    self.assertEqual(data['findings'][0]['screenshot'], 'shop.png')


if __name__ == '__main__':
    unittest.main()
