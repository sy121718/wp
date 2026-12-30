"""校验实际商品卡片净宽、间距、滚动吸附和页面边界。"""

import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
    page = browser.new_page(reduced_motion="reduce")
    page.route(
        "**/*", lambda route: route.continue_() if route.request.url.startswith("file:") else route.abort()
    )
    page.goto(Path(sys.argv[1]).as_uri())
    for width, count, gap in [(1440, 3.7, 20), (900, 3, 20), (390, 2, 10)]:
        page.set_viewport_size({"width": width, "height": 900})
        track = page.locator(".sky-c-list1 .sky-product-list-items")
        track.evaluate(
            "n=>Promise.all(n.getAnimations({subtree:true}).filter(a=>a instanceof CSSTransition).map(a=>a.finished))"
        )
        track.evaluate("n=>n.scrollLeft=0")
        metrics = track.evaluate("""n=>{
           const r=n.getBoundingClientRect(),a=n.children[0].getBoundingClientRect(),b=n.children[1].getBoundingClientRect();
           return {width:r.width, card:a.width, gap:b.left-a.right, snap:getComputedStyle(n).scrollSnapType,
           child:getComputedStyle(n.children[0]).scrollSnapAlign, overflow:document.documentElement.scrollWidth-innerWidth};
        }""")
        print(width, metrics)
        # 用来源轮播两侧各半间距的槽宽减去内边距，独立验算净卡宽。
        expected = (metrics["width"] + gap) / count - gap
        assert abs(metrics["card"] - expected) < 0.1 and abs(metrics["gap"] - gap) < 0.1, metrics
        assert metrics["overflow"] <= 0 and metrics["snap"] == "x mandatory" and metrics["child"] == "start", (
            metrics
        )
        track.evaluate("n=>n.scrollLeft=n.children[0].getBoundingClientRect().width*.83")
        page.wait_for_function(
            """()=>{const n=document.querySelector('.sky-c-list1 .sky-product-list-items');
           return Math.abs(n.children[1].getBoundingClientRect().left-n.getBoundingClientRect().left)<1;}""",
            timeout=2000,
        )
    browser.close()
