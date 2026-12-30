"""以实际CSS输出验证所有设备隐藏组合及原display，包含小数视口边界。"""

import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

content = Path(sys.argv[1]).read_text()


def check(frame, width):
    bit = 1 if width > 1024 else 2 if width > 767 else 4
    records = frame.locator("[data-mask]").evaluate_all(
        "els=>els.map(e=>({mask:Number(e.dataset.mask),mode:e.dataset.mode,display:getComputedStyle(e).display}))"
    )
    for row in records:
        expected = (
            "none"
            if row["mask"] & bit
            else ("flex" if bit == 1 else "grid" if bit == 2 else "inline-flex")
            if row["mode"] == "authored"
            else row["mode"]
        )
        assert row["display"] == expected, (width, row, expected)
    assert len(records) == 32


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
    page = browser.new_page(viewport={"width": 1440, "height": 900})
    page.set_content(content)
    for width in [390, 767, 768, 1024, 1025, 1440]:
        page.set_viewport_size({"width": width, "height": 900})
        check(page, width)
    page.set_viewport_size({"width": 1600, "height": 900})
    for width in [767.5, 1024.5]:
        page.evaluate(
            "args=>{const f=document.createElement('iframe');f.style.width=args.width+'px';f.style.border='0';f.srcdoc=args.content;document.body.append(f)}",
            {"width": width, "content": content},
        )
        frame = page.frames[-1]
        frame.locator("[data-mask]").first.wait_for(state="attached")
        check(frame, width)
    browser.close()
