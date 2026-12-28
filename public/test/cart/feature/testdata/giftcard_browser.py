"""真实后台发卡充值、发布账号选卡与购物车扣款。"""
import json, os, sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

f = json.load(sys.stdin)
shots = os.getenv("GOWP_GIFT_SHOTS")
def shot(page, name):
    if shots:
        page.screenshot(path=os.path.join(shots,name+".png"),full_page=True)

def response(r):
    assert r.status == 200, (r.url, r.status, r.text()[:300])

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=os.getenv("GOWP_CHROME","/usr/bin/google-chrome"),args=["--no-sandbox"])
    staff = browser.new_context(ignore_https_errors=True)
    name, token = f["cookie"].split("=",1)
    staff.add_cookies([{"name":name,"value":token,"url":f["admin"]}])
    admin = staff.new_page()
    admin.on("dialog",lambda d:d.accept())
    admin.on("pageerror",lambda e:print(e))
    admin.set_default_timeout(5000)
    path = f["admin"]+"/admin/giftcards?projectId="+f["project"]+"&siteId="+f["site"]
    response(admin.goto(path))
    def write(action, values):
        form = admin.locator('form[action="/admin/giftcards/'+action+'"]')
        for key, value in values.items():
            form.locator("[name="+key+"]").fill(value)
        with admin.expect_response(lambda r:r.url.endswith("/admin/giftcards/"+action)) as saved:
            form.locator("[type=submit]").click()
            confirm = admin.locator('[role="dialog"]:visible button:visible, dialog:visible button:visible')
            if confirm.count(): confirm.last.click()
        response(saved.value)
        assert saved.value.headers.get("x-ui-action")=="1"
        admin.wait_for_load_state("networkidle")
    write("issue",{"userId":f["uid"],"name":"会员礼遇","amount":"30.00","reason":"隔离测试初始授予"})
    admin.locator("details summary").filter(has_text="调整礼品卡").click()
    write("change",{"amount":"1.00","reason":"隔离测试充值"})
    expect(admin.locator("body")).to_contain_text("31.00")
    shot(admin,"admin")
    context=browser.new_context(ignore_https_errors=True,viewport={"width":390,"height":844})
    page=context.new_page()
    page.set_default_timeout(6000)
    page.on("pageerror",lambda e:print(e))
    page.on("response",lambda r:print(r.status,r.url) if r.status>=400 else None)
    response(page.goto(f["origin"]+"/card-payment"))
    form=page.locator('form[data-user-flow="login"]')
    expect(form.get_by_role("button",name="登录",exact=True)).to_be_enabled()
    form.locator("[name=account]").fill(f["buyer"])
    form.locator("[name=password]").fill(f["password"])
    with page.expect_response(lambda r:urlsplit(r.url).path=="/api/site/user/ui/login") as logged:
        form.get_by_role("button",name="登录",exact=True).click()
    response(logged.value)
    expect(page.locator('[data-user-section="account"]')).to_be_visible()
    session=context.request.get(f["origin"]+"/api/site/user/session")
    headers={"X-CSRF-Token":session.headers["x-csrf-token"]}
    response(context.request.post(f["origin"]+"/api/site/cart/add",form={"projectId":f["project"],"variantId":f["variant"],"quantity":"1"},headers=headers))
    page.reload()
    pay=page.locator('form:has(button[data-cart-checkout-quote])')
    for key,val in {"email":f["email"],"name":"收卡会员","phone":"13800000000","address":"隔离测试地址"}.items():
        pay.locator("[name="+key+"]").fill(val)
    pay.locator("button[data-cart-checkout-quote]").click()
    with page.expect_response(lambda r:urlsplit(r.url).path=="/api/site/checkout/payment-methods") as methods:
        pay.locator("[data-cart-payment-start]").click()
    response(methods.value)
    assert "no-store" in methods.value.headers["cache-control"]
    cards=[c for c in methods.value.json()["data"] if c["code"].startswith("gc:")]
    assert len(cards)==1, methods.value.text()
    selector=pay.locator("[name=paymentMethod]")
    if selector.input_value()!=cards[0]["code"]:
        selector.select_option(cards[0]["code"])
    expect(pay.locator("[data-cart-order]")).to_be_enabled()
    shot(page,"checkout")
    with page.expect_response(lambda r:urlsplit(r.url).path=="/api/site/cart/ui/checkout") as ordered:
        pay.locator("[data-cart-order]").click()
    response(ordered.value)
    expect(page.locator("[data-cart-receipt=checkout]")).to_be_visible()
    page.locator('[data-read-src="/api/site/giftcards/card"]').click()
    expect(page.locator("[data-giftcard-card]")).to_contain_text("21.00")
    shot(page,"account")
    browser.close()
