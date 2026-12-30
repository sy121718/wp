"""真实Chromium验证，全部页面三种宽度扫描，抽查原生目录和商品主任务。"""

import fcntl
import json
import logging
import os
import sys
from pathlib import Path
from urllib.parse import parse_qs

from batch_plan import WIDTHS
from playwright.sync_api import sync_playwright

if not __debug__:
    raise SystemExit("禁止使用 python -O")
work = Path(sys.argv[1])
site = work / "site"
pack = json.loads((work / "theme.json").read_text())
(work / ".verify").mkdir(exist_ok=True)
locks = []
for filename in (
    [".verify/browser.lock"]
    if os.getenv("WD_NATIVE_VERIFY_CHILD") == "1"
    else [".verify.lock", ".verify/browser.lock"]
):
    lock = (work / filename).open("a")
    locks.append(lock)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        raise SystemExit("该工作目录正在验收，禁止并发浏览器写入")
result = {"widths": list(WIDTHS), "interactions": [], "overflow": [], "errors": [], "screenshots": []}


def record(name, width):
    result["interactions"].append({"width": width, "check": name, "passed": True})


try:
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
        for width in result["widths"]:
            page = browser.new_page(
                viewport={"width": width, "height": 1000}, has_touch=width < 500, reduced_motion="reduce"
            )
            page.set_default_timeout(8000)
            errors = []
            page.on("pageerror", lambda e, errors=errors: errors.append(str(e)))

            def ready(page=page):
                page.wait_for_function(
                    """()=>Array.from(document.images).filter(i=>{const r=i.getBoundingClientRect();return r.width>0&&r.height>0&&r.bottom>0&&r.top<innerHeight&&r.left<innerWidth&&r.right>0}).every(i=>i.complete&&i.naturalWidth>0)"""
                )
                page.evaluate("()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))")

            def go(file, page=page, ready=ready, width=width):
                page.goto((site / file).as_uri(), wait_until="load")
                ready()
                assert page.evaluate("document.documentElement.scrollWidth") <= width, f"{file} 首屏溢出"

            go("index.html")
            if width == 1440:
                sources = [m["fileName"] for m in pack["media"] if m.get("mimeType", "").startswith("image/")]
                invalid = page.evaluate(
                    """async names=>{const results=await Promise.all(names.map(async name=>{const img=new Image();img.src=new URL(name,location.href).href;try{await Promise.race([img.decode(),new Promise((_,reject)=>setTimeout(()=>reject(new Error('timeout')),10000))]);return img.naturalWidth>0?null:name}catch{return name}}));return results.filter(Boolean)}""",
                    sources,
                )
                assert not invalid, f"离线图片不能解码 {invalid}"
                result["decodedImages"] = len(sources)

            assert page.locator("header, [role=banner], .sky-nav").count(), "缺少导航"
            images = page.locator("img").all()
            assert any(i.evaluate("e=>e.complete&&e.naturalWidth>0") for i in images), "首页没有成功加载图片"
            page.screenshot(path=str(work / f"home-{width}.jpg"), quality=82, full_page=False)
            result["screenshots"].append(f"home-{width}.jpg")
            slider = page.locator("[data-slider]").first
            if slider.count():
                viewport = slider.locator("[data-viewport]").first
                if viewport.evaluate("el=>el.scrollWidth-el.clientWidth>1"):
                    arrow = slider.locator("[data-next]:visible").first
                    dots = slider.locator(".sky-slider-dot:visible")
                    if arrow.count():
                        arrow.click()
                    else:
                        assert dots.count() > 1, "滚动区没有可见的轮播控制"
                        dots.nth(1).click()
                    page.wait_for_function("el=>el.scrollLeft>1", arg=viewport.element_handle())
                    record("首页轮播切换", width)
                else:
                    assert not slider.locator(
                        "[data-next]:visible,[data-prev]:visible,.sky-slider-dot:visible"
                    ).count(), "无溢出时应隐藏轮播控制"
                    record("所有项已可见，轮播控件收起", width)
            if width < 500:
                burger = page.locator(".sky-nav-burger:visible").first
                if burger.count():
                    burger.click()
                    toggle = page.locator(".sky-nav-toggle:checked")
                    assert toggle.count(), "移动菜单未展开"
                    menu = page.locator('.sky-nav-list a[href="products.html"]:visible').first
                    if menu.count():
                        menu.click()
                        page.wait_for_url("**/products.html")
                        record("移动导航进入目录", width)
            go("products.html")
            cards = page.locator("li[data-quick-view-card]")
            count = cards.count()
            assert count > 0, "目录没有商品卡片"
            first = cards.first
            first.scroll_into_view_if_needed()
            assert first.locator("[data-quick-view]").count() == 1, "商品卡片快览按钮应只有一个"
            if width < 500:
                first.locator(".sky-product-list-media").tap()
            else:
                first.hover()
                first.locator("[data-quick-view]").click()
            modal = page.locator("[data-plan-modal][open]")
            modal.wait_for()
            assert page.locator("dialog[open]").count() == 1, "重复快览弹窗"
            assert modal.locator("input[type=radio]").count() > 0, "快览缺少规格"
            modal.locator(".sky-plan-action").click()
            assert int(page.locator("[data-plan-count]").first.inner_text()) >= 1, "选品未加入清单"
            modal.locator("[data-plan-close]").click()
            record("卡片单按钮、触屏快览、规格加入清单", width)
            search = page.locator("[data-catalog-search-form] input[name=q]").first
            assert search.count(), "目录缺少实际搜索"
            search.fill("__wd_native_no_match_713__")
            page.wait_for_timeout(450)
            assert page.locator("li[data-quick-view-card]:visible").count() == 0, "搜索无结果未生效"
            page.locator("[data-preview-reset]").click()
            page.wait_for_timeout(150)
            assert page.locator("li[data-quick-view-card]:visible").count() == count, "空态恢复失败"
            record("搜索空态和恢复", width)
            filters = page.locator('.sky-product-list-filters a[data-catalog-query*="option."]')
            if filters.count():
                chosen = None
                for link in filters.all():
                    query = parse_qs(link.get_attribute("data-catalog-query"))
                    option = next(((k[7:], v[0]) for k, v in query.items() if k.startswith("option.")), None)
                    if not option:
                        continue
                    expected = sum(
                        any(
                            v["enabled"] and v["optionValues"].get(option[0]) in option[1].split(",")
                            for v in p["variants"]
                        )
                        for p in pack["products"]
                    )
                    if 0 < expected < count:
                        chosen = (link, expected)
                        break
                if chosen:
                    link, expected = chosen
                    if not link.is_visible():
                        page.locator(".sky-product-list-filter-toggle").first.click()
                    link.click()
                    assert page.locator("li[data-quick-view-card]").count() == expected, (
                        "属性筛选数量与导入规格不符"
                    )
                    link.click()
                    assert page.locator("li[data-quick-view-card]").count() == count, "属性筛选撤销失败"
                    toggle = page.locator(".sky-product-list-filter-toggle input")
                    if toggle.count() and toggle.is_checked():
                        apply = page.locator("[data-catalog-apply]:visible")
                        if apply.count():
                            apply.click()
                        else:
                            page.locator(".sky-product-list-filter-toggle").first.click()
                    record("真实规格属性筛选和撤销", width)
            sorting_checked = False
            sort = page.locator("[data-catalog-price-sort]:visible").first
            if sort.count():
                sort.click()
                sorting_checked = True
            else:
                menu = page.locator("[data-catalog-sort]:visible").first
                if menu.count():
                    menu.locator("summary").click()
                    menu.locator("a[data-catalog-query*=priceAsc]").click()
                    sorting_checked = True
            if sorting_checked:
                prices = {}
                for product in pack["products"]:
                    facts = json.loads((work / ".verify" / (product["slug"] + ".fields")).read_text())
                    price = float(facts["product.minPrice"])
                    assert price == min(float(v["price"]) for v in product["variants"] if v["enabled"]), (
                        "原生最低价与导入有效规格价格不符"
                    )
                    prices[product["slug"] + ".html"] = price
                ordered = page.locator("li[data-quick-view-card]").evaluate_all(
                    "els=>els.map(e=>e.dataset.quickUrl)"
                )
                actual_prices = [prices[url] for url in ordered]
                assert actual_prices == sorted(actual_prices), f"排序后导入价格顺序不符 {actual_prices}"
                record("原生有效规格最低价排序", width)
            layouts = page.locator('[data-catalog-query*="layout="]:visible')
            if layouts.count() > 1:
                layouts.last.click()
                assert page.locator(".sky-product-list-items").first.evaluate(
                    'e=>!!e.style.getPropertyValue("--sky-stagger-columns")'
                ), "切列未同步错峰列数"
                record("布局切列及错峰列数", width)
            # 正常动态模式单独实测：真实视口时间线、可读性与 reduce 的样式区别。
            motion_item = page.locator("li[data-quick-view-card]").first
            motion_item.scroll_into_view_if_needed()
            reduced = motion_item.evaluate(
                "e=>({duration:getComputedStyle(e).animationDuration,timeline:getComputedStyle(e).animationTimeline,name:getComputedStyle(e).animationName})"
            )
            page.emulate_media(reduced_motion="no-preference")
            motion_item.scroll_into_view_if_needed()
            page.wait_for_timeout(120)
            normal = motion_item.evaluate(
                "e=>({duration:getComputedStyle(e).animationDuration,timeline:getComputedStyle(e).animationTimeline,name:getComputedStyle(e).animationName,opacity:getComputedStyle(e).opacity,visibility:getComputedStyle(e).visibility})"
            )
            assert float(normal["opacity"]) > 0 and normal["visibility"] == "visible", (
                "正常动效模式商品不可读"
            )
            assert normal["name"] != "none" and normal["timeline"] != "auto", "商品入场缺少CSS视口时间线"
            assert normal["duration"] != reduced["duration"], "减少动效模式未改变入场动画"
            result.setdefault("motion", []).append({"width": width, "normal": normal, "reduced": reduced})
            record("正常动态入场与减少动效差异", width)
            page.emulate_media(reduced_motion="reduce")
            # 默认挑实际有图集、规格数较多的商品，覆盖详情而非造假静态占位。
            item = max(pack["products"], key=lambda p: (len(p["variants"]), len(p["images"])))
            go(item["slug"] + ".html")
            gallery = page.locator(".sky-pg-main").first
            assert gallery.count() and gallery.evaluate("e=>e.naturalWidth>0"), "详情主图加载失败"
            assert page.locator("[data-variant-picker=selector]").count() == 1, "详情缺少原生规格选择"
            selector = page.locator("[data-variant-picker=selector]")
            fields = json.loads((work / ".verify" / (item["slug"] + ".fields")).read_text())
            variants = [v for v in json.loads(fields["product.variants"]) if v["enabled"]]
            actual_ids = selector.locator("[data-variant-row]").evaluate_all(
                "els=>els.map(e=>e.dataset.variantRow)"
            )
            assert set(actual_ids) == {v["id"] for v in variants}, "详情规格行与真实回读SKU不符"
            for variant in variants:
                row = selector.locator('[data-variant-row="' + variant["id"] + '"]')
                assert row.get_attribute("data-variant-sku") == variant["sku"], "详情SKU展示不符"
                assert float(row.get_attribute("data-variant-price-raw")) == float(variant["price"]), (
                    "详情规格价格展示不符"
                )
            target = variants[-1]
            for key, value in target["options"].items():
                radio = selector.locator('input[type=radio][name="' + key + '"][value="' + value + '"]')
                assert radio.count() == 1, "缺少当前真实规格选项"
                if len(variants) == 1:
                    assert radio.is_checked(), "唯一SKU的规格值未自动选中"
                else:
                    radio.check(force=True)
            for key, value in target["options"].items():
                assert (
                    selector.locator('input[type=radio][name="' + key + '"]:checked').input_value() == value
                ), "详情规格切换后选中值不符"
            opener = page.locator("[data-pg-open]").first
            if opener.count():
                opener.click()
                page.locator("dialog[data-pg-dialog][open]").wait_for()
                page.keyboard.press("Escape")
            detail = page.locator("[data-productplan=detail] button").first
            if detail.count():
                detail.click()
                opened = page.locator("[data-plan-modal][open]")
                opened.wait_for()
                for key, value in target["options"].items():
                    assert (
                        opened.locator('input[type=radio][name="' + key + '"]:checked').input_value() == value
                    ), "详情清单未承接所选规格"
                page.keyboard.press("Escape")
            record("商品图集、原生规格和详情清单", width)
            # 全页滚动检查，包含中段、底部、减少动效与页面脚本错误。
            for file in sorted(site.glob("*.html")):
                go(file.name)
                height = page.evaluate("document.documentElement.scrollHeight")
                for y in range(0, height, 760):
                    page.evaluate("(y)=>window.scrollTo(0,y)", y)
                    ready()
                    overflow = page.evaluate("document.documentElement.scrollWidth")
                    assert overflow <= width, f"{file.name} y={y} 横向溢出 {overflow}>{width}"
                result["overflow"].append(
                    {"file": file.name, "width": width, "height": height, "passed": True}
                )
            assert not errors, errors
            page.close()
        browser.close()
    result["passed"] = True
except Exception as error:
    result["passed"] = False
    result["errors"].append(str(error))
    logging.getLogger(__name__).exception("浏览器验证失败")
finally:
    (work / ".verify/browser.json").write_text(json.dumps(result, ensure_ascii=False, indent=2))
print(
    json.dumps(
        {
            "passed": result["passed"],
            "pagesChecked": len(result["overflow"]),
            "interactions": len(result["interactions"]),
        },
        ensure_ascii=False,
    )
)
if not result["passed"]:
    sys.exit(1)
