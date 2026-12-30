"""从当前来源独立导出原生页眉/页脚，不构造首页，不授予整站验收。"""

import argparse
import base64
import fcntl
import hashlib
import json
import logging
import re
import shutil
import subprocess
import sys
from copy import deepcopy
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
NATIVE = HERE.parent / "wd_native"
sys.path.insert(0, str(NATIVE))
from batch_plan import code_fingerprint, digest
from sources import name_ok, read, save, sha

FORMAT = "wd-native-part-export-v1"
LOADED_EXPORT_SHA = sha(Path(__file__))
STORAGE_URL = re.compile(r"/storage/atelier/[^\s\"'<>\\)#?]+")


def load_scan(path):
    paths = [path]
    if path.is_dir():
        paths = (
            [path / "source-scan.json"]
            if (path / "source-scan.json").is_file()
            else sorted(path.glob("*.json"))
        )
    result = {}
    version = None
    for file in paths:
        value = read(file)
        version = value.get("sourceVersion", version)
        for item in value.get("themes", [value] if value.get("slug") else []):
            slug = name_ok(item["slug"])
            if slug in result:
                raise ValueError("扫描来源重复 " + slug)
            result[slug] = item
    if not result:
        raise ValueError("缺少来源扫描记录")
    return result, version


def protect_output(output, inputs):
    output = output.resolve()
    for source in [*(Path(x).resolve() for x in inputs), ROOT / "tmp/wd-batch", ROOT / "tmp/wd-fidelity"]:
        if output == source or output.is_relative_to(source) or source.is_relative_to(output):
            raise ValueError("输出不能覆盖输入或历史目录：" + str(output))
    for name in (".work", ".tools", "history"):
        if not (output / name).resolve().is_relative_to(output):
            raise ValueError("输出子目录越界 " + name)
    marker = output / ".wd-part-export.json"
    if (
        output.exists()
        and any(output.iterdir())
        and (not marker.is_file() or read(marker).get("format") != FORMAT)
    ):
        raise ValueError("非空目录没有本工具标记，拒绝混写：" + str(output))
    output.mkdir(parents=True, exist_ok=True)
    save(marker, {"format": FORMAT})
    return output


def string_fields(value, path="", node_id=None):
    if isinstance(value, dict):
        node_id = value.get("id", node_id)
        for key, item in value.items():
            yield from string_fields(item, path + "." + key, node_id)
    elif isinstance(value, list):
        for index, item in enumerate(value):
            yield from string_fields(item, path + f"[{index}]", node_id)
    elif isinstance(value, str):
        yield path, value, node_id


def dependencies(document, settings, mapping):
    result = []
    for path, value, node in string_fields(document):
        key = re.sub(r"\[\d+\]$", "", path.rsplit(".", 1)[-1])
        if not value:
            continue
        if key in {"link", "href", "url", "buttonLink", "ctaLink"} and not value.startswith(
            ("/storage/atelier/", "data:")
        ):
            result.append(
                {
                    "kind": "link",
                    "path": path,
                    "nodeID": node,
                    "value": value,
                    "bindingState": "fragment-local" if value.startswith("#") else "target-site-review",
                }
            )
        elif key in {
            "pageId",
            "templateId",
            "blockId",
            "panelBlockId",
            "productId",
            "categoryId",
            "pickedIds",
        }:
            result.append(
                {
                    "kind": "entity-reference",
                    "path": path,
                    "nodeID": node,
                    "value": value,
                    "bindingState": "pending",
                }
            )
    for key in ("headerTemplateId", "footerTemplateId"):
        if settings.get(key):
            result.append(
                {
                    "kind": "site-template-placement",
                    "path": "settings." + key,
                    "value": settings[key],
                    "bindingState": "target-site-review",
                }
            )
    result.extend(
        {"kind": "source-binding", **row, "bindingState": "pending"}
        for row in mapping.get("sourceBindings", [])
    )
    return result


def media_closure(document, settings, media):
    strings = [v for _, v, _ in string_fields({"document": document, "settings": settings})]
    expected = {url for text in strings for url in STORAGE_URL.findall(text)}
    available = {row["url"]: row for row in media.values()}
    missing = expected - available.keys()
    if missing:
        raise ValueError("部件媒体依赖缺失 " + str(sorted(missing)))
    result = []
    for url in sorted(expected):
        row = available[url]
        if not row.get("mimeType", "").startswith(("image/", "font/")):
            raise ValueError("部件不接受音视频或活动媒体：" + url)
        raw = base64.b64decode(row["base64"], validate=True)
        if not raw:
            raise ValueError("空部件媒体：" + url)
        result.append(deepcopy(row))
    return result


class Checker:
    def __init__(self, output, native_sha):
        self.native_sha = native_sha
        stamp = digest(
            {"exporter": LOADED_EXPORT_SHA, "checker": sha(HERE / "wd_part_check.go"), "runtime": native_sha}
        )
        tools = output / ".tools"
        tools.mkdir(exist_ok=True)
        self.binary = tools / (stamp + "-check")
        with (tools / "build.lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            metadata = tools / (stamp + ".json")
            valid = (
                self.binary.is_file()
                and metadata.is_file()
                and read(metadata).get("sha256") == sha(self.binary)
            )
            if not valid:
                temp = self.binary.with_suffix(".part")
                subprocess.run(
                    ["go", "build", "-o", str(temp), str(HERE / "wd_part_check.go")], cwd=ROOT, check=True
                )
                if code_fingerprint() != native_sha:
                    temp.unlink(missing_ok=True)
                    raise ValueError("构建校验器期间转换/原生输入变化")
                temp.replace(self.binary)
                save(metadata, {"sha256": sha(self.binary), "nativeCodeSHA256": native_sha})
        self.sha256 = sha(self.binary)

    def __call__(self, document):
        result = subprocess.run(
            [str(self.binary), str(document)], capture_output=True, text=True, check=False
        )
        if result.returncode:
            raise ValueError("原生文档校验失败：" + result.stderr.strip()[-1600:])
        facts = json.loads(result.stdout)
        if facts.get("status") != "passed" or facts.get("documentSHA256") != sha(document):
            raise ValueError("校验器未确认本次文档字节")
        return facts


def archive_role(output, slug, role):
    target = output / slug
    wrapper = target / (role + ".json")
    document = target / (role + "-document.json")
    if wrapper.is_file():
        history = output / "history" / slug / role / sha(wrapper)
        history.mkdir(parents=True, exist_ok=True)
        for file in (wrapper, document):
            if file.is_file():
                dest = history / file.name
                if dest.exists():
                    if sha(dest) != sha(file):
                        raise ValueError("历史部件内容冲突")
                    file.unlink()
                else:
                    file.replace(dest)


def export_theme(
    work, source, source_version, output, checker, factory, native_sha, roles=("header", "footer")
):
    slug = name_ok(work.name)
    target = output / slug
    if not target.resolve().is_relative_to(output):
        raise ValueError("部件目录越过本轮输出根目录")
    target.mkdir(parents=True, exist_ok=True)
    states = []
    inputs = {name: sha(work / name) for name in ("source.json", "catalog.json")}
    base_source = read(work / "source.json")
    if base_source.get("slug") != slug:
        raise ValueError("工作目录与来源slug不符")
    modified = deepcopy(base_source)
    modified["conversionScope"] = "structure"
    modified["fontDownloadAllowed"] = False
    scratch = output / ".work" / slug / digest(inputs)
    fonts = scratch / "fonts"
    if not fonts.resolve().is_relative_to(output):
        raise ValueError("字体暂存目录越界")
    fonts.mkdir(parents=True, exist_ok=True)
    original_fonts = Path(base_source.get("fontDirectory", work / "fonts"))
    for file in sorted(original_fonts.rglob("*")):
        if file.is_file() and file.suffix in {".json", ".woff2", ".woff", ".ttf", ".otf", ".txt", ".css"}:
            dest = fonts / file.relative_to(original_fonts)
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(file, dest)
    modified["fontDirectory"] = str(fonts)
    base = factory(modified, read(work / "catalog.json"), None)
    if base.sections.resolved.sources != source["sourceHashes"]:
        raise ValueError("来源扫描与转换器实际读取的文件摘要不一致")
    for role in roles:
        document_file = target / (role + "-document.json")
        archive_role(output, slug, role)
        try:
            if role == "footer" and source.get("requirements", {}).get("footerMode") == "hidden":
                states.append(
                    {
                        "slug": slug,
                        "role": role,
                        "status": "hidden",
                        "reason": "来源明确隐藏页脚；独立预页脚不混充footer预设",
                        "prefooter": [
                            {k: d.get(k) for k in ("key", "recordId", "sourceField")}
                            for d in source.get("documents", [])
                            if d.get("role") == "prefooter" and d.get("selection") == "selected"
                        ],
                    }
                )
                continue
            theme = deepcopy(base)
            template = theme.source_part(role)
            if template is None:
                states.append(
                    {
                        "slug": slug,
                        "role": role,
                        "status": "hidden",
                        "reason": "来源隐藏或没有该部件，不生成空预设",
                    }
                )
                continue
            document = template["draftDocument"]
            if not document.get("root"):
                raise ValueError("空部件不能作为预设")
            save(document_file, document)
            facts = checker(document_file)
            if facts.get("status") != "passed" or facts.get("documentSHA256") != sha(document_file):
                raise ValueError("校验回执未确认本次文档")
            settings = theme.pack["settings"]
            media = media_closure(document, settings, theme.media)
            trace = theme.sections.report
            record = trace.get(role)
            footer_mode = source.get("requirements", {}).get("footerMode")
            widgets = source.get("footerWidgets")
            if role == "footer" and footer_mode == "widgets":
                if not isinstance(widgets, list):
                    raise ValueError("widgets页脚缺少明确的footerWidgets来源列表")
                record = "widgets"
            selected = [
                d
                for d in source.get("documents", [])
                if d.get("role") == role
                and d.get("selection") == "selected"
                and str(d.get("recordId", d.get("nodeID"))) == str(record)
            ]
            fields = [d.get("sourceField") for d in selected]
            if (
                any(sha(work / name) != value for name, value in inputs.items())
                or code_fingerprint() != native_sha
            ):
                raise ValueError("导出期间来源输入或原生代码变化，未授予通过")
            item = {
                "source": {
                    "slug": slug,
                    "recordId": record,
                    "sourceHashes": source["sourceHashes"],
                    "sourceVersion": source_version,
                    "role": role,
                    "sourceFields": fields,
                    "footerMode": footer_mode if role == "footer" else None,
                    "footerWidgets": widgets if role == "footer" and footer_mode == "widgets" else None,
                },
                "template": template,
                "media": media,
                "settings": settings,
                "fontLicenses": theme.pack.get("fontLicenses", {}),
                "validated": True,
                "dependencies": dependencies(document, settings, trace),
                "sourceTrace": {
                    "nodes": trace.get("nodes", []),
                    "fields": trace.get("fieldMappings", []),
                    "issues": trace.get("issues", []),
                    "references": source.get("references", []),
                    "media": {
                        row["url"]: {
                            **trace.get("references", {}).get(row["url"], {}),
                            "sha256": hashlib.sha256(
                                base64.b64decode(row["base64"], validate=True)
                            ).hexdigest(),
                        }
                        for row in media
                    },
                    "fonts": trace.get("fonts", []),
                    "footerWidgets": source.get("footerWidgets") if role == "footer" else None,
                },
                "verification": {
                    "status": "passed",
                    "method": "builder.ValidatePage",
                    "inputSHA256": digest(template),
                    "documentFile": document_file.name,
                    "documentSHA256": sha(document_file),
                    "nativeCodeSHA256": native_sha,
                    "exporterSHA256": LOADED_EXPORT_SHA,
                    "checker": facts,
                    "technicalPassed": False,
                    "structurePassed": False,
                    "bindingsPassed": False,
                },
            }
            save(target / (role + ".json"), item)
            states.append(
                {
                    "slug": slug,
                    "role": role,
                    "status": "validated-document",
                    "file": slug + "/" + role + ".json",
                    "documentSHA256": sha(document_file),
                }
            )
        except Exception as error:
            logging.getLogger(__name__).exception("部件导出失败 %s/%s", slug, role)
            document_file.unlink(missing_ok=True)
            states.append({"slug": slug, "role": role, "status": "failed", "error": str(error)})
        finally:
            save(target / (role + "-status.json"), states[-1])
    return states


def merge_manifest_items(previous, updates, selected_slugs, roles):
    """局部重跑仅替换选中站点/角色；其他证据保持原样。"""
    selected_slugs, roles = set(selected_slugs), set(roles)
    retained = [
        row
        for row in previous
        if row.get("slug") not in selected_slugs
        or (row.get("role") in {"header", "footer"} and row["role"] not in roles)
    ]
    return [*retained, *updates]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path, help="包含各slug/source.json、catalog.json的根目录")
    parser.add_argument("--scan", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--slugs", nargs="*")
    parser.add_argument("--roles", nargs="+", choices=("header", "footer"), default=["header", "footer"])
    args = parser.parse_args()
    work = args.work.resolve()
    output = protect_output(args.output, [work, args.scan.resolve()])
    scan, version = load_scan(args.scan.resolve())
    before = code_fingerprint()
    from convert import Theme

    if before != code_fingerprint():
        raise ValueError("加载转换器期间代码变化")
    results = []
    with (output / ".export.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        checker = Checker(output, before)
        selected_slugs = args.slugs or sorted(scan)
        prior_manifest = read(output / "manifest.json") if (output / "manifest.json").is_file() else {}
        previous = prior_manifest.get("items", [])
        for slug in selected_slugs:
            name_ok(slug)
            try:
                results.extend(
                    export_theme(work / slug, scan[slug], version, output, checker, Theme, before, args.roles)
                )
            except Exception as error:
                logging.getLogger(__name__).exception("部件来源准备失败 %s", slug)
                for role in args.roles:
                    archive_role(output, slug, role)
                results.append({"slug": slug, "status": "failed", "error": str(error)})
            save(
                output / "manifest.json",
                {
                    "format": FORMAT,
                    "sourceVersion": version,
                    "nativeCodeSHA256": before,
                    "scope": "native-parts-only",
                    "technicalPassed": False,
                    "structurePassed": False,
                    "bindingsPassed": False,
                    "items": merge_manifest_items(previous, results, selected_slugs, args.roles),
                },
            )
    print(
        json.dumps(
            {
                "items": len(results),
                "validated": sum(x["status"] == "validated-document" for x in results),
                "failed": sum(x["status"] == "failed" for x in results),
            },
            ensure_ascii=False,
        )
    )
    return int(any(x["status"] == "failed" for x in results))


if __name__ == "__main__":
    sys.exit(main())
