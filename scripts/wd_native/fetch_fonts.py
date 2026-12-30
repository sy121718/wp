"""按真实来源字体需求解析授权本地文件、固定缓存或显式 Google 字体资源。"""

import argparse
import fcntl
import hashlib
import re
import shutil
from io import BytesIO
from pathlib import Path
from urllib.parse import quote, urlencode, urlsplit

import requests
from sources import read, save, sha

SYSTEM_FONTS = {
    "arial",
    "helvetica",
    "times new roman",
    "georgia",
    "courier new",
    "verdana",
    "tahoma",
    "trebuchet ms",
    "system-ui",
    "sans-serif",
    "serif",
    "monospace",
    "inherit",
    "default",
    "-apple-system",
    "blinkmacsystemfont",
    "segoe ui",
}
LIMIT = 12 * 1024 * 1024


def request_bytes(url, hosts):
    u = urlsplit(url)
    if u.scheme != "https" or u.netloc not in hosts:
        raise ValueError("字体资源来源不在授权域名内")
    with requests.get(
        url,
        timeout=(8, 40),
        allow_redirects=False,
        stream=True,
        headers={"User-Agent": "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36"},
    ) as response:
        response.raise_for_status()
        parts, size = [], 0
        for part in response.iter_content(65536):
            size += len(part)
            if size > LIMIT:
                raise ValueError("字体资源过大")
            parts.append(part)
    return b"".join(parts)


def obtain(directory, name, url, expected):
    if Path(name).name != name or not name.endswith((".woff2", "-OFL.txt", "-LICENSE.txt")):
        raise ValueError("无效字体资源名称")
    target = directory / name
    if target.exists():
        if sha(target) != expected:
            raise ValueError("本地字体版本不同，拒绝覆盖")
        return
    raw = request_bytes(url, {"fonts.gstatic.com", "raw.githubusercontent.com"})
    if hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError("字体或许可摘要改变，必须重新审核来源")
    with target.open("xb") as file:
        file.write(raw)


def to_woff2(raw):
    """在已取得来源许可后转换真实SFNT/WOFF，保留时间戳以保证同输入字节确定。"""
    if len(raw) > LIMIT or raw[:4] not in (b"wOF2", b"wOFF", b"\x00\x01\x00\x00", b"OTTO"):
        raise ValueError("字体来源签名不受支持")
    if raw[:4] == b"wOF2":
        return raw, None
    import fontTools
    from fontTools.ttLib import TTFont

    with TTFont(BytesIO(raw), recalcTimestamp=False) as font:
        font.flavor = "woff2"
        output = BytesIO()
        font.save(output)
    return output.getvalue(), {
        "tool": "fontTools",
        "version": fontTools.__version__,
        "sourceFormat": raw[:4].hex(),
        "targetFormat": "woff2",
        "recalcTimestamp": False,
    }


def inspect_font(path):
    """读取二进制名称、字形覆盖和权重；无法校验时显式失败，不假定字体完整。"""
    try:
        from fontTools.ttLib import TTFont
    except ImportError as exc:
        raise RuntimeError("字体校验需要 fonttools 与 brotli，请安装后重试") from exc
    if not path.is_file() or not 0 < path.stat().st_size <= LIMIT or path.read_bytes()[:4] != b"wOF2":
        raise ValueError("原生主题只支持经校验的 WOFF2 字体文件")
    with TTFont(path, lazy=True) as font:
        names = font["name"]
        family = names.getDebugName(16) or names.getDebugName(1)
        license_text = names.getDebugName(13) or ""
        cmap = set((font.getBestCmap() or {}).keys())
        axes = {a.axisTag: (a.minValue, a.maxValue) for a in font["fvar"].axes} if "fvar" in font else {}
        weight = axes.get("wght") or (font["OS/2"].usWeightClass, font["OS/2"].usWeightClass)
        return {
            "axes": axes,
            "family": family,
            "characters": cmap,
            "weight": weight,
            "style": "italic" if font["OS/2"].fsSelection & 1 or font["post"].italicAngle else "normal",
            "licenseText": license_text,
        }


def validate_face(directory, record, face, requirement):
    name = face["file"]
    if Path(name).name != name:
        raise ValueError("字体清单路径越界")
    path = directory / name
    if sha(path) != face["sha256"]:
        raise ValueError("字体缓存摘要不匹配")
    actual = inspect_font(path)
    base_family = requirement["family"].casefold()
    binary_family = actual["family"].casefold()
    suffixes = {
        "thin": 100,
        "extra light": 200,
        "extralight": 200,
        "ultralight": 200,
        "light": 300,
        "regular": 400,
        "normal": 400,
        "book": 400,
        "medium": 500,
        "semi bold": 600,
        "semibold": 600,
        "demibold": 600,
        "bold": 700,
        "extra bold": 800,
        "extrabold": 800,
        "ultrabold": 800,
        "black": 900,
        "heavy": 900,
    }
    named_weight = next(
        (weight for suffix, weight in suffixes.items() if binary_family == base_family + " " + suffix), None
    )
    family_matches = binary_family == base_family or (
        named_weight is not None and actual["weight"] == (named_weight, named_weight)
    )
    if not family_matches and not (record.get("sourceAlias") and face.get("sourceField")):
        raise ValueError("字体二进制名称与来源声明不符")
    declared = str(face.get("weight", "400")).split()
    if not 1 <= len(declared) <= 2 or not all(w.isdecimal() for w in declared):
        raise ValueError("字体清单权重形状无效")
    declared_range = (min(map(int, declared)), max(map(int, declared)))
    if declared_range[0] < actual["weight"][0] or declared_range[1] > actual["weight"][1]:
        if not (
            (record.get("sourceAlias") and face.get("sourceField"))
            or (
                record.get("provider") == "google-fonts"
                and face.get("cssFamily", "").casefold() == base_family
            )
        ):
            raise ValueError("字体清单宣称的权重超出实际文件")
        actual["weightMapping"] = (
            "explicit source CSS" if record.get("sourceAlias") else "Google official CSS declaration"
        )
    if face.get("style", "normal") != actual["style"]:
        raise ValueError("字体清单宣称的样式与实际文件不符")
    required = {ord(c) for c in requirement.get("characters", "") if ord(c) >= 32}
    missing = required - actual["characters"]
    # 标点与 emoji 的字形按浏览器既有系统后备栈处理，不改来源文本或字体文件。
    allowed_fallback = {0x2011, 0x2033, 0x2764, 0xFE0F}
    if missing - allowed_fallback:
        raise ValueError("字体缺少来源所用字符：" + ",".join(f"U+{n:04X}" for n in sorted(missing)[:16]))
    actual["charactersVerified"] = len(required - missing)
    actual["glyphFallback"] = {
        "missingCodepoints": [f"U+{n:04X}" for n in sorted(missing)],
        "status": "system-fallback-pending-review" if missing else "not-needed",
        "rule": "CSS per-character system font fallback; source text unchanged",
        "verified": not missing,
    }
    if record.get("licenseFile"):
        license_file = directory / record["licenseFile"]
        if (
            Path(record["licenseFile"]).name != record["licenseFile"]
            or sha(license_file) != record["licenseSHA256"]
        ):
            raise ValueError("字体许可文件摘要不匹配")
        license_text = license_file.read_text()
    elif record.get("authorization") == "user-provided-source":
        license_text = actual["licenseText"]
    else:
        raise ValueError("字体缺少来源授权或可核验许可")
    actual["declaredWeightRange"] = declared_range
    return path, actual, license_text


def local_records(roots, directory):
    result = []
    for root in roots:
        root = Path(root).resolve()
        for path in sorted(root.rglob("*.woff2")):
            if not path.resolve().is_relative_to(root):
                raise ValueError("本地字体符号链接越过授权源根目录")
            info = inspect_font(path)
            digest = sha(path)
            name = "source-" + digest[:24] + ".woff2"
            target = directory / name
            if not target.exists():
                shutil.copyfile(path, target)
            elif sha(target) != digest:
                raise ValueError("本地来源字体缓存不一致")
            lo, hi = info["weight"]
            result.append(
                {
                    "authorization": "user-provided-source",
                    "source": str(path.relative_to(root)),
                    "fonts": [
                        {
                            "name": info["family"],
                            "file": name,
                            "sha256": digest,
                            "weight": str(int(lo)) if lo == hi else f"{int(lo)} {int(hi)}",
                            "style": "normal",
                        }
                    ],
                }
            )
    return result


def google_record(requirement, directory):
    family = requirement["family"]
    weights = sorted(
        {int(w) for w in requirement.get("weights", ["400", "600", "700"]) if str(w).isdecimal()}
    )
    if not weights or any(not 1 <= w <= 1000 for w in weights):
        raise ValueError("字体所需权重无效")
    characters = "".join(sorted(set(requirement.get("characters", ""))))
    if len(characters) > 1800:
        raise ValueError("字体字符需求超过单次可审核子集范围")
    axis = ":wght@" + ";".join(map(str, weights))
    if "italic" in requirement.get("styles", []):
        axis = ":ital,wght@" + ";".join(f"{italic},{weight}" for italic in (0, 1) for weight in weights)
    query = {"family": family + axis, "display": "swap"}
    if characters:
        query["text"] = characters
    url = "https://fonts.googleapis.com/css2?" + urlencode(query, quote_via=quote)
    css = request_bytes(url, {"fonts.googleapis.com"}).decode("utf8")
    license_raw, license_url = None, None
    directory_name = re.sub("[^a-z0-9]", "", family.casefold())
    for folder, filename in [
        ("ofl", "OFL.txt"),
        ("apache", "LICENSE.txt"),
        ("ufl", "UFL.txt"),
        ("ufl", "LICENSE.txt"),
    ]:
        candidate = (
            f"https://raw.githubusercontent.com/google/fonts/main/{folder}/{directory_name}/{filename}"
        )
        try:
            license_raw = request_bytes(candidate, {"raw.githubusercontent.com"})
            license_url = candidate
            break
        except requests.HTTPError as exc:
            if exc.response is None or exc.response.status_code != 404:
                raise
    if license_raw is None:
        raise ValueError("没有取得当前字体可核验的授权文本")
    license_text = license_raw.decode("utf8")
    if not any(k in license_text for k in ("OPEN FONT LICENSE", "Apache License", "UBUNTU FONT LICENCE")):
        raise ValueError("字体许可内容不能识别，未自动认定授权")
    digest = hashlib.sha256(license_raw).hexdigest()
    license_file = "font-" + digest[:20] + "-LICENSE.txt"
    target = directory / license_file
    if target.exists() and sha(target) != digest:
        raise ValueError("字体许可缓存不一致")
    if not target.exists():
        target.write_bytes(license_raw)
    faces = []
    for block in re.findall(r"@font-face\s*\{([^}]+)\}", css):
        source = re.search(r"url\(([^)]+)\)", block)
        css_family = re.search(r"font-family:\s*([^;]+)", block)
        weight = re.search(r"font-weight:\s*([^;]+)", block)
        style = re.search(r"font-style:\s*([^;]+)", block)
        if not source or not weight:
            raise ValueError("字体CSS没有完整face定义")
        face_url = source[1].strip("\"'")
        raw = request_bytes(face_url, {"fonts.gstatic.com"})
        source_digest = hashlib.sha256(raw).hexdigest()
        raw, conversion = to_woff2(raw)
        digest = hashlib.sha256(raw).hexdigest()
        name = "font-" + digest[:24] + ".woff2"
        path = directory / name
        if path.exists() and sha(path) != digest:
            raise ValueError("字体缓存内容不一致")
        if not path.exists():
            path.write_bytes(raw)
        inspect_font(path)
        faces.append(
            {
                "name": family,
                "cssFamily": css_family[1].strip("\"'") if css_family else None,
                "file": name,
                "sha256": digest,
                "url": face_url,
                "css": url,
                "cssSHA256": hashlib.sha256(css.encode()).hexdigest(),
                "sourceSHA256": source_digest,
                "conversion": conversion,
                "weight": weight[1].strip(),
                "style": style[1].strip() if style else "normal",
            }
        )
    if not faces:
        raise ValueError("没有返回可导入字体face")
    return {
        "provider": "google-fonts",
        "fonts": faces,
        "license": license_url,
        "licenseFile": license_file,
        "licenseSHA256": sha(target),
    }


def resolve_fonts(requirements, directory, roots=(), download=False, files=None):
    directory = Path(directory)
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / "fonts.json"
    cache = read(path) if path.exists() else []
    local = local_records(roots, directory) if roots else []
    available = [*local, *cache]
    resolved, evidence, additions = [], [], []
    for req in requirements:
        family = req["family"]
        if req.get("kind") == "system" or family.casefold() in SYSTEM_FONTS or family == "System font stack":
            evidence.append(
                {"family": family, "status": "system", "embedded": False, "sources": req.get("sources", [])}
            )
            continue
        matches = [(r, f) for r in available for f in r["fonts"] if f["name"].casefold() == family.casefold()]
        for asset in req.get("assets", []):
            source = Path(files[asset["id"]]) if files and asset["id"] in files else None
            raw = source.read_bytes() if source and source.is_file() else None
            if raw is None and download:
                raw = request_bytes(
                    re.sub(r"^http://", "https://", asset["url"]), {"dummy.xtemos.com", "woodmart.xtemos.com"}
                )
            if raw is None:
                continue
            digest = hashlib.sha256(raw).hexdigest()
            name = "source-" + digest[:24] + ".woff2"
            target = directory / name
            if target.exists() and sha(target) != digest:
                raise ValueError("来源字体缓存摘要不符")
            if not target.exists():
                target.write_bytes(raw)
            record = {
                "sourceAlias": True,
                "authorization": "user-provided-source",
                "fonts": [
                    {
                        "name": family,
                        "weight": asset["weight"],
                        "style": asset["style"],
                        "file": name,
                        "sha256": digest,
                        "url": asset["url"],
                        "source": asset["source"],
                        "sourceField": asset["sourceField"],
                    }
                ],
            }
            matches.extend((record, face) for face in record["fonts"])
            if record not in cache and record not in additions:
                additions.append(record)
        google_attempted = False
        if not matches and download and (req.get("google") or not req.get("assets")):
            google_attempted = True
            record = google_record(req, directory)
            matches = [(record, f) for f in record["fonts"]]
            additions.append(record)
            merge_records(directory, [record])
        if not matches:
            raise ValueError("缺少来源字体，未静默替换：" + family)
        weights = {int(w) for w in req.get("weights", []) if str(w).isdecimal()}
        good = []
        failures = []
        for record, face in matches:
            try:
                source, info, license_text = validate_face(directory, record, face, req)
            except (ValueError, OSError) as exc:
                failures.append(str(exc))
                continue
            good.append((record, face, source, info, license_text))
        styles = set(req.get("styles") or ["normal"])
        covered = {
            (info["style"], w)
            for _, _, _, info, _ in good
            for w in weights
            if info["declaredWeightRange"][0] <= w <= info["declaredWeightRange"][1]
        }
        expected = {(style, w) for style in styles for w in weights}
        if (
            download
            and req.get("google")
            and not google_attempted
            and (not good or expected - covered or styles - {info["style"] for _, _, _, info, _ in good})
        ):
            record = google_record(req, directory)
            additions.append(record)
            merge_records(directory, [record])
            for face in record["fonts"]:
                try:
                    source, info, license_text = validate_face(directory, record, face, req)
                except (ValueError, OSError) as exc:
                    failures.append(str(exc))
                    continue
                good.append((record, face, source, info, license_text))
            covered = {
                (info["style"], w)
                for _, _, _, info, _ in good
                for w in weights
                if info["declaredWeightRange"][0] <= w <= info["declaredWeightRange"][1]
            }
        weight_fallbacks = []
        for style, requested in sorted(expected - covered):
            available_weights = {
                w
                for _, _, _, info, _ in good
                if info["style"] == style
                for w in range(int(info["declaredWeightRange"][0]), int(info["declaredWeightRange"][1]) + 1)
            }
            if not available_weights:
                continue
            if 400 <= requested <= 500:
                order = (
                    sorted(w for w in available_weights if requested <= w <= 500)
                    + sorted((w for w in available_weights if w < requested), reverse=True)
                    + sorted(w for w in available_weights if w > 500)
                )
            elif requested < 400:
                order = sorted((w for w in available_weights if w <= requested), reverse=True) + sorted(
                    w for w in available_weights if w > requested
                )
            else:
                order = sorted(w for w in available_weights if w >= requested) + sorted(
                    (w for w in available_weights if w < requested), reverse=True
                )
            matched = order[0]
            covered.add((style, requested))
            weight_fallbacks.append(
                {
                    "style": style,
                    "requested": requested,
                    "matchedDeclaredWeight": matched,
                    "rule": "CSS same-family font weight matching",
                    "status": "degraded-pending-review",
                }
            )
        if styles - {info["style"] for _, _, _, info, _ in good}:
            raise ValueError("字体缺少来源所需的样式：" + family + "；" + str(failures))
        if not good or expected - covered:
            raise ValueError(f"字体 {family} 字形/权重校验失败：{failures or sorted(expected - covered)}")
        for record, face, source, info, license_text in good:
            url = "/storage/atelier/" + source.name
            item = {
                "family": family,
                "url": url,
                "weight": face["weight"],
                "style": face.get("style", "normal"),
            }
            if item in resolved:
                continue
            resolved.append(item)
            if record not in cache and record not in additions:
                additions.append(record)
            evidence.append(
                {
                    **face,
                    "family": family,
                    "status": "embedded",
                    "charactersVerified": info["charactersVerified"],
                    "glyphFallback": info["glyphFallback"],
                    "binaryFamily": info["family"],
                    "binaryWeight": info["weight"],
                    "weightMapping": info.get("weightMapping"),
                    "weightFallbacks": weight_fallbacks,
                    "precision": "degraded-pending-review"
                    if weight_fallbacks
                    or info.get("weightMapping")
                    or info["glyphFallback"]["missingCodepoints"]
                    else "exact",
                    "axes": info.get("axes", {}),
                    "sources": req.get("sources", []),
                    "licenseText": license_text,
                    "licenseFile": record.get("licenseFile"),
                    "authorization": record.get("authorization"),
                    "license": record.get("license"),
                    "licenseSHA256": record.get("licenseSHA256"),
                }
            )
    if additions:
        merge_records(directory, additions)
    return resolved, evidence


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--requirements", type=Path)
    parser.add_argument("--source-root", action="append", default=[], type=Path)
    parser.add_argument("--download-google", action="store_true")
    args = parser.parse_args()
    args.directory.mkdir(exist_ok=True, parents=True)
    if args.requirements:
        data = read(args.requirements)
        reqs = data.get("requirements", data).get("fonts", []) if isinstance(data, dict) else data
        fonts, evidence = resolve_fonts(reqs, args.directory, args.source_root, args.download_google)
        save(args.directory / "font-proof.json", {"fonts": fonts, "evidence": evidence})
    else:
        # 已锁定清单只是离线缓存种子，不限制来源可使用的family。
        manifest = read(Path(__file__).with_name("fonts.json"))
        for item in manifest:
            obtain(args.directory, item["licenseFile"], item["license"], item["licenseSHA256"])
            for font in item["fonts"]:
                obtain(args.directory, font["file"], font["url"], font["sha256"])
        current = read(args.directory / "fonts.json") if (args.directory / "fonts.json").exists() else []
        save(args.directory / "fonts.json", [*current, *[r for r in manifest if r not in current]])


def merge_records(directory, additions):
    """下载不持锁，提交时重读并合并，防止不同family并行丢失清单。"""
    directory = Path(directory)
    directory.mkdir(parents=True, exist_ok=True)
    with (directory / ".manifest.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        path = directory / "fonts.json"
        current = read(path) if path.is_file() else []
        save(path, [*current, *[r for r in additions if r not in current]])


def font_snapshot(requirements, directory):
    """仅绑定当前主题实际通过字形/样式校验的face和许可字节。"""
    directory = Path(directory)
    fonts, evidence = resolve_fonts(requirements, directory)
    files = {}
    faces = []
    for item in evidence:
        if item["status"] != "embedded":
            continue
        face = {k: v for k, v in item.items() if k != "licenseText"}
        faces.append(face)
        files[item["file"]] = item["sha256"]
        if item.get("licenseFile"):
            files[item["licenseFile"]] = item["licenseSHA256"]
    return {
        "format": "wd-font-snapshot-v1",
        "families": sorted({f["family"] for f in fonts}),
        "faces": faces,
        "files": dict(sorted(files.items())),
    }


if __name__ == "__main__":
    main()
