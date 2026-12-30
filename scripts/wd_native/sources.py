"""只读取本地 WXR 与自有配置。只从演示资源域下载静态图片和字体。"""

import csv
import hashlib
import json
import logging
import os
import re
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urlsplit

import requests
from lxml import etree
from PIL import Image

RASTER = {".jpg", ".jpeg", ".webp", ".png", ".gif", ".avif"}
FONTS = {".woff", ".woff2"}
HOSTS = {"dummy.xtemos.com", "woodmart.xtemos.com"}
LIMIT = 32 * 1024 * 1024
LOCAL = threading.local()


def read(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def save(path, data):
    path.parent.mkdir(exist_ok=True, parents=True)
    temp = path.with_name(f".{path.name}.{os.getpid()}.part")
    temp.write_text(json.dumps(data, ensure_ascii=False, separators=(",", ":")), encoding="utf8")
    temp.replace(path)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def name_ok(name):
    if not isinstance(name, str) or not re.fullmatch("[a-z0-9_-]+", name):
        raise ValueError(f"主题目录名非法 {name!r}")
    return name


def settings(config):
    opts = read(config)
    versions = {name_ok(k): v for k, v in read(Path(opts["versions"])).items() if v["type"] == "version"}
    for version in versions.values():
        name_ok(version["base"])
    return opts, versions


def parse(directory, prefix="content-elementor"):
    records, refs = [], {}
    xml = directory / (prefix + ".xml")
    if not xml.exists():
        raise FileNotFoundError(xml)
    for f in [*sorted(directory.glob(prefix + "-images*.xml")), xml]:
        tree = etree.parse(str(f), etree.XMLParser(no_network=True, resolve_entities=False))
        for item in tree.findall("./channel/item"):

            def field(key, element=item):
                return element.findtext("{http://wordpress.org/export/1.2/}" + key, "")

            raw = field("attachment_url")
            key = field("post_id")
            if raw:
                if not key.isdecimal():
                    raise ValueError(f"{f} 媒体编号非法 {key}")
                refs[key] = re.sub("^http://", "https://", raw.strip())
            if f == xml:
                records.append(
                    {
                        "origin": directory.name,
                        "name": item.findtext("title"),
                        "kind": field("post_type"),
                        "id": key,
                        "slug": field("post_name"),
                        "parent": field("post_parent"),
                        "desc": item.findtext("{http://purl.org/rss/1.0/modules/content/}encoded"),
                        "taxonomy": [
                            [t.get("domain"), t.get("nicename"), t.text] for t in item.findall("category")
                        ],
                        "meta": {
                            field("meta_key", m): field("meta_value", m) for m in item.findall("{*}postmeta")
                        },
                    }
                )
    return records, refs


def fill_missing(data, records, refs):
    """同一演示的不同编辑器导出编号各异，只按同一商品与规格回填无来源的缩略图。"""
    cache, fallback = {}, {}
    for r in records:
        thumb = r["meta"].get("_thumbnail_id", "")
        if (
            r["kind"] not in ("product", "product_variation")
            or not thumb.isdecimal()
            or thumb == "0"
            or thumb in refs
            or not r["slug"]
        ):
            continue
        origin = r["origin"]
        for prefix in ("content", "content-gutenberg"):
            directory = data / origin
            if not (directory / (prefix + ".xml")).is_file():
                continue
            if (origin, prefix) not in cache:
                cache[origin, prefix] = parse(directory, prefix)
            alternate, media = cache[origin, prefix]

            def attrs(row):
                return {k: v for k, v in row["meta"].items() if k.startswith("attribute_")}

            def identity(row, collection):
                if row["kind"] == "product":
                    return row["slug"]
                parent = next(
                    (
                        p
                        for p in collection
                        if p["kind"] == "product"
                        and p["id"] == row["parent"]
                        and p["origin"] == row["origin"]
                    ),
                    None,
                )
                if parent and parent["slug"] and attrs(row):
                    return (parent["slug"], attrs(row), row["name"])
                return None

            key = identity(r, records)
            matches = [
                other
                for other in alternate
                if other["kind"] == r["kind"] and key and key == identity(other, alternate)
            ]
            if len(matches) != 1:
                continue
            alt_id = matches[0]["meta"].get("_thumbnail_id")
            url = media.get(alt_id)
            if url and media_kind(url) == "image":
                refs[thumb] = url
                fallback[thumb] = {"slug": r["slug"], "source": prefix, "id": alt_id, "url": url}
                break
    return fallback


def media_kind(url):
    u = urlsplit(url)
    if u.scheme != "https" or u.netloc not in HOSTS:
        raise ValueError(f"不支持的资源来源 {url}")
    ext = Path(u.path).suffix.lower()
    if ext in RASTER or ext == ".svg":
        return "image"
    if ext in FONTS:
        return "font"
    return "skipped"


def check_file(path, ext):
    if not 0 < path.stat().st_size <= LIMIT:
        raise ValueError("资源超出字节限制")
    if ext in FONTS:
        with path.open("rb") as f:
            if f.read(4) not in (b"wOFF", b"wOF2"):
                raise ValueError("字体签名不匹配")
    elif ext == ".svg":
        doc = etree.parse(str(path), etree.XMLParser(no_network=True, resolve_entities=False))
        if etree.QName(doc.getroot()).localname != "svg":
            raise ValueError("SVG 格式不符")
    else:
        with Image.open(path) as image:
            image.verify()


class Store:
    def __init__(self, root):
        self.root = root
        root.mkdir(parents=True, exist_ok=True)
        self.known = {}

    def path(self, url):
        raw = Path(urlsplit(url).path).name
        safe = re.sub("[^a-zA-Z0-9_.-]", "-", raw)[-140:]
        return self.root / (hashlib.sha256(url.encode()).hexdigest()[:24] + "-" + safe)

    def reuse(self, old):
        for table in sorted(old.glob("*/*.csv")):
            with table.open(encoding="utf-8-sig") as stream:
                for row in csv.DictReader(stream):
                    if not row.get("文件名") or not row.get("SHA256"):
                        continue
                    url = row["源文件"]
                    if media_kind(url) == "skipped":
                        continue
                    file = table.parent / Path(row["文件名"]).name
                    dest = self.path(url)
                    if not dest.exists() and file.is_file() and sha(file) == row["SHA256"]:
                        part = dest.with_suffix(".part")
                        part.write_bytes(file.read_bytes())
                        part.replace(dest)

    def fetch(self, url):
        kind = media_kind(url)
        if kind == "skipped":
            return {"url": url, "kind": kind}
        if url in self.known:
            return self.known[url]
        path = self.path(url)
        part = path.with_name(path.name + ".part")
        if not hasattr(LOCAL, "client"):
            LOCAL.client = requests.Session()
        for attempt in range(3):
            try:
                if not path.exists():
                    with LOCAL.client.get(
                        url, timeout=(8, 35), allow_redirects=False, stream=True
                    ) as response:
                        if response.status_code != 200:
                            raise ValueError(f"HTTP {response.status_code}")
                        with part.open("wb") as f:
                            for chunk in response.iter_content(65536):
                                if f.tell() + len(chunk) > LIMIT:
                                    raise ValueError("文件过大")
                                f.write(chunk)
                    check_file(part, path.suffix.lower())
                    part.replace(path)
                else:
                    try:
                        check_file(path, path.suffix.lower())
                    except Exception:
                        path.rename(path.with_name(path.name + ".invalid"))
                        raise
                result = {
                    "url": url,
                    "file": str(path),
                    "kind": kind,
                    "size": path.stat().st_size,
                    "sha256": sha(path),
                }
                self.known[url] = result
                return result
            except (
                requests.RequestException,
                OSError,
                ValueError,
                etree.XMLSyntaxError,
                SyntaxError,
            ) as error:
                part.unlink(missing_ok=True)
                if attempt == 2:
                    return {"url": url, "kind": kind, "error": str(error)[:350]}
                time.sleep(2**attempt)


SLIDE_IMAGE = re.compile(r'"url";s:\d+:"([^"]+)";s:2:"id";(?:i:|s:\d+:")(\d+)')


def slide_refs(records):
    """新版本的页设置优先于旧 image 字段，不反序列化 PHP 对象。"""
    for r in records:
        if r["kind"] != "woodmart_slide":
            continue
        meta = r["meta"]
        chosen = SLIDE_IMAGE.findall(meta.get("_elementor_page_settings", ""))
        if not chosen:
            chosen = SLIDE_IMAGE.findall(meta.get("image", ""))
        for slot in ("bg_image_desktop", "bg_image_mobile", "bg_image_tablet"):
            chosen.extend(SLIDE_IMAGE.findall(meta.get(slot, "")))
        for raw, key in chosen:
            url = re.sub("^http://", "https://", raw)
            if urlsplit(url).hostname in HOSTS and media_kind(url) == "image":
                yield key, url


def supplement(work):
    data = read(work / "raw.json")
    manifest = read(work / "media.json")
    extra = {i: url for i, url in slide_refs(data["records"]) if i not in manifest}
    if not extra:
        return
    store = Store(work.parents[1] / "cache")
    for key, url in extra.items():
        row = store.fetch(url)
        if "error" in row:
            raise ValueError("轮播背景缺失 " + str(row))
        manifest[key] = row
        data["files"][key] = row["file"]
    state = read(work / "download.json")
    state["images"] = len(data["files"])
    save(work / "raw.json", data)
    save(work / "media.json", manifest)
    save(work / "download.json", state)


def optional_json(path):
    # 部分演示包用空文件或空数组表示无媒体覆盖，损坏的非空 JSON 仍需报错。
    if not path.exists() or path.stat().st_size == 0:
        return {}
    value = read(path)
    return {} if value == [] else value


def collect(work, opts, slug, version, store, pool):
    base = version["base"]
    data = Path(opts["data"])
    records, refs = parse(data / base)
    more, overrides = parse(data / slug)
    refs.update(overrides)
    records.extend(more)
    images = optional_json(data / slug / "images-elementor.json")
    if not isinstance(images, dict):
        raise TypeError("媒体替换表格式错误")
    for r in records:
        group = {"product": "products", "post": "blog", "portfolio": "portfolio"}.get(r["kind"])
        replace = (images.get(group) or {}).get(r["slug"])
        if replace:
            r["meta"]["_thumbnail_id"] = str(replace)
    fallback = fill_missing(data, records, refs)
    save(work / "substitutions.json", fallback)
    if not refs or not records:
        raise ValueError("来源文档为空")
    jobs = list(dict.fromkeys(refs.values()))
    found = {}
    for row in pool.map(store.fetch, jobs):
        found[row["url"]] = row
    manifest = {k: found[url] for k, url in refs.items()}
    save(work / "media.json", manifest)
    failed = {k: v["error"] for k, v in manifest.items() if "error" in v}
    if failed:
        raise ValueError(f"{len(failed)} 项资源获取失败，见 media.json {str(failed)[:240]}")
    files = {k: v["file"] for k, v in manifest.items() if v["kind"] == "image"}
    save(
        work / "raw.json",
        {
            "slug": slug,
            "title": version["title"],
            "base": base,
            "seed": opts["seed"],
            "options": optional_json(data / slug / "options-elementor.json"),
            "images": images,
            "files": files,
            "records": records,
        },
    )
    return {
        "images": len(files),
        "fonts": sum(x["kind"] == "font" for x in manifest.values()),
        "skipped": sum(x["kind"] == "skipped" for x in manifest.values()),
    }


def acquire(config, keys):
    import fcntl

    opts, versions = settings(config)
    root = config.parent
    with (root / "download.lock").open("a") as lock, ThreadPoolExecutor(max_workers=4) as pool:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        store = Store(root / "cache")
        if opts.get("existing"):
            store.reuse(Path(opts["existing"]))
        first = ["keyboards", "perfumes", "pets", "vegetables", "furniture2"]
        order = list(dict.fromkeys(first + list(versions)))
        errors = []
        for slug in keys or [k for k in order if k in versions and k not in opts.get("accepted", {})]:
            work = root / "work" / name_ok(slug)
            state = work / "download.json"
            save(state, {"state": "downloading", "at": time.time()})
            try:
                counts = collect(work, opts, slug, versions[slug], store, pool)
                save(state, dict(state="ready", at=time.time(), **counts))
                print(slug, counts, flush=True)
            except Exception as e:
                logging.getLogger(__name__).exception("获取主题资源失败")
                errors.append(slug)
                save(state, {"state": "failed", "at": time.time(), "error": str(e)[:500]})
        print("下载结束", len(store.known), "失败", errors, flush=True)
        return int(bool(errors))


if __name__ == "__main__":
    sys.exit(acquire(Path(sys.argv[1]).resolve(), sys.argv[2:]))
