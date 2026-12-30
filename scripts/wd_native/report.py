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


def legacy_snapshot(root, config, versions):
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


def legacy_report(root, config, versions):
    output = Path(config["output"])
    output.mkdir(parents=True, exist_ok=True)
    entries = legacy_snapshot(root, config, versions)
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
        title="WD 旧批量技术记录",
        heading="WD 旧批量结果与验收边界",
        intro="旧批量结果属于通用布局重建。WD 原版页眉、页面布局及样式结构尚未完成还原验收，不能计为 WD 结构转换完成。",
        accepted_label="原有样本",
        ready_label="本批资源就绪",
        error_label="技术检查阻塞",
        meaning="原技术结果保留：技术检查通过仅表示隔离导入、静态编译和交互检查通过。结构状态独立列出，本批通用重建结果待重做；原有独立样本另行核验。下载和预览仍指向旧结果，不代表 WD 原版结构还原。",
        workmessage="新结构还原在 tmp/wd-fidelity 单独推进，首套为 Furniture2；该工作目录尚未提供可用看板入口。本页只更正验收状态，不重新运行旧批量转换。",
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


UNIVERSAL_LABELS = {
    "waiting": "待分析",
    "analysis": "来源能力分析",
    "blocked": "来源能力阻断",
    "candidate": "可尝试转换",
    "prepare": "获取并冻结本站资料",
    "resources-ready": "本站资源快照就绪",
    "validateCandidate": "布局原生文档校验",
    "catalog": "商品转换",
    "convert": "布局转换",
    "converted": "已生成候选",
    "verify": "隔离验证",
    "structure": "结构证据采样",
    "pack": "导出技术候选",
    "passed": "技术检查通过",
    "failed": "阶段失败可重试",
    "stale": "输入或代码已更新，需重验",
}
AXIS_LABELS = {
    "passed": "技术通过",
    "pending-review": "结构待审核",
    "pending": "真实绑定待核验",
    "not-run": "技术未运行",
    "blocked": "阻断",
    "failed": "失败",
    "stale": "已失效",
    "running": "验证中",
}


def snapshot(root, config, versions):
    if config.get("pipeline") != "wd-universal-v1":
        return legacy_snapshot(root, config, versions)
    from batch_plan import digest

    plan = read(root / "plan.json") if (root / "plan.json").is_file() else {}
    planned = {x["slug"]: x for x in plan.get("themes", [])}
    entries = []
    for slug, version in versions.items():
        target = root / "work" / slug
        latest = planned.get(slug, {})
        item = {
            "slug": slug,
            "title": version["title"],
            "base": version["base"],
            "state": "waiting",
            "brand": BRANDS.get(slug, (slug,))[0],
            "technicalState": "not-run",
            "structureState": "pending-review",
            "bindingsState": "pending",
            "structurePassed": False,
            "bindingsPassed": False,
            "implementation": "source-structure-candidate",
            "currentInputSHA256": latest.get("inputSHA256"),
            "currentCodeSHA256": plan.get("codeSHA256"),
            "fullScopeState": "candidate" if latest.get("candidate") else "blocked",
            "structureScopeState": "candidate" if latest.get("structureCandidate") else "blocked",
            "blockers": latest.get("blockers", []),
            "partial": latest.get("partial", []),
        }
        if target.resolve().is_relative_to(root.resolve()) and (target / "status.json").is_file():
            status = read(target / "status.json")
            expected = digest({"input": latest.get("inputSHA256"), "scope": status.get("scope", "full")})
            valid = status.get("sourceFingerprint") == expected and status.get("codeSHA256") == plan.get(
                "codeSHA256"
            )
            item.update(status)
            if valid:
                item["currentInputSHA256"] = status.get("inputSHA256", latest.get("inputSHA256"))
            if not valid:
                item.update(state="stale", technicalState="stale")
                item.pop("folder", None)
            elif (
                status.get("state") == "passed"
                and not (Path(config["output"]) / status.get("folder", "") / "index.html").is_file()
            ):
                item.update(state="failed", technicalState="failed", error="本版候选文件缺失")
            if (target / "structure-proof.json").is_file() and valid:
                structure = read(target / "structure-proof.json")
                if (
                    structure.get("fingerprint") == status.get("fingerprint")
                    and structure.get("status") == "structure-mismatch"
                ):
                    item["structureState"] = "blocked"
        failure_path = root / "failures" / (slug + ".json")
        if failure_path.is_file():
            failure = read(failure_path)
            if failure.get("codeSHA256") == plan.get("codeSHA256") and failure.get("at", 0) >= item.get(
                "at", 0
            ):
                item.update(failure)
                item.pop("folder", None)
        item.update(structurePassed=False, bindingsPassed=False)
        entries.append(item)
    return entries


def report(root, config, versions):
    if config.get("pipeline") != "wd-universal-v1":
        return legacy_report(root, config, versions)
    output = Path(config["output"])
    output.mkdir(parents=True, exist_ok=True)
    entries = snapshot(root, config, versions)
    stamp = datetime.now().astimezone().isoformat(timespec="seconds")
    counts = Counter(x["state"] for x in entries)
    axes = {
        key: Counter(x[key] for x in entries) for key in ("technicalState", "structureState", "bindingsState")
    }
    save(
        output / "进度.json",
        {
            "pipeline": "wd-universal-v1",
            "updated": stamp,
            "counts": counts,
            "axes": axes,
            "sourceVersion": config["sourceVersion"],
            "items": [
                dict(
                    item,
                    blockers=item.get("blockers", [])[:8],
                    blockerCount=len(item.get("blockers", [])),
                    partial=item.get("partial", [])[:3],
                    partialCount=len(item.get("partial", [])),
                )
                for item in entries
            ],
        },
    )
    rows = []
    for item in entries:
        slug, state = item["slug"], item["state"]
        report_file = output / "reports" / (slug + ".json")
        if not report_file.is_file() or read(report_file) != item:
            save(report_file, item)
        issues = item.get("blockers", [])
        reason = item.get("error") or "; ".join(str(x.get("reason", x)) for x in issues[:5])
        fields = [str(x.get("sourceField", x.get("field", ""))) for x in issues[:5]]
        if fields:
            reason += "\n来源字段：" + ", ".join(fields)
        links = f'<a href="reports/{escape(slug)}.json">状态与来源证据</a>'
        if item.get("folder") and state == "passed":
            base = escape(item["folder"])
            links += f'<a href="{base}/index.html">技术候选预览</a><a href="{base}/candidate.zip" download>技术候选包</a>'
        if reason:
            links += f"<details><summary>阻断或未完成原因</summary><pre>{escape(reason)}</pre></details>"
        axis = "<br>".join(
            escape(label + "：" + AXIS_LABELS.get(item[key], item[key]))
            for label, key in (
                ("技术", "technicalState"),
                ("结构", "structureState"),
                ("绑定", "bindingsState"),
            )
        )
        fingerprint = escape((item.get("currentInputSHA256") or "未生成")[:16])
        css = (
            "error" if state in {"failed", "blocked", "stale"} else ("ok" if state == "passed" else "active")
        )
        rows.append(
            f'<li><div><b>{escape(item["brand"])}</b><small>{escape(item["title"])} / {escape(slug)}</small><small>输入SHA {fingerprint}</small></div><span class="{css}">{UNIVERSAL_LABELS.get(state, state)}<small>{escape(item.get("scope", "full"))} · full来源：{escape(item["fullScopeState"])}</small></span><span>{axis}</span><div>{links}</div></li>'
        )
    page = Template(TEMPLATE.read_text()).substitute(
        title="WD 通用来源转换进度",
        heading="来源能力、技术验证与独立验收",
        intro="逐站按活动来源闭包判定能力；未知组件或布局明确阻断，不使用统一首页或页眉回落。",
        accepted_label="可尝试full转换",
        ready_label="已生成候选",
        error_label="阻断或阶段失败",
        meaning="技术通过仅代表当前输入和代码版本的隔离导入、发布编译与三端交互验证。结构审核、真实业务绑定保持独立状态，均未自动通过。",
        workmessage="structure 范围只生成来源布局候选，目录、来源模板和业务仍未完成；full 范围的技术候选包也不代表完整还原审核。历史已审包及旧批次保持原位，本轮不自动上线。",
        updated=stamp,
        total=len(entries),
        accepted=counts["candidate"],
        ready=counts["converted"],
        passed=axes["technicalState"]["passed"],
        errors=counts["blocked"] + counts["failed"],
        rows="\n".join(rows),
    )
    temp = output / ".index.tmp"
    temp.write_text(page, encoding="utf8")
    temp.replace(output / "index.html")
    return counts
