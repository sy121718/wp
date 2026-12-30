"""扫描授权本地 WD 来源，不执行 PHP/JS、不下载媒体、不导入转换器。"""

import argparse
import json
from collections import Counter
from pathlib import Path

from source_defaults import source_versions, theme_root
from source_graph import index_source
from sources import name_ok, parse, read, save, sha


def scan_sources(data: Path, versions: dict) -> dict:
    data = data.resolve()
    root = theme_root(data)
    version = None
    if root and (root / "style.css").is_file():
        import re

        match = re.search(r"^\s*Version:\s*(\S+)", (root / "style.css").read_text(), re.MULTILINE)
        version = match[1] if match else None
    output = {
        "format": "wd-source-scan-v1",
        "sourceVersion": (version + " Elementor") if version else "unknown Elementor",
        "themes": [],
    }
    for slug, item in versions.items():
        if item.get("type", "version") != "version":
            continue
        slug = name_ok(slug)
        base = name_ok(item["base"])
        row = {
            "slug": slug,
            "sourceHashes": {},
            "documents": [],
            "requirements": {"widgets": {}, "headers": [], "fonts": [], "footerMode": None},
            "issues": [],
        }
        try:
            records = []
            for origin in dict.fromkeys([base, slug]):
                raw, _ = parse(data / origin)
                records.extend(raw)
            src = {
                "slug": slug,
                "base": base,
                "data": str(data),
                "records": records,
                "options": read(data / slug / "options-elementor.json"),
            }
            result = index_source(src)
            row.update(
                sourceHashes=result.sources,
                documents=result.documents,
                requirements=result.requirements,
                issues=result.issues,
                optionSources=result.option_sources,
                pageHeaders=result.page_headers,
                references=result.references,
                aliases=result.aliases,
                layoutResolution=result.layout_resolution,
            )
            row["activityCounts"] = dict(Counter(d.get("activity", "library") for d in result.documents))
            row["menus"] = result.menus
            row["footerWidgets"] = result.footer_widgets
            row["sidebars"] = result.sidebars
        except (ValueError, TypeError, KeyError, OSError, json.JSONDecodeError) as exc:
            row["issues"].append({"severity": "error", "source": slug, "field": "source", "reason": str(exc)})
            for origin in dict.fromkeys([base, slug]):
                path = data / origin / "content-elementor.xml"
                if path.is_file():
                    row["sourceHashes"][str(path.relative_to(data))] = sha(path)
        output["themes"].append(row)
    return output


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data", required=True, type=Path)
    parser.add_argument("--versions", type=Path)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    versions = read(args.versions) if args.versions else source_versions(theme_root(args.data.resolve()))
    result = scan_sources(args.data, versions)
    save(args.output, result)
    print(
        json.dumps(
            {
                "themes": len(result["themes"]),
                "errors": sum(any(i["severity"] == "error" for i in t["issues"]) for t in result["themes"]),
                "output": str(args.output),
            },
            ensure_ascii=False,
        )
    )


if __name__ == "__main__":
    main()
