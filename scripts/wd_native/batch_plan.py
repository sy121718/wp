"""通用 WD 队列的来源能力计划、内容指纹和只读媒体缓存。"""

import csv
import fcntl
import hashlib
import json
import re
import threading
from pathlib import Path
from urllib.parse import urlsplit

from sources import Store, check_file, media_kind, name_ok, read, sha

ROOT = Path(__file__).resolve().parents[2]
PIPELINE = "wd-universal-v1"
SCAN_FORMAT = "wd-source-scan-v1"
WIDTHS = (1440, 768, 390)


class StaleInputError(RuntimeError):
    """执行期间输入变化，旧指纹不能记为验证通过。"""


def digest(value):
    return hashlib.sha256(
        json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()
    ).hexdigest()


def compiler_inputs(root=ROOT):
    groups = {
        "converter": ["scripts/wd_native"],
        "builder": ["pkg/builder", "internal/builder"],
        "runtime": ["pkg/view", "internal/templates/components"],
        "entities": [
            "internal/module/project",
            "internal/module/product",
            "internal/module/page",
            "internal/module/presentation",
            "internal/module/contenttemplate",
        ],
        "snapshots": ["public/schema", "public/lang"],
    }
    suffixes = {
        ".py",
        ".go",
        ".gotxt",
        ".html",
        ".js",
        ".ts",
        ".css",
        ".json",
        ".sql",
        ".svg",
        ".png",
        ".jpg",
        ".jpeg",
        ".woff",
        ".woff2",
    }

    def relevant(path):
        return (
            path.is_file()
            and path.suffix in suffixes
            and not path.name.endswith(("_test.py", "_test.go", ".test.cjs"))
            and path.name not in {"report.py", "progress.html"}
            and "__pycache__" not in path.parts
        )

    hashes = {}
    for key, trees in groups.items():
        paths = sorted({p for tree in trees for p in (root / tree).rglob("*") if relevant(p)})
        if key == "runtime":
            paths += [
                p
                for p in (
                    root / "internal/templates/src/js/enhance.ts",
                    root / "internal/templates/static/js/enhance.js",
                )
                if p.is_file()
            ]
        hashes[key] = digest({str(p.relative_to(root)): sha(p) for p in sorted(set(paths))})
    hashes["modules"] = digest({p.name: sha(p) for p in (root / "go.mod", root / "go.sum") if p.is_file()})
    return hashes


def code_fingerprint(root=ROOT):
    return digest(compiler_inputs(root))


def configuration(path):
    config = read(path)
    if config.get("pipeline") != PIPELINE:
        raise ValueError("需要 wd-universal-v1 新配置；旧批次只可读取报告，不能继续执行旧转换队列")
    root = path.resolve().parent
    protected = [ROOT / "tmp/wd-batch", ROOT / "tmp/wd-fidelity"]
    protected.extend(Path(x).resolve() for x in config.get("readOnlyRoots", []))
    for old in protected:
        if root == old.resolve() or root.is_relative_to(old.resolve()):
            raise ValueError("禁止在受保护的旧目录写入：" + str(root))
    if not (root / "work").resolve().is_relative_to(root):
        raise ValueError("工作目录指向新根目录之外，禁止写入历史目录")
    output = Path(config.get("output", root / "output")).resolve()
    if not output.is_relative_to(root) or output == root:
        raise ValueError("通用输出必须位于新工作根目录的子目录")
    config["output"] = str(output)
    cache = Path(config.get("cache", root / "cache")).resolve()
    if not cache.is_relative_to(root) or cache == root:
        raise ValueError("可写cache必须位于本轮新根目录内")
    config["cache"] = str(cache)
    if not config.get("sourceVersion"):
        raise ValueError("缺少本批 sourceVersion，不能将旧来源快照默认为当前版本")
    versions = {
        name_ok(k): v for k, v in read(Path(config["versions"])).items() if v.get("type") == "version"
    }
    if not versions:
        raise ValueError("版本表没有主题")
    from source_defaults import source_versions, theme_root

    theme = theme_root(Path(config["data"]).resolve())
    if not theme:
        raise ValueError("来源不是可识别的授权主题目录")
    registered = {k: v for k, v in source_versions(theme).items() if v.get("type") == "version"}
    if versions.keys() != registered.keys() or any(
        versions[k].get("base") != registered[k].get("base") for k in registered
    ):
        raise ValueError("版本表与当前包注册快照不符，请从当前来源重新生成，不能沿用旧批次清单")
    config["_themeRoot"] = str(theme)
    config["_registrySHA256"] = sha(theme / "inc/configs/versions.php")
    config["_themeStyleSHA256"] = sha(theme / "style.css")
    for v in versions.values():
        name_ok(v["base"])
    return config, versions


def documents(theme):
    docs = theme.get("documents", [])
    if not isinstance(docs, list):
        raise TypeError("documents 必须是来源扫描文档列表")
    return [
        d
        for d in docs
        if (d.get("selection") == "selected" and d.get("active", True))
        or d.get("activity") == "globalConditional"
    ]


def source_nodes(doc):
    def walk(items):
        for n in items:
            yield n
            yield from walk(n.get("children") or [])

    return walk(doc.get("nodes") or [])


def analyze_theme(theme, assess):
    findings, issues = [], list(theme.get("issues", []))
    selected = documents(theme)
    for doc in selected:
        integration = (
            "native-inline-nav-panel"
            if doc.get("role") == "menu-block"
            else ("source-template-portability" if doc.get("activity") == "globalConditional" else None)
        )
        if integration:
            verdict = assess("integration", integration, doc.get("settings") or {})
            references = [r for r in theme.get("references", []) if r.get("target") == doc["key"]]
            field = (
                next((r["field"] for r in references if r.get("field")), None)
                or doc.get("conditionSource")
                or doc.get("sourceField")
                or next((n.get("sourceField") for n in source_nodes(doc)), "")
            )
            findings.append(
                {
                    **verdict,
                    "document": doc["key"],
                    "scope": doc.get("scope"),
                    "documentRole": doc.get("role"),
                    "sourceField": field,
                    "nodeID": doc.get("nodeID"),
                    "targetSourceField": doc.get("sourceField"),
                    "references": references,
                    "settingsKeys": [],
                }
            )
        for n in source_nodes(doc):
            header = (
                n.get("domain") == "header"
                or doc.get("kind") in {"header", "whb"}
                or doc.get("role") == "header"
            )
            if header:
                domain, kind = "header", n.get("widgetType") or n.get("type") or n.get("elType")
            elif n.get("elType") in {"section", "column", "container"}:
                domain, kind = "layout", n["elType"]
            else:
                domain, kind = "widget", n.get("widgetType") or n.get("elType")
            verdict = assess(domain, kind or "", n.get("settings") or {})
            if verdict.get("status") not in {"mapped", "partial", "blocked"}:
                raise ValueError("能力判定返回无效状态 " + str(verdict))
            findings.append(
                {
                    **verdict,
                    "document": doc["key"],
                    "scope": doc.get("scope"),
                    "documentRole": doc.get("role"),
                    "sourceField": n.get("sourceField", doc.get("sourceField", "")),
                    "nodeID": n.get("nodeID"),
                    "settingsKeys": sorted((n.get("settings") or {}).keys()),
                }
            )
    if not selected:
        issues.append({"severity": "error", "field": "documents", "reason": "没有选中的活动来源文档"})
    blockers = [x for x in findings if x["status"] == "blocked"]
    blockers += [x for x in issues if x.get("severity") == "error" and x.get("scope") != "inventory"]
    partial = [x for x in findings if x["status"] == "partial"]

    def missing_popup_candidate(issue):
        if not (
            issue.get("code") == "missing-popup-content"
            and issue.get("structureCandidateAllowed") is True
            and issue.get("widgetType") == "wd_popup"
            and issue.get("targetKind") == "cms_block"
        ):
            return False
        return any(
            n.get("widgetType") == "wd_popup"
            and n.get("nodeID") == issue.get("nodeID")
            and str((n.get("settings") or {}).get("content")) == issue.get("targetID")
            and n.get("sourceField", "") + ".settings.content" == issue.get("field")
            for doc in selected
            for n in source_nodes(doc)
        )

    return {
        "slug": theme["slug"],
        "sourceHashes": theme.get("sourceHashes", {}),
        "documents": theme.get("documents", []),
        "requirements": theme.get("requirements", {}),
        "pageHeaders": theme.get("pageHeaders", {}),
        "references": theme.get("references", []),
        "findings": findings,
        "issues": issues,
        "blockers": blockers,
        "partial": partial,
        "structureLimitations": [x for x in blockers if missing_popup_candidate(x)],
        "candidate": not blockers,
        "fieldAuditState": "pending",
        "structureBlockers": [
            x
            for x in blockers
            if not missing_popup_candidate(x)
            and (
                x.get("scope") not in {"template", "page"}
                or x.get("documentRole") in {"home", "header", "footer", "prefooter"}
            )
        ],
        "coverage": {
            "selectedDocuments": len(selected),
            "inventoryDocuments": len(theme.get("documents", [])) - len(selected),
            "activeComponents": len(findings),
            "activeWidgetTypes": len({x["type"] for x in findings if x["domain"] == "widget"}),
            "byScope": {
                scope: {
                    status: sum(x.get("scope") == scope and x["status"] == status for x in findings)
                    for status in ("mapped", "partial", "blocked")
                }
                for scope in ("home", "page", "template", "global")
            },
        },
    }


def input_fingerprint(theme, config, code_sha):
    seed = Path(config["seed"])
    return digest(
        {
            "source": theme,
            "sourceVersion": config["sourceVersion"],
            "codeSHA256": code_sha,
            "seedSHA256": config.get("_seedSHA256") or sha(seed),
            "registrySHA256": config.get("_registrySHA256"),
            "themeStyleSHA256": config.get("_themeStyleSHA256"),
            "brand": config.get("brands", {}).get(theme["slug"]),
            "widths": WIDTHS,
        }
    )


def outputs_match(record, work):
    outputs = record.get("outputs") or {}
    return bool(outputs) and all(
        (work / name).is_file() and sha(work / name) == value for name, value in outputs.items()
    )


def stage_current(record, fingerprint, work):
    return (
        record.get("status") == "passed"
        and record.get("fingerprint") == fingerprint
        and outputs_match(record, work)
    )


class OfflineStore:
    """复用有来源的文件；缺失或损坏直接返回错误，绝不启动下载。"""

    def __init__(self, roots):
        self.roots = list(dict.fromkeys(Path(x).resolve() for x in roots))
        self.index = {}
        for root in self.roots:
            for table in sorted(root.glob("*/media.json")):
                for row in read(table).values():
                    if row.get("url") and row.get("file"):
                        self.index.setdefault(row["url"], []).append(row)
            for table in sorted(root.glob("*/*.csv")):
                with table.open(encoding="utf-8-sig") as stream:
                    for row in csv.DictReader(stream):
                        if row.get("源文件") and row.get("文件名") and row.get("SHA256"):
                            self.index.setdefault(row["源文件"], []).append(
                                {
                                    "url": row["源文件"],
                                    "file": str(table.parent / Path(row["文件名"]).name),
                                    "sha256": row["SHA256"],
                                }
                            )

    def fetch(self, url):
        kind = media_kind(url)
        if kind == "skipped":
            return {"url": url, "kind": kind}
        rows = list(self.index.get(url, []))
        raw = Path(urlsplit(url).path).name
        filename = (
            hashlib.sha256(url.encode()).hexdigest()[:24] + "-" + re.sub("[^a-zA-Z0-9_.-]", "-", raw)[-140:]
        )
        rows.extend({"file": str(root / filename)} for root in self.roots)
        errors = []
        for row in rows:
            file = Path(row["file"])
            if not file.is_file():
                continue
            actual = sha(file)
            if row.get("sha256") and actual != row["sha256"]:
                errors.append("缓存摘要不符 " + str(file))
                continue
            try:
                check_file(file, file.suffix.lower())
            except (ValueError, OSError, SyntaxError) as error:
                errors.append(str(error))
                continue
            return {
                "url": url,
                "file": str(file.resolve()),
                "kind": kind,
                "size": file.stat().st_size,
                "sha256": actual,
                "provenance": "read-only-cache",
            }
        return {"url": url, "kind": kind, "error": "; ".join(errors) or "本地缓存缺失，未执行网络下载"}


class CacheFirstStore(OfflineStore):
    """旧目录只读；只有显式授权缺口获取时才写本轮cache。"""

    def __init__(self, roots, writable_root, allow_fetch=False):
        writable_root = Path(writable_root).resolve()
        super().__init__([writable_root, *roots])
        self.writable_root = writable_root
        self.allow_fetch = allow_fetch
        self.writer = Store(writable_root)
        self.fetch_slots = threading.BoundedSemaphore(2)

    def fetch(self, url):
        # media_kind在网络调用前实施既有域名、类型白名单；音视频及活动源码均不下载。
        cached = super().fetch(url)
        if not cached.get("error") or not self.allow_fetch:
            return cached
        locks = self.writable_root / "locks"
        locks.mkdir(exist_ok=True)
        with (locks / (hashlib.sha256(url.encode()).hexdigest() + ".lock")).open("a") as guard:
            fcntl.flock(guard, fcntl.LOCK_EX)
            cached = super().fetch(url)
            if not cached.get("error"):
                return cached
            self.writer.known.pop(url, None)
            with self.fetch_slots:
                result = self.writer.fetch(url)
            if not result.get("error"):
                result = dict(result, provenance="authorized-cache-fetch")
                self.index.setdefault(url, []).append(result)
            return result


def resource_snapshot(work, analysis):
    """仅包含该站来源清单、品牌文件及实际引用字体，不扫描共享cache目录。"""
    from fetch_fonts import font_snapshot

    rows = []
    for key, item in sorted(read(work / "media.json").items()):
        if item.get("kind") == "skipped":
            continue
        file = Path(item["file"])
        actual = sha(file)
        if actual != item["sha256"]:
            raise ValueError("本站媒体摘要变化：" + key)
        rows.append({"key": key, "url": item["url"], "file": str(file.resolve()), "sha256": actual})
    source = read(work / "source.json")
    for key in ("logo", "mark", "logo-light"):
        if source.get("brand", {}).get(key):
            file = Path(source["brand"][key])
            rows.append({"key": "brand:" + key, "file": str(file.resolve()), "sha256": sha(file)})
    fonts = font_snapshot(analysis.get("requirements", {}).get("fonts", []), work / "fonts")
    for name, value in fonts["files"].items():
        rows.append({"key": "font:" + name, "file": str((work / "fonts" / name).resolve()), "sha256": value})
    out = {"format": "wd-theme-resources-v1", "files": rows, "fonts": fonts}
    out["sha256"] = digest(out)
    return out


def resources_current(work):
    path = work / "resources.json"
    if not path.is_file() or not (work / "analysis.json").is_file():
        return False
    try:
        return digest(resource_snapshot(work, read(work / "analysis.json"))) == digest(read(path))
    except (ValueError, OSError, KeyError):
        return False
