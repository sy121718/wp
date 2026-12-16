"""对三个确定的业务变异做反向验收。只覆盖本次 go test 的编译输入，不写工作区。"""
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
CASES = [
    ('pkg/builder/components/tabs/tabs.go', 'if 1.05/bg >= 4.5', 'if 1.05/bg >= 3',
     './pkg/builder/components/tabs', 'TestSegmentedContrast', '普通文字至少 4.5'),
    ('internal/module/inventory/service/inventory_stock_reserve.go',
     'remaining := row.ReservedQuantity + delta', 'remaining := row.ReservedQuantity',
     './public/test/inventory/feature', 'TestReservationSequence', '返回行与独立账本不符'),
    ('internal/module/purchase/service/purchase_receipt.go', 'Idempotent: idempotent, CostUpdated: true',
     'Idempotent: false, CostUpdated: true', './public/test/purchase/feature',
     'TestReceiptReplaySequence', '幂等回执不符'),
]


def run(package, test, overlay=None):
    cmd = ['go', 'test', '-count=1', '-timeout=2m', '-json', '-run', '^' + test + '$']
    if overlay:
        cmd.append('-overlay=' + str(overlay))
    result = subprocess.run(cmd + [package], cwd=ROOT, capture_output=True, text=True,
                            env={**os.environ, 'GOWP_REQUIRE_PG': '1'}, timeout=180)
    events = [json.loads(line) for line in result.stdout.splitlines()]
    target = [e for e in events if e.get('Test') == test]
    if not target:
        raise RuntimeError(f'{test} 未执行：{result.stderr[-500:]}')
    return result.returncode, target[-1]['Action'], ''.join(e.get('Output', '') for e in target)


def main():
    for source, old, new, package, test, reason in CASES:
        path = ROOT / source
        text = path.read_text(encoding='utf-8')
        if text.count(old) != 1:
            raise RuntimeError(f'{source} 变异点已变化，需重新核对')
        status, action, output = run(package, test)
        if status or action != 'pass':
            raise RuntimeError(f'{test} 原版未通过：{output[-500:]}')
        with tempfile.TemporaryDirectory() as folder:
            mutant = Path(folder) / path.name
            mutant.write_text(text.replace(old, new), encoding='utf-8')
            overlay = Path(folder) / 'overlay.json'
            overlay.write_text(json.dumps({'Replace': {str(path): str(mutant)}}), encoding='utf-8')
            status, action, output = run(package, test, overlay)
        if status != 1 or action != 'fail' or reason not in output:
            raise RuntimeError(f'{test} 未按指定判据捕获变异：{output[-500:]}')
        print(test, next(line.strip() for line in output.splitlines() if reason in line))


if __name__ == '__main__':
    main()
