"""固定来源目录的主题资料索引、可续传下载和静态检查；不运行第三方代码。"""

from __future__ import annotations

import argparse
import fcntl
import hashlib
import io
import json
import re
import stat
import threading
import time
import zipfile
from collections import Counter
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import UTC, datetime
from html import escape
from pathlib import Path, PurePosixPath
from urllib.parse import unquote, urljoin, urlsplit

import requests
from lxml import html

ORIGIN = "https://down.cheshirex.com"
ROOT = ORIGIN + "/WordPress/Themes/"
DEFAULT_WORK = Path(__file__).resolve().parents[2] / "tmp/theme-library"
STATIC = frozenset(
    [
        ".php",
        ".js",
        ".ts",
        ".css",
        ".scss",
        ".less",
        ".html",
        ".htm",
        ".json",
        ".xml",
        ".txt",
        ".md",
        ".csv",
        ".yaml",
        ".yml",
        ".ini",
        ".pot",
        ".po",
        ".mo",
        ".dat",
        ".png",
        ".jpg",
        ".jpeg",
        ".webp",
        ".gif",
        ".svg",
        ".avif",
        ".ico",
        ".woff",
        ".woff2",
        ".ttf",
        ".otf",
    ]
)
AV = frozenset(
    [
        ".mp3",
        ".mp4",
        ".m4a",
        ".m4v",
        ".mov",
        ".wav",
        ".ogg",
        ".oga",
        ".ogv",
        ".flac",
        ".aac",
        ".webm",
        ".avi",
        ".midi",
        ".mid",
    ]
)
MAX_UNPACKED = 2 * 1024**3
MAX_MEMBER = 128 * 1024**2
LOCK = threading.Lock()
LOCAL = threading.local()


def stamp():
    return datetime.now(UTC).isoformat()


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")
    tmp.replace(path)


def safe_name(value):
    return re.sub(r"[^\w.-]+", "-", value).strip(".-") or "package"


def allowed(url):
    p = urlsplit(url)
    if (
        p.scheme != "https"
        or p.hostname != "down.cheshirex.com"
        or p.port not in (None, 443)
        or p.username
        or p.password
        or p.query
        or p.fragment
    ):
        raise ValueError("来源URL不在固定白名单内")
    decoded = unquote(p.path)
    if (
        not decoded.startswith("/WordPress/Themes/")
        or ".." in PurePosixPath(decoded).parts
        or "\\" in decoded
    ):
        raise ValueError("来源路径超出主题目录")
    return url


def response(url, **kwargs):
    allowed(url)
    if not hasattr(LOCAL, "session"):
        LOCAL.session = requests.Session()
        LOCAL.session.trust_env = False  # 不读取 .netrc、代理凭据或外部认证环境。
    for _ in range(6):
        r = LOCAL.session.get(url, allow_redirects=False, timeout=(20, 90), **kwargs)
        if r.is_redirect:
            target = allowed(urljoin(url, r.headers["Location"]))
            r.close()
            url = target
            continue
        r.raise_for_status()
        return r
    raise ValueError("目录重定向次数超限")


def listing(text, url):
    """解析 h5ai 的无JS回落表；相对链接只接受当前目录的直接子项。"""
    allowed(url)
    doc = html.fromstring(text)
    entries = []
    for tr in doc.xpath("//tr[td]"):
        links = tr.xpath(
            './td[contains(concat(" ", normalize-space(@class), " "), " fb-n ")]/a[@href]'
        ) or tr.xpath("./td/a[@href]")
        if not links:
            continue
        a = links[0]
        target = urljoin(url, a.get("href"))
        try:
            allowed(target)
        except ValueError:
            continue
        if target == url or not target.startswith(url):
            continue
        tail = unquote(urlsplit(target).path[len(urlsplit(url).path) :]).strip("/")
        if "/" in tail or not tail:
            continue
        cells = [" ".join(td.text_content().split()) for td in tr.xpath("./td")]
        date = tr.xpath('./td[contains(@class,"fb-d")]/text()')
        size = tr.xpath('./td[contains(@class,"fb-s")]/text()')
        entries.append(
            {
                "name": a.text_content().strip(),
                "url": target,
                "directory": target.endswith("/"),
                "mtime": date[0].strip() if date else (cells[-2] if len(cells) > 2 else ""),
                "size": size[0].strip() if size else (cells[-1] if len(cells) > 1 else ""),
            }
        )
    return entries


def read_listing(url, work):
    r = response(url)
    try:
        text = r.text
    finally:
        r.close()
    file = work / "listings" / (hashlib.sha256(url.encode()).hexdigest()[:20] + ".html")
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(text)
    return listing(text, url)


def version(name):
    matches = re.findall(r"(?<!\d)(\d+(?:\.\d+)+)(?!\d)", name)
    return tuple(int(n) for n in matches[-1].split(".")) if matches else ()


def latest(entries):
    candidates = [e for e in entries if e["directory"] or e["name"].lower().endswith(".zip")]
    if not candidates:
        raise ValueError("目录中没有版本目录或ZIP包")
    numbered = [e for e in candidates if version(e["name"])]
    return max(numbered or candidates, key=lambda e: (version(e["name"]), e["mtime"], e["name"]))


def walk_packages(entry, work, depth=0, seen=None):
    if depth > 10:
        raise ValueError("版本子目录超过10层")
    if not entry["directory"]:
        return [entry] if entry["name"].lower().endswith(".zip") else []
    seen = set() if seen is None else seen
    if entry["url"] in seen:
        return []
    seen.add(entry["url"])
    result = []
    for child in read_listing(entry["url"], work):
        if child["directory"]:
            result.extend(walk_packages(child, work, depth + 1, seen))
        elif Path(child["name"]).suffix.lower() == ".zip":
            result.append(child)
    return result


def inventory(work, category=None):
    current = (
        json.loads((work / "inventory.json").read_text())
        if (work / "inventory.json").exists()
        else {"root": ROOT, "themes": []}
    )
    themes = {t["name"]: t for t in current["themes"]}
    entries = read_listing(ROOT, work)
    selected = [e for e in entries if e["directory"] and (category is None or e["name"] == category)]
    if category and not selected:
        raise ValueError("来源没有该主题分类：" + category)
    selected.sort(key=lambda e: (e["name"] != "The7", e["name"]))
    for entry in selected:
        record = dict(entry, checkedAt=stamp())
        try:
            chosen = latest(read_listing(entry["url"], work))
            packages = walk_packages(chosen, work)
            if not packages:
                raise ValueError("最新版本没有ZIP包")
            record.update(
                state="indexed",
                selected=chosen,
                version=".".join(map(str, version(chosen["name"]))),
                packages=packages,
            )
        except (requests.RequestException, ValueError, OSError) as exc:
            record.update(state="failed", error=str(exc))
        themes[entry["name"]] = record
        current.update(themes=list(themes.values()), updatedAt=stamp())
        save(work / "inventory.json", current)
        state = (
            json.loads((work / "download-state.json").read_text())
            if (work / "download-state.json").exists()
            else {}
        )
        report(work, current, state)
        print(
            json.dumps(
                {"stage": "inventory", "theme": entry["name"], "state": record["state"]}, ensure_ascii=False
            ),
            flush=True,
        )
    return current


def checked_zip(path):
    with zipfile.ZipFile(path) as z:
        infos = z.infolist()
        if (
            len(infos) > 100000
            or sum(i.file_size for i in infos) > MAX_UNPACKED
            or any(i.file_size > MAX_MEMBER for i in infos)
        ):
            raise ValueError("ZIP静态检查体积超限")
        bad = z.testzip()
        if bad:
            raise ValueError("ZIP CRC失败：" + bad)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def download_one(package, category, release, work, old, progress=None):
    url = allowed(package["url"])
    name = safe_name(Path(unquote(urlsplit(url).path)).stem) + "-v" + safe_name(release or "latest") + ".zip"
    # 一个版本的不同子目录可含同名包，用URL摘要消除冲突。
    relative = unquote(urlsplit(url).path).split("/")[5:-1]
    if len(relative) > 1:
        name = name[:-4] + "-" + hashlib.sha256(url.encode()).hexdigest()[:8] + ".zip"
    target = work / "packages" / safe_name(category) / name
    target.parent.mkdir(parents=True, exist_ok=True)
    record = dict(package, category=category, release=release, file=str(target.resolve()), checkedAt=stamp())
    if target.exists():
        digest = sha(target)
        if old.get("sha256") and old["sha256"] != digest:
            raise ValueError("已下载原文件SHA变化，保留文件并拒绝覆盖：" + str(target))
        checked_zip(target)
        return dict(record, state="downloaded", bytes=target.stat().st_size, sha256=digest, resumed=True)
    partial = target.with_suffix(".zip.part")
    offset = partial.stat().st_size if partial.exists() else 0
    headers = {"Range": f"bytes={offset}-"} if offset else {}
    with response(url, stream=True, headers=headers) as r:
        append = r.status_code == 206 and offset > 0
        if append and not r.headers.get("Content-Range", "").startswith(f"bytes {offset}-"):
            raise ValueError("续传响应范围不符")
        expected = int(r.headers["Content-Length"]) if r.headers.get("Content-Length", "").isdigit() else None
        count = 0
        notified = 0.0
        with partial.open("ab" if append else "wb") as f:
            for chunk in r.iter_content(64 * 1024):
                if chunk:
                    f.write(chunk)
                    count += len(chunk)
                    if progress and time.monotonic() - notified >= 5:
                        progress(
                            dict(
                                record,
                                state="downloading",
                                bytes=(offset if append else 0) + count,
                                expectedBytes=(offset if append else 0) + (expected or 0),
                            )
                        )
                        notified = time.monotonic()
        if expected is not None and count != expected:
            raise ValueError("下载字节数与响应长度不符")
    try:
        checked_zip(partial)
    except (ValueError, zipfile.BadZipFile):
        partial.replace(partial.with_name(partial.name + ".invalid-" + str(time.time_ns())))
        raise
    digest = sha(partial)
    partial.replace(target)
    return dict(record, state="downloaded", bytes=target.stat().st_size, sha256=digest, resumed=offset > 0)


def safe_member(info):
    p = PurePosixPath(info.filename)
    return bool(p.parts) and not (
        p.is_absolute()
        or ".." in p.parts
        or "\\" in info.filename
        or ":" in p.parts[0]
        or stat.S_ISLNK(info.external_attr >> 16)
    )


def inspect_archive(path, work, extract=False):
    checked_zip(path)
    digest = sha(path)
    result = {
        "file": str(path.resolve()),
        "sha256": digest,
        "bytes": path.stat().st_size,
        "checkedAt": stamp(),
        "state": "static-inspected",
        "files": 0,
        "extracted": 0,
        "skippedAV": [],
        "unsafe": [],
        "nestedArchives": [],
        "dataFiles": [],
        "presetTypes": {},
        "demoReferences": [],
        "licenseMarkers": [],
        "converted": False,
    }
    dest = work / "static" / digest[:16]
    budget = [0]

    def scan(z, prefix="", depth=0):
        for info in z.infolist():
            if info.is_dir():
                continue
            result["files"] += 1
            name = prefix + info.filename
            if not safe_member(info):
                result["unsafe"].append(name)
                continue
            suffix = PurePosixPath(info.filename).suffix.lower()
            if suffix in AV:
                result["skippedAV"].append(name)
                continue
            if suffix not in STATIC and suffix != ".zip":
                continue
            budget[0] += info.file_size
            if budget[0] > MAX_UNPACKED or info.file_size > MAX_MEMBER:
                raise ValueError("嵌套静态提取总量超限")
            data = z.read(info)
            if suffix == ".zip":
                result["nestedArchives"].append(name)
                if depth < 3:
                    with zipfile.ZipFile(io.BytesIO(data)) as nested:
                        scan(nested, name[:-4] + "/", depth + 1)
                continue
            if extract:
                output = dest / name
                if not output.resolve().is_relative_to(dest.resolve()):
                    raise ValueError("静态提取目录含越界软链接：" + name)
                output.parent.mkdir(parents=True, exist_ok=True)
                if output.exists() and output.read_bytes() != data:
                    raise ValueError("静态提取路径冲突：" + name)
                output.write_bytes(data)
                result["extracted"] += 1
            if (
                suffix in {".xml", ".json", ".dat", ".css", ".php", ".txt", ".html"}
                and len(data) <= 4 * 1024**2
            ):
                text = data.decode("utf-8", errors="replace")
                kind = ""
                if suffix == ".xml" and ("<wp:post_type>" in text or "wordpress.org/export/" in text):
                    kind = "wxr"
                elif suffix in {".json", ".dat"} and (
                    "elementor" in text.lower() or "content" in text and "settings" in text
                ):
                    kind = "elementor-data"
                elif suffix in {".json", ".dat"}:
                    kind = "structured-data"
                elif suffix == ".css" and re.search(r"--[\w-]+\s*:", text):
                    kind = "css-variables"
                if kind:
                    result["presetTypes"][kind] = result["presetTypes"].get(kind, 0) + 1
                    result["dataFiles"].append(
                        {
                            "path": name,
                            "type": kind,
                            "bytes": len(data),
                            "sha256": hashlib.sha256(data).hexdigest(),
                        }
                    )
                if re.search(r"(?i)(purchase.?code|license.?key|activation.?code)", text):
                    result["licenseMarkers"].append(name)
                for ref in re.findall(r'https?://[^\s\'"<>\\]+', text):
                    if (
                        re.search(r"(?i)(demo|prebuilt|starter|template|import)", ref)
                        and ref not in result["demoReferences"]
                        and len(result["demoReferences"]) < 100
                    ):
                        result["demoReferences"].append(ref)

    with zipfile.ZipFile(path) as z:
        scan(z)
    if extract:
        result["staticDirectory"] = str(dest.resolve())
    save(work / "inspections" / (digest + ".json"), result)
    return result


def report(work, inv, state):
    rows = []
    for theme in inv.get("themes", []):
        packages = [state.get("entries", {}).get(p["url"], {}) for p in theme.get("packages", [])]
        types = Counter()
        for p in packages:
            types.update(p.get("inspection", {}).get("presetTypes", {}))
        rows.append(
            "<tr>"
            + "".join(
                "<td>" + escape(str(v)) + "</td>"
                for v in (
                    theme["name"],
                    theme.get("version", ""),
                    sum(p.get("bytes", 0) for p in packages),
                    (
                        f"{sum(p.get('state') == 'downloaded' for p in packages)}/{len(packages)} 包；"
                        + (
                            "主题资料齐备"
                            if packages and all(p.get("state") == "downloaded" for p in packages)
                            else "尚未齐备"
                        )
                    ),
                    dict(types),
                    sum(len(p.get("inspection", {}).get("dataFiles", [])) for p in packages),
                    sum(len(p.get("inspection", {}).get("demoReferences", [])) for p in packages),
                    theme.get("error", "") or "; ".join(p.get("error", "") for p in packages),
                )
            )
            + "</tr>"
        )
    page = (
        '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="refresh" content="15"><title>主题资料清单</title><style>body{font:15px system-ui;max-width:1400px;margin:40px auto;padding:0 20px;background:#faf9f5;color:#25241f}table{border-collapse:collapse;width:100%}td,th{padding:12px;border-bottom:1px solid #ddd;text-align:left;overflow-wrap:anywhere}p{line-height:1.8}</style><h1>主题资料清单</h1><p>已拿到数据仅指包内静态文件已通过检查，不代表已转换或导入。远程地址仅作静态线索，尚未获取；公开数据可由后续资料任务直接读取，实际访问失败时另记响应状态。原始压缩包不在此页面公开。</p><p><a href="index.html">刷新进度</a> · <a href="native/index.html">原生样式提取结果（独立任务生成）</a></p><div style="overflow-x:auto"><table><thead><tr>'
        + "".join(
            "<th>" + v + "</th>"
            for v in [
                "主题",
                "版本",
                "下载字节",
                "检查状态",
                "包内资料类型",
                "已拿到数据文件",
                "尚未获取的远程线索",
                "问题",
            ]
        )
        + "</tr></thead><tbody>"
        + "".join(rows)
        + "</tbody></table></div>"
    )
    (work / "index.html").write_text(page)


def package_priority(package, theme):
    path = unquote(urlsplit(package["url"]).path).lower()
    attachment = bool(re.search(r"/(?:plugins?|addons?|extensions?)/|(?:^|[-_])child(?:[-_.]|$)", path))
    size = re.fullmatch(r"([\d.]+)\s*([KMGT]?)B?", package.get("size", "").strip(), re.IGNORECASE)
    estimated = (
        float(size[1]) * 1024 ** ("KMGT".index(size[2].upper()) + 1)
        if size and size[2]
        else (float(size[1]) if size else float("inf"))
    )
    return attachment, estimated, theme["name"], package["name"]


def download(work, category=None, exclude=()):
    inv = json.loads((work / "inventory.json").read_text())
    file = work / "download-state.json"
    state = json.loads(file.read_text()) if file.exists() else {"entries": {}}
    tasks = [
        (p, t)
        for t in inv["themes"]
        if t.get("state") == "indexed"
        and t["name"] not in exclude
        and (category is None or t["name"] == category)
        for p in t.get("packages", [])
    ]

    tasks.sort(key=lambda item: package_priority(*item))

    def update(p, result):
        with LOCK:
            state["entries"][p["url"]] = result
            state["updatedAt"] = stamp()
            save(file, state)
            report(work, inv, state)

    def job(p, t):
        failures = []
        for attempt in range(1, 4):
            try:
                result = download_one(
                    p,
                    t["name"],
                    t.get("version", ""),
                    work,
                    state["entries"].get(p["url"], {}),
                    lambda value: update(p, value),
                )
                result["inspection"] = inspect_archive(Path(result["file"]), work, extract=True)
                result["attempts"] = attempt
                break
            except (requests.RequestException, ValueError, OSError, zipfile.BadZipFile, RuntimeError) as exc:
                failures.append(str(exc))
                result = dict(
                    p,
                    category=t["name"],
                    state="failed",
                    error=str(exc),
                    checkedAt=stamp(),
                    attempts=attempt,
                    attemptErrors=failures[:],
                )
                if not isinstance(exc, (requests.RequestException, OSError)) or attempt == 3:
                    break
                update(p, dict(result, state="retrying"))
                time.sleep(min(2**attempt, 4))
        update(p, result)
        print(
            json.dumps(
                {
                    "stage": "download",
                    "theme": t["name"],
                    "state": result["state"],
                    "file": result.get("file"),
                    "error": result.get("error"),
                },
                ensure_ascii=False,
            ),
            flush=True,
        )

    with (work / ".download.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        with ThreadPoolExecutor(max_workers=2) as pool:
            for task in as_completed([pool.submit(job, p, t) for p, t in tasks]):
                task.result()
    return 1 if any(state["entries"].get(p["url"], {}).get("state") == "failed" for p, _ in tasks) else 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["inventory", "download", "inspect"])
    parser.add_argument("--work", type=Path, default=DEFAULT_WORK)
    parser.add_argument("--category")
    parser.add_argument("--exclude-category", action="append", default=[])
    parser.add_argument("--inventory-first", action="store_true")
    parser.add_argument("--archive", type=Path)
    parser.add_argument("--extract", action="store_true")
    args = parser.parse_args()
    work = args.work.resolve()
    work.mkdir(parents=True, exist_ok=True)
    if args.command == "inventory":
        inventory(work, args.category)
        return 0
    if args.command == "download":
        if args.inventory_first:
            inventory(work, args.category)
        return download(work, args.category, args.exclude_category)
    if args.archive is None:
        parser.error("inspect需要--archive")
    result = inspect_archive(args.archive.resolve(), work, args.extract)
    print(
        json.dumps(
            {
                k: v
                for k, v in result.items()
                if k in {"file", "bytes", "files", "extracted", "presetTypes", "staticDirectory"}
            },
            ensure_ascii=False,
        )
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
