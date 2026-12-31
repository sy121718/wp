"""将已验证、已去重的WD原生页眉页脚重建为后台受控预设；不安装整站。"""

import argparse
import base64
import copy
import hashlib
import json
import re
import shutil
import subprocess
from pathlib import Path
from urllib.parse import urlsplit, urlunsplit

VERSION = "wd-structure-presets-v1"
ASSET_PREFIX = "/static/presets/wd/"
REFERENCE_KEYS = {"panelBlockId", "productId", "pickedIds", "templateId", "formId", "collectionId"}
LINK_KEYS = {"url", "href", "link", "linkUrl", "button_url", "action_url", "button_link"}


def canonical(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":")).encode()


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def read(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def checked_local(root, name):
    if not isinstance(name, str) or Path(name).is_absolute():
        raise ValueError("依赖文件必须使用相对路径")
    path = (root / name).resolve()
    if not path.is_relative_to(root.resolve()) or not path.is_file():
        raise ValueError("依赖文件不存在或路径越界")
    return path


def image_asset(media):
    raw = base64.b64decode(media["base64"], validate=True)
    if len(raw) > 2 * 1024 * 1024:
        raise ValueError("单项预设图片超过2MiB预算")
    if raw.startswith(b"\x89PNG\r\n\x1a\n"):
        mime, suffix = "image/png", ".png"
    elif raw.startswith(b"\xff\xd8\xff"):
        mime, suffix = "image/jpeg", ".jpg"
    elif raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
        mime, suffix = "image/webp", ".webp"
    else:
        raise ValueError("预设只接受签名可核对的PNG/JPEG/WebP图片")
    if media.get("mimeType") != mime:
        raise ValueError("媒体MIME与真实签名不符")
    return sha(raw) + suffix, raw, mime


def local_link(value, slug, overrides):
    if not isinstance(value, str) or not value:
        return value
    if value in overrides:
        value = overrides[value]
    url = urlsplit(value)
    if url.username or url.password or url.scheme not in ("", "http", "https", "mailto", "tel"):
        raise ValueError("导航链接含不安全协议或凭据")
    if url.scheme in ("mailto", "tel"):
        return value
    if url.netloc:
        # 授权材料的演示地址不能成为目标工程的导航。
        if url.hostname and (url.hostname.endswith("xtemos.com") or url.hostname.endswith("woodmart.com")):
            return "/"
        if not url.scheme:
            raise ValueError("不接受协议相对的外部导航")
        return value
    path = url.path
    prefix = "/wd-" + slug
    if path == prefix or path == prefix + "/":
        path = "/"
    elif path.startswith(prefix + "/"):
        path = path[len(prefix) :]
    if path.startswith("/products/wd-"):
        path = "/products"
    if path.startswith("/wd-"):
        raise ValueError("导航仍引用另一个来源演示站点")
    if path and not path.startswith(("/", "#")):
        raise ValueError("导航必须是明确站内路径或安全绝对URL")
    return urlunsplit(("", "", path, url.query, url.fragment))


def portable_document(document, slug, media, overrides, role="part"):
    document = copy.deepcopy(document)
    identities = {}

    def identify(nodes, prefix):
        for pos, node in enumerate(nodes or []):
            current = prefix + "-" + str(pos)
            if node.get("id"):
                identities[node["id"]] = current
            identify(node.get("children"), current)

    identify(document.get("root"), "wdp-" + role + "-" + slug)
    images, assets, rewrites = {}, {}, []
    serialized = canonical(document).decode()
    for item in media:
        if item.get("url") and item["url"] in serialized:
            name, raw, mime = image_asset(item)
            images[item["url"]] = ASSET_PREFIX + name
            assets[name] = (raw, mime)
    settings = document.setdefault("settings", {})
    for key in ("theme", "themeOverride", "structure", "structureOverride"):
        settings.pop(key, None)

    def walk(value, key=""):
        if isinstance(value, dict):
            result = {}
            for k, v in value.items():
                if k in REFERENCE_KEYS and v not in (None, "", []):
                    raise ValueError("独立预设包含不可移植实体引用：" + k)
                # 来源的字体家族需要全站声明；独立组件按目标站字体继承。
                if k == "fontFamily":
                    continue
                result[k] = walk(v, k)
            return result
        if isinstance(value, list):
            return [walk(v, key) for v in value]
        if isinstance(value, str):
            if value in identities:
                return identities[value]
            for old, new in images.items():
                value = value.replace(old, new)
            if "/storage/" in value:
                raise ValueError("文档存在未随包提供的storage媒体")
            if (key in LINK_KEYS or value.startswith(("/wd-", "/products/wd-"))) and not value.startswith(
                ASSET_PREFIX
            ):
                rewritten = local_link(value, slug, overrides)
                if value != rewritten:
                    rewrites.append({"from": value, "to": rewritten})
                return rewritten
            if "http" in value and key not in LINK_KEYS and re.search(r"https?://", value):
                raise ValueError("文档仍有未自托管的外部资源或内嵌外链")
            if re.search(r"(?:javascript:|data:|<script|<iframe)", value, re.IGNORECASE):
                raise ValueError("文档包含可执行或内嵌资源")
        return value

    return walk(document), assets, rewrites


def build(parts, exports, output, validator, overrides=None):
    index_file = parts / "index.json"
    index = read(index_file)
    if index.get("format") != "wd-parts-v1":
        raise ValueError("必须使用真实去重索引")
    if validator is None or not validator.is_file():
        raise ValueError("必须提供实际Go文档校验程序")
    output.mkdir(parents=True, exist_ok=True)
    docs, assets, mappings, seen = [], {}, [], set()
    for entry in index["entries"]:
        if entry.get("layer") != "native" or entry.get("status") != "document-validated":
            continue
        group = entry["exactGroup"]
        if group in seen:
            continue
        role, slug = entry["role"], entry["slug"]
        if role not in ("header", "footer"):
            continue
        wrapper_path = exports / slug / (role + ".json")
        if sha(wrapper_path.read_bytes()) != entry["inputSHA256"]:
            raise ValueError(slug + "来源wrapper与去重输入摘要不符")
        wrapper = read(wrapper_path)
        payload = read(checked_local(parts, entry["file"]))
        if wrapper["template"] != payload["template"] or wrapper["source"] != entry["source"]:
            raise ValueError(slug + "来源模板与去重文档不一致")
        proof = wrapper["verification"]
        source_doc = checked_local(wrapper_path.parent, proof["documentFile"])
        if (
            proof.get("status") != "passed"
            or proof.get("method") != "builder.ValidatePage"
            or sha(canonical(wrapper["template"])) != proof["inputSHA256"]
            or sha(source_doc.read_bytes()) != proof["documentSHA256"]
            or read(source_doc) != wrapper["template"]["draftDocument"]
        ):
            raise ValueError(slug + "原生文档校验证据不一致")
        document, used, links = portable_document(
            payload["template"]["draftDocument"], slug, payload.get("media", []), overrides or {}, role
        )
        identity = sha(canonical(document))
        docfile = output / "validation" / (identity + ".json")
        docfile.parent.mkdir(exist_ok=True)
        docfile.write_bytes(canonical(document))
        checked = subprocess.run(
            [str(validator.resolve()), str(docfile.resolve())],
            capture_output=True,
            text=True,
            timeout=40,
            check=False,
        )
        if checked.returncode:
            raise ValueError(slug + "可移植化后Go校验失败：" + (checked.stderr or checked.stdout)[-400:])
        key = "wd." + role + "-" + identity[:20]
        members = index["exactGroups"][group]["members"]
        source_slugs = sorted({m["slug"] for m in members})
        docs.append(
            {
                "key": key,
                "version": 1,
                "role": role,
                "label": slug,
                "group": entry["skeletonGroup"].split("-")[-1][:12],
                "sources": source_slugs,
                "document": document,
                "assets": sorted(ASSET_PREFIX + name for name in used),
            }
        )
        assets.update(used)
        mappings.append(
            {
                "key": key,
                "exactGroup": group,
                "sourceSHA256": entry["inputSHA256"],
                "sourceThemes": source_slugs,
                "documentSHA256": identity,
                "linkRewrites": links,
                "fontPolicy": "inherit-target-site",
            }
        )
        seen.add(group)
    if not docs:
        raise ValueError("没有已验证的原生页眉页脚")
    if sum(len(v[0]) for v in assets.values()) > 24 * 1024 * 1024:
        raise ValueError("预设媒体超过24MiB总预算")
    docs.sort(key=lambda r: (r["role"], r["group"], r["label"], r["key"]))
    catalog = {"schemaVersion": 1, "presets": docs}
    (output / "catalog.json").write_bytes(canonical(catalog))
    assetdir = output / "media"
    assetdir.mkdir(exist_ok=True)
    for name, (raw, _) in assets.items():
        (assetdir / name).write_bytes(raw)
    report = {
        "format": VERSION,
        "sourceIndexSHA256": sha(index_file.read_bytes()),
        "validatorSHA256": sha(validator.read_bytes()),
        "presets": len(docs),
        "headers": sum(d["role"] == "header" for d in docs),
        "footers": sum(d["role"] == "footer" for d in docs),
        "assets": len(assets),
        "assetBytes": sum(len(v[0]) for v in assets.values()),
        "catalogSHA256": sha(canonical(catalog)),
        "mappings": mappings,
    }
    (output / "mapping.json").write_bytes(canonical(report))
    return report


def install(output, repo):
    catalog = read(output / "catalog.json")
    docdir = repo / "internal/builder/extensions/presets/structure-library"
    mediadir = repo / "internal/templates/static/presets/wd"
    docdir.mkdir(parents=True, exist_ok=True)
    mediadir.mkdir(parents=True, exist_ok=True)
    required = {url.removeprefix(ASSET_PREFIX) for p in catalog["presets"] for url in p["assets"]}
    for name in required:
        shutil.copyfile(checked_local(output / "media", name), mediadir / name)
    shutil.copyfile(output / "catalog.json", docdir / "catalog.json")
    # 此目录只属于本生成器；不删除其它公共媒体。
    for path in mediadir.iterdir():
        if path.is_file() and path.name not in required:
            path.unlink()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--parts", required=True, type=Path)
    parser.add_argument("--exports", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--validator", required=True, type=Path)
    parser.add_argument("--links", type=Path, help="可选的来源链接到目标链接JSON映射")
    parser.add_argument("--install", type=Path, metavar="REPO", help="生成成功后安装到指定源码仓")
    args = parser.parse_args()
    report = build(
        args.parts, args.exports, args.output, args.validator, read(args.links) if args.links else {}
    )
    if args.install:
        install(args.output, args.install)
    print(json.dumps({k: v for k, v in report.items() if k != "mappings"}, ensure_ascii=False))


if __name__ == "__main__":
    main()
