"""读取已编译的本地页面，按真实来源节点采样。只输出校准证据，不升级通过状态。"""

import argparse
import os
from collections import Counter
from pathlib import Path

from playwright.sync_api import sync_playwright
from source_layout import ADAPTERS
from sources import read, save, sha


def collect(d, audit, b):
    slug = d.name
    if slug not in ADAPTERS:
        raise ValueError("结构未适配")
    geom = read(audit / "browser-evidence.json")
    mapping = read(d / "mapping.json")
    proof = read(d / "proof.json")
    roots = read(audit / "sections.json")
    if proof.get("status") != "passed" or proof["sha256"] != sha(d / "theme.json"):
        raise ValueError("尚未完成本版技术核验")
    order = [x["nodeID"] for x in roots]
    if [x["source"] for x in mapping["sections"]] != order:
        raise ValueError("来源根节点顺序不一致")
    compare = (
        [[0], [1, 2, 3], [4], [5, 6, 7], [8, 9], [10], [11], [12], [13], [14, 15], [16]]
        if slug == "furniture2"
        else [[i] for i in range(14)]
    )
    diffs = [
        "公开样本站为 8.6.4 Gutenberg，实际输入为 8.6.11 Elementor。原站厂商品牌按要求替换为本地原创标志。",
        "原生滚动导航、搜索、购物车交互有差异。交易及账户支持页另附，未复原来源站全部独立页面。",
    ]
    if slug == "furniture2":
        diffs += [
            "来源 87a388f 按 ID 排序，15、17 为 Accessories 和 Armchairs，公开版为 Chairs 和 Tables。按 8.6.11 原始 ID 保留。",
            "来源箭头样式 3 未声明手机隐藏，因 390px 遮挡标题，在手机隐藏左右箭头并保留手势和圆点。",
            "末尾 35a30bd 来源显示 330/216px 后渐隐展开。原生仅首段可见，其余通过手风琴展开，尚未等效。",
            "指定组 10+3 个商品与热点用图片、价格快照做结构校准，非导入后实时绑定。",
            "分类图标为原生图片链接组合，非导航组件图片字段。",
        ]
    else:
        diffs += [
            "第三张横幅与首张复用源图，公开版第三张为纯黄。",
            "本版 post16 没有禁用 prefooter，首页末尾与 47 号预页脚各有一次社区区块，公开版只显示一次。",
            "四组商品轮播源均未指定分类，不据相邻标题推测分类或虚构绑定。",
            "源图外溢层与原生组件内部横向滚动存在差异。",
        ]
    out = {
        "slug": slug,
        "structurePassed": False,
        "status": "calibration",
        "technicalVerification": proof["status"],
        "sourceVersion": "8.6.11 Elementor",
        "referenceVersion": "8.6.4 Gutenberg",
        "referenceURL": geom["url"],
        "themeSHA256": proof["sha256"],
        "htmlSHA256": sha(d / "site/index.html"),
        "mappingSHA256": sha(d / "mapping.json"),
        "sourceFields": mapping["sources"],
        "images": mapping["references"],
        "slides": mapping.get("slides", []),
        "sourceRoots": mapping["sections"],
        "sourceOrderMatched": True,
        "header": mapping["header"],
        "footer": mapping["footer"],
        "prefooter": mapping.get("prefooter"),
        "bindingStatus": "pending",
        "bindingsPassed": False,
        "bindings": mapping["sourceBindings"],
        "bindingCounts": dict(Counter(x["field"] for x in mapping["sourceBindings"])),
        "differences": diffs,
        "pendingTruncation": mapping.get("pendingTruncation"),
        "adapterNotes": mapping["downgrades"],
        "widths": [],
    }
    for name in ("brandRoles", "contrastAdjustments", "categoryCountSnapshots"):
        out[name] = mapping.get(name, [])
    for ref in geom["widths"]:
        w = ref["width"]
        page = b.new_page(viewport={"width": w, "height": 1000}, reduced_motion="reduce", has_touch=w < 500)
        page.route(
            "**/*",
            lambda route: (
                route.continue_() if route.request.url.startswith(("file:", "data:")) else route.abort()
            ),
        )
        page.goto((d / "site/index.html").as_uri())
        page.wait_for_timeout(300)
        fonts = page.evaluate(
            """async()=>{await document.fonts.ready;return [...document.fonts].map(f=>({family:f.family,weight:f.weight,status:f.status}))}"""
        )
        if not (d / f"home-{w}.jpg").exists():
            raise ValueError("缺少首屏截图")
        total = page.evaluate("document.documentElement.scrollHeight")
        for top in range(0, total, 740):
            page.evaluate("y=>window.scrollTo({top:y,behavior:'instant'})", top)
            page.wait_for_timeout(85)
        page.evaluate("()=>window.scrollTo({top:0,behavior:'instant'})")
        page.wait_for_timeout(180)
        page.screenshot(path=str(d / f"full-{w}.jpg"), quality=84, full_page=True)

        def dimensions(sel, page=page):
            return page.locator(sel).first.evaluate(
                """n=>{let r=n.getBoundingClientRect(),s=getComputedStyle(n);return {x:r.x,y:r.y,width:r.width,height:r.height,display:s.display,font:s.fontFamily,visible:r.height>0&&r.width>0,margin:s.margin,padding:s.padding}}""",
                timeout=2200,
            )

        rows = []
        for x in mapping["nodes"]:
            if x["source"] == "row":
                rows.append({**x, **dimensions(".sky-c-header-" + x["target"])})
        sections = []
        for source, link, ids in zip(roots, mapping["sections"], compare, strict=True):
            sample = dimensions(".sky-c-" + link["target"])
            first = ref["sections"][ids[0]]
            last = ref["sections"][ids[-1]]
            exp = {"y": first["y"], "height": last["y"] + last["height"] - first["y"]}
            sections.append(
                {
                    **link,
                    "sourceField": source["sourceField"],
                    "native": sample,
                    "referenceBlocks": ids,
                    "publicReference": exp,
                    "delta": {k: round(sample[k] - v, 2) for k, v in exp.items()},
                }
            )
        href = [r["height"] for r in ref["header"] if r["class"].startswith("whb-row ") and r["height"]]
        heights = [r["height"] for r in rows if r["visible"]]
        live = page.evaluate("""()=>{let images=[],families={},shelves=[];for(const n of document.querySelectorAll('[class*=sky-c-wd-node-],header img,footer img')){const style=getComputedStyle(n),r=n.getBoundingClientRect();let url=n.currentSrc||style.backgroundImage;
  if(url&&url!=='none'&&url.length<600)images.push({node:n.className.split(' ')[0],file:url.split('/').pop().replace(/[")]/g,''),position:n.currentSrc?style.objectPosition:style.backgroundPosition,x:r.x,y:r.y,width:r.width,height:r.height});
  if(r.width>0&&n.innerText&&n.innerText.length<140&&!families[style.fontFamily])families[style.fontFamily]={node:n.className.split(' ')[0],sample:n.innerText.slice(0,36),size:style.fontSize,weight:style.fontWeight};}
  for(const n of document.querySelectorAll('.sky-product-list-items')){const r=n.getBoundingClientRect(),a=n.children[0]?.getBoundingClientRect(),s=getComputedStyle(n);
  if(a&&r.width>0&&s.display==='flex')shelves.push({width:r.width,card:a.width,count:n.childElementCount,gap:s.columnGap,snap:s.scrollSnapType,visible:(r.width+parseFloat(s.columnGap))/(a.width+parseFloat(s.columnGap))})}
  return {images,families,shelves,documentWidth:document.documentElement.scrollWidth,documentHeight:document.documentElement.scrollHeight}}""")
        print(
            slug,
            w,
            "页眉行高",
            heights,
            "来源根节点",
            len(sections),
            "已加载字体",
            [f["family"] for f in fonts if f["status"] == "loaded"],
        )
        out["widths"].append(
            {
                "width": w,
                "height": 1000,
                "referenceHeights": href,
                "nativeHeights": heights,
                "rowHeightsMatched": href == heights,
                "rows": rows,
                "sections": sections,
                "fonts": fonts,
                "files": {f"{part}-{w}.jpg": sha(d / f"{part}-{w}.jpg") for part in ["home", "full"]},
                **live,
            }
        )
        page.close()
    save(d / "structure-proof.json", out)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    parser.add_argument("audit", type=Path)
    args = parser.parse_args()
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
        try:
            collect(args.work.resolve(), args.audit.resolve(), browser)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
