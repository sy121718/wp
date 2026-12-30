"""从本地同版 WXR、WHB 和主题选项建立结构索引，不隐式猜测来源页面。"""

import base64
import json
import re
import subprocess
from pathlib import Path

from lxml import etree, html
from sources import name_ok, optional_json, sha

# 逐套审核结构后才扩展白名单。技术导入通过与视觉还原验收分别记录。
ADAPTERS = {"furniture2", "keyboards"}
DEVICES = (("desktop", ""), ("tablet", "_tablet"), ("mobile", "_mobile"))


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
    return {
        k: dim({"size": values[k], "unit": values.get("unit", "px")})
        for k in ["top", "right", "bottom", "left"]
        if values.get(k) not in ("", None)
    }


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


def index_source(src):
    slug = name_ok(src["slug"])
    if slug not in ADAPTERS:
        raise ValueError(f"{slug} 结构待适配，禁止回落到通用版式")
    if not src.get("data"):
        raise ValueError("旧来源未包含原始布局根目录，请重新采集当前版本")
    base = Path(src["data"])
    path = base / slug
    options = optional_json(path / "options-elementor.json")
    if options != src["options"]:
        raise ValueError("选项与采集版本不一致")
    records = src["records"]
    home = [
        r
        for r in records
        if r["origin"] == slug
        and r["kind"] == "page"
        and r["name"].casefold() == ("Home " + slug).casefold()
        and r["meta"].get("_elementor_data")
    ]
    footer = [r for r in records if r["kind"] == "cms_block" and r["id"] == str(options["footer_html_block"])]
    if len(home) != 1 or len(footer) != 1:
        raise ValueError("无法唯一定位首页或页脚区块")
    override = home[0]["meta"].get("_woodmart_whb_header")
    selected = options["default_header"] if override in (None, "", "none") else override
    headers = []
    for f in sorted(path.glob("header-*-elementor.json")):
        item = optional_json(f)
        if item and item["id"] == selected:
            headers.append((f, item))
    if len(headers) != 1:
        raise ValueError("无法唯一定位所选页眉的 WHB 结构")
    header_file, header = headers[0]
    if options.get("footer_content_type") != "html_block":
        raise ValueError("未适配的页脚类型")
    terms = {}
    orders = {}
    sources = {}
    for origin in [name_ok(src["base"]), slug]:
        xml = base / origin / "content-elementor.xml"
        sources[str(xml.relative_to(base))] = sha(xml)
        channel = etree.parse(str(xml), etree.XMLParser(no_network=True, resolve_entities=False)).find(
            "channel"
        )
        for t in channel.findall("{*}term"):
            kind = t.findtext("{*}term_taxonomy")
            key = t.findtext("{*}term_slug") if kind == "woodmart_slider" else t.findtext("{*}term_id")
            terms.setdefault(kind, {})[key] = {
                "name": t.findtext("{*}term_name"),
                "slug": t.findtext("{*}term_slug"),
                "meta": {
                    n.findtext("{*}meta_key"): n.findtext("{*}meta_value") for n in t.findall("{*}termmeta")
                },
            }
        for row in channel.findall("item"):
            orders[(origin, row.findtext("{*}post_id"))] = int(row.findtext("{*}menu_order") or "0")
    for f in [header_file, path / "options-elementor.json"]:
        sources[str(f.relative_to(base))] = sha(f)
    if options.get("disable_footer") not in ("1", 1) or home[0]["meta"].get("_woodmart_footer_off") not in (
        None,
        "",
        "0",
        0,
    ):
        raise ValueError("未适配的隐藏页脚设置")
    menus = {}
    for r in records:
        if r["kind"] != "nav_menu_item":
            continue
        for taxonomy, key, _ in r["taxonomy"]:
            if taxonomy == "nav_menu":
                menus.setdefault(key, []).append(r)
    for menu in menus.values():
        menu.sort(key=lambda r: orders[(r["origin"], r["id"])])
    return header, home[0], footer[0], menus, terms, sources


def raster(raw):
    """只把无脚本、无外部引用的 SVG 作为内存图像交给系统 librsvg 光栅化。"""
    doc = etree.fromstring(raw, etree.XMLParser(no_network=True, resolve_entities=False, load_dtd=False))
    for e in doc.iter():
        if not isinstance(e.tag, str):
            continue
        if etree.QName(e).localname.lower() in ("script", "foreignobject", "image", "iframe", "audio", "video"):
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
        directory = Path(self.src["fontDirectory"])
        records = json.loads((directory / "fonts.json").read_text())
        names = {self.body["font-family"], self.heading["font-family"], self.navfont["font-family"]}
        for r in [self.home_record, self.footer_record]:
            names.update(re.findall(r'"[\w-]*font_family"\s*:\s*"([\w -]+)"', r["meta"]["_elementor_data"]))
        result = []
        evidence = []
        for record in records:
            for face in record["fonts"]:
                family = face["name"]
                if family not in names:
                    continue
                if not re.fullmatch(r"[a-z0-9-]+\.woff2", face["file"]) or not re.fullmatch(
                    r"[a-z0-9-]+-OFL\.txt", record["licenseFile"]
                ):
                    raise ValueError("非法字体或许可文件名")
                path = directory / face["file"]
                license_file = directory / record["licenseFile"]
                if sha(path) != face["sha256"] or sha(license_file) != record["licenseSHA256"]:
                    raise ValueError("字体或许可摘要不匹配")
                raw = path.read_bytes()
                if not raw.startswith(b"wOF2") or "SIL OPEN FONT LICENSE" not in license_file.read_text():
                    raise ValueError("字体格式或许可不受支持")
                url = "/storage/atelier/" + path.name
                self.l.media[url] = {
                    "url": url,
                    "fileName": path.name,
                    "mimeType": "font/woff2",
                    "base64": base64.b64encode(raw).decode(),
                }
                result.append({"family": family, "url": url, "weight": face["weight"], "style": "normal"})
                evidence.append(
                    {
                        **face,
                        "license": record["license"],
                        "licenseFile": license_file.name,
                        "licenseSHA256": record["licenseSHA256"],
                    }
                )
                self.l.pack.setdefault("fontLicenses", {})[license_file.name] = license_file.read_text()
        missing = names - {f["family"] for f in result}
        if missing:
            raise ValueError(f"缺少来源所用的自托管字体 {sorted(missing)}")
        self.report["fonts"] = evidence
        return result
