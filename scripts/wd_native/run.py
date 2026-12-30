"""本地单写者流水线。下载可与渲染并行，技术检查通过后才暴露预览和主题包。"""

import argparse
import base64
import fcntl
import hashlib
import json
import logging
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from branding import render
from playwright.sync_api import sync_playwright
from report import report as write_report
from source_layout import ADAPTERS
from sources import read, save, settings, sha, supplement

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]
ORDER = ("furniture2", "keyboards")


WRITE_LOCK = threading.Lock()


def report(*args):
    with WRITE_LOCK:
        return write_report(*args)


def check_theme(work):
    theme = read(work / "theme.json")
    coverage = read(work / "catalog-report.json")
    counts = coverage["coverage"]
    groups = read(work / "catalog.json").get("groups", [])
    if (
        coverage["errors"]
        or counts["sourceProducts"] != len(theme["products"]) + len(groups)
        or counts["sourceVariations"] != counts["convertedSourceVariations"]
    ):
        raise ValueError("商品与规格来源未对齐")
    if theme["currency"] != "USD":
        raise ValueError("演示包应与测试币种 USD 一致")
    media = theme.pop("media")
    digest = {hashlib.sha256(base64.b64decode(m["base64"], validate=True)).hexdigest() for m in media}
    if sha(work / "branding/logo.png") not in digest:
        raise ValueError("新标志未随包导入")
    raw = json.dumps(theme, ensure_ascii=False).lower()
    for token in ("woodmart", "xtemos.com", "atelier-shop-chair", "栖木", "回弧休闲椅"):
        if token in raw:
            raise ValueError("旧主题标识残留 " + token)
    if "core.productlist" not in raw or "interaction" not in raw:
        raise ValueError("缺少原生列表或交互")
    read(work / "mapping.json")
    return {
        "products": len(theme["products"]),
        "pages": len(theme["pages"]),
        "templates": len(theme["templates"]),
        "variants": counts["outputVariants"],
        "warnings": len(coverage["warnings"]),
    }


def publish(work, output):
    site = work / "site"
    proof = read(work / "proof.json")
    stages = (
        "validateDocuments",
        "isolatedImport",
        "readback",
        "publishCompile",
        "offlineExport",
        "browser",
    )
    if (
        proof.get("status") != "passed"
        or proof.get("sha256") != sha(work / "theme.json")
        or not all(proof["stages"].get(s, {}).get("passed") for s in stages)
        or not proof["browser"].get("passed")
    ):
        raise ValueError("验收步骤未通过或验收输入已更新")
    if not (site / "index.html").is_file() or not (site / "products.html").is_file():
        raise ValueError("缺少验证证据或离线页面")
    pack = read(work / "theme.json")
    if len(list(site.glob("*.html"))) < len(pack["pages"]) + len(pack["products"]):
        raise ValueError("离线页面数量不足")
    for src in site.glob("*.html"):
        if "woodmart" in src.read_text().lower():
            raise ValueError("旧字标残留 " + src.name)
    for width in (390, 1440):
        checked = {r["file"] for r in proof["browser"]["overflow"] if r["width"] == width and r["passed"]}
        if checked != {f.name for f in site.glob("*.html")}:
            raise ValueError(f"{width} 像素浏览器漏检页面")
    directory = "sites/" + work.name + "-" + sha(work / "theme.json")[:12]
    dest = output / directory
    dest.parent.mkdir(exist_ok=True, parents=True)
    # 逐版本保留已验收目录，重跑失败不影响上一版。
    if dest.exists():
        directory += "-" + str(time.time_ns())
        dest = output / directory
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix=".staging-") as scratch:
        tmp = Path(scratch) / "files"
        shutil.copytree(site, tmp)
        for file in [
            "theme.json",
            "mapping.json",
            "proof.json",
            "home-390.jpg",
            "home-1440.jpg",
        ]:
            shutil.copy2(work / file, tmp / file)
        shutil.copytree(work / "branding", tmp / "branding")
        with zipfile.ZipFile(tmp / "theme.zip", "w", zipfile.ZIP_DEFLATED, compresslevel=4) as z:
            for file in [tmp / "theme.json", *sorted((tmp / "branding").glob("*"))]:
                z.write(file, file.relative_to(tmp))
        with zipfile.ZipFile(tmp / "theme.zip") as z:
            if z.testzip() is not None or z.read("theme.json") != (work / "theme.json").read_bytes():
                raise ValueError("交付包读回不一致")
        tmp.rename(dest)
    return directory


def execute(work, stage, attempt):
    log = work / f"{attempt}-{stage}.log"
    with log.open("wb") as out:
        result = subprocess.run(
            [sys.executable, str(HERE / (stage + ".py")), str(work)],
            cwd=REPO,
            stdout=out,
            check=False,
            stderr=subprocess.STDOUT,
            timeout=1200,
        )
    if result.returncode:
        text = log.read_text(errors="replace")
        if stage == "catalog" and (work / "catalog-report.json").exists():
            diagnostics = read(work / "catalog-report.json")
            messages = [
                *diagnostics.get("errors", []),
                *diagnostics.get("blockers", []),
            ]
            if messages:
                text = "\n".join(
                    " / ".join(str(item[k]) for k in ("origin", "id") if item.get(k))
                    + ": "
                    + str(item.get("message", item))
                    for item in messages
                )
        if stage == "verify" and (work / "proof.json").is_file():
            text = read(work / "proof.json").get("error", "未完成全部检查")
            if "browser" in text and (work / "browser.log").is_file():
                lines = (work / "browser.log").read_text().splitlines()
                problem = next(
                    (s for s in lines if s.startswith(("AssertionError:", "playwright."))),
                    None,
                )
                if problem:
                    text += " " + problem
        raise RuntimeError(f"{stage} 退出码 {result.returncode}，详见 {log.name}\n" + text.strip()[-500:])


def process(root, config, versions, slug, iteration):
    work = root / "work" / slug
    if slug not in ADAPTERS or not read(work / "raw.json").get("data"):
        raise ValueError(f"{slug} 结构待适配或未重新采集来源，请使用独立工作目录")
    state = work / "status.json"
    row = {"attempt": iteration}

    def progress(stage, **kwargs):
        row.update(kwargs, state=stage, at=time.time())
        save(state, row)
        print(time.strftime("%H:%M:%S"), slug, stage, row.get("error", ""), flush=True)
        report(root, config, versions)

    try:
        progress("branding")
        supplement(work)
        manifest = read(work / "media.json")
        for entry in manifest.values():
            if entry["kind"] != "skipped" and sha(Path(entry["file"])) != entry["sha256"]:
                raise ValueError("资源摘要错误，请重新获取 " + entry["url"])
        with sync_playwright() as engine:
            browser = engine.chromium.launch()
            try:
                render(work, browser.new_page())
            finally:
                browser.close()
        for stage in ("catalog", "convert"):
            progress(stage)
            execute(work, stage, iteration)
        progress("verify", **check_theme(work))
        (work / "proof.json").unlink(missing_ok=True)
        execute(work, "verify", iteration)
        progress("pack")
        directory = publish(work, Path(config["output"]))
        progress("passed", folder=directory)
    except Exception as e:
        logging.getLogger(__name__).exception("主题处理失败")
        progress("failed", step=row.get("state"), error=str(e)[-650:])


def locked(path):
    with path.open("a") as file:
        try:
            fcntl.flock(file, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return True
        return False


def run(config_path, requested, retry, force, workers):
    config, versions = settings(config_path)
    root = config_path.parent
    accepted = config.get("accepted", {})
    work = root / "work"
    selected = [
        k for k in dict.fromkeys([*ORDER, *versions]) if k in ADAPTERS and k in versions and k not in accepted
    ]
    if requested:
        invalid = set(requested) - set(selected)
        if invalid:
            raise ValueError("未知主题、受保护样本或结构待适配 " + str(sorted(invalid)))
        selected = list(dict.fromkeys(requested))
    report(root, config, versions)
    processed = set()
    attempted_download = set()
    downloader = None
    errors = []
    executor = ThreadPoolExecutor(max_workers=workers)
    running = {}
    try:
        while True:
            if downloader and downloader.poll() is not None:
                if downloader.returncode:
                    print("下载器返回", downloader.returncode, "逐站检查状态", flush=True)
                downloader = None
            for slug, future in list(running.items()):
                if future.done():
                    future.result()
                    if read(work / slug / "status.json")["state"] != "passed":
                        errors.append(slug)
                    del running[slug]
            pending, ready = [], []
            for slug in selected:
                if slug in processed:
                    continue
                folder = work / slug
                status = read(folder / "status.json") if (folder / "status.json").exists() else {}
                media = read(folder / "download.json") if (folder / "download.json").exists() else {}
                if (
                    status.get("state") == "passed"
                    and not force
                    and (Path(config["output"]) / status["folder"] / "index.html").exists()
                ):
                    continue
                if media.get("state") != "ready" or not (folder / "raw.json").is_file():
                    pending.append(slug)
                elif status.get("state") == "failed" and not (retry or force):
                    errors.append(slug)
                    processed.add(slug)
                else:
                    ready.append((slug, status.get("attempt", 0) + 1))
            busy = downloader is not None or locked(root / "download.lock")
            if pending and not busy:
                # 并行下载意外退出时重新接管，失败资源至多再试一次。
                resume = [slug for slug in pending if slug not in attempted_download]
                if resume:
                    attempted_download.update(resume)
                    downloader = subprocess.Popen(
                        [
                            sys.executable,
                            str(HERE / "sources.py"),
                            str(config_path),
                            *resume,
                        ],
                        cwd=REPO,
                    )
                    busy = True
                else:
                    errors.extend(pending)
                    processed.update(pending)
            for slug, attempt in ready[: workers - len(running)]:
                running[slug] = executor.submit(process, root, config, versions, slug, attempt)
                processed.add(slug)
            if not running and not (pending and busy):
                break
            report(root, config, versions)
            time.sleep(3)
    finally:
        executor.shutdown(wait=True)
        if downloader:
            code = downloader.wait()
            if code:
                print("下载进程失败", code, flush=True)
                errors.append("download")
        report(root, config, versions)
    print("本次处理结束，需处理", sorted(set(errors)), flush=True)
    return int(bool(errors))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="处理本地 WD 原生主题，已通过的主题默认跳过")
    parser.add_argument("config", type=Path)
    parser.add_argument("slugs", nargs="*")
    parser.add_argument("--retry", action="store_true", help="重新运行失败的转换")
    parser.add_argument("--force", action="store_true", help="重新转换已明确指定的主题，保留旧版产物")
    parser.add_argument("--workers", type=int, default=1, choices=(1, 2), help="最多同时验收两套")
    args = parser.parse_args()
    path = args.config.resolve()
    if args.force and not args.slugs:
        parser.error("--force 必须指定主题")
    with (path.parent / "batch.lock").open("a") as guard:
        fcntl.flock(guard, fcntl.LOCK_EX | fcntl.LOCK_NB)
        sys.exit(run(path, args.slugs, args.retry, args.force, args.workers))
