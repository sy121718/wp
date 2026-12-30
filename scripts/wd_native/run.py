"""唯一通用 WD 本地队列：来源能力分析、无下载转换、显式隔离验证；不自动上线。"""

import argparse
import base64
import fcntl
import logging
import os
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import zipfile
from concurrent.futures import ThreadPoolExecutor
from copy import deepcopy
from pathlib import Path

from batch_plan import (
    PIPELINE,
    SCAN_FORMAT,
    WIDTHS,
    CacheFirstStore,
    StaleInputError,
    analyze_theme,
    code_fingerprint,
    compiler_inputs,
    configuration,
    digest,
    input_fingerprint,
    resource_snapshot,
    resources_current,
    stage_current,
)
from report import report as write_report
from sources import collect, read, save, sha, slide_refs

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]
WRITE_LOCK = threading.Lock()
REPORT_AT = {}
CODE_CHECK_LOCK = threading.Lock()
CODE_CHECK_RESULT = {"started": -1.0, "value": ""}


def checked_code_fingerprint():
    # 只能复用在本次请求之后开始的计算；先前结果不能掩盖刚发生的源码修改。
    requested = time.monotonic()
    with CODE_CHECK_LOCK:
        if CODE_CHECK_RESULT["started"] >= requested:
            return CODE_CHECK_RESULT["value"]
        started = time.monotonic()
        value = code_fingerprint()
        CODE_CHECK_RESULT.update(started=started, value=value)
        return value


def report(*args, force=False):
    with WRITE_LOCK:
        key = str(args[0])
        now = time.monotonic()
        if not force and now - REPORT_AT.get(key, -1) < 15:
            return None
        result = write_report(*args)
        REPORT_AT[key] = time.monotonic()
        return result


def check_theme(work, scope="full"):
    theme = read(work / "theme.json")
    mapping = read(work / "mapping.json")
    if scope == "full":
        coverage = read(work / "catalog-report.json")
        counts = coverage["coverage"]
        groups = read(work / "catalog.json").get("groups", [])
        if (
            coverage.get("errors")
            or coverage.get("blockers")
            or counts["sourceProducts"] != len(theme.get("products", [])) + len(groups)
            or counts["sourceVariations"] != counts["convertedSourceVariations"]
        ):
            raise ValueError("商品与规格来源未对齐，不能作为完整技术候选")
        omitted = [
            x
            for x in mapping.get("templateMappings", [])
            if x.get("status") in {"omitted", "blocked", "unsupported"}
        ]
        issues = [
            x
            for x in mapping.get("issues", [])
            if x.get("severity") == "error" or x.get("status") == "blocked"
        ]
        if omitted or issues:
            raise ValueError("活动来源模板或字段未完成映射：" + str((omitted + issues)[:5]))
    media = theme.get("media", [])
    urls = [m["url"] for m in media]
    if len(set(urls)) != len(urls):
        raise ValueError("媒体URL重复")
    for item in media:
        base64.b64decode(item["base64"], validate=True)
    return {
        "products": len(theme.get("products", [])),
        "pages": len(theme["pages"]),
        "templates": len(theme["templates"]),
        "media": len(media),
    }


def publish(work, output):
    """只导出完整技术验证的候选文件，结构及业务绑定资格不由技术检查授予。"""
    site, proof = work / "site", read(work / "proof.json")
    state = read(work / "status.json")
    stages = ("validateDocuments", "isolatedImport", "readback", "publishCompile", "offlineExport", "browser")
    if (
        state.get("pipeline") != PIPELINE
        or state.get("scope") != "full"
        or not state.get("codeSHA256")
        or proof.get("codeSHA256") != state.get("codeSHA256")
        or proof.get("status") != "passed"
        or proof.get("sha256") != sha(work / "theme.json")
        or proof.get("fingerprint") != state.get("fingerprint")
        or not all(proof["stages"].get(s, {}).get("passed") for s in stages)
        or not proof.get("browser", {}).get("passed")
    ):
        raise ValueError("本版完整技术验收未通过或输入指纹已更新")
    check_theme(work, "full")
    files = {p.name for p in site.glob("*.html")}
    if not {"index.html", "products.html"} <= files:
        raise ValueError("缺少离线页面")
    for width in WIDTHS:
        checked = {r["file"] for r in proof["browser"]["overflow"] if r["width"] == width and r["passed"]}
        if checked != files:
            raise ValueError(f"{width} 像素浏览器漏检页面")
    directory = f"sites/{work.name}-{state['fingerprint'][:16]}"
    dest = output / directory
    if not dest.resolve().is_relative_to(output.resolve()):
        raise ValueError("候选输出目录指向本轮输出之外")
    if dest.exists():
        if sha(dest / "theme.json") != sha(work / "theme.json") or any(
            not (dest / p.relative_to(site)).is_file() or sha(dest / p.relative_to(site)) != sha(p)
            for p in site.rglob("*")
            if p.is_file()
        ):
            raise ValueError("既有候选目录字节不同，禁止覆盖")
        return directory
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix=".candidate-") as scratch:
        temp = Path(scratch) / "result"
        shutil.copytree(site, temp)
        for file in ["theme.json", "mapping.json", "proof.json", "structure-proof.json", "analysis.json"]:
            if (work / file).is_file():
                shutil.copyfile(work / file, temp / file)
        for width in WIDTHS:
            for prefix in ("home", "full"):
                src = work / f"{prefix}-{width}.jpg"
                if src.is_file():
                    shutil.copyfile(src, temp / src.name)
        save(
            temp / "candidate-status.json",
            {
                "technicalState": "passed",
                "structurePassed": False,
                "bindingsPassed": False,
                "scope": "full",
                "fingerprint": state["fingerprint"],
                "notice": "技术候选；来源结构和真实业务绑定仍需独立审核，不代表完整还原验收",
            },
        )
        with zipfile.ZipFile(temp / "candidate.zip", "w", zipfile.ZIP_DEFLATED, compresslevel=4) as archive:
            archive.write(work / "theme.json", "theme.json")
            archive.write(temp / "candidate-status.json", "candidate-status.json")
        with zipfile.ZipFile(temp / "candidate.zip") as archive:
            if (
                archive.testzip() is not None
                or archive.read("theme.json") != (work / "theme.json").read_bytes()
            ):
                raise ValueError("候选包读回不一致")
        temp.rename(dest)
    return directory


def execute(work, stage, attempt):
    state = read(work / "status.json") if (work / "status.json").is_file() else {}
    stamp = state.get("fingerprint", "manual")[:12]
    log = work / f"{stamp}-{attempt}-{stage}.log"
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
        diagnostics = work / ("catalog-report.json" if stage == "catalog" else "proof.json")
        if diagnostics.is_file():
            details = read(diagnostics)
            messages = [*details.get("errors", []), *details.get("blockers", [])]
            if messages:
                text = "\n".join(
                    " / ".join(str(x.get(k, "")) for k in ("origin", "id", "sourceField"))
                    + ": "
                    + str(x.get("message", x.get("reason", x)))
                    for x in messages
                )
            elif details.get("error"):
                text = details["error"]
        raise RuntimeError(f"{stage} 退出码 {result.returncode}，详见 {log.name}\n" + text.strip()[-1200:])


def prepare(work, config, version, store, scope):
    from branding import render
    from playwright.sync_api import sync_playwright

    with ThreadPoolExecutor(max_workers=2) as pool:
        result = collect(work, config, work.name, version, store, pool)
    save(
        work / "download.json",
        {
            **result,
            "state": "ready",
            "network": "authorized-missing-only" if store.allow_fetch else "disabled",
        },
    )
    raw, manifest = read(work / "raw.json"), read(work / "media.json")
    for key, url in slide_refs(raw["records"]):
        if key in manifest:
            continue
        item = store.fetch(url)
        if item.get("error"):
            raise ValueError(f"来源轮播资源 {key}: {item['error']}")
        manifest[key] = item
        raw["files"][key] = item["file"]
    for key, item in manifest.items():
        if item.get("kind") == "font":
            raw["files"][key] = item["file"]
    raw["conversionScope"] = scope
    fonts = work / "fonts"
    fonts.mkdir(exist_ok=True)
    inputs = Path(config["fonts"])
    records = read(fonts / "fonts.json") if (fonts / "fonts.json").is_file() else []
    for file in sorted(inputs.rglob("*")):
        if not file.is_file() or file.suffix.lower() not in {
            ".woff",
            ".woff2",
            ".ttf",
            ".otf",
            ".txt",
            ".css",
        }:
            continue
        target = fonts / file.relative_to(inputs)
        target.parent.mkdir(parents=True, exist_ok=True)
        if not target.is_file():
            shutil.copyfile(file, target)
        elif sha(target) != sha(file):
            raise ValueError("本站字体缓存与输入同名但字节不同：" + str(file.name))
    if (inputs / "fonts.json").is_file():
        for record in read(inputs / "fonts.json"):
            if record not in records:
                records.append(record)
    save(fonts / "fonts.json", records)
    raw["fontDirectory"] = str(fonts.resolve())
    raw["fontDownloadAllowed"] = False
    save(work / "raw.json", raw)
    save(work / "media.json", manifest)
    with sync_playwright() as engine:
        browser = engine.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
        try:
            page = browser.new_page()
            page.route("**/*", lambda route: route.abort())
            render(work, page, config.get("brands"))
        finally:
            browser.close()
    from fetch_fonts import resolve_fonts

    analysis = read(work / "analysis.json")
    requirements = analysis.get("requirements", {}).get("fonts", [])
    from urllib.parse import urlsplit

    for req in requirements:
        for asset in req.get("assets", []):
            if Path(urlsplit(asset["url"]).path).suffix.lower() not in {".woff", ".woff2", ".ttf", ".otf"}:
                raise ValueError("来源字体URL不是静态字体：" + asset["url"])
    resolved, evidence = resolve_fonts(
        requirements, fonts, [Path(config["_themeRoot"])], download=store.allow_fetch, files=raw["files"]
    )
    save(work / "font-evidence.json", {"faces": resolved, "requirements": requirements, "evidence": evidence})
    snapshot = resource_snapshot(work, analysis)
    save(work / "resources.json", snapshot)
    return [
        "source.json",
        "raw.json",
        "media.json",
        "resources.json",
        "font-evidence.json",
        *[str(p.relative_to(work)) for p in (work / "branding").glob("*")],
    ]


def validate_candidate(work):
    from verify import validate_layout

    return validate_layout(work)


def process(root, config, versions, theme, analysis, code_sha, phase, scope, store, retry=False, force=False):
    slug = theme["slug"]
    work = root / "work" / slug
    if not work.resolve().is_relative_to(root.resolve()) or any(
        not (work / name).resolve().is_relative_to(root.resolve()) for name in ("site", ".verify", "branding")
    ):
        raise ValueError("工作目录含指向本轮根目录外的链接，禁止覆盖历史产物")
    work.mkdir(parents=True, exist_ok=True)
    source_input = input_fingerprint(theme, config, code_sha)
    source_fingerprint = digest({"input": source_input, "scope": scope})
    previous = read(work / "status.json") if (work / "status.json").is_file() else {}
    current = previous.get("pipeline") == PIPELINE and previous.get("sourceFingerprint") == source_fingerprint
    original = deepcopy(previous)
    if previous and (not current or force):
        history = work / "history" / (previous.get("fingerprint", "unknown") + "-" + str(time.time_ns()))
        save(history / "status.json", previous)
        for filename in ("analysis.json", "mapping.json", "proof.json", "structure-proof.json"):
            if (work / filename).is_file():
                shutil.copyfile(work / filename, history / filename)
    row = previous if current and not force else {"stages": {}}
    row.update(
        pipeline=PIPELINE,
        slug=slug,
        scope=scope,
        sourceVersion=config["sourceVersion"],
        sourceInputSHA256=source_input,
        sourceFingerprint=source_fingerprint,
        codeSHA256=code_sha,
        structureState="pending-review",
        bindingsState="pending",
        structurePassed=False,
        bindingsPassed=False,
        analysis=analysis.get("coverage", {}),
        acquirePolicy="cache-first-fetch-missing" if store.allow_fetch else "cache-only",
    )
    if not current or force:
        row.update(inputSHA256=source_input, fingerprint=source_fingerprint)
    row.pop("error", None)
    row.pop("folder", None)

    def progress(state, **kwargs):
        row.update(kwargs, state=state, at=time.time())
        save(work / "status.json", row)
        print(time.strftime("%H:%M:%S"), slug, state, row.get("error", ""), flush=True)
        report(root, config, versions)

    dependencies = {
        "analysis": [],
        "prepare": ["analysis"],
        "catalog": ["prepare"],
        "convert": ["catalog"],
        "validateCandidate": ["convert"],
        "verify": ["convert"],
        "structure": ["verify"],
    }

    def check_inputs(resources=False):
        observed_code = checked_code_fingerprint()
        if observed_code != code_sha:
            row["observedCodeSHA256"] = observed_code
            raise StaleInputError("阶段执行期间源码内容指纹已变化，请重试当前版本")
        if config.get("data"):
            for field, expected in theme.get("sourceHashes", {}).items():
                path = (
                    Path(config["_themeRoot"]) / field.removeprefix("@theme/")
                    if field.startswith("@theme/")
                    else Path(config["data"]) / field
                )
                if not path.is_file() or sha(path) != expected:
                    raise StaleInputError("阶段执行期间来源文件已变化：" + field)
            for key, name in (
                ("_registrySHA256", "inc/configs/versions.php"),
                ("_themeStyleSHA256", "style.css"),
            ):
                if sha(Path(config["_themeRoot"]) / name) != config[key]:
                    raise StaleInputError("阶段执行期间来源注册或主题版本已变化：" + name)
        if resources and not resources_current(work):
            raise StaleInputError("阶段执行期间本站实际引用的媒体/字体内容已变化，请重试")

    def stage(name, fn):
        stage_fingerprint = digest(
            {
                "input": source_fingerprint if name in {"analysis", "prepare"} else row["fingerprint"],
                "stage": name,
                "dependencies": {
                    key: row["stages"].get(key, {}).get("outputs") for key in dependencies[name]
                },
            }
        )
        prior = row["stages"].get(name, {})
        if (
            not force
            and stage_current(prior, stage_fingerprint, work)
            and (name != "prepare" or resources_current(work))
        ):
            return
        if (
            current
            and prior.get("status") == "failed"
            and not (retry or force or (name == "prepare" and store.allow_fetch))
        ):
            raise RuntimeError(f"{name} 先前失败，检查诊断后加 --retry 重试该阶段")
        attempt = prior.get("attempt", 0) + 1
        row["stages"][name] = {"status": "running", "attempt": attempt, "fingerprint": stage_fingerprint}
        progress(name, technicalState="running")
        try:
            files = fn(attempt)
            if name == "prepare":
                snapshot = read(work / "resources.json")
                effective = digest({"source": source_input, "resources": snapshot["sha256"]})
                row.update(
                    resourcesSHA256=snapshot["sha256"],
                    inputSHA256=effective,
                    fingerprint=digest({"input": effective, "scope": scope}),
                )
                if original and original.get("fingerprint") != row["fingerprint"] and current:
                    history = work / "history" / (original["fingerprint"] + "-" + str(time.time_ns()))
                    save(history / "status.json", original)
                    for filename in ("proof.json", "mapping.json", "structure-proof.json"):
                        if (work / filename).is_file():
                            shutil.copyfile(work / filename, history / filename)
            check_inputs(resources=name != "analysis")
            row["stages"][name].update(status="passed", outputs={name: sha(work / name) for name in files})
            progress(name)
        except Exception as error:
            changed_error = None
            try:
                check_inputs(resources=name not in {"analysis", "prepare"})
            except StaleInputError as changed:
                changed_error = StaleInputError(str(changed) + "; 原阶段错误：" + str(error))
            failure = changed_error or error
            row["stages"][name].update(
                status="stale" if isinstance(failure, StaleInputError) else "failed", error=str(failure)
            )
            if changed_error is not None:
                raise changed_error from error
            raise

    try:
        stage("analysis", lambda _: (save(work / "analysis.json", analysis), ["analysis.json"])[1])
        blockers = analysis["blockers"] if scope == "full" else analysis["structureBlockers"]
        if blockers and phase != "fetch-missing":
            progress(
                "blocked",
                technicalState="blocked",
                blockers=blockers,
                error="; ".join(x.get("reason", str(x)) for x in blockers[:8]),
            )
            return
        if phase == "analyze":
            progress("candidate", technicalState="not-run", blockers=[])
            return
        stage("prepare", lambda _: prepare(work, config, versions[slug], store, scope))
        if phase == "fetch-missing":
            progress("resources-ready", technicalState="not-run", blockers=blockers)
            return
        if scope == "full":
            stage(
                "catalog", lambda n: (execute(work, "catalog", n), ["catalog.json", "catalog-report.json"])[1]
            )
        else:
            # 布局候选仍使用真实商品来源供布局映射，失败不得伪造空商品继续。
            stage(
                "catalog", lambda n: (execute(work, "catalog", n), ["catalog.json", "catalog-report.json"])[1]
            )

        def conversion(n):
            execute(work, "convert", n)
            summary = check_theme(work, scope)
            row.update(summary)
            if scope == "structure":
                (work / "theme.json").replace(work / "layout-candidate.json")
                return ["layout-candidate.json", "mapping.json"]
            return ["theme.json", "mapping.json"]

        stage("convert", conversion)
        check_inputs(resources=True)
        if scope == "structure":
            stage("validateCandidate", lambda _: validate_candidate(work))
            row["documentValidationState"] = "passed"
        if scope == "structure" or phase == "convert":
            progress(
                "converted",
                technicalState="not-run",
                catalogState="incomplete" if scope == "structure" else "converted",
                templateState="incomplete" if scope == "structure" else "pending-verification",
                businessState="incomplete",
            )
            return
        stage(
            "verify",
            lambda n: (
                execute(work, "verify", n),
                [
                    "proof.json",
                    ".verify/browser.json",
                    *[str(p.relative_to(work)) for p in (work / "site").rglob("*") if p.is_file()],
                ],
            )[1],
        )
        stage("structure", lambda n: (execute(work, "structure_proof", n), ["structure-proof.json"])[1])
        check_inputs(resources=True)
        progress("pack", technicalState="passed")
        directory = publish(work, Path(config["output"]))
        progress("passed", technicalState="passed", folder=directory)
    except Exception as error:
        logging.getLogger(__name__).exception("主题处理失败 %s", slug)
        outcome = "stale" if isinstance(error, StaleInputError) else "failed"
        progress(outcome, technicalState=outcome, step=row.get("state"), error=str(error)[-1800:])


def run(
    config_path,
    requested=(),
    retry=False,
    force=False,
    workers=1,
    phase="convert",
    scope="full",
    fetch_missing=False,
):
    from capabilities import assess_component
    from source_scan import scan_sources

    config, versions = configuration(config_path)
    root = config_path.resolve().parent
    if force and not requested:
        raise ValueError("--force 必须明确指定主题")
    if set(requested) - versions.keys():
        raise ValueError("版本表未包含主题 " + str(sorted(set(requested) - versions.keys())))
    print("扫描当前来源", len(versions), "套，未下载媒体或连接数据库", flush=True)
    scan = scan_sources(Path(config["data"]), versions)
    if scan.get("format") != SCAN_FORMAT or scan.get("sourceVersion") != config["sourceVersion"]:
        raise ValueError("来源扫描格式/版本与新配置不符")
    themes = {x["slug"]: x for x in scan["themes"]}
    if themes.keys() != versions.keys():
        raise ValueError("来源扫描未完整覆盖版本表")
    save(root / "source-scan.json", scan)
    store = CacheFirstStore(
        config.get("cacheRoots", []), Path(config["cache"]), fetch_missing or phase == "fetch-missing"
    )
    config["_seedSHA256"] = sha(Path(config["seed"]))
    code_sha = code_fingerprint()
    analyses = {}
    for slug, theme in themes.items():
        try:
            analyses[slug] = analyze_theme(theme, assess_component)
        except Exception as error:
            logging.getLogger(__name__).exception("来源能力分析失败 %s", slug)
            issue = {
                "severity": "error",
                "source": slug,
                "field": "capability-analysis",
                "reason": str(error),
            }
            analyses[slug] = {
                "slug": slug,
                "sourceHashes": theme.get("sourceHashes", {}),
                "documents": theme.get("documents", []),
                "blockers": [issue],
                "structureBlockers": [issue],
                "partial": [],
                "coverage": {},
                "candidate": False,
            }
    plan = {
        "pipeline": PIPELINE,
        "sourceVersion": config["sourceVersion"],
        "codeSHA256": code_sha,
        "compilerInputs": compiler_inputs(),
        "themes": [
            {
                "slug": slug,
                "inputSHA256": input_fingerprint(themes[slug], config, code_sha),
                "candidate": a["candidate"],
                "structureCandidate": not a["structureBlockers"],
                "coverage": a["coverage"],
                "blockers": a["blockers"],
                "partial": a["partial"],
            }
            for slug, a in analyses.items()
        ],
    }
    save(root / "plan.json", plan)
    selected = list(dict.fromkeys(requested or versions))
    report(root, config, versions)
    failed = []
    with ThreadPoolExecutor(max_workers=workers) as pool:
        futures = {
            pool.submit(
                process,
                root,
                config,
                versions,
                themes[slug],
                analyses[slug],
                code_sha,
                phase,
                scope,
                store,
                retry,
                force,
            ): slug
            for slug in selected
        }
        for future, slug in futures.items():
            try:
                future.result()
            except Exception as error:
                logging.getLogger(__name__).exception("主题队列边界失败 %s", slug)
                save(
                    root / "failures" / (slug + ".json"),
                    {
                        "state": "failed",
                        "technicalState": "failed",
                        "error": str(error),
                        "codeSHA256": code_sha,
                        "at": time.time(),
                    },
                )
                failed.append(slug)
            path = root / "work" / slug / "status.json"
            if (
                path.is_file()
                and path.resolve().is_relative_to(root)
                and read(path).get("state") in {"failed", "stale"}
            ):
                failed.append(slug)
    report(root, config, versions, force=True)
    failed = sorted(set(failed))
    print(f"本次{len(selected)}站：失败{len(failed)}；阻断、技术、结构与绑定状态见独立看板", flush=True)
    return int(bool(failed))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("config", type=Path)
    parser.add_argument("slugs", nargs="*")
    parser.add_argument(
        "--phase", choices=("analyze", "fetch-missing", "convert", "verify"), default="convert"
    )
    parser.add_argument(
        "--fetch-missing", action="store_true", help="只在缓存缺失时按来源白名单获取图片/字体；不执行源代码"
    )
    parser.add_argument("--scope", choices=("full", "structure"), default="full")
    parser.add_argument("--retry", action="store_true")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--workers", type=int, choices=(1, 2, 4), default=1)
    args = parser.parse_args()
    path = args.config.resolve()
    configuration(path)
    with (path.parent / "batch.lock").open("a") as guard:
        fcntl.flock(guard, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return run(
            path, args.slugs, args.retry, args.force, args.workers, args.phase, args.scope, args.fetch_missing
        )


if __name__ == "__main__":
    sys.exit(main())
