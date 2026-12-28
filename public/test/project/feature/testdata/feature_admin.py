"""真实后台项目、站点与导航开关验收。"""
import os
import sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

origin, project, site, cookie = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get("GOWP_CHROME","/usr/bin/google-chrome"),
                                 args=["--disable-background-networking","--no-sandbox"])
    staff = browser.new_context(viewport={"width":1366,"height":920},locale="zh-CN")
    staff.route("**/*",lambda route:route.continue_() if urlsplit(route.request.url).netloc==urlsplit(origin).netloc else route.abort())
    name,value=cookie.split("=",1)
    staff.add_cookies([{"name":name,"value":value,"url":origin}])
    page=staff.new_page()
    page.on("dialog",lambda d:d.accept())
    errors=[]
    page.on("pageerror",lambda err:errors.append(str(err)))
    page.set_default_timeout(8500)
    path=origin+"/admin/project/features?projectId="+project+"&siteId="+site
    media=origin+"/admin/media/optimization"
    assert page.request.get(media).status==403
    response=page.goto(path)
    assert response.ok,(response.status,page.locator("body").inner_text()[:440])
    expect(page.locator('[name="projectBits"]')).to_have_count(24)
    expect(page.locator('[name="siteBits"]')).to_have_count(22)
    expect(page.locator('[name="siteBits"]:checked')).to_have_count(0)
    def save(revision):
        with page.expect_response(lambda r:r.url.endswith("/admin/project/features/save")) as saved:
            page.locator("#feature-save [type=submit]").click()
            confirm=page.locator('[role="dialog"]:visible button:visible, dialog:visible button:visible')
            if confirm.count():
                confirm.last.click()
        r=saved.value
        assert r.ok and r.headers.get("x-ui-action")=="1",(r.status,r.text()[:250])
        expect(page.locator('#feature-save [name=revision]')).to_have_value(str(revision))
    def control(name,bit):
        return page.locator('[name='+name+'][value="'+str(bit)+'"]')
    menu=page.locator('a[href="/admin/giftcards"]')
    expect(menu).to_have_count(0)
    for bit in [1,2,4,8,16,1024,524288]:
        control("projectBits",bit).check()
        if bit not in [16,1024,524288]:
            control("siteBits",bit).check()
    save(2)
    expect(page.locator('[name="siteBits"]:checked')).to_have_count(4)
    expect(menu.first).to_be_attached()
    expect(control("siteBits",1024)).to_have_count(0)
    for width in [1366,390]:
        page.set_viewport_size({"width":width,"height":920})
        assert page.reload().ok
        if width<1024:
            page.wait_for_function("document.querySelector('.subnav').getBoundingClientRect().right < 1")
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"),width
        if shots:=os.environ.get("GOWP_FEATURE_SHOTS"):
            page.screenshot(path=os.path.join(shots,"features-"+str(width)+".png"))
    assert page.goto(media).ok
    expect(page.locator("#media-scope option")).to_have_count(1)
    expect(page.locator("#media-scope")).to_have_value(project)
    assert page.goto(path).ok
    control("projectBits",524288).uncheck()
    control("projectBits",1).uncheck()
    save(3)
    expect(control("siteBits",1)).to_be_checked()
    expect(menu).to_have_count(0)
    assert page.request.get(media).status==403
    assert not errors,errors
    print("工程、本站选择与全局导航热更新通过，1366 / 390")
    browser.close()
