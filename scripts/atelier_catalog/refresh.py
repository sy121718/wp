"""从真实公开站点重建目录封面与入口；只写本地发布产物，不执行交易。"""

from __future__ import annotations

import argparse
import base64
import hashlib
import json
import re
from datetime import UTC, datetime
from html import escape
from pathlib import Path
from urllib.parse import urljoin, urlsplit

from lxml import html
from PIL import Image
from playwright.sync_api import Error as PlaywrightError
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]
DEFAULT = ROOT / "tmp/atelier-live-audit"
PRIORITY = ("shop-coffee", "shop-chair", "shop-sound")


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def dataset(text, name):
    match = re.search(r"const\s+" + re.escape(name) + r"\s*=\s*", text)
    if not match:
        raise ValueError("目录缺少数据集 " + name)
    value, length = json.JSONDecoder().raw_decode(text[match.end() :])
    return value, match.start(), match.end() + length


def replace_dataset(text, name, data):
    _, start, end = dataset(text, name)
    return (
        text[:start]
        + "const "
        + name
        + "="
        + json.dumps(data, ensure_ascii=False, separators=(",", ":"))
        + text[end:]
    )


def sources(work):
    root = html.fromstring((work / "index-live.html").read_text())
    sites = html.fromstring((work / "sites-live.html").read_text())
    entries = {}
    for row in sites.xpath("//article[@data-slug]"):
        slug = row.get("data-slug")
        links = row.xpath(".//a[starts-with(@href,'https://')]/@href")
        if len(links) != 1:
            raise ValueError("目录真实站点不唯一 " + slug)
        entries[slug] = {"slug": slug, "url": links[0], "main": False}
    for row in root.xpath("//article[@data-slug]"):
        slug = row.get("data-slug")
        links = row.xpath(".//a[starts-with(@href,'https://')]/@href")
        if slug not in entries or links != [entries[slug]["url"]]:
            raise ValueError("两个目录真实入口不一致 " + slug)
        entries[slug]["main"] = True
    if len(entries) != 92 or sum(e["main"] for e in entries.values()) != 20:
        raise ValueError("目录数量不是20/92")
    for e in entries.values():
        p = urlsplit(e["url"])
        if p.scheme != "https" or not p.hostname.endswith(".skydllnb.com") or p.username or p.password:
            raise ValueError("真实站点URL不符合本轮范围")
    return entries


def variants(source, release, slug, kind=""):
    result = []
    with Image.open(source) as image:
        for width in (480, 960):
            copy = image.resize((width, round(image.height * width / image.width)), Image.Resampling.LANCZOS)
            import io

            out = io.BytesIO()
            copy.convert("RGB").save(out, format="WEBP", quality=82, method=6)
            data = out.getvalue()
            name = (
                slug
                + ("-" + kind if kind else "")
                + "-live-"
                + hashlib.sha256(data).hexdigest()[:12]
                + ".webp"
            )
            (release / "tiles" / name).write_bytes(data)
            result.append({"width": width, "height": copy.height, "url": "/tiles/" + name})
    return result


def capture_entry(work, e):
    release = work / "release"
    evidence = work / "evidence"
    slug = e["slug"]
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/google-chrome", args=["--no-sandbox"])
        page = browser.new_page(
            viewport={"width": 1440, "height": 940}, device_scale_factor=1, reduced_motion="no-preference"
        )
        blocked = []

        def allow(route):
            request = route.request
            suffix = Path(urlsplit(request.url).path).suffix.lower()
            if (
                request.method not in {"GET", "HEAD"}
                or request.resource_type == "media"
                or suffix in {".mp3", ".wav", ".ogg", ".mp4", ".webm", ".mov"}
            ):
                blocked.append({"method": request.method, "url": request.url})
                route.abort()
            else:
                route.continue_()

        page.set_default_timeout(15000)
        page.route("**/*", allow)
        print(json.dumps({"stage": "open", "slug": slug, "url": e["url"]}), flush=True)
        try:
            response = page.goto(e["url"], wait_until="domcontentloaded", timeout=45000)
            if response is None or response.status != 200:
                raise ValueError("真实首页响应失败 " + str(response.status if response else None))
            print(json.dumps({"stage": "loaded", "slug": slug}), flush=True)
            page.evaluate(
                "Promise.race([document.fonts.ready,new Promise(resolve=>setTimeout(resolve,8000))])"
            )
            page.evaluate(
                """async()=>{const images=Array.from(document.images).filter(i=>{const r=i.getBoundingClientRect();return r.width>5&&r.height>5&&r.top<innerHeight&&r.bottom>0&&r.left<innerWidth&&r.right>0&&(i.currentSrc||i.getAttribute('src'))});await Promise.race([Promise.all(images.map(i=>i.decode())),new Promise((_,reject)=>setTimeout(()=>reject(new Error('首屏图片未完整解码')),90000))]);return images.map(i=>({src:i.currentSrc,complete:i.complete,width:i.naturalWidth}))}"""
            )
            page.wait_for_timeout(1000)
            h1 = (
                " ".join(page.locator("h1").first.inner_text().split())
                if page.locator("h1").count()
                else page.title()
            )
            source = evidence / (slug + ".png")
            page.screenshot(path=str(source), full_page=False)
            record = dict(
                e,
                ready=True,
                motion="normal",
                title=h1,
                capturedAt=datetime.now(UTC).isoformat(),
                viewport={"width": 1440, "height": 940},
                finalURL=page.url,
                sourceSHA256=hashlib.sha256(response.body()).hexdigest(),
                screenshotSHA256=hashlib.sha256(source.read_bytes()).hexdigest(),
                cover=variants(source, release, slug),
                blockedWrites=len([r for r in blocked if r["method"] not in {"GET", "HEAD"}]),
            )
            record["links"] = page.locator("a[href]").evaluate_all(
                "els=>els.map(a=>a.href).filter(u=>u.startsWith(location.origin+'/'))"
            )
            if e["main"]:
                # 两种细节模式也来自真实站点，不再引用旧包截图。
                header = page.locator("header").first
                if header.count() and header.bounding_box() and header.bounding_box()["height"] > 20:
                    header_source = evidence / (slug + "-header.png")
                    header.screenshot(path=str(header_source))
                else:
                    header_source = source
                record["header"] = variants(header_source, release, slug, "header")
                page.evaluate("scrollTo(0,document.documentElement.scrollHeight)")
                page.wait_for_timeout(200)
                footer = page.locator("footer").last
                footer_source = evidence / (slug + "-footer.png")
                if footer.count() and footer.bounding_box() and footer.bounding_box()["height"] > 20:
                    footer.screenshot(path=str(footer_source))
                else:
                    page.screenshot(path=str(footer_source), full_page=False)
                record["footer"] = variants(footer_source, release, slug, "footer")
            record["framePolicy"] = {
                k: v
                for k, v in response.headers.items()
                if k in {"x-frame-options", "content-security-policy"}
            }
            return record
        finally:
            page.close()
            browser.close()


def capture(work, only=None, force=False):
    release = work / "release"
    (release / "tiles").mkdir(parents=True, exist_ok=True)
    (work / "evidence").mkdir(exist_ok=True)
    manifest_file = work / "manifest.json"
    manifest = json.loads(manifest_file.read_text()) if manifest_file.exists() else {"entries": {}}
    entries = sources(work)
    selected = [
        e
        for e in entries.values()
        if (only is None or e["slug"] in only)
        and (force or not manifest["entries"].get(e["slug"], {}).get("ready"))
    ]
    selected.sort(
        key=lambda e: (
            e["slug"] not in PRIORITY,
            PRIORITY.index(e["slug"]) if e["slug"] in PRIORITY else 99,
            not e["main"],
            e["slug"],
        )
    )
    from concurrent.futures import ThreadPoolExecutor, as_completed

    with ThreadPoolExecutor(max_workers=2) as pool:
        futures = {pool.submit(capture_entry, work, e): e for e in selected}
        for future in as_completed(futures):
            e = futures[future]
            try:
                record = future.result()
                manifest["entries"][e["slug"]] = record
                manifest.setdefault("errors", {}).pop(e["slug"], None)
                print(
                    json.dumps(
                        {
                            "stage": "captured",
                            "slug": e["slug"],
                            "title": record["title"],
                            "cover": record["cover"][1]["url"],
                        },
                        ensure_ascii=False,
                    ),
                    flush=True,
                )
            except (OSError, ValueError, RuntimeError, PlaywrightError) as exc:
                manifest.setdefault("errors", {})[e["slug"]] = str(exc)
                print(
                    json.dumps({"stage": "failed", "slug": e["slug"], "error": str(exc)}, ensure_ascii=False),
                    flush=True,
                )
            save(manifest_file, manifest)
    if manifest.get("errors"):
        raise RuntimeError("真实截图未全部成功：" + ", ".join(manifest["errors"]))
    return manifest


def image_data(versions):
    return [
        versions[1]["width"],
        versions[1]["height"],
        ", ".join(v["url"] + " " + str(v["width"]) + "w" for v in versions),
    ]


def set_image(image, record, kind="cover"):
    versions = record[kind]
    image.set("src", versions[0]["url"])
    image.set("srcset", image_data(versions)[2])
    image.set("width", str(versions[1]["width"]))
    image.set("height", str(versions[1]["height"]))
    image.set(
        "alt", record["title"] + (" · 页眉" if kind == "header" else " · 页脚" if kind == "footer" else "")
    )


def redirect_document(target, title):
    return (
        '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>'
        + escape(title)
        + ' · 当前站点</title><link rel="canonical" href="'
        + escape(target, quote=True)
        + '"><body><p id="notice">预览已更新为当前发布站点。</p><a target="_top" rel="noopener" href="'
        + escape(target, quote=True)
        + '">打开当前页面 ↗</a><script>const destination='
        + json.dumps(target, ensure_ascii=False)
        + '+location.search+location.hash;try{if(top!==self)top.location.replace(destination);else location.replace(destination)}catch{document.getElementById("notice").textContent="请点击链接，在当前窗口打开已发布页面。"}</script></body></html>'
    )


def script_hashes(release, files):
    """从最终序列化HTML提取原样script.text，不裁剪空白，不改写文档。"""
    pages = {}
    hashes = set()
    for file in files:
        raw = (release / file).read_bytes()
        doc = html.fromstring(raw.decode("utf-8"))
        scripts = []
        for index, script in enumerate(doc.xpath("//script[not(@src)]")):
            text = (script.text or "").encode("utf-8")
            digest = "sha256-" + base64.b64encode(hashlib.sha256(text).digest()).decode("ascii")
            scripts.append(
                {
                    "index": index,
                    "type": script.get("type", "text/javascript"),
                    "bytes": len(text),
                    "hash": digest,
                }
            )
            hashes.add(digest)
        pages[file] = {"htmlSHA256": hashlib.sha256(raw).hexdigest(), "scripts": scripts}
    return {"algorithm": "sha256", "pages": pages, "hashes": sorted(hashes)}


def assemble(work, root_only=False):
    release = work / "release"
    manifest = json.loads((work / "manifest.json").read_text())
    entries = manifest["entries"]
    expected = sources(work)
    required = {slug for slug, e in expected.items() if e["main"] or not root_only}
    if not required <= entries.keys() or not all(entries[slug].get("ready") for slug in required):
        raise ValueError("必须先完成对应真实站点的完整截图")
    root_text = (work / "index-live.html").read_text()
    data, _, _ = dataset(root_text, "data")
    media, _, _ = dataset(root_text, "media")
    aliases = {}
    public_pages = (
        json.loads((work / "public-pages.json").read_text()) if (work / "public-pages.json").exists() else {}
    )
    route_sources = {}
    for item in data:
        slug = item["slug"]
        current = entries[slug]
        # 包只作为旧入口key与公开draftPath的路由台账；不读取或覆盖线上文档。
        public_key = slug.removeprefix("shop-")
        if public_key in public_pages:
            pages = public_pages[public_key]
            route_sources[slug] = "public-pages.json"
        else:
            pages = json.loads((ROOT / "tmp/commerce92/allthemes" / (slug + ".json")).read_text())["pages"]
            route_sources[slug] = "tmp/commerce92/allthemes/" + slug + ".json:pages"
        routes = {}
        for page in pages:
            path = page["draftPath"]
            target = urljoin(current["url"], path)
            if not path.startswith("/") or urlsplit(target).netloc != urlsplit(current["url"]).netloc:
                raise ValueError("发布路径台账包含越界URL：" + slug)
            routes[page["key"]] = target
        if routes.get("home") != current["url"]:
            raise ValueError("发布路径台账与真实首页不符：" + slug)
        missing = set(item["pages"]) - routes.keys()
        if missing:
            raise ValueError("旧页面没有精确公开路径：" + slug + str(missing))
        item.update(title=current["title"], liveURL=current["url"], livePages=routes)
        item["pages"]["home"] = current["title"]
        media[slug + ".jpg"] = image_data(current["cover"])
        media[slug + "-header.jpg"] = image_data(current["header"])
        media[slug + "-footer.jpg"] = image_data(current["footer"])
        for key in item["pages"]:
            name = slug + ("" if key == "home" else "--" + key) + ".html"
            aliases["preview/" + name] = routes[key]
            path = release / "preview" / name
            path.parent.mkdir(exist_ok=True)
            path.write_text(redirect_document(routes[key], item["name"] + " · " + item["pages"][key]))
    root_text = replace_dataset(root_text, "data", data)
    root_text = replace_dataset(root_text, "media", media)
    old = "$('pages').onchange=()=>{$('new').href=$('view').src='preview/'+d.slug+($('pages').value==='home'?'':'--'+$('pages').value)+'.html'+(mode==='footer'&&$('pages').value==='home'?'#end':'')};"
    new = """$('pages').onchange=()=>{const url=d.livePages[$('pages').value];$('new').href=url;$('view').removeAttribute('src');$('view').srcdoc='<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{font:18px system-ui;padding:36px;background:#faf9f5;color:#28251f}a{color:inherit}</style><h2>预览已切换到真实发布站点</h2><p>点击下方链接，在新窗口体验当前页面。</p><a target="_blank" rel="noopener" href="'+url+'">打开当前页面 ↗</a></html>'};"""
    if old not in root_text:
        raise ValueError("根目录预览脚本形状发生变化，停止替换")
    root_text = root_text.replace(old, new)
    old_click = "e.preventDefault();if(b.dataset.select)toggle(b.dataset.select);else show(+b.dataset.open)"
    if old_click not in root_text:
        raise ValueError("根目录选择逻辑形状发生变化")
    root_text = root_text.replace(
        old_click,
        "if(b.matches('a[target=\"_blank\"]'))return;e.preventDefault();if(b.dataset.select)toggle(b.dataset.select);else show(+b.dataset.open)",
    )
    root = html.fromstring(root_text)
    for row in root.xpath("//article[@data-slug]"):
        e = entries[row.get("data-slug")]
        for link in row.xpath(".//a[@data-open]"):
            link.set("href", e["url"])
            link.set("target", "_blank")
            link.set("rel", "noopener")
        set_image(row.xpath(".//img")[0], e)
    sites = None
    if not root_only:
        sites = html.fromstring((work / "sites-live.html").read_text())
        for row in sites.xpath("//article[@data-slug]"):
            e = entries[row.get("data-slug")]
            link = row.xpath('.//a[starts-with(@href,"https://")]')[0]
            if link.get("href") != e["url"]:
                raise ValueError("92目录目标意外变化")
            set_image(row.xpath(".//img")[0], e)
    coffee = entries["shop-coffee"]["cover"][1]["url"]
    for doc in [root, sites]:
        if doc is None:
            continue
        for meta in doc.xpath('//meta[@property="og:image" or @name="twitter:image"]'):
            meta.set("content", "https://atelier.skydllnb.com" + coffee)
        for script in doc.xpath('//script[@type="application/ld+json"]'):
            raw = script.text or ""
            for old, target in aliases.items():
                raw = raw.replace("https://atelier.skydllnb.com/" + old, target)
            script.text = raw
    (release / "index.html").write_text(
        "<!doctype html>\n" + html.tostring(root, encoding="unicode", method="html")
    )
    if sites is not None:
        (release / "sites").mkdir(exist_ok=True)
        (release / "sites/index.html").write_text(
            "<!doctype html>\n" + html.tostring(sites, encoding="unicode", method="html")
        )
    files = ["index.html"] if root_only else ["index.html", "sites/index.html"]
    save(work / "script-hashes.json", script_hashes(release, files))
    # 只发布当前清单实际引用的内容hash图片，删除本轮早期未完整解码的试截图。
    used = {
        v["url"].split("/")[-1]
        for e in entries.values()
        for kind in ["cover", "header", "footer"]
        for v in e.get(kind, [])
    }
    for image in (release / "tiles").glob("*.webp"):
        if image.name not in used:
            image.unlink()
    manifest["release"] = {
        "generatedAt": datetime.now(UTC).isoformat(),
        "rootCards": 20,
        "siteCards": 0 if root_only else 92,
        "legacyAliases": aliases,
        "routeSources": route_sources,
        "tiles": len(used),
        "sourceFiles": ["index-live.html", "sites-live.html"],
        "htmlFiles": ["index.html"] if root_only else ["index.html", "sites/index.html"],
    }
    save(work / "manifest.json", manifest)
    save(release / "catalog-manifest.json", manifest)
    print(
        json.dumps(
            {
                "stage": "assembled",
                "root": 20,
                "sites": 0 if root_only else 92,
                "aliases": len(aliases),
                "tiles": len(used),
            },
            ensure_ascii=False,
        ),
        flush=True,
    )
    return manifest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["capture", "build"])
    parser.add_argument("--work", type=Path, default=DEFAULT)
    parser.add_argument("--only", nargs="+")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--root-only", action="store_true")
    args = parser.parse_args()
    if args.command == "capture":
        capture(args.work.resolve(), args.only, args.force)
    else:
        assemble(args.work.resolve(), args.root_only)


if __name__ == "__main__":
    main()
