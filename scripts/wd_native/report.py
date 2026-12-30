"""导出静态的批处理看板和机器可读进度，不将源资料和服务日志放进演示站。"""

from collections import Counter
from datetime import datetime
from html import escape
from pathlib import Path
from string import Template

from branding import BRANDS
from sources import read, save

LABELS = {
    "accepted": "原有样本",
    "waiting": "等待资源",
    "downloading": "下载中",
    "ready": "等待转换",
    "branding": "生成标志",
    "catalog": "整理商品",
    "convert": "转换页面",
    "verify": "隔离导入与浏览器验证",
    "pack": "打包中",
    "passed": "技术检查通过",
    "failed": "技术检查阻塞",
}
TEMPLATE = Path(__file__).with_name("progress.html")


def snapshot(root, config, versions):
    entries = []
    for slug, version in versions.items():
        local = root / "work" / slug
        entry = {"slug": slug, "title": version["title"], "base": version["base"]}
        if slug in config.get("accepted", {}):
            original = Path(config["accepted"][slug])
            status = "accepted" if original.is_file() else "failed"
            entry.update(state=status, brand={"pottery": "陶序", "plants": "植间"}.get(slug, slug))
            if not original.is_file():
                entry["error"] = "未找到原有样本包"
        else:
            entry.update(state="waiting", brand=BRANDS[slug][0])
            media = local / "download.json"
            state = local / "status.json"
            if media.exists():
                entry.update(read(media))
            if state.exists():
                record = read(state)
                if entry["state"] == "ready" or record["state"] == "passed":
                    entry.update(record)
            if (
                entry["state"] == "passed"
                and not (Path(config["output"]) / entry["folder"] / "index.html").is_file()
            ):
                entry.update(state="failed", error="离线交付目录已移动或缺失")
        # 旧批次技术状态与WD原版结构还原分开记录，不写回来源状态或accepted配置。
        original_sample = slug in config.get("accepted", {})
        entry["structureState"] = "pending-review" if original_sample else "pending-rework"
        entry["structureLabel"] = "原有样本待单独核验" if original_sample else "WD原版结构待重做"
        entry["implementation"] = "original-sample" if original_sample else "generic-layout-rebuild"
        entries.append(entry)
    return entries


def report(root, config, versions):
    output = Path(config["output"])
    output.mkdir(parents=True, exist_ok=True)
    entries = snapshot(root, config, versions)
    counts = Counter(item["state"] for item in entries)
    stamp = datetime.now().astimezone().isoformat(timespec="seconds")
    structure_counts = Counter(item["structureState"] for item in entries)
    save(
        output / "进度.json",
        {
            "updated": stamp,
            "counts": counts,
            "structureCounts": structure_counts,
            "scope": {
                "implementation": "generic-layout-rebuild",
                "technicalMeaning": "通过仅代表隔离导入、静态编译和交互检查",
                "structureMeaning": "WD原版页眉、页面布局及样式结构未完成还原验收",
                "fidelityWork": "tmp/wd-fidelity",
                "firstTheme": "furniture2",
            },
            "items": entries,
        },
    )
    rows = []
    previews = []
    order = [
        "failed",
        "verify",
        "convert",
        "catalog",
        "pack",
        "branding",
        "downloading",
        "passed",
        "accepted",
        "ready",
        "waiting",
    ]
    for item in sorted(entries, key=lambda x: order.index(x["state"])):
        slug, state = item["slug"], item["state"]
        badge = (
            "ok"
            if state in ["passed", "accepted"]
            else ("error" if state == "failed" else ("idle" if state in ["ready", "waiting"] else "active"))
        )
        links = ""
        if state == "passed":
            base = escape(item["folder"])
            previews.append(
                (
                    item.get("at", 0),
                    (
                        f'<article><a href="{base}/index.html"><img width="1440" height="950" loading="lazy" src="{base}/home-1440.jpg" alt="{escape(item["brand"])}旧通用布局首页">'
                        f'<b>{escape(item["brand"])}</b></a><a href="{base}/home-390.jpg">手机截图</a></article>'
                    ),
                )
            )
            links = (
                f'<a href="{base}/index.html">旧结果预览</a><a href="{base}/theme.zip" download>旧重建包</a>'
            )
        if state == "accepted":
            original = Path(config["accepted"][slug])
            site = original.parent / slug.capitalize() / "index.html"
            links = f'<a href="{site.as_uri()}">预览</a><a href="{original.as_uri()}" download>原生包</a>'
        if item.get("error"):
            links = f"<details><summary>查看原因</summary><pre>{escape(item['error'])}</pre></details>"
        assets = str(item["images"]) + " 张图片" if "images" in item else "—"
        if item.get("products"):
            assets += " · " + str(item["products"]) + " 件商品"
        rows.append(
            f"<li><div><b>{escape(item['brand'])}</b><small>{escape(item['title'])}</small></div>"
            f'<span class="{badge}">{LABELS[state]}<small class="structure">{escape(item["structureLabel"])}</small></span><span>{assets}</span><div>{links}</div></li>'
        )
    page = Template(TEMPLATE.read_text()).substitute(
        updated=stamp[:19].replace("T", " "),
        total=len(entries),
        passed=counts["passed"],
        accepted=counts["accepted"],
        ready=sum("images" in x for x in entries),
        errors=counts["failed"],
        rows="\n".join(rows),
    )
    if previews:
        strip = (
            '<h2>旧通用布局结果 · 技术回看</h2><section aria-label="旧批量技术结果预览">'
            + "".join(card for _, card in sorted(previews, reverse=True)[:12])
            + "</section>"
        )
        page = page.replace("<!--gallery-->", strip)
    temp = output / ".index.tmp"
    temp.write_text(page, encoding="utf8")
    temp.replace(output / "index.html")
    return counts
