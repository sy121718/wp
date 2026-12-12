"""汇总定向 go test -json 事件流，只输出场景、耗时和明确允许的指标，不复制请求日志。"""
import argparse
import json
from pathlib import Path
import re
import sys


DIMENSIONS = ('space', 'hierarchy', 'consistency', 'content', 'balance')


def visual_summary(samples):
    coverage = {key: dict(measured=0, unchecked=[]) for key in DIMENSIONS}
    findings = []
    for name, sample in samples.items():
        if sample['count'] != len(sample['findings']):
            raise ValueError(f'{name} 视觉问题明细不完整')
        for dim, stats in coverage.items():
            if sample['coverage'][dim] > 0:
                stats['measured'] += 1
            else:
                stats['unchecked'].append(name)
        for issue in sample['findings']:
            findings.append(dict(page=sample['page'], width=sample['width'], theme=sample['theme'],
                                 screenshot=name, **issue))
    findings.sort(key=lambda f: (f['level'] != 'error', f['page'], f['rule'], f['width'], f['theme']))
    return dict(samples=len(samples), coverage=coverage, findings=findings)


def report(files, required):
    tests, packages, metrics = [], [], []
    samples = {}
    for path in files:
        running = set()
        sample_counts = {}
        results = []
        with path.open(encoding='utf-8') as stream:
            for line in stream:
                event = json.loads(line)
                action, package, test = event['Action'], event.get('Package'), event.get('Test')
                key = (package, test)
                if action in ('start', 'run'):
                    if not package or key in running or (action == 'run') != bool(test) or (test and (package, None) not in running):
                        raise ValueError(f'{path.name} 测试开始事件不匹配：{key}')
                    running.add(key)
                elif action in ('pass', 'skip', 'fail'):
                    if key not in running or (package, None) not in running:
                        raise ValueError(f'{path.name} 缺少匹配的开始事件：{key}')
                    running.remove(key)
                    row = dict(package=package, status=action, seconds=round(event.get('Elapsed', 0), 3))
                    if test:
                        if key in sample_counts:
                            row['visualSamples'] = sample_counts.pop(key)
                        results.append(dict(row, test=test))
                    else:
                        packages.append(row)
                elif action == 'output':
                    text = event.get('Output', '').strip()
                    visual = re.match(r'^\S+_test\.go:\d+: VISUAL-(SAMPLE|FINDING) (.+)$', text)
                    if visual and key in running and test:
                        data = json.loads(visual[2])
                        name = data['sample']
                        if visual[1] == 'SAMPLE':
                            if name in samples:
                                raise ValueError(f'{name} 视觉样本重复')
                            samples[name] = dict(data, findings=[])
                            sample_counts[key] = sample_counts.get(key, 0) + 1
                        else:
                            issue = data['finding']
                            if issue['category'] not in DIMENSIONS or issue['level'] not in ('review', 'error'):
                                raise ValueError(f'{name} 视觉问题分类无效')
                            samples[name]['findings'].append(issue)
                        continue
                    for label in ('EDITOR-RETENTION ', 'JOURNEY-COST ', 'LAYOUT-REVIEW ', 'LAYOUT-SWEEP ', 'BUILDER-SWEEP ', 'COMBO-SWEEP ', 'THEME-SWEEP '):
                        if label in text:
                            data = json.loads(text.split(label, 1)[1])
                            metrics.append(dict(test=test, metric=label.strip(), value=data))
                    match = re.search(r'(菜单页=\d+ 视口样本=\d+ 文字实测=\d+ 排版建议=\d+ 背景复核=\d+|resource batch=\d+ \{[A-Za-z0-9: -]+\})$', text)
                    if match:
                        metrics.append(dict(test=test, metric=match[1]))
        if not results or running:
            raise ValueError(f'{path.name} 没有执行测试或结果不完整：{len(running)} 个未结束')
        tests.extend(results)
    passed = {t['test'] for t in tests if t['status'] == 'pass'}
    missing = sorted(set(required) - passed)
    ok = not missing and bool(packages) and all(r['status'] == 'pass' for r in tests + packages)
    result = dict(ok=ok, missing=missing, packages=packages, metrics=metrics, tests=tests)
    if samples:
        result['visual'] = visual_summary(samples)
        if any(f['level'] == 'error' for f in result['visual']['findings']):
            result['ok'] = False
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('logs', type=Path, nargs='+')
    parser.add_argument('--require', nargs='+', default=[])
    args = parser.parse_args()
    try:
        result = report(args.logs, args.require)
    except (ValueError, OSError, KeyError) as err:
        result = dict(ok=False, error=str(err))
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0 if result['ok'] else 1


if __name__ == '__main__':
    sys.exit(main())
