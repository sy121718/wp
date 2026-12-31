"""从本地同版 WXR、WHB 和主题选项建立结构索引，不隐式猜测来源页面。"""

import base64
import hashlib
import json
import re
import subprocess
from pathlib import Path
from urllib.parse import unquote

from lxml import etree, html
from source_graph import index_source
from sources import sha

DEVICES = (("desktop", ""), ("tablet", "_tablet"), ("mobile", "_mobile"))


def safe_source_key(value):
    """安全键保持原字节；编码或Unicode来源键使用稳定可追溯别名。"""
    if not isinstance(value, str) or not value:
        raise ValueError("来源页面键为空或不是字符串")
    if re.fullmatch(r"[A-Za-z0-9_-]+", value):
        return value
    stem = re.sub(r"[^A-Za-z0-9_-]+", "-", unquote(value)).strip("-") or "source"
    return stem[:48] + "-" + hashlib.sha256(value.encode("utf8")).hexdigest()[:12]


def text(value):
    if not value:
        return ""
    doc = html.fragment_fromstring(str(value), create_parent="div")
    for tag in doc.xpath(".//script|.//style|.//iframe|.//svg"):
        tag.drop_tree()
    for tag in doc.xpath(".//br|.//p|.//li"):
        tag.tail = " " + (tag.tail or "")
    return " ".join(doc.text_content().split())


def number(value, default=None):
    if isinstance(value, dict):
        value = value.get("size")
    if value in ("", None):
        return default
    if not re.fullmatch(r"-?\d+(?:\.\d+)?", str(value)):
        raise ValueError(f"无效的数值 {value}")
    return float(value)


def dim(value):
    if isinstance(value, str):
        typed = re.fullmatch(r"(-?\d+(?:\.\d+)?)(px|em|rem|vh|vw|%)", value.strip())
        if typed:
            return f"{float(typed[1]):g}{typed[2]}"
    size = number(value)
    if size is None:
        return ""
    unit = value.get("unit", "px") if isinstance(value, dict) else "px"
    if unit not in ("px", "em", "rem", "vh", "vw", "%"):
        raise ValueError(f"未支持的尺寸单位 {unit}")
    return f"{size:g}{unit}"


def responsive(props, key, convert=dim, default=None):
    result = {}
    for device, suffix in DEVICES:
        value = props.get(key + suffix)
        if value in ("", None):
            continue
        output = convert(value)
        if output not in ("", None):
            result[device] = output
    if default is not None:
        result.setdefault("desktop", default)
    return result


def edges(values):
    result = {}
    for key in ("top", "right", "bottom", "left"):
        value = values.get(key)
        if value in ("", None):
            continue
        if values.get("unit") == "custom":
            value = str(value).strip()
            if value != "auto" and not re.fullmatch(
                r"-?(?:\d+(?:\.\d+)?|\.\d+)(?:px|em|rem|vh|vw|%)?", value
            ):
                raise ValueError("自定义边距不是安全的数值/单位或auto")
            if value != "auto" and not re.search(r"[a-z%]$", value) and float(value) != 0:
                raise ValueError("非零自定义边距必须有明确CSS单位")
            result[key] = value
        else:
            result[key] = dim({"size": value, "unit": values.get("unit", "px")})
    return result


def fields(row):
    return {k: v["value"] for k, v in row.get("params", {}).items() if isinstance(v, dict) and "value" in v}


def elements(record):
    raw = record["meta"].get("_elementor_data")
    if not raw:
        raise ValueError(f"来源 {record['id']} 缺少 Elementor 结构")
    data = json.loads(raw)
    if not isinstance(data, list) or not data:
        raise ValueError(f"来源 {record['id']} 结构无效")
    return data


def raster(raw):
    """只把无脚本、无外部引用的 SVG 作为内存图像交给系统 librsvg 光栅化。"""
    doc = etree.fromstring(raw, etree.XMLParser(no_network=True, resolve_entities=False, load_dtd=False))
    for e in doc.iter():
        if not isinstance(e.tag, str):
            continue
        if etree.QName(e).localname.lower() in (
            "script",
            "foreignobject",
            "image",
            "iframe",
            "audio",
            "video",
        ):
            raise ValueError("不支持活动或外部 SVG 内容")
        for k, v in e.attrib.items():
            name = etree.QName(k).localname.lower()
            if name.startswith("on") or (name == "href" and not v.startswith("#")):
                raise ValueError("不支持 SVG 外部引用或事件")
    data = etree.tostring(doc)
    if re.search(rb"@import|url\(\s*[^#\s]", data, re.IGNORECASE):
        raise ValueError("不支持外部 SVG 样式")
    return subprocess.run(
        [
            "/usr/bin/python3",
            "-I",
            "-c",
            """import sys, gi
gi.require_version("Rsvg","2.0")
from gi.repository import Rsvg
h=Rsvg.Handle.new_from_data(sys.stdin.buffer.read())
w,hgt=h.get_intrinsic_size_in_pixels()[1:]
if w>4096 or hgt>4096: raise ValueError("图标尺寸超限")
p=h.get_pixbuf()
if p.get_width()*p.get_height()>16777216:raise ValueError("图像超限")
sys.stdout.buffer.write(p.save_to_bufferv("png",[],[])[1])
""",
        ],
        input=data,
        stdout=subprocess.PIPE,
        timeout=8,
        check=True,
    ).stdout


class Assets:
    def asset(self, ref):
        key = str(ref.get("id", "") if isinstance(ref, dict) else ref)
        if key in {"logo", "mark", "logo-light"}:
            path = Path(self.src["brand"][key])
        else:
            if key not in self.src["files"]:
                raise ValueError(f"缺少来源媒体 {key}")
            path = Path(self.src["files"][key])
        ext = path.suffix.lower()
        file = f"wd-{self.slug}-page-{key}" + (".png" if ext == ".svg" else ext)
        url = "/storage/atelier/" + file
        if url not in self.l.media:
            mime = {
                ".jpg": "jpeg",
                ".jpeg": "jpeg",
                ".png": "png",
                ".webp": "webp",
                ".svg": "png",
                ".gif": "gif",
            }[ext]
            raw = path.read_bytes()
            if ext == ".svg":
                raw = raster(raw)
            self.l.media[url] = {
                "url": url,
                "fileName": file,
                "mimeType": "image/" + mime,
                "base64": base64.b64encode(raw).decode(),
            }
            self.report["references"][url] = {"id": key, "source": path.name, "sha256": sha(path)}
        return url

    def fonts(self):
        from fetch_fonts import resolve_fonts
        from source_defaults import theme_root

        directory = Path(self.src["fontDirectory"])
        resolved = self.resolved
        root = theme_root(Path(self.src["data"]))
        result, evidence = resolve_fonts(
            resolved.requirements["fonts"],
            directory,
            [root] if root else [],
            download=bool(self.src.get("fontDownloadAllowed")),
            files=self.src.get("files"),
        )
        for font in result:
            file = directory / Path(font["url"]).name
            self.l.media[font["url"]] = {
                "url": font["url"],
                "fileName": file.name,
                "mimeType": "font/woff2",
                "base64": base64.b64encode(file.read_bytes()).decode(),
            }
        for item in evidence:
            license_text = item.pop("licenseText", "")
            if license_text:
                key = item.get("licenseFile") or ("font-" + item["sha256"][:24] + "-LICENSE.txt")
                self.l.pack.setdefault("fontLicenses", {})[key] = license_text
        self.report["fonts"] = evidence
        return result


__all__ = [
    "DEVICES",
    "Assets",
    "dim",
    "edges",
    "elements",
    "fields",
    "index_source",
    "number",
    "raster",
    "responsive",
    "text",
]
