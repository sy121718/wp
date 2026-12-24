"""用本地 Chrome 验证资源抽屉、留空地址和导航。只访问 Go 测试启动的临时服务。"""
import os
import sys

from playwright.sync_api import expect, sync_playwright


def create(page, kind, title, address="", parent=""):
    page.locator('[data-drawer-src="/admin/menus/new"]').first.click()
    page.locator("#menu-title").fill(title)
    page.locator("#menu-type").select_option(kind, force=True)
    if parent:
        parent_id = page.locator("#menu-parent option").filter(has_text=parent).first.get_attribute("value")
        page.locator("#menu-parent").select_option(parent_id, force=True)
    if address and kind == "5":
        page.locator("#resource-link").fill(address)
    if address and kind == "2":
        page.locator("#resource-route").select_option(address, force=True)
    with page.expect_navigation(wait_until="networkidle"):
        with page.expect_response(lambda r: r.request.method == "POST" and r.url.endswith("/admin/menus/create")) as response:
            page.locator("#menu-form button[type=submit]").click()
        assert response.value.ok, response.value.status


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"), headless=True)
    page = browser.new_page()
    page.set_default_timeout(8000)
    origin = sys.argv[1]
    page.goto(origin + "/admin/menus")
    for kind, title in [("2", "留空内部资源"), ("5", "留空外链资源")]:
        create(page, kind, title)
        expect(page.locator(".rail [aria-disabled=true]").filter(has_text=title)).to_have_count(1)
    create(page, "1", "空目录测试")
    assert not page.locator(".rail").get_by_text("空目录测试").count()
    create(page, "5", "资料入口", "https://example.org/", "留空内部资源")
    page.locator(".rail button").filter(has_text="留空内部资源").click()
    child = page.locator('.rail a[href="https://example.org/"]')
    expect(child).to_be_visible()
    expect(child).to_have_attribute("target", "_blank")
    assert page.url == origin + "/admin/menus"
    page.keyboard.press("Escape")
    create(page, "2", "无权入口", "GET /admin/probe")
    assert not page.locator('.rail a[href="/admin/probe"]').count()
    assert "/admin/probe" not in page.locator("#admin-command-data").text_content()
    browser.close()
