"""验收单个原生主题：隔离安装 → 实体回读 → 发布编译 → 离线浏览器。"""

import base64
import fcntl
import hashlib
import json
import logging
import os
import re
import shutil
import subprocess
import sys
import time
from copy import deepcopy
from decimal import Decimal
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.parse import urlsplit

from batch_plan import PIPELINE, WIDTHS, StaleInputError, code_fingerprint

ROOT = Path(__file__).resolve().parents[2]
TOOLS = Path(__file__).resolve().parent


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2))


def nodes(doc):
    def walk(items):
        for n in items:
            yield n
            yield from walk(n.get("children") or [])

    return list(walk(doc.get("root") or []))


def run(cmd, work, name, env=None, cwd=ROOT):
    log = work / (name + ".log")
    with log.open("w") as out:
        result = subprocess.run(cmd, cwd=cwd, env=env, stdout=out, check=False, stderr=subprocess.STDOUT)
    if result.returncode:
        raise RuntimeError(f"{name} 失败，退出码 {result.returncode}；详见 {log.name}")
    return log


def run_browser(work, env):
    # Chrome 的 SingletonSocket 有系统路径长度上限，浏览器临时文件不能嵌套在主题工作目录中。
    with TemporaryDirectory(prefix="wdc-", dir="/tmp") as scratch:
        return run(
            [sys.executable, str(TOOLS / "verify_browser.py"), str(work)],
            work,
            "browser",
            dict(env, WD_NATIVE_VERIFY_CHILD="1", TMPDIR=scratch),
        )


def validation_binary(work):
    """同一编译输入只构建一次无数据库文档校验器，兄弟worker共享锁和只读二进制。"""
    from sources import sha

    stamp = code_fingerprint()
    tools = work.parents[1] / "tools"
    tools.mkdir(parents=True, exist_ok=True)
    cache = tools / stamp
    with (tools / ".validation-build.lock").open("a") as guard:
        fcntl.flock(guard, fcntl.LOCK_EX)
        executable = cache / "validation.test"
        metadata = cache / "validation.json"
        if executable.is_file() and metadata.is_file():
            info = json.loads(metadata.read_text())
            if info.get("codeSHA256") == stamp and info.get("sha256") == sha(executable):
                return executable, info
        cache.mkdir(exist_ok=True)
        overlay = cache / "overlay.json"
        save(
            overlay,
            {
                "Replace": {
                    str(ROOT / "internal/module/project/service/temp_wd_native_test.go"): str(
                        TOOLS / "validation.gotxt"
                    )
                }
            },
        )
        temporary = cache / "validation.part"
        run(
            [
                "go",
                "test",
                "-c",
                "-overlay=" + str(overlay),
                "-o",
                str(temporary),
                "./internal/module/project/service",
            ],
            work,
            "build-layout-validator",
        )
        if code_fingerprint() != stamp:
            temporary.unlink(missing_ok=True)
            raise StaleInputError("构建文档校验器期间代码变化，工具缓存未授予通过")
        temporary.replace(executable)
        info = {"codeSHA256": stamp, "sha256": sha(executable)}
        save(metadata, info)
        return executable, info


def validate_layout(work):
    from sources import sha

    state = json.loads((work / "status.json").read_text())
    if state.get("pipeline") != PIPELINE or state.get("scope") != "structure":
        raise ValueError("布局文档校验只接受本轮structure候选，不改历史目录")
    candidate = work / "layout-candidate.json"
    before = sha(candidate)
    report = {
        "passed": False,
        "status": "running",
        "input": "layout-candidate.json",
        "sha256": before,
        "scope": "documents-only",
        "technicalPassed": False,
        "structurePassed": False,
        "bindingsPassed": False,
    }
    save(work / "layout-validation.json", report)
    try:
        executable, info = validation_binary(work)
        log = run(
            [str(executable), "-test.run=^TestWDNativePackage$", "-test.v"],
            work,
            state["fingerprint"][:12] + "-layout-validation",
            dict(os.environ, WD_NATIVE_WORK=str(work), WD_NATIVE_PACKAGE="layout-candidate.json"),
        )
        if "--- PASS: TestWDNativePackage" not in log.read_text():
            raise RuntimeError("布局原生文档校验未实际执行通过")
        if before != sha(candidate) or info["codeSHA256"] != code_fingerprint():
            raise StaleInputError("布局文档校验期间输入或源码变化")
        report.update(
            passed=True,
            status="passed",
            codeSHA256=info["codeSHA256"],
            validatorSHA256=info["sha256"],
            log=log.name,
        )
    except Exception as error:
        report.update(status="stale" if isinstance(error, StaleInputError) else "failed", error=str(error))
        raise
    finally:
        save(work / "layout-validation.json", report)
    return ["layout-validation.json"]


def valid_license_name(name):
    return (
        Path(name).name == name
        and re.fullmatch(r"(?:[a-z0-9-]+-OFL\.txt|font-[a-f0-9]{20}-LICENSE\.txt)", name) is not None
    )


def binaries(work):
    with (work.parent / ".build.lock").open("a") as build_lock:
        fcntl.flock(build_lock, fcntl.LOCK_EX)
        return _binaries_unlocked(work)


def _binaries_unlocked(work):
    # 二进制只在输入工作目录保存；同批兄弟目录通过硬链接复用同版构建。
    # 按内容而非mtime判定构建版本；同版产物只在本轮兄弟目录复用。
    stamp = code_fingerprint()
    dest = work / ".verify"
    for other in sorted(work.parent.glob("*/.verify/build-stamp")):
        if other.parent == dest or other.read_text() != stamp:
            continue
        if all((other.parent / f).exists() for f in ["import.test", "validation.test", "compiler"]):
            for f in ["import.test", "validation.test", "compiler"]:
                (dest / f).unlink(missing_ok=True)
                os.link(other.parent / f, dest / f)
            (dest / "build-stamp").write_text(stamp)
            return
    if (
        (dest / "build-stamp").exists()
        and (dest / "build-stamp").read_text() == stamp
        and all((dest / f).exists() for f in ["import.test", "validation.test", "compiler"])
    ):
        return
    for filename in ["import.test", "validation.test", "compiler"]:
        (dest / filename).unlink(missing_ok=True)
    executable, _ = validation_binary(work)
    os.link(executable, dest / "validation.test")
    for name, package, overlay_target, src in [
        (
            "import",
            "./public/test/product/feature",
            "public/test/product/feature/temp_wd_native_test.go",
            "import.gotxt",
        ),
    ]:
        overlay = dest / (name + "-overlay.json")
        save(overlay, {"Replace": {str(ROOT / overlay_target): str(TOOLS / src)}})
        run(
            ["go", "test", "-c", "-overlay=" + str(overlay), "-o", str(dest / (name + ".test")), package],
            work,
            "build-" + name,
        )
    run(["go", "build", "-o", str(dest / "compiler"), str(TOOLS / "compile.go")], work, "build-compiler")
    (dest / "build-stamp").write_text(stamp)


def compare_catalog(pack, actual):
    assert actual["currency"] == pack["currency"], "币种回读不符"
    expected = {p["slug"]: p for p in pack["products"]}
    observed = {p["slug"]: p for p in actual["products"]}
    assert expected.keys() == observed.keys(), "商品slug回读不符"
    for slug, p in expected.items():
        a = observed[slug]
        for key in ["name", "sku", "attributeKeys", "images", "imageAlts", "defaultImage"]:
            observed_value = a[key]
            if key == "images":
                observed_value = [v.removeprefix("https://media.example.test") for v in observed_value]
            if key == "defaultImage":
                observed_value = observed_value.removeprefix("https://media.example.test")
            assert observed_value == p[key], f"{slug} 商品字段回读变化: {key}"
        assert Decimal(str(a["defaultPrice"])) == Decimal(str(p["defaultPrice"])), f"{slug} 默认价格变化"
        variants = {v["skuCode"]: v for v in a["variants"]}
        assert len(variants) == len(p["variants"]), f"{slug} 规格数变化"
        for v in p["variants"]:
            av = variants[v["skuCode"]]
            assert av["optionValues"] == v["optionValues"], f"{slug} 规格选项变化"
            assert av["enabled"] == v["enabled"], f"{slug} 规格状态变化"
            assert av.get("stockLimit") == v.get("stockLimit"), f"{slug} {v['skuCode']} 规格可售上限变化"
            assert Decimal(str(av["price"])) == Decimal(str(v["price"])), f"{slug} 规格金额变化"
    attrs = {a["key"]: a for a in actual["attributes"]}
    assert attrs.keys() == {a["key"] for a in pack["attributes"]}, "属性回读不符"
    for attr in pack["attributes"]:
        a = attrs[attr["key"]]
        assert a["name"] == attr["name"] and a["isVariation"] == attr["isVariation"], "属性定义变化"
        assert {(v["key"], v["label"]) for v in a["values"]} == {
            (v["key"], v["label"]) for v in attr["values"]
        }, "属性值变化"


def prepare(work, pack):
    mid = work / ".verify"
    docs = mid / "documents"
    docs.mkdir(exist_ok=True)
    (mid / "compiled").mkdir(exist_ok=True)
    installed = json.loads((mid / "installed.json").read_text())
    pages = {p["key"]: p for p in pack["pages"]}
    templates = {p["key"]: p for p in pack["templates"]}
    assert {"home", "products"} <= pages.keys(), "缺少首页或商品列表"
    assert {"header", "product-detail"} <= templates.keys(), "缺少必要模板"
    footer_keys = {k for k, v in templates.items() if v.get("entityType") == "footer" or k == "footer"}
    if footer_keys or "footerTemplateId" in pack["settings"]:
        assert footer_keys == {"footer"} and pack["settings"].get("footerTemplateId") == "footer", (
            "页脚模板与主题设置不一致"
        )
        assert templates["footer"].get("entityType") == "footer", "页脚模板类型错误"
    assert len(installed["pages"]) == len(pages) and len(installed["templates"]) == len(templates), (
        "安装数量不符"
    )
    reopened = {}
    for prefix, records in [("page", pages), ("template", templates)]:
        for key, record in records.items():
            d = json.loads((mid / "reopened" / f"{prefix}-{key}.json").read_text())
            original = nodes(record["draftDocument"])
            read = nodes(d)
            assert [(n["id"], n["type"]) for n in original] == [(n["id"], n["type"]) for n in read], (
                f"{key} 节点或顺序回读变化"
            )

            def normalized_props(value):
                if isinstance(value, dict):
                    return {k: normalized_props(v) for k, v in value.items() if k != "id"}
                if isinstance(value, list):
                    return [normalized_props(v) for v in value]
                return value

            for a, b in zip(original, read):
                assert normalized_props(a.get("props", {})) == normalized_props(b.get("props", {})), (
                    f"{key}/{a['id']} 原生配置回读变化"
                )
                assert bool(a.get("hidden")) == bool(b.get("hidden")), f"{key}/{a['id']} 显隐回读变化"
                for prop in ["interaction"]:
                    assert a.get("props", {}).get("advanced", {}).get(prop) == b.get("props", {}).get(
                        "advanced", {}
                    ).get(prop), f"{key}/{a['id']} 动效回读变化"
                assert a.get("bindings", {}) == b.get("bindings", {}), f"{key}/{a['id']} 字段绑定回读变化"
            reopened[prefix + "-" + key] = d
    compare_catalog(pack, json.loads((mid / "catalog-export.json").read_text()))
    entries = []
    routes = {}
    filenames = set()

    def add(key, file, doc, slug=""):
        assert re.fullmatch(r"[A-Za-z0-9_-]+", file) and file not in filenames, (
            f"不安全或重复输出文件名 {file}"
        )
        filenames.add(file)
        d = deepcopy(doc)
        head = deepcopy(reopened["template-header"]["root"])
        foot = deepcopy(reopened["template-footer"]["root"]) if footer_keys else []
        for prefix, roots in [("header", head), ("footer", foot)]:
            for n in nodes({"root": roots}):
                n["id"] = prefix + "-" + n["id"]
        d["root"] = head + d.get("root", []) + foot
        save(docs / (file + ".json"), d)
        entries.append({"key": key, "file": file, "slug": slug})

    for key, p in pages.items():
        file = "index" if key == "home" else key
        add(key, file, reopened["page-" + key])
        routes[p["draftPath"]] = file + ".html"
    for product in pack["products"]:
        slug = product["slug"]
        add("product:" + slug, slug, reopened["template-product-detail"], slug)
        routes["/products/" + slug] = slug + ".html"
    assert len(routes) == len(entries), "路径重复"
    actions = {id: pages[key]["draftPath"] for key, id in installed["pages"].items()}
    save(mid / "theme.conf", pack["settings"])
    save(mid / "manifest.json", {"entries": entries, "actions": actions})
    return entries, routes


def export(work, pack, entries, routes):
    from lxml import html

    site = work / "site"
    if site.exists():
        shutil.rmtree(site)
    site.mkdir()
    media = {}
    media_bytes = 0
    for m in pack["media"]:
        filename = m["fileName"]
        assert Path(filename).name == filename and filename not in ["demo.js", "index.html"], (
            f"媒体文件名非法 {filename}"
        )
        raw = base64.b64decode(m["base64"], validate=True)
        assert raw, f"空媒体 {filename}"
        target = site / filename
        if target.exists():
            assert target.read_bytes() == raw, f"同名媒体冲突 {filename}"
        target.write_bytes(raw)
        media_bytes += len(raw)
        if m.get("mimeType") == "font/woff2":
            assert raw.startswith(b"wOF2"), f"未知字体格式 {filename}"
            # file:// 下的同目录字体也受跨源策略限制，离线副本直接内联同一份字体。
            filename = "data:font/woff2;base64," + m["base64"]
        media[m["url"]] = filename
        media["https://media.example.test" + m["url"]] = filename
    for name, license_text in pack.get("fontLicenses", {}).items():
        assert valid_license_name(name), "字体许可文件名称非法"
        (site / name).write_text(license_text)
    # 编译 HTML 中同时含编码URL和data-plan-items中的JSON，统一按最长路径替换。
    replacements = {**routes, **media}
    replacements.update({k.replace("/", "\\/"): v for k, v in list(replacements.items())})
    pattern = re.compile("|".join(re.escape(k) for k in sorted(replacements, key=len, reverse=True)))
    facts = {}
    for item in pack["products"]:
        fields = json.loads((work / ".verify" / (item["slug"] + ".fields")).read_text())
        facts[item["slug"]] = {"minPrice": fields["product.minPrice"], "maxPrice": fields["product.maxPrice"]}
    facts_json = json.dumps(facts, ensure_ascii=False, separators=(",", ":")).replace("<", "\\u003c")
    broken = []
    externals = set()
    for entry in entries:
        text = (work / ".verify" / "compiled" / (entry["file"] + ".html")).read_text()
        text = pattern.sub(lambda m: replacements[m[0]], text)
        text = text.replace(
            'data-plan-hub="00000000-0000-0000-0000-000000000001/',
            'data-plan-hub="00000000-0000-0000-0000-000000000001/wd-offline-'
            + hashlib.sha256((work / "theme.json").read_bytes()).hexdigest()[:16]
            + "/",
        )
        text = text.replace(' data-site-read="', ' data-offline-read="')
        text = text.replace(
            "<head>",
            '<head><meta http-equiv="Content-Security-Policy" content="connect-src &apos;none&apos;;form-action &apos;none&apos;;img-src file: data: blob: &apos;self&apos;;media-src &apos;none&apos;">',
        )
        text = text.replace(
            "</body>",
            '<script type="application/json" id="wd-offline-catalog">'
            + facts_json
            + '</script><script src="demo.js"></script></body>',
        )
        (site / (entry["file"] + ".html")).write_text(text)
    shutil.copyfile(TOOLS / "demo.js", site / "demo.js")
    for file in site.glob("*.html"):
        d = html.fromstring(file.read_text())
        css_urls = re.findall(r"""url\(\s*["']?([^\)"']+)""", file.read_text())
        for url in d.xpath('//a/@href|//img/@src|//script/@src|//link[@rel="stylesheet"]/@href') + css_urls:
            parsed = urlsplit(url)
            if parsed.scheme in ("data", "mailto", "tel"):
                continue
            if parsed.scheme or parsed.netloc:
                externals.add(url)
                if url in css_urls or url in d.xpath(
                    '//img/@src|//script/@src|//link[@rel="stylesheet"]/@href'
                ):
                    broken.append([file.name, url])
                continue
            target = parsed.path
            if target and not (site / target).is_file():
                broken.append([file.name, url])
    assert not broken, f"离线链接或资源缺失 {broken[:12]}"
    return {
        "files": len(entries),
        "media": len(pack["media"]),
        "mediaBytes": media_bytes,
        "externalLinks": sorted(externals),
    }


def main():
    if not __debug__:
        raise SystemExit("禁止使用 python -O：验收断言必须启用")
    if len(sys.argv) == 3 and sys.argv[1] == "--candidate":
        work = Path(sys.argv[2]).resolve()
        result = validate_layout(work)
        print(
            json.dumps(
                {"scope": "documents-only", "outputs": result, "technicalPassed": False}, ensure_ascii=False
            )
        )
        return 0
    if len(sys.argv) != 2:
        raise SystemExit("用法：python3 scripts/wd_native/verify.py [--candidate] <工作目录绝对路径>")
    work = Path(sys.argv[1])
    assert work.is_absolute(), "工作目录必须为绝对路径"
    work.mkdir(parents=True, exist_ok=True)
    lock = (work / ".verify.lock").open("w")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        raise SystemExit("该工作目录正在验收，禁止并发写入")
    state = json.loads((work / "status.json").read_text()) if (work / "status.json").is_file() else {}
    if state.get("pipeline") != PIPELINE or state.get("scope") != "full":
        raise SystemExit("只验收本轮通用full工作目录；布局候选和历史目录不能冒充完整隔离导入")
    proof = {
        "pipeline": PIPELINE,
        "fingerprint": state["fingerprint"],
        "codeSHA256": code_fingerprint(),
        "sourceVersion": state["sourceVersion"],
        "structurePassed": False,
        "bindingsPassed": False,
        "widths": list(WIDTHS),
        "status": "running",
        "input": "theme.json",
        "started": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "stages": {},
        "limits": ["本地演示阻止账户表单与真实支付", "视觉还原度需另行人工验收"],
    }

    def stage(name, fn):
        start = time.monotonic()
        out = fn()
        proof["stages"][name] = {"passed": True, "seconds": round(time.monotonic() - start, 2)}
        save(work / "proof.json", proof)
        return out

    try:
        pack = json.loads((work / "theme.json").read_text())
        assert pack["currency"] == "USD", "本批要求USD演示计价"
        proof["sha256"] = hashlib.sha256((work / "theme.json").read_bytes()).hexdigest()
        proof["counts"] = {k: len(pack[k]) for k in ["pages", "templates", "products", "attributes", "media"]}
        proof["counts"]["variants"] = sum(len(p["variants"]) for p in pack["products"])
        (work / ".verify").mkdir(exist_ok=True)
        stage("buildTools", lambda: binaries(work))
        env = dict(os.environ, WD_NATIVE_WORK=str(work), TMPDIR=str(work / ".verify"))
        if (work / ".verify/reopened").exists():
            shutil.rmtree(work / ".verify/reopened")
        for old in list((work / ".verify").glob("*.fields")) + [
            work / ".verify/installed.json",
            work / ".verify/catalog-export.json",
            work / ".verify/published.json",
        ]:
            old.unlink(missing_ok=True)
        stage(
            "validateDocuments",
            lambda: run(
                [str(work / ".verify/validation.test"), "-test.run=^TestWDNativePackage$", "-test.v"],
                work,
                "validation",
                env,
                ROOT / "internal/module/project/service",
            ),
        )
        stage(
            "isolatedImport",
            lambda: run(
                [str(work / ".verify/import.test"), "-test.run=^TestWDNativeTheme$", "-test.v"],
                work,
                "import",
                env,
                ROOT / "public/test/product/feature",
            ),
        )
        assert "--- PASS: TestWDNativeTheme" in (work / "import.log").read_text(), "隔离导入测试未实际通过"
        # 即使底层测试因PG缺失跳过，回读证据不存在也必须失败。
        entries, routes = stage("readback", lambda: prepare(work, pack))
        stage(
            "publishCompile", lambda: run([str(work / ".verify/compiler"), str(work)], work, "compile", env)
        )
        proof["offline"] = stage("offlineExport", lambda: export(work, pack, entries, routes))
        stage("browser", lambda: run_browser(work, env))
        proof["browser"] = json.loads((work / ".verify/browser.json").read_text())
        assert proof["sha256"] == hashlib.sha256((work / "theme.json").read_bytes()).hexdigest(), (
            "验收期间theme.json发生变化"
        )
        assert proof["codeSHA256"] == code_fingerprint(), "验收期间源码内容发生变化"
        proof["status"] = "passed"
    except Exception as error:
        proof["status"] = "failed"
        proof["error"] = str(error)
        save(work / "proof.json", proof)
        logging.getLogger(__name__).exception("主题验收失败")
        return 1
    finally:
        proof["finished"] = time.strftime("%Y-%m-%dT%H:%M:%S%z")
        save(work / "proof.json", proof)
    print(json.dumps({"status": "passed", "work": str(work), "counts": proof["counts"]}, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    sys.exit(main())
