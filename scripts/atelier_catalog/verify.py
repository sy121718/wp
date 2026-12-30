"""在本地HTTP服务验证目录操作与旧iframe入口，只对真实站点发只读请求。"""

from __future__ import annotations

import argparse
import json
import re
import threading
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from lxml import html
from playwright.sync_api import sync_playwright
from refresh import DEFAULT, save, script_hashes

CSP_PROBE = """window.__catalogScriptViolations=[];document.addEventListener('securitypolicyviolation',e=>{if(e.disposition==='enforce'&&e.effectiveDirective.startsWith('script-src'))window.__catalogScriptViolations.push({directive:e.effectiveDirective,blockedURI:e.blockedURI,line:e.lineNumber})})"""


def request_guard(blocked):
    def guard(route):
        request = route.request
        if request.method not in {"GET", "HEAD"} or request.resource_type == "media":
            blocked.append(request.url)
            route.abort()
        else:
            route.continue_()

    return guard


def strict_catalog_csp(hashes):
    allowed = " ".join("'" + value + "'" for value in hashes)
    return (
        "default-src 'self'; script-src 'self' "
        + allowed
        + "; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-src 'self'; frame-ancestors 'self'; object-src 'none'; base-uri 'self'"
    )


def assert_script_policy(page):
    blocked = page.evaluate("window.__catalogScriptViolations || []")
    assert not blocked, "CSP拒绝目录脚本：" + json.dumps(blocked, ensure_ascii=False)


def verify(work, root_only=False):
    release = work / "release"
    manifest = json.loads((release / "catalog-manifest.json").read_text())
    entries = manifest["entries"]
    hash_file = work / "script-hashes.json"
    hashes = json.loads(hash_file.read_text())
    files = ["index.html"] if root_only else ["index.html", "sites/index.html"]
    scope = list(hashes["pages"])
    assert set(files) <= set(scope) <= {"index.html", "sites/index.html"}, "脚本哈希清单未覆盖本次目录"
    expected_hashes = script_hashes(release, scope)
    assert hashes == expected_hashes, "最终HTML与script-hashes.json不符，请重新build"
    csp = strict_catalog_csp(hashes["hashes"])
    aliases = manifest["release"]["legacyAliases"]
    assert len(aliases) == 432
    for file, target in aliases.items():
        doc = html.fromstring((release / file).read_text())
        assert doc.xpath('//link[@rel="canonical"]/@href') == [target]
        assert doc.xpath('//a[@target="_top"]/@href') == [target]
        assert "top.location.replace" in doc.xpath("//script")[0].text
    for file in ["index.html"] + ([] if root_only else ["sites/index.html"]):
        doc = html.fromstring((release / file).read_text())
        for row in doc.xpath("//article[@data-slug]"):
            e = entries[row.get("data-slug")]
            image = row.xpath(".//img")[0]
            assert image.get("src") == e["cover"][0]["url"]
            assert (release / image.get("src").lstrip("/")).is_file()
            if file == "index.html":
                assert row.xpath(".//a[@data-open]/@href") == [e["url"], e["url"]]
            else:
                assert row.xpath('.//a[starts-with(@href,"https://")]/@href') == [e["url"]]
    source = (work / "sites-live.html").read_text()
    match = re.search(r"\bpublished\s*=\s*", source)
    published = json.JSONDecoder().raw_decode(source[match.end() :])[0]
    legacy = "preview/shop-coffee--story.html"
    target = aliases[legacy]

    class Handler(SimpleHTTPRequestHandler):
        def end_headers(self):
            if urlsplit(self.path).path in {"/", "/index.html", "/sites/", "/sites/index.html"}:
                self.send_header("Content-Security-Policy", csp)
            super().end_headers()

        def do_GET(self):
            if self.path == "/cached.html":
                body = (
                    '<!doctype html><meta charset="utf-8"><iframe src="/' + legacy + '"></iframe>'
                ).encode()
                self.send_response(200)
                self.send_header("Content-Type", "text/html;charset=utf-8")
                self.end_headers()
                self.wfile.write(body)
            elif self.path == "/sites/status.json":
                body = json.dumps(published).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(body)
            else:
                super().do_GET()

    server = ThreadingHTTPServer(("127.0.0.1", 0), partial(Handler, directory=str(release)))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    origin = "http://127.0.0.1:" + str(server.server_port)
    results = []
    try:
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path="/usr/bin/google-chrome")
            for width in [390, 1440]:
                context = browser.new_context(viewport={"width": width, "height": 1000})
                blocked = []
                context.add_init_script(CSP_PROBE)

                context.route("**/*", request_guard(blocked))
                page = context.new_page()
                page.set_default_timeout(10000)
                errors = []
                page.on("pageerror", lambda e, messages=errors: messages.append(str(e)))
                response = page.goto(origin + "/", wait_until="domcontentloaded")
                assert response.header_value("content-security-policy") == csp
                assert_script_policy(page)
                assert page.locator(".entry").count() == 20
                page.locator("#query").fill("zzz-no-match")
                assert page.locator(".empty").is_visible()
                page.locator("#query").fill("咖啡")
                assert page.locator(".entry:not([hidden])").count() == 1
                page.locator("#query").fill("")
                page.locator('[data-k="电商"]').click()
                assert page.locator(".entry:not([hidden])").count() == 10
                page.locator('[data-k=""]').click()
                page.locator("#industry").select_option("家具家居")
                assert page.locator(".entry:not([hidden])").count() == 1
                page.locator("#industry").select_option("")
                for mode in ["header", "footer", ""]:
                    page.locator('[data-mode="' + mode + '"]').click()
                    src = page.locator("[data-slug=shop-coffee] img").get_attribute("src")
                    assert ("-" + mode + "-live-" if mode else "-live-") in src
                page.locator("[data-select=shop-coffee]").click()
                assert page.locator("[data-select=shop-coffee]").get_attribute("aria-pressed") == "true"
                page.locator("#listBtn").click()
                assert "--slug shop-coffee" in page.locator("#command").input_value()
                page.locator("#part").select_option("header")
                assert "--only header" in page.locator("#command").input_value()
                page.locator("#choices [data-close]").click()
                assert (
                    page.locator("[data-slug=shop-coffee] a[download]").get_attribute("href")
                    == "packages/shop-coffee.json"
                )
                with context.expect_page() as popup:
                    page.locator("[data-slug=shop-coffee] .cover").click()
                live = popup.value
                live.wait_for_url(entries["shop-coffee"]["url"], wait_until="domcontentloaded")
                assert live.locator("h1").first.inner_text() == "早啊，"
                live.close()
                assert page.url == origin + "/"
                assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
                page.screenshot(path=str(work / f"catalog-root-{width}.png"), full_page=False)
                assert_script_policy(page)
                if not root_only:
                    response = page.goto(origin + "/sites/", wait_until="domcontentloaded")
                    assert response.header_value("content-security-policy") == csp
                    assert_script_policy(page)
                    assert page.locator("main article").count() == 92
                    page.locator("#query").fill("昼火")
                    page.wait_for_timeout(500)
                    assert 0 < page.locator("main article:not([hidden])").count() < 92
                    page.locator("#query").fill("")
                    page.wait_for_timeout(500)
                    assert page.locator("main article:not([hidden])").count() == 92
                    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
                    page.screenshot(path=str(work / f"catalog-sites-{width}.png"), full_page=False)
                    assert_script_policy(page)
                # 模拟缓存旧根页：同源iframe中的兼容页必须将顶层带到真实站点。
                page.goto(origin + "/cached.html", wait_until="commit")
                page.wait_for_url(target, wait_until="domcontentloaded", timeout=45000)
                assert urlsplit(page.url).path == "/atelier-shop-coffee/story"
                assert not errors, errors
                results.append(
                    {
                        "width": width,
                        "rootCards": 20,
                        "siteCards": 0 if root_only else 92,
                        "cachedFrameTarget": page.url,
                        "blockedWrites": len(blocked),
                    }
                )
                context.close()
            browser.close()
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
    report = {
        "passed": True,
        "rootOnly": root_only,
        "aliases": len(aliases),
        "results": results,
        "csp": {"enforced": True, "scriptHashes": hashes["hashes"]},
    }
    save(work / ("verify-root.json" if root_only else "verify-all.json"), report)
    print(json.dumps(report, ensure_ascii=False))
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, default=DEFAULT)
    parser.add_argument("--root-only", action="store_true")
    args = parser.parse_args()
    verify(args.work.resolve(), args.root_only)
