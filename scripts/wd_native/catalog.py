"""将本地 WXR 商品记录转换为原生目录；错误保留报告并阻止产出成功包。"""

from __future__ import annotations

import base64
import hashlib
import io
import itertools
import json
import re
import sys
import xml.etree.ElementTree as ET
from collections import Counter, defaultdict
from decimal import Decimal, InvalidOperation
from html import escape
from html.parser import HTMLParser
from pathlib import Path

from PIL import Image


class CatalogError(ValueError):
    pass


class PlainText(HTMLParser):
    """只保留文本，不把来源脚本、样式、表单或外部媒体带入商品正文。"""

    blocked = frozenset(
        {
            "script",
            "style",
            "iframe",
            "object",
            "embed",
            "form",
            "audio",
            "video",
            "svg",
        }
    )
    blocks = frozenset({"p", "div", "br", "li", "h1", "h2", "h3", "h4", "tr"})

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.parts, self.stack = [], []

    def handle_starttag(self, tag, attrs):
        if self.stack or tag in self.blocked:
            if tag not in {"embed"}:
                self.stack.append(tag)
        elif tag in self.blocks:
            self.parts.append("\n")

    def handle_endtag(self, tag):
        if self.stack:
            if tag in self.stack:
                self.stack = self.stack[: self.stack.index(tag)]
        elif tag in self.blocks:
            self.parts.append("\n")

    def handle_data(self, data):
        if not self.stack:
            self.parts.append(data)


def plain(value):
    parser = PlainText()
    parser.feed(str(value or ""))
    return "\n".join(
        x for part in "".join(parser.parts).splitlines() if (x := re.sub(r"\s+", " ", part).strip())
    )


def token(value):
    out = re.sub(r"[^a-z0-9]+", "-", plain(value).lower()).strip("-")
    if not out:
        if not plain(value):
            raise CatalogError(f"无法生成原生键：{value!r}")
        out = "u-" + hashlib.sha256(plain(value).encode()).hexdigest()[:16]
    return out


def money(value):
    try:
        amount = Decimal(str(value).strip())
    except InvalidOperation as exc:
        raise CatalogError(f"价格非法：{value!r}") from exc
    if (
        not amount.is_finite()
        or amount < 0
        or amount > Decimal("9999999999.99")
        or amount != amount.quantize(Decimal(".01"))
    ):
        raise CatalogError(f"价格超出原生两位精度或范围：{value!r}")
    # JSON 数值由精确分值转换；仅在原生 numeric(12,2) 可表示范围内输出。
    return int(amount) if amount == amount.to_integral() else float(amount)


class PHPValue:
    """仅解析 WXR 中属性元数据的 PHP 标量/数组；拒绝对象和可执行载荷。"""

    def __init__(self, raw):
        self.data, self.pos = str(raw or "").encode(), 0

    def until(self, sep):
        end = self.data.index(sep, self.pos)
        value, self.pos = self.data[self.pos : end], end + len(sep)
        return value

    def expect(self, value):
        if self.data[self.pos : self.pos + len(value)] != value:
            raise CatalogError("属性序列化结构非法")
        self.pos += len(value)

    def read(self):
        kind = self.until(b":")
        if kind == b"a":
            count = int(self.until(b":"))
            if not 0 <= count <= 10000:
                raise CatalogError("属性数组长度非法")
            self.expect(b"{")
            result = {}
            for _ in range(count):
                key = self.read()
                result[key] = self.read()
            self.expect(b"}")
            return result
        if kind == b"s":
            size = int(self.until(b":"))
            self.expect(b'"')
            value = self.data[self.pos : self.pos + size].decode()
            self.pos += size
            self.expect(b'";')
            return value
        if kind in {b"i", b"b"}:
            return int(self.until(b";"))
        raise CatalogError("只允许属性数组、字符串与整数")


def php_attributes(raw):
    if not raw:
        return {}
    try:
        parser = PHPValue(raw)
        result = parser.read()
        if parser.pos != len(parser.data) or not isinstance(result, dict):
            raise CatalogError("属性序列化尾部非法")
        return result
    except (ValueError, IndexError, UnicodeError) as exc:
        raise CatalogError(f"属性元数据无法解析：{exc}") from exc


class Converter:
    def __init__(self, source):
        self.source = source
        self.slug = token(source["slug"])
        self.records = source["records"]
        self.files = source["files"]
        self.report = {
            "slug": self.slug,
            "errors": [],
            "warnings": [],
            "blockers": [],
            "coverage": {},
            "products": [],
            "mediaSources": [],
            "branding": [],
        }
        self.media, self.media_by_path, self.attrs, self.cats = [], {}, {}, {}
        self.attr_raw_values = {}
        self.variant_skus, self.source_skus, self.product_slugs = set(), {}, set()
        self.byid, self.variations = {}, defaultdict(list)
        for r in self.records:
            ref = self.ref(r)
            if ref in self.byid:
                self.issue(
                    "errors"
                    if r["kind"] in {"product", "product_variation"}
                    or self.byid[ref]["kind"] in {"product", "product_variation"}
                    else "warnings",
                    "duplicate-source-id",
                    r,
                    "相同来源目录重复ID",
                )
            self.byid[ref] = r
            if r["kind"] == "product_variation":
                self.variations[(ref[0], str(r["parent"]))].append(r)
        self.brand = plain(source.get("brand", {}).get("name") or source.get("title", self.slug))
        self.brand_slug = token(source.get("brand", {}).get("latin") or self.brand)
        self.brand_mappings = set()

    @staticmethod
    def ref(r):
        return str(r.get("origin", "")), str(r["id"])

    def issue(self, level, code, r, message, **extra):
        self.report[level].append(
            dict(
                code=code,
                origin=r.get("origin", ""),
                id=str(r.get("id", "")),
                message=message,
                **extra,
            )
        )

    def source_price(self, value, r):
        try:
            return money(value)
        except CatalogError:
            self.issue(
                "blockers",
                "unsupported-source-price",
                r,
                "来源金额不能精确映射原生两位小数；保持原金额，不舍入或改用原价",
                sourcePrice=value,
                nativeDecimalPlaces=2,
                sourcePrices={
                    k: v
                    for k, v in r.get("meta", {}).items()
                    if k in {"_price", "_regular_price", "_sale_price"}
                },
            )
            raise

    def rebrand(self, value, r, field):
        original = str(value or "")
        replacement = self.brand_slug if field == "slug" else self.brand
        updated, count = re.subn("woodmart", lambda _: replacement, original, flags=re.IGNORECASE)
        marker = (*self.ref(r), field, original)
        if count and marker not in self.brand_mappings:
            self.brand_mappings.add(marker)
            self.report["branding"].append(
                {
                    "origin": self.ref(r)[0],
                    "sourceId": self.ref(r)[1],
                    "field": field,
                    "original": original,
                    "replacement": updated,
                    "count": count,
                }
            )
        return updated

    def product_slug(self, r):
        return "wd-" + self.slug + "-" + token(self.rebrand(r.get("slug") or r["id"], r, "slug"))

    def distinguish_variants(self, r, variants, rows, row_sources, attrkeys):
        if len(attrkeys) >= 8:
            raise CatalogError("重复来源规格增加款号后超过原生8项属性限制")
        key = "wd-style" if "wd-style" not in attrkeys else "wd-source-style"
        if key in attrkeys:
            raise CatalogError("款号属性与现有来源维度重码")
        normalized_skus = Counter(
            token(v["meta"]["_sku"]) for v in variants if str(v.get("meta", {}).get("_sku", "")).strip()
        )
        styles = {}
        for v in variants:
            sku = str(v.get("meta", {}).get("_sku", "")).strip()
            if sku and normalized_skus[token(sku)] == 1:
                value = "sku-" + token(sku)[:50] + "-" + hashlib.sha256(sku.encode()).hexdigest()[:12]
                label, raw = plain(sku), "SKU:" + sku
            else:
                origin, ident = self.ref(v)
                value = "source-" + token((origin or "source") + "-" + ident)
                label, raw = (
                    f"来源编号 {origin or 'source'}/{ident}",
                    "ID:" + origin + ":" + ident,
                )
            self.attribute(key, "款号", value, label, raw=raw)
            styles[self.ref(v)] = {
                "sourceId": str(v["id"]),
                "sourceSKU": sku,
                "key": value,
                "label": label,
            }
        for row, v in zip(rows, row_sources):
            row["optionValues"][key] = styles[self.ref(v)]["key"]
        signatures = [tuple(sorted(row["optionValues"].items())) for row in rows]
        if len(set(signatures)) != len(rows):
            raise CatalogError("加入真实来源款号后仍存在重复规格，不覆盖来源记录")
        attrkeys.append(key)
        self.issue(
            "warnings",
            "duplicate-options-distinguished",
            r,
            "来源变体规格组合重复；保留原维度并增加真实款号区分，不虚构颜色或覆盖记录",
            attributeKey=key,
            sourceVariants=len(variants),
            outputVariants=len(rows),
            styles=list(styles.values()),
        )

    def image(self, ident, r):
        ident = str(ident)
        origin = str(r.get("origin", ""))
        path = self.files.get(origin + ":" + ident) or self.files.get(ident)
        if not path:
            raise CatalogError(f"缺少图片映射 {origin}:{ident}")
        path = Path(path)
        data = path.read_bytes()
        digest = hashlib.sha256(data).hexdigest()
        if digest in self.media_by_path:
            return self.media_by_path[digest]
        if data.lstrip().startswith((b"<svg", b"<?xml")):
            if b"<!DOCTYPE" in data.upper() or b"<!ENTITY" in data.upper():
                raise CatalogError(f"SVG不能含DTD或实体：{path}")
            try:
                doc = ET.fromstring(data)
            except ET.ParseError as exc:
                raise CatalogError(f"SVG非法：{path}") from exc
            if doc.tag.split("}")[-1] != "svg":
                raise CatalogError(f"非SVG图片：{path}")
            for n in doc.iter():
                if n.tag.split("}")[-1] in {
                    "script",
                    "foreignObject",
                    "audio",
                    "video",
                    "iframe",
                    "animate",
                    "animateTransform",
                    "set",
                }:
                    raise CatalogError(f"SVG含禁用内容：{path}")
                if n.tag.split("}")[-1] == "style" and re.search(
                    r"(?i)(?:@import|javascript:|url\(\s*[\'\"]?(?:https?:|//|data:))",
                    n.text or "",
                ):
                    raise CatalogError(f"SVG样式含外部内容：{path}")
                for key, value in n.attrib.items():
                    if (
                        key.lower().startswith("on")
                        or (key.split("}")[-1] in {"href", "src"} and not value.startswith("#"))
                        or re.search(
                            r"(?i)(?:javascript:|@import|url\(\s*[\'\"]?(?:https?:|//|data:))",
                            value,
                        )
                    ):
                        raise CatalogError(f"SVG含外部或可执行内容：{path}")
            ext, mime = ".svg", "image/svg+xml"
        else:
            with Image.open(io.BytesIO(data)) as im:
                if getattr(im, "is_animated", False):
                    raise CatalogError(f"不接受动画商品图片：{path}")
                formats = {
                    "JPEG": (".jpg", "image/jpeg"),
                    "PNG": (".png", "image/png"),
                    "WEBP": (".webp", "image/webp"),
                    "GIF": (".gif", "image/gif"),
                    "AVIF": (".avif", "image/avif"),
                }
                if im.format not in formats:
                    raise CatalogError(f"不支持的商品图片格式：{path}")
                ext, mime = formats[im.format]
                im.verify()
        name = f"wd-{self.slug}-product-{token(ident)}-{digest[:12]}{ext}"
        url = "/storage/atelier/" + name
        self.media.append(
            {
                "url": url,
                "fileName": name,
                "mimeType": mime,
                "base64": base64.b64encode(data).decode("ascii"),
            }
        )
        self.media_by_path[digest] = url
        self.report["mediaSources"].append(
            {
                "url": url,
                "sourceId": ident,
                "origin": origin,
                "path": str(path),
                "sha256": digest,
            }
        )
        return url

    def attribute(self, key, name, value, label, raw=None):
        if len(key) > 80 or len(value) > 80 or len(label) > 120:
            raise CatalogError(f"属性超出原生长度限制 {key}:{value}")
        original = str(value if raw is None else raw)
        old = self.attr_raw_values.setdefault((key, value), original)
        if old != original:
            raise CatalogError(f"属性值归一化重码：{key}:{old!r}/{original!r}")
        attr = self.attrs.setdefault(key, {"key": key, "name": name[:100], "isVariation": True, "values": []})
        if not any(v["key"] == value for v in attr["values"]):
            if len(attr["values"]) >= 100:
                raise CatalogError(f"属性值超过原生100项限制：{key}")
            attr["values"].append(
                {
                    "key": value,
                    "label": label,
                    "enabled": True,
                    "sort": (len(attr["values"]) + 1) * 10,
                }
            )
        return value

    def product(self, r):
        meta, ref = r.get("meta", {}), self.ref(r)
        title = plain(self.rebrand(r["name"], r, "name"))
        if not title or len(title) > 200:
            raise CatalogError("商品名缺失或超过200字符")
        slug = self.product_slug(r)
        if slug in self.product_slugs or len(slug) > 200:
            raise CatalogError(f"商品slug重码或过长：{slug}")
        self.product_slugs.add(slug)
        terms = [t for t in r.get("taxonomy", []) if len(t) >= 3]
        cats = [t for t in terms if t[0] == "product_cat"]
        if not cats:
            raise CatalogError("商品缺少来源分类")
        cat = token(cats[0][1])
        catlabel = plain(cats[0][2])
        self.attribute("wd-type", "分类", cat, catlabel, raw=cats[0][1])
        replacement = self.source.get("images", {}).get("products", {}).get(r.get("slug"))
        thumb = replacement or meta.get("_thumbnail_id")
        if not thumb:
            raise CatalogError("商品缺少首图")
        images = [self.image(thumb, r)]
        gallery = [x.strip() for x in str(meta.get("_product_image_gallery", "")).split(",") if x.strip()]
        if replacement:
            if gallery:
                self.issue(
                    "warnings",
                    "replaced-gallery",
                    r,
                    "当前主题替换首图；不混入共用base旧图库",
                    omittedIds=gallery,
                )
        else:
            for ident in gallery:
                url = self.image(ident, r)
                if url not in images:
                    images.append(url)
        variants = self.variations.get(ref, [])
        if variants and self.source.get("conversionScope") == "structure":
            # 仅布局候选允许隔离金额无来源或超精度的规格，原始记录、父子关系和问题金额仍要对账。
            exact = []
            for variant in variants:
                prices = variant.get("meta", {})
                price = prices.get("_price")
                try:
                    money(price)
                except CatalogError:
                    self.issue(
                        "warnings", "structure-excluded-variant-price", variant,
                        "布局候选排除此来源变体，缺价或金额超出原生精度，不补价或舍入。",
                        sourcePrice=price, parentId=ref[1], sourceSKU=prices.get("_sku", ""),
                        sourcePrices={k: prices[k] for k in ("_price", "_regular_price", "_sale_price") if k in prices},
                    )
                else:
                    exact.append(variant)
            if not exact:
                raise CatalogError("没有可精确表示金额的来源规格，拒绝生成无价商品")
            variants = exact
        types = [t[1] for t in terms if t[0] == "product_type"]
        if "variable" in types and not variants:
            raise CatalogError("来源为可变商品但缺少变体，不自动制造规格")
        if any(t in {"external", "grouped"} for t in types):
            raise CatalogError(f"来源商品类型尚不能无损转换：{types}")
        declared = php_attributes(meta.get("_product_attributes"))
        dimensions = sorted(
            {
                k[len("attribute_") :]
                for v in variants
                for k in v.get("meta", {})
                if k.startswith("attribute_")
            }
        )
        # 声明为变体的属性也须覆盖；缺键在 WooCommerce 中表示任意值。
        if variants:
            dimensions = sorted(
                set(dimensions)
                | {
                    str(k)
                    for k, v in declared.items()
                    if isinstance(v, dict) and str(v.get("is_variation")).lower() in {"1", "true"}
                }
            )
        if len(dimensions) + 1 > 8:
            raise CatalogError("商品属性超过原生8项限制")
        labels = {(t[0], str(t[1])): plain(t[2]) for t in terms}
        choices, attrkeys = {}, ["wd-type"]
        for dim in dimensions:
            key = "wd-" + token(dim.removeprefix("pa_"))
            if key == "wd-type":
                key = "wd-option-type"
            if key in attrkeys:
                raise CatalogError("来源属性归一化后重码")
            attrkeys.append(key)
            values = [str(t[1]) for t in terms if t[0] == dim]
            config = declared.get(dim, {})
            if not values and isinstance(config, dict):
                values = [x.strip() for x in str(config.get("value", "")).split("|") if x.strip()]
            values += [
                str(v["meta"].get("attribute_" + dim))
                for v in variants
                if v.get("meta", {}).get("attribute_" + dim)
            ]
            choices[dim] = list(dict.fromkeys(values))
        product_sku = f"WD-{self.slug}-{token(ref[0] or 'source')}-{token(r['id'])}"
        if len(product_sku) > 100:
            product_sku = (
                "WD-" + hashlib.sha256((self.slug + ":" + ref[0] + ":" + ref[1]).encode()).hexdigest()[:24]
            )
        self.check_source_sku(meta.get("_sku"), r)
        rows, row_sources, seen, duplicate_options = [], [], set(), False
        for v in variants or [r]:
            vm = v.get("meta", {})
            self.check_source_sku(vm.get("_sku"), v, skip=not variants)
            price_raw = vm.get("_price")
            if price_raw in (None, ""):
                price_raw = vm.get("_sale_price") or vm.get("_regular_price")
                if price_raw not in (None, ""):
                    self.issue(
                        "warnings",
                        "price-fallback",
                        v,
                        "来源_price缺失，读取来源sale/regular价格",
                    )
            price = self.source_price(price_raw, v)
            combos = []
            for dim in dimensions:
                current = vm.get("attribute_" + dim)
                vals = [str(current)] if current not in (None, "") else choices[dim]
                if not vals:
                    raise CatalogError(f"变体 {v['id']} 的任意规格 {dim} 没有来源选项")
                if current in (None, ""):
                    self.issue(
                        "warnings",
                        "wildcard-expanded",
                        v,
                        "任意规格按来源商品声明展开",
                        attribute=dim,
                        values=vals,
                    )
                combos.append(vals)
            combinations = itertools.product(*combos) if combos else [()]
            for values in combinations:
                opts = {"wd-type": cat}
                for dim, key, value in zip(dimensions, attrkeys[1:], values):
                    vk = token(value)
                    label = labels.get((dim, value), plain(value))
                    self.attribute(
                        key,
                        plain(declared.get(dim, {}).get("name", dim.removeprefix("pa_")))
                        if isinstance(declared.get(dim, {}), dict)
                        else dim,
                        vk,
                        label,
                        raw=value,
                    )
                    opts[key] = vk
                sig = tuple(sorted(opts.items()))
                if sig in seen:
                    duplicate_options = True
                seen.add(sig)
                sku = product_sku + "-" + str(len(rows) + 1)
                if len(sku) > 100 or sku in self.variant_skus:
                    raise CatalogError(f"原生SKU重码或过长：{sku}")
                self.variant_skus.add(sku)
                row_sources.append(v)
                # 售罄仍是有效规格。只有明确缺货才设置可售上限 0，未知库存或允许预订不推断数量。
                sold_out = vm.get("_stock_status", meta.get("_stock_status")) == "outofstock"
                rows.append(
                    {
                        "enabled": True,
                        **({"stockLimit": 0} if sold_out else {}),
                        "optionValues": opts,
                        "price": price,
                        "skuCode": sku,
                    }
                )
                if len(rows) > 200:
                    raise CatalogError("展开变体超过原生200项限制")
            vi = vm.get("_thumbnail_id")
            if variants and vi and not replacement:
                if str(vi) not in self.files and (ref[0] + ":" + str(vi)) not in self.files:
                    self.issue(
                        "warnings",
                        "variant-image-unavailable",
                        v,
                        "来源变体图未提供；保留规格价格，沿用父商品图库，不虚构颜色图",
                        imageId=str(vi),
                        parentId=ref[1],
                    )
                else:
                    image = self.image(vi, v)
                    if image not in images:
                        images.append(image)
        if duplicate_options:
            self.distinguish_variants(r, variants or [r], rows, row_sources, attrkeys)
        if len(images) > 20:
            raise CatalogError("商品图片超过原生20张限制")
        # 变体图保留在图库，商品可售上限不替代仓库实物数量。
        omitted = {
            k: meta[k]
            for k in ["_stock", "_manage_stock", "_regular_price", "_sale_price"]
            if meta.get(k) not in (None, "")
        }
        if omitted:
            self.issue(
                "warnings",
                "native-field-limits",
                r,
                "未导入仓库实物数量或划线价，售罄规格单独设置可售上限为 0",
                source=omitted,
            )
        desc = plain(r.get("desc"))
        if not desc:
            desc = title
        facts = [
            " / ".join(plain(t[2]) for t in terms if t[0] == k)
            for k in dict.fromkeys(t[0] for t in terms if t[0].startswith("pa_") or t[0] == "product_brand")
        ]
        desc += ("\n" + "\n".join(facts)) if facts else ""
        desc = self.rebrand(desc, r, "description")
        desc_html = "".join("<p>" + escape(line) + "</p>" for line in desc.splitlines() if line)
        if len(desc_html) > 20000:
            raise CatalogError("清理后商品描述超过原生20000字符限制")
        raw_default = meta.get("_price")
        if raw_default in (None, ""):
            default_price = min(v["price"] for v in rows)
            self.issue(
                "warnings",
                "parent-price-fallback",
                r,
                "来源父商品_price为空，展示价取实际规格最低价",
            )
        else:
            default_price = self.source_price(raw_default, r)
        self.cats.setdefault(cat, {"key": cat, "name": catlabel, "image": images[0]})
        self.report["products"].append(
            {
                "origin": ref[0],
                "sourceId": ref[1],
                "slug": slug,
                "sourceSKU": meta.get("_sku", ""),
                "sourceVariationIds": [str(v["id"]) for v in variants],
                "sourceVariationFacts": [
                    {
                        "id": str(v["id"]),
                        "meta": {
                            k: v.get("meta", {})[k]
                            for k in v.get("meta", {})
                            if k.startswith("attribute_")
                            or k
                            in {
                                "_price",
                                "_regular_price",
                                "_sale_price",
                                "_stock",
                                "_sku",
                                "_stock_status",
                                "_thumbnail_id",
                            }
                        },
                    }
                    for v in variants
                ],
                "sourceCategories": [t[1] for t in cats],
                "variants": len(rows),
                "images": len(images),
            }
        )
        return {
            "name": title,
            "slug": slug,
            "sku": product_sku,
            "unit": "件",
            "subtitle": (catlabel + " / " + title)[:500],
            "productType": "variable",
            "defaultImage": images[0],
            "images": images,
            "imageAlts": [(title + " · " + str(i + 1))[:200] for i in range(len(images))],
            "defaultPrice": default_price,
            "attributeKeys": attrkeys,
            "description": {"html": desc_html},
            "seoTitle": (title + " · " + self.brand)[:200],
            "seoDescription": desc.replace("\n", " ")[:500],
            "variants": rows,
        }

    def check_source_sku(self, value, r, skip=False):
        if not value or skip:
            return
        key = str(value).strip()
        if key in self.source_skus and self.source_skus[key] != self.ref(r):
            self.issue(
                "warnings",
                "duplicate-source-sku",
                r,
                "来源SKU重码；原生编码按来源ID生成，不丢记录",
                sourceSKU=key,
                previous=list(self.source_skus[key]),
            )
        self.source_skus[key] = self.ref(r)

    def group(self, r, products):
        meta, ref = r.get("meta", {}), self.ref(r)
        raw_children = php_attributes(meta.get("_children"))
        if not raw_children:
            raise CatalogError("组合商品缺少来源子商品")
        children = []
        for ident in raw_children.values():
            child = self.byid.get((ref[0], str(ident)))
            if not child or child.get("kind") != "product":
                raise CatalogError(f"组合商品子项不存在：{ident}")
            slug = self.product_slug(child)
            if slug not in products:
                raise CatalogError(f"组合商品子项未成功转换为可购商品：{ident}")
            if slug in children:
                raise CatalogError(f"组合商品重复子项：{ident}")
            children.append(slug)
        ident = self.source.get("images", {}).get("products", {}).get(r.get("slug")) or meta.get(
            "_thumbnail_id"
        )
        if not ident:
            raise CatalogError("组合商品缺少来源首图")
        slug = self.product_slug(r)
        if slug in products:
            raise CatalogError("组合商品与可购买商品slug重码")
        self.report.setdefault("groups", []).append(
            {
                "sourceId": ref[1],
                "origin": ref[0],
                "sourceChildIds": list(raw_children.values()),
                "children": children,
            }
        )
        return {
            "name": plain(self.rebrand(r["name"], r, "name")),
            "sourceId": ref[1],
            "slug": slug,
            "image": self.image(ident, r),
            "children": children,
        }

    def run(self):
        products, groups, group_sources = [], [], []
        parents = {self.ref(r) for r in self.records if r["kind"] == "product"}
        for r in self.records:
            if r["kind"] == "product_variation" and (self.ref(r)[0], str(r["parent"])) not in parents:
                self.issue("errors", "orphan-variation", r, "变体找不到同来源父商品")
        for r in self.records:
            if r["kind"] == "product":
                if any(t[0] == "product_type" and t[1] == "grouped" for t in r.get("taxonomy", [])):
                    group_sources.append(r)
                    continue
                try:
                    products.append(self.product(r))
                except (CatalogError, OSError, ValueError, KeyError) as exc:
                    self.issue("errors", "product-conversion", r, str(exc))
        for r in group_sources:
            try:
                groups.append(self.group(r, {p["slug"] for p in products}))
            except (CatalogError, OSError, ValueError, KeyError) as exc:
                self.issue("errors", "group-conversion", r, str(exc))
        counts = Counter(r["kind"] for r in self.records)
        self.report["coverage"] = {
            "sourceRecords": len(self.records),
            "sourceProducts": counts["product"],
            "sourceGroups": len(group_sources),
            "convertedProducts": len(products),
            "convertedGroups": len(groups),
            "sourceVariations": counts["product_variation"],
            "excludedPriceVariations": sum(
                w["code"] == "structure-excluded-variant-price" for w in self.report["warnings"]
            ),
            "convertedSourceVariations": sum(len(p["sourceVariationIds"]) for p in self.report["products"]),
            "outputVariants": sum(len(p["variants"]) for p in products),
            "byOrigin": {
                origin: dict(Counter(r["kind"] for r in self.records if str(r.get("origin", "")) == origin))
                for origin in sorted({str(r.get("origin", "")) for r in self.records})
            },
        }
        if not 1 <= len(products) <= 100:
            self.report["errors"].append(
                {
                    "code": "product-count",
                    "message": f"原生目录要求1..100商品，当前{len(products)}",
                }
            )
        if not 1 <= len(self.attrs) <= 200:
            self.report["errors"].append({"code": "attribute-count", "message": "原生属性数量超限或为空"})
        return {
            "products": products,
            "attributes": list(self.attrs.values()),
            "currency": "USD",
            "media": self.media,
            "categories": list(self.cats.values()),
            "groups": groups,
        }, self.report


def convert(source):
    return Converter(source).run()


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    if len(args) != 1 or not Path(args[0]).is_absolute():
        raise SystemExit("用法：python3 scripts/wd_native/catalog.py <工作目录绝对路径>")
    work = Path(args[0])
    source = json.loads((work / "source.json").read_text())
    output, report = convert(source)
    (work / "catalog-report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    target = work / "catalog.json"
    if report["errors"] or report["blockers"]:
        target.unlink(missing_ok=True)
        print(
            json.dumps(
                {
                    "slug": source["slug"],
                    "errors": len(report["errors"]),
                    "blockers": len(report["blockers"]),
                    "report": str(work / "catalog-report.json"),
                },
                ensure_ascii=False,
            ),
            file=sys.stderr,
        )
        return 1
    target.write_text(json.dumps(output, ensure_ascii=False, separators=(",", ":")) + "\n")
    print(
        json.dumps(
            {
                "slug": source["slug"],
                "products": len(output["products"]),
                "variants": report["coverage"]["outputVariants"],
                "media": len(output["media"]),
            },
            ensure_ascii=False,
        )
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
