#!/usr/bin/env python3
"""在指定提交的隔离快照上记录可复核的 Chrome 原始样本。"""
import argparse
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
PACKAGE = Path("internal/module/workbench/inbound/http")


def collect(ref, output, samples):
    sha = subprocess.check_output(
        ["git", "rev-parse", "--verify", "--end-of-options", ref + "^{commit}"],
        cwd=ROOT, text=True).strip()
    print("采集", sha, flush=True)
    with tempfile.TemporaryDirectory() as tmp:
        src = Path(tmp) / "src"
        src.mkdir()
        with subprocess.Popen(["git", "archive", sha], cwd=ROOT, stdout=subprocess.PIPE) as archive:
            subprocess.run(["tar", "-x", "-C", src], stdin=archive.stdout, check=True)
        if archive.returncode:
            raise RuntimeError("快照导出失败")
        env = dict(os.environ, GOWORK="off", PERF_SAMPLES=str(samples),
                   PERF_DRIVER=str(HERE / "measure.cjs"), PERF_RESULT=str(output))
        with output.with_suffix(".log").open("w") as log:
            def run(*args):
                start = time.perf_counter()
                subprocess.run(args, cwd=src, env=env, stdout=log,
                               stderr=subprocess.STDOUT, check=True)
                return round((time.perf_counter() - start) * 1000, 2)

            # 首次检出先生成 go:embed 输入。所有样本复用 Go 缓存，编译计时不算入浏览器。
            build = ["go", "run", "./cmd/assetbuild"]
            types = ["go", "tool", "tsgo", "-p", "tsconfig.json", "--noEmit"]
            run(*build)
            run(*types)
            times = [{"typecheckMs": run(*types), "assetbuildMs": run(*build)}
                     for _ in range(samples)]
            run(*build, "-check")
            overlay = Path(tmp) / "overlay.json"
            overlay.write_text(json.dumps({"Replace": {
                str(src / PACKAGE / "browser_perf_test.go"): str(HERE / "fixture.go.tmpl")}}))
            run("go", "test", "-overlay=" + str(overlay), "./" + str(PACKAGE),
                "-run", "^TestBrowserPerf$", "-v", "-count=1")
        data = json.loads(output.read_text())
        data.update(commit=sha, builds=times)
        output.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
        return data


def medians(rows):
    return {k: round(statistics.median(r[k] for r in rows), 2)
            for k, v in rows[0].items() if isinstance(v, (int, float))}


def main():
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("commits", nargs="+", help="按顺序测量一个或多个提交")
    args.add_argument("--samples", type=int, default=3)
    args.add_argument("--out", type=Path, required=True, help="新目录，保存逐次数据与中位数")
    opt = args.parse_args()
    if opt.samples < 1:
        args.error("至少采集一个样本")
    folder = opt.out.resolve()
    folder.mkdir(parents=True)
    print("原始样本和日志", folder, flush=True)
    for i, ref in enumerate(opt.commits):
        data = collect(ref, folder / f"{i}.json", opt.samples)
        summary = {"commit": data["commit"], "browser": data["browser"],
                   "samples": opt.samples, "build": medians(data["builds"])}
        for name in ("list", "drawer", "canvas", "edit", "plain", "gallery"):
            for cache in ("cold", "warm"):
                rows = [r for r in data["rows"] if r["name"] == name and r["cache"] == cache]
                if len(rows) != opt.samples:
                    raise ValueError(f"{name} {cache} 样本不足")
                summary[name + "-" + cache] = medians(rows)
        text = json.dumps(summary, ensure_ascii=False, indent=2)
        (folder / f"{i}.summary.json").write_text(text + "\n")
        print(text, flush=True)


if __name__ == "__main__":
    main()
