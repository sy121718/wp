"""通过隔离数据库和真实浏览器验收本地转换结果。只运行项目内原生模板生成的 HTML。"""

from __future__ import annotations

import argparse
import base64
import json
import os
import re
import subprocess
from hashlib import sha256
from pathlib import Path
from tempfile import TemporaryDirectory

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]


def check(value, message):
    if not value:
        raise ValueError(message)


def import_and_compile(work):
    source = Path(__file__).with_name("the7_check.gotxt").resolve()
    target = ROOT / "public/test/page/feature/temp_the7_test.go"
    with TemporaryDirectory() as tmp:
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
        subprocess.run(
            [
                "go",
                "test",
                "-overlay=" + str(overlay),
                "./public/test/page/feature",
                "-count=1",
                "-run",
                "^TestThe7LibraryImport$",
                "-v",
            ],
            env={**os.environ, "THE7_OUTPUT": str(work)},
            cwd=ROOT,
            check=True,
        )


def rows(doc):
    for item in doc.get("root") or doc.get("children") or []:
        interaction = item["props"].get("advanced", {}).get("interaction") or {}
        yield item["id"], item["type"], interaction
        yield from rows(item)


def local_pages(work, data):
    out = work / "preview"
    out.mkdir(exist_ok=True)
    compiled = work / "compiled"
    paths = {}
    tracks = 0
    for record in data["pages"] + data["templates"]:
        key = record["key"]
        check(re.fullmatch(r"[a-zA-Z0-9_-]+", key), f"不合法的文档键 {key}")
        document = json.loads((compiled / (key + ".json")).read_text())
        expected = list(rows(record["draftDocument"]))
        check(expected == list(rows(document)), f"组件顺序或交互配置回读不一致 {key}")
        tracks += sum(bool(s[2]) for s in expected)
    for page in data["pages"]:
        paths[page["draftPath"]] = ("index" if page["key"] == "home" else page["key"]) + ".html"
    check(len(paths) == len(data["pages"]), "发现重复的页面地址")
    for item in data["media"]:
        name = item["fileName"]
        check(re.fullmatch(r"[a-zA-Z0-9_-]+\.(?:png|webp|jpe?g|woff2)", name), f"不安全的静态资源名 {name}")
        (out / name).write_bytes(base64.b64decode(item["base64"], validate=True))
        paths[item["url"]] = name
        paths["https://media.example.test" + item["url"]] = name
    # 按完整路径匹配，避免首页前缀吞掉同站其他链接。
    pattern = re.compile(
        "(?:" + "|".join(re.escape(k) for k in sorted(paths, key=len, reverse=True)) + r")(?=[\x22\x27?#\s)])"
    )
    csp = "connect-src 'none';form-action 'none';img-src 'self' file: data:;font-src 'self' file: data:;media-src 'none';object-src 'none';frame-src 'none'"
    output = []
    for page in data["pages"]:
        raw = (compiled / (page["key"] + ".html")).read_text()
        text = pattern.sub(lambda m: paths[m[0]], raw)
        text = text.replace("<head>", f'<head><meta http-equiv="Content-Security-Policy" content="{csp}">')
        path = out / paths[page["draftPath"]]
        path.write_text(text)
        output.append(path)
    return output, tracks


def screenshots(files):
    results = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
        for width in [1440, 390]:
            errors = []
            page = browser.new_page(viewport={"width": width, "height": 900}, has_touch=width < 500)
            page.set_default_timeout(5000)
            page.on("pageerror", lambda error, bag=errors: bag.append(str(error)))
            page.on(
                "console",
                lambda event, bag=errors: bag.append(event.text[:180]) if event.type == "error" else None,
            )

            def reject(route, bag=errors):
                bag.append("外部请求 " + route.request.url[:100])
                route.abort()

            page.route(re.compile("^https?://"), reject)
            for f in files:
                page.goto(f.as_uri(), wait_until="load")
                page.wait_for_timeout(180)
                if f.name in ("index.html", "bakery.html"):
                    stem = "home" if f.stem == "index" else f.stem
                    page.screenshot(path=str(f.parent / f"{stem}-{width}.jpg"), quality=88)
                check(page.locator("h1").count() >= 1, f"{f.name} 缺少主标题")
                height = page.evaluate("document.documentElement.scrollHeight")
                for y in range(0, height, 620):
                    page.evaluate('(y)=>scrollTo({top:y,behavior:"instant"})', y)
                    page.wait_for_timeout(70)
                    check(
                        page.evaluate("document.documentElement.scrollWidth") <= width,
                        f"{f.name} 在 {width}px 横向溢出",
                    )
                bad = page.evaluate(
                    """async()=>{const bad=[];for (const i of document.images) {if (!i.src)continue;i.loading='eager';try {await i.decode()} catch {bad.push(i.src)}}return bad}"""
                )
                check(not bad, f"图像解码失败 {bad}")
                links = page.locator("a[href]").evaluate_all("xs=>xs.map(a=>a.getAttribute('href'))")
                for href in links:
                    if href.startswith(("#", "mailto:", "tel:")):
                        continue
                    dest = href.split("#")[0].split("?")[0]
                    check(dest in {p.name for p in files}, f"{f.name} 存在不可达链接 {href}")
                check(not errors, f"{f.name} 浏览器报错 {errors[:3]}")
                results.append({"width": width, "page": f.name, "height": height, "links": len(links)})
            if any(f.name == "bakery.html" for f in files):
                page.goto((files[0].parent / "index.html").as_uri())
                for selector, target in [
                    ('article a[href="bakery.html"]', "bakery"),
                    ('a[href="brewery.html"]', "brewery"),
                    ('header a[href="index.html"]', "index"),
                ]:
                    link = page.locator(selector).first
                    if width < 500:
                        link.tap()
                    else:
                        link.hover()
                        link.click()
                    page.wait_for_url("**/" + target + ".html")
                check(not errors, f"页面跳转报错 {errors[:3]}")
                results[-len(files)]["navigation"] = "首页卡片 → 烘焙 → 精酿 → 首页"
            page.close()
        browser.close()
    return results


def verify(work):
    proof = work / "verification.json"
    raw = (work / "theme.json").read_bytes()
    report = {"state": "running", "themeSHA256": sha256(raw).hexdigest()}
    try:
        data = json.loads(raw)
        report["presetSHA256"] = {
            p.stem: sha256(p.read_bytes()).hexdigest() for p in sorted((work / "presets").glob("*.json"))
        }
        import_and_compile(work)
        files, tracks = local_pages(work, data)
        report.update(
            presets=len(list((work / "presets").glob("*.json"))),
            pages=len(files),
            templates=len(data["templates"]),
            interactions=tracks,
        )
        report["browser"] = screenshots(files)
        report["state"] = "passed"
    except Exception as exc:
        report.update(state="failed", error=str(exc))
        raise
    finally:
        proof.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    print(json.dumps(verify(parser.parse_args().output.resolve()), ensure_ascii=False))
