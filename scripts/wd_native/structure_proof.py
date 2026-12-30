"""按来源闭包采样原生根顺序、页眉选择、三端几何和字段证据；不授予人工验收状态。"""

import argparse
import os
from collections import Counter
from pathlib import Path

from batch_plan import PIPELINE, WIDTHS, documents, source_nodes
from sources import read, save, sha


def source_evidence(analysis, mapping):
    selected = documents(analysis)
    homes = [d for d in selected if d.get("role") == "home"]
    roots = [n["nodeID"] for d in homes for n in d.get("nodes", [])]
    mapped = mapping.get("sections", [])
    source_order = [x.get("source", x.get("nodeID")) for x in mapped]
    headers = [d for d in selected if d.get("role") == "header" or d.get("kind") in {"header", "whb"}]
    expected_headers = [d.get("nodeID") for d in headers]
    if len(homes) == 1:
        home = homes[0]
        origin = str(home.get("source", "")).split("/")[0]
        home_header = analysis.get("pageHeaders", {}).get(origin + ":" + str(home.get("nodeID")))
        if home_header:
            expected_headers = [home_header]
    actual_header = mapping.get("header")
    consumed = set()
    for record in mapping.get("fieldMappings", []):
        field = record.get("sourceField")
        if field:
            for key in record.get("fields", []) + record.get("ignoredFields", []):
                consumed.add((field, key))
    unmapped = []
    for doc in selected:
        for node in source_nodes(doc):
            field = node.get("sourceField", "")
            for key in node.get("settings", {}):
                if (field, key) not in consumed:
                    unmapped.append(
                        {
                            "document": doc["key"],
                            "scope": doc.get("scope"),
                            "nodeID": node.get("nodeID"),
                            "sourceField": field,
                            "setting": key,
                        }
                    )
    return {
        "sourceRoots": roots,
        "mappedRoots": source_order,
        "sourceOrderMatched": bool(homes) and roots == source_order,
        "headerSelection": {
            "selected": expected_headers,
            "actual": actual_header,
            "matched": len(expected_headers) == 1 and actual_header == expected_headers[0],
        },
        "fieldCoverage": {
            "meaning": "fields仅代表适配器消费过该键，不等于视觉等效",
            "consumed": len(consumed),
            "unmapped": unmapped,
            "state": "pending-audit" if unmapped else "pending-visual-review",
        },
    }


def collect(work, reference, browser):
    state = read(work / "status.json")
    if state.get("pipeline") != PIPELINE:
        raise ValueError("结构采样只写入本轮独立通用工作目录，不改历史包")
    proof = read(work / "proof.json")
    if (
        proof.get("status") != "passed"
        or proof.get("fingerprint") != state.get("fingerprint")
        or proof.get("sha256") != sha(work / "theme.json")
    ):
        raise ValueError("尚未完成当前输入/代码指纹的技术核验")
    analysis, mapping = read(work / "analysis.json"), read(work / "mapping.json")
    evidence = source_evidence(analysis, mapping)
    out = {
        "pipeline": PIPELINE,
        "slug": work.name,
        "status": "pending-review",
        "structurePassed": False,
        "bindingsPassed": False,
        "bindingStatus": "pending",
        "sourceVersion": state["sourceVersion"],
        "fingerprint": state["fingerprint"],
        "themeSHA256": proof["sha256"],
        "htmlSHA256": sha(work / "site/index.html"),
        "mappingSHA256": sha(work / "mapping.json"),
        "sourceHashes": analysis["sourceHashes"],
        "sourceDocuments": [
            {k: d.get(k) for k in ("key", "scope", "role", "sourceField", "nodeID", "activity")}
            for d in documents(analysis)
        ],
        "bindings": mapping.get("sourceBindings", []),
        "bindingCounts": dict(Counter(x.get("field", "unknown") for x in mapping.get("sourceBindings", []))),
        "templateMappings": mapping.get("templateMappings", []),
        "issues": mapping.get("issues", []),
        "adapterNotes": mapping.get("downgrades", []),
        "reference": reference or None,
        "widths": [],
        **evidence,
    }
    if not evidence["sourceOrderMatched"] or not evidence["headerSelection"]["matched"]:
        out["status"] = "structure-mismatch"
    for width in WIDTHS:
        page = browser.new_page(
            viewport={"width": width, "height": 1000}, reduced_motion="reduce", has_touch=width < 500
        )
        try:
            page.route(
                "**/*",
                lambda route: (
                    route.continue_() if route.request.url.startswith(("file:", "data:")) else route.abort()
                ),
            )
            page.goto((work / "site/index.html").as_uri(), wait_until="load")
            page.evaluate("document.fonts.ready")
            total = page.evaluate("document.documentElement.scrollHeight")
            for top in range(0, total, 740):
                page.evaluate("y=>window.scrollTo({top:y,behavior:'instant'})", top)
                page.wait_for_timeout(60)
            page.evaluate("()=>window.scrollTo({top:0,behavior:'instant'})")
            page.wait_for_timeout(100)
            page.screenshot(path=str(work / f"full-{width}.jpg"), quality=82, full_page=True)
            page.screenshot(path=str(work / f"home-{width}.jpg"), quality=82, full_page=False)
            geometry = []
            for record in mapping.get("nodes", []):
                target = record.get("target")
                if not target:
                    continue
                candidates = [f".sky-c-{target}", f".sky-c-header-{target}", f".sky-c-footer-{target}"]
                locator = next(
                    (page.locator(sel).first for sel in candidates if page.locator(sel).count()), None
                )
                if locator is None:
                    geometry.append({**record, "found": False})
                    continue
                data = locator.evaluate(
                    """n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {x:r.x,y:r.y,width:r.width,height:r.height,display:s.display,visible:r.width>0&&r.height>0,padding:s.padding,margin:s.margin,font:s.fontFamily}}"""
                )
                geometry.append({**record, "found": True, **data})
            ref = next((r for r in (reference or {}).get("widths", []) if r.get("width") == width), None)
            out["widths"].append(
                {
                    "width": width,
                    "height": 1000,
                    "nodes": geometry,
                    "documentWidth": page.evaluate("document.documentElement.scrollWidth"),
                    "fonts": page.evaluate(
                        "()=>[...document.fonts].map(f=>({family:f.family,weight:f.weight,status:f.status}))"
                    ),
                    "referenceGeometry": ref,
                    "referenceStatus": "provided-not-auto-approved" if ref else "not-provided",
                    "files": {
                        f"{kind}-{width}.jpg": sha(work / f"{kind}-{width}.jpg") for kind in ("home", "full")
                    },
                }
            )
        finally:
            page.close()
    save(work / "structure-proof.json", out)
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    parser.add_argument("--reference", type=Path, help="可选的同版本来源几何配置，不使用主题名硬编码对照")
    args = parser.parse_args()
    from playwright.sync_api import sync_playwright

    with sync_playwright() as engine:
        browser = engine.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
        try:
            collect(args.work.resolve(), read(args.reference) if args.reference else None, browser)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
