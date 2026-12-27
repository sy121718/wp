#!/usr/bin/env python3
"""只读解析本地插件资料，安全展开归档并生成可复查的静态特征索引。"""

import argparse
import collections
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import subprocess
import tarfile
import time
import zipfile


TEXT_SUFFIXES = {
    ".php", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".css", ".scss", ".sass",
    ".less", ".html", ".htm", ".twig", ".json", ".xml", ".txt", ".md", ".sql", ".patch",
    ".diff", ".yaml", ".yml", ".ini", ".conf", ".pot", ".po", ".svg", ".map", ".sh",
}
ARCHIVE_SUFFIXES = (".zip", ".tar", ".tgz", ".tar.gz", ".tar.bz2", ".tar.xz")
PATTERNS = {
    "hooks": re.compile(r"\b(?:add_action|add_filter|do_action|apply_filters)\s*\(\s*['\"]([^'\"\r\n]{1,180})['\"]"),
    "routes": re.compile(r"\b(?:register_rest_route|register_post_type|register_taxonomy|register_block_type|add_shortcode)\s*\(\s*['\"]([^'\"\r\n]{1,180})['\"]"),
    "classes": re.compile(r"\b(?:class|interface|trait)\s+([A-Za-z_][A-Za-z0-9_\\]{1,180})"),
    "functions": re.compile(r"\bfunction\s+([A-Za-z_][A-Za-z0-9_]{1,180})\s*\("),
    "options": re.compile(r"\b(?:get_option|add_option|update_option|register_setting|delete_option)\s*\(\s*['\"]([^'\"\r\n]{1,180})['\"]"),
    "tables": re.compile(r"\b(?:CREATE\s+TABLE(?:\s+IF\s+NOT\s+EXISTS)?|ALTER\s+TABLE|INSERT\s+INTO)\s+[`\"]?([A-Za-z_][A-Za-z0-9_]{1,180})", re.I),
}
SIGNALS = {
    "cart_recovery": r"abandon(?:ed|ment)?[ _-]?cart|cart[ _-]?abandon|cart_recovery|recover_cart",
    "discount_pricing": r"tier[ _-]?pric|discount[ _-]?rule|dynamic[ _-]?pric|quantity[ _-]?discount|bulk[ _-]?pric",
    "bundles_options": r"bundled[ _-]?item|product[ _-]?(?:bundle|option)|conditional[ _-]?logic|sku[ _-]?alias",
    "gift_credit_rewards": r"gift[ _-]?card|store[ _-]?credit|points[ _-]?(?:and[ _-]?)?reward|loyalty",
    "subscription_membership": r"subscription|membership|renewal|recurring[ _-]?payment",
    "affiliate_funnel": r"affiliate|referral|upsell|downsell|order[ _-]?bump|sales[ _-]?funnel",
    "shipping_tracking": r"shipment|tracking[ _-]?(?:number|provider)|yunexpress|shipping[ _-]?label|fulfil",
    "payment": r"payment[ _-]?(?:gateway|intent)|wintopay|cartadicredito|apple[ _-]?pay|google[ _-]?pay",
    "seo": r"canonical|sitemap|structured[ _-]?data|schema\.org|meta[ _-]?description|redirect[ _-]?manager",
    "performance_media": r"lazy[ _-]?load|critical[ _-]?css|page[ _-]?cache|webp|avif|image[ _-]?optim",
    "forms_leads_chat": r"form[ _-]?submission|contact[ _-]?form|gravity[ _-]?forms|flamingo|rapidchat|lead[ _-]?capture",
    "builder": r"elementor|gutenberg|register_block_type|block[ _-]?editor|visual[ _-]?builder|revslider",
    "security": r"wordfence|firewall|malware|login[ _-]?(?:security|limit)|rate[ _-]?limit",
}
SIGNAL_PATTERNS = {key: re.compile(pattern, re.I) for key, pattern in SIGNALS.items()}
PREFILTERS = {
    "hooks": ("add_action", "add_filter", "do_action", "apply_filters"),
    "routes": ("register_rest_route", "register_post_type", "register_taxonomy", "register_block_type", "add_shortcode"),
    "classes": ("class", "interface", "trait"), "functions": ("function",),
    "options": ("get_option", "add_option", "update_option", "register_setting", "delete_option"),
    "tables": ("create", "alter", "insert"), "cart_recovery": ("abandon", "cart_recovery", "recover_cart"),
    "discount_pricing": ("pric", "discount"), "bundles_options": ("bundled", "product", "conditional", "sku"),
    "gift_credit_rewards": ("gift", "credit", "points", "loyalty"),
    "subscription_membership": ("subscription", "membership", "renewal", "recurring"),
    "affiliate_funnel": ("affiliate", "referral", "upsell", "downsell", "bump", "funnel"),
    "shipping_tracking": ("shipment", "tracking", "yunexpress", "shipping", "fulfil"),
    "payment": ("payment", "wintopay", "cartadicredito", "apple", "google"),
    "seo": ("canonical", "sitemap", "structured", "schema.org", "meta", "redirect"),
    "performance_media": ("lazy", "critical", "page", "webp", "avif", "image"),
    "forms_leads_chat": ("form", "contact", "gravity", "flamingo", "rapidchat", "lead"),
    "builder": ("elementor", "gutenberg", "register_block_type", "block", "visual", "revslider"),
    "security": ("wordfence", "firewall", "malware", "login", "limit"),
}
SCAN_RULES_SHA256 = hashlib.sha256(json.dumps({"patterns": {key: [value.pattern, value.flags] for key, value in PATTERNS.items()}, "signals": {key: [value.pattern, value.flags] for key, value in SIGNAL_PATTERNS.items()}, "text_suffixes": sorted(TEXT_SUFFIXES), "scanner_schema": 1}, sort_keys=True).encode("utf-8")).hexdigest()


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(block)
    return value.hexdigest()


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    temporary.replace(path)


def stage_original(path, relative, cache):
    """有限并发预取，后续随机读取只访问本地缓存；中断文件不成为完成文件。"""
    target = cache / "originals" / relative
    target.parent.mkdir(parents=True, exist_ok=True)
    temporary = target.with_name(target.name + ".part")
    print(json.dumps({"source": relative, "phase": "读取原始资料"}, ensure_ascii=False), flush=True)
    metadata_path = cache / "original-manifests" / (hashlib.sha256(relative.encode("utf-8")).hexdigest() + ".json")
    metadata = path.stat()
    if target.exists() and metadata_path.exists():
        expected = json.loads(metadata_path.read_text(encoding="utf-8"))
        if expected["source_bytes"] == metadata.st_size and expected["source_mtime_ns"] == metadata.st_mtime_ns:
            if target.stat().st_size != expected["source_bytes"] or digest(target) != expected["sha256"]:
                raise ValueError("原始资料缓存摘要不一致")
            return target
    attempts_path = cache / "read-attempts" / (hashlib.sha256(relative.encode("utf-8")).hexdigest() + ".json")
    attempts = json.loads(attempts_path.read_text(encoding="utf-8")) if attempts_path.exists() else []
    started = time.monotonic()
    part_manifest = metadata_path.with_suffix(".part.json")
    current_source = {"source_bytes": metadata.st_size, "source_mtime_ns": metadata.st_mtime_ns}
    if temporary.exists():
        partial = json.loads(part_manifest.read_text(encoding="utf-8")) if part_manifest.exists() else {}
        if any(partial.get(key) != value for key, value in current_source.items()):
            raise ValueError("部分读取缓存缺少匹配的源记录，拒绝续读")
        if temporary.stat().st_size > metadata.st_size:
            raise ValueError("部分读取缓存大于原件，拒绝续读")
        if partial.get("partial_bytes") != temporary.stat().st_size or partial.get("partial_sha256") != digest(temporary):
            raise ValueError("部分读取缓存摘要不一致，拒绝续读")
    write_json(part_manifest, {**current_source, "partial_bytes": temporary.stat().st_size if temporary.exists() else 0, "partial_sha256": digest(temporary) if temporary.exists() else hashlib.sha256(b"").hexdigest()})
    timeout = 180 if not attempts else 360
    copy_program = "import shutil,sys\nwith open(sys.argv[1],'rb') as source, open(sys.argv[2],'ab') as output:\n source.seek(output.tell())\n shutil.copyfileobj(source,output,1024*1024)\n"
    resume_offset = temporary.stat().st_size if temporary.exists() else 0
    try:
        result = subprocess.run([os.sys.executable, "-c", copy_program, str(path), str(temporary)], stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout, check=False)
        if result.returncode:
            raise OSError("原始资料读取失败，复制进程状态 " + str(result.returncode))
    except (OSError, subprocess.SubprocessError) as error:
        attempts.append({"attempt": len(attempts) + 1, "outcome": "failed", "elapsed_seconds": round(time.monotonic() - started, 2), "resume_offset": resume_offset, "partial_bytes": temporary.stat().st_size if temporary.exists() else 0, "error": type(error).__name__})
        write_json(part_manifest, {**current_source, "partial_bytes": temporary.stat().st_size if temporary.exists() else 0, "partial_sha256": digest(temporary) if temporary.exists() else hashlib.sha256(b"").hexdigest()})
        write_json(attempts_path, attempts)
        if isinstance(error, subprocess.TimeoutExpired):
            raise TimeoutError("原始资料读取超时（" + str(timeout) + " 秒）；已保存 " + str(attempts[-1]["partial_bytes"]) + " 字节用于续读") from error
        raise
    if temporary.stat().st_size != metadata.st_size:
        raise ValueError("原始资料复制长度不一致")
    temporary.replace(target)
    attempts.append({"attempt": len(attempts) + 1, "outcome": "completed", "elapsed_seconds": round(time.monotonic() - started, 2), "resume_offset": resume_offset, "bytes": metadata.st_size})
    write_json(attempts_path, attempts)
    write_json(metadata_path, {"source": relative, "source_bytes": metadata.st_size, "source_mtime_ns": metadata.st_mtime_ns, "sha256": digest(target)})
    return target


def declared_archive_kind(path):
    name = path.name.lower()
    if name.endswith(".zip"):
        return "zip"
    if name.endswith(ARCHIVE_SUFFIXES[1:]):
        return "tar"
    return None


def archive_kind(path):
    """以实际容器确认格式，后缀只用于提示，不将误命名包误报为损坏。"""
    with path.open("rb") as stream:
        header = stream.read(512)
    plausible_zip = declared_archive_kind(path) is not None or header.startswith((b"PK\x03\x04", b"PK\x05\x06", b"PK\x07\x08"))
    if header.startswith((b"PK\x03\x04", b"PK\x05\x06", b"PK\x07\x08")) and zipfile.is_zipfile(path):
        return "zip"
    plausible_tar = declared_archive_kind(path) is not None or header.startswith((b"\x1f\x8b", b"BZh", b"\xfd7zXZ")) or header[257:262] == b"ustar"
    if plausible_tar and tarfile.is_tarfile(path):
        return "tar"
    if plausible_zip and zipfile.is_zipfile(path):
        return "zip"
    return None


def safe_target(root, name):
    name = name.replace("\\", "/")
    pure = PurePosixPath(name)
    if pure.is_absolute() or ".." in pure.parts or "\x00" in name:
        raise ValueError("归档成员路径越界")
    target = root.joinpath(*pure.parts)
    if not target.resolve().is_relative_to(root.resolve()):
        raise ValueError("归档成员路径越界")
    return target


def extract(path, destination, budget):
    """只写普通文件；不恢复权限、软链接、硬链接、设备和归档所有者。"""
    destination.mkdir(parents=True, exist_ok=True)
    errors = []
    total = 0
    members = 0
    manifest = {}

    def copy_member(name, size, stream):
        nonlocal total, members
        target = safe_target(destination, name)
        if size > 512 * 1024 * 1024 or total + size > budget:
            raise ValueError("归档超出展开字节预算")
        if target.exists():
            raise ValueError("归档包含重复目标文件")
        target.parent.mkdir(parents=True, exist_ok=True)
        with target.open("xb") as output:
            copied = shutil.copyfileobj(stream, output)
        actual = target.stat().st_size
        if actual != size:
            raise ValueError("归档成员实际长度不符")
        total += actual
        members += 1
        manifest[str(target.relative_to(destination))] = {"bytes": actual, "sha256": digest(target)}

    if archive_kind(path) == "zip":
        with zipfile.ZipFile(path) as archive:
            for member in archive.infolist():
                if member.is_dir():
                    continue
                try:
                    if member.flag_bits & 1:
                        raise ValueError("加密成员未解析")
                    mode = member.external_attr >> 16
                    if stat.S_ISLNK(mode):
                        raise ValueError("软链接未展开")
                    with archive.open(member) as stream:
                        copy_member(member.filename, member.file_size, stream)
                except (OSError, ValueError, RuntimeError, zipfile.BadZipFile) as error:
                    errors.append({"member": member.filename, "error": str(error)})
    else:
        with tarfile.open(path, "r:*") as archive:
            for member in archive:
                if member.isdir():
                    continue
                try:
                    if not member.isfile():
                        raise ValueError("非普通文件未展开")
                    stream = archive.extractfile(member)
                    if stream is None:
                        raise ValueError("读取成员失败")
                    with stream:
                        copy_member(member.name, member.size, stream)
                except (OSError, ValueError, RuntimeError, tarfile.TarError) as error:
                    errors.append({"member": member.name, "error": str(error)})
    return {"files": members, "bytes": total, "errors": errors, "manifest": manifest}


def validate_extracted_cache(destination, stamp, extraction):
    manifest = extraction.get("manifest")
    if manifest is None:
        raise ValueError("缓存缺少逐文件摘要，不可证明完整性")
    files = sorted(value for value in destination.rglob("*") if value.is_file() and value != stamp)
    if {str(value.relative_to(destination)) for value in files} != set(manifest):
        raise ValueError("展开缓存的文件集合不一致")
    for path in files:
        expected = manifest[str(path.relative_to(destination))]
        if path.stat().st_size != expected["bytes"] or digest(path) != expected["sha256"]:
            raise ValueError("展开缓存的文件摘要不一致：" + str(path.relative_to(destination)))


def source_text(path):
    if path.suffix.lower() == ".pdf":
        if not shutil.which("pdftotext"):
            return None, "PDF 缺少 pdftotext，已校验原字节但未提取正文"
        result = subprocess.run(["pdftotext", "-layout", str(path), "-"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
        if result.returncode:
            return None, "PDF 正文提取失败"
        return result.stdout.decode("utf-8", errors="replace"), None
    raw = path.read_bytes()
    if path.suffix.lower() not in TEXT_SUFFIXES and "\x00" in raw[:8192].decode("latin1"):
        return None, None
    if path.suffix.lower() not in TEXT_SUFFIXES:
        try:
            return raw.decode("utf-8"), None
        except UnicodeDecodeError:
            return None, None
    return raw.decode("utf-8", errors="replace"), None


def scan_files(root, files, evidence_path):
    counts = collections.Counter()
    feature_sets = {key: set() for key in PATTERNS}
    signal_counts = collections.Counter()
    signal_samples = collections.defaultdict(list)
    entrypoints = []
    documents = []
    errors = []
    extensions = collections.Counter()
    last_progress = time.monotonic()
    evidence_path.parent.mkdir(parents=True, exist_ok=True)
    with evidence_path.open("w", encoding="utf-8") as evidence:
        for path in files:
            relative = str(path.relative_to(root))
            try:
                size = path.stat().st_size
                record = {"path": relative, "bytes": size, "sha256": digest(path)}
                counts["files"] += 1
                counts["bytes"] += size
                extensions[path.suffix.lower() or "<none>"] += 1
                if archive_kind(path):
                    record["kind"] = "archive"
                    counts["archive_files"] += 1
                else:
                    text, problem = source_text(path)
                    if problem:
                        errors.append({"path": relative, "error": problem})
                    if text is None:
                        record["kind"] = "binary"
                        counts["binary_files"] += 1
                        counts["binary_bytes"] += size
                    else:
                        record["kind"] = "text"
                        record["lines"] = text.count("\n") + bool(text)
                        counts["text_files"] += 1
                        counts["text_bytes"] += size
                        counts["text_lines"] += record["lines"]
                        record["features"] = {}
                        ascii_lower = text.lower() if text.isascii() else None
                        for key, pattern in PATTERNS.items():
                            if ascii_lower is not None and not any(value in ascii_lower for value in PREFILTERS[key]):
                                continue
                            values = sorted(set(pattern.findall(text)))
                            if values:
                                feature_sets[key].update(values)
                                record["features"][key] = values
                        record["signals"] = {}
                        for key, pattern in SIGNAL_PATTERNS.items():
                            if ascii_lower is not None and not any(value in ascii_lower for value in PREFILTERS[key]):
                                continue
                            matches = sum(1 for unused in pattern.finditer(text))
                            if matches:
                                signal_counts[key] += matches
                                record["signals"][key] = matches
                                if len(signal_samples[key]) < 12 and path.suffix.lower() not in {".map", ".po", ".pot"}:
                                    signal_samples[key].append(relative)
                        if path.suffix.lower() == ".php":
                            header = text[:10000]
                            name = re.search(r"^\s*\*?\s*(?:Plugin|Theme) Name:\s*(.+)$", header, re.M | re.I)
                            if name:
                                version = re.search(r"^\s*\*?\s*Version:\s*(.+)$", header, re.M | re.I)
                                entrypoints.append({"path": relative, "name": name.group(1).strip()[:200], "version": version.group(1).strip()[:80] if version else None})
                        if path.name.lower().startswith(("readme", "changelog", "license", "licence")) or path.suffix.lower() in {".md", ".pdf", ".patch", ".sql"}:
                            documents.append(relative)
                evidence.write(json.dumps(record, ensure_ascii=False) + "\n")
                if counts["files"] % 1000 == 0 or time.monotonic() - last_progress >= 30:
                    print(json.dumps({"phase": "扫描文本", "package": root.name, "scanned_files": counts["files"], "total_files": len(files), "scanned_bytes": counts["bytes"]}, ensure_ascii=False), flush=True)
                    last_progress = time.monotonic()
            except (OSError, ValueError, subprocess.SubprocessError) as error:
                errors.append({"path": relative, "error": str(error)})
    return {
        "counts": dict(counts), "extensions": dict(extensions.most_common()),
        "features": {key: {"unique": len(values), "examples": sorted(values)[:50]} for key, values in feature_sets.items()},
        "signals": dict(signal_counts.most_common()), "signal_samples": dict(signal_samples),
        "entrypoints": entrypoints, "documents": documents, "errors": errors,
    }


def slug(path, checksum):
    safe = re.sub(r"[^A-Za-z0-9._-]+", "-", path.name).strip("-.")[:90] or "source"
    return safe + "-" + checksum[:12]


def domain_for(source):
    name = source.lower()
    if "ipi-driver" in name:
        return "platform"
    if any(value in name for value in ("woocommerce", "woo-", "cartflows", "tier-pricing", "affiliate", "ipi-yunexpress", "wintopay", "product-options", "setup-bundle", "check-wpo", "wpo-settings")):
        return "commerce"
    if any(value in name for value in ("yoast", "wordpress-seo", "wp-rocket", "wp-smush", "wp-super-cache", "autoptimize", "wordfence", "elementor", "kadence", "astra", "woodmart", "generateblocks", "otter", "spectra", "stackable", "revslider", "private-motion", "contact-form", "gravity", "flamingo", "rapidchat", "advanced-custom-fields", "classic-editor")):
        return "traffic-builder"
    return "ancillary"


def render_detail(item, docs):
    scan = item.get("scan", {})
    count = scan.get("counts", {})
    lines = ["# " + item["source"], "", "本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。", "", "- 实际解析输入 SHA-256：`" + str(item["sha256"]) + "`", "- 原始资料整包 SHA-256：`" + str(item.get("source_sha256")) + "`", "- 输入来源核验：`" + item.get("input_provenance", {}).get("mode", "original") + "`", "- 分类：" + item["kind"], "- 业务域（文件名初筛，需专项按源码核实）：`" + item["domain"] + "`", "- 临时展开目录：`" + item["extracted_path"] + "`", "- 逐文件证据：`" + item["evidence_path"] + "`", "- 解析状态：" + item["status"], "", "## 覆盖", "", f"本级 {count.get('files', 0)} 个文件，{count.get('bytes', 0):,} 字节；文本 {count.get('text_files', 0)} 个，{count.get('text_bytes', 0):,} 字节，{count.get('text_lines', 0):,} 行；二进制 {count.get('binary_files', 0)} 个。嵌套归档单独登记，不把二进制字节称为源码。", ""]
    if item.get("input_provenance", {}).get("mode") == "local-archive-member-matched":
        lines += ["云端归档中央目录与本地归档的逐成员路径、大小、压缩长度、CRC32、类型和偏移一致；扫描输入来自本地归档。尚未完整读取云端压缩字节，原始资料整包 SHA-256 留空，不能声称完成云端归档的加密摘要校验。", ""]
    if item.get("duplicate_of"):
        lines += ["与 `" + item["duplicate_of"] + "` 字节完全相同，复用同一静态解析结果。", ""]
    if item.get("archive_type_mismatch"):
        lines += ["文件名后缀标称 `" + str(item.get("declared_archive_kind")) + "`，实际容器 `" + str(item.get("actual_archive_kind")) + "`，按实际格式展开。", ""]
    if scan.get("entrypoints"):
        lines += ["## 实际插件入口", ""]
        for entry in scan["entrypoints"]:
            lines.append(f"- `{entry['path']}`：{entry['name']}；版本 `{entry['version']}`")
        lines.append("")
    lines += ["## 业务特征及定位", "", "下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。", ""]
    for key, value in scan.get("signals", {}).items():
        lines.append(f"- `{key}`：{value} 次；定位：" + "、".join("`" + value + "`" for value in scan.get("signal_samples", {}).get(key, [])[:5]))
    lines += ["", "## 接口与持久化索引", ""]
    for key, values in scan.get("features", {}).items():
        lines.append(f"- `{key}`：{values['unique']} 个不同字面量/标识符；示例 " + "、".join("`" + value.replace("`", "") + "`" for value in values["examples"][:20]))
    lines += ["", "完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。", "", "## 说明与补丁入口", ""]
    for document in scan.get("documents", [])[:80]:
        lines.append("- `" + document + "`")
    if len(scan.get("documents", [])) > 80:
        lines.append("- 其余说明文件见 inventory.json 的完整 documents 数组。")
    problems = item.get("errors", []) + scan.get("errors", [])
    lines += ["", "## 异常与限制", ""]
    if problems:
        lines += ["- `" + str(error.get("member", error.get("path", "归档"))) + "`：" + error["error"] for error in problems]
    else:
        lines.append("归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。")
    lines += ["", "## 迁入判定", "", "以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。", ""]
    (docs / "source-analysis" / (item["id"] + ".md")).write_text("\n".join(lines), encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--cache", type=Path, default=Path("/tmp/gowp-plugin-research"))
    parser.add_argument("--output", type=Path, default=Path("docs/plugin-research"))
    args = parser.parse_args()
    source = args.source.resolve()
    cache = args.cache.resolve()
    docs = args.output.resolve()
    if not source.is_dir():
        raise SystemExit("资料目录不存在")
    if cache.is_relative_to(source) or docs.is_relative_to(source):
        raise SystemExit("输出目录不能位于只读资料目录内")
    docs.joinpath("source-analysis").mkdir(parents=True, exist_ok=True)
    cache.joinpath("sources").mkdir(parents=True, exist_ok=True)
    seen = {}
    items = []
    priority = ("woo-discount", "woocommerce-smart", "woocommerce-product-options-2.4.0-q3zh-qty10", "tier-pricing", "woocommerce-subscriptions", "affiliate-wp", "cartflows", "wordpress-seo", "Yoast", "wp-rocket", "wp-smush", "woocommerce-gift", "woocommerce-points", "woocommerce-memberships", "woocommerce-product-bundles", "shipment-tracking", "cart-abandon", "ipi-yunexpress")
    def source_order(path):
        relative = str(path.relative_to(source))
        partial = cache / "originals" / (relative + ".part")
        complete = cache / "originals" / relative
        if partial.exists() and not complete.exists():
            return (0, path.stat().st_size - partial.stat().st_size, str(path))
        if complete.exists():
            return (1, 0, str(path))
        return (2, next((index for index, value in enumerate(priority) if value.lower() in path.name.lower()), len(priority)), str(path))
    top_files = sorted((path for path in source.rglob("*") if path.is_file()), key=source_order)
    pool = concurrent.futures.ThreadPoolExecutor(max_workers=4)
    futures = {str(path.relative_to(source)): pool.submit(stage_original, path, str(path.relative_to(source)), cache) for path in top_files}
    pending = {future: (source / relative, relative, None, 0) for relative, future in futures.items()}
    queue = collections.deque()
    while queue or pending:
        if not queue:
            completed, unused = concurrent.futures.wait(pending, timeout=30, return_when=concurrent.futures.FIRST_COMPLETED)
            if not completed:
                print(json.dumps({"phase": "等待资料读取", "pending_originals": len(pending)}, ensure_ascii=False), flush=True)
                continue
            for future in sorted(completed, key=lambda value: pending[value][1]):
                queue.append(pending.pop(future))
        path, relative, parent, depth = queue.popleft()
        source_identity = hashlib.sha256(relative.encode("utf-8")).hexdigest()[:8]
        checksum = None
        declared_kind = declared_archive_kind(path)
        item = {"id": "unread-" + source_identity, "source": relative, "domain": domain_for(relative), "parent": parent, "depth": depth, "bytes": None, "sha256": None, "declared_archive_kind": declared_kind, "actual_archive_kind": None, "kind": declared_kind or ("document" if path.suffix.lower() in {".md", ".pdf", ".txt"} else "standalone"), "status": "解析完成", "errors": [], "scan": {}, "extracted_path": "", "evidence_path": ""}
        try:
            if depth == 0:
                path = futures[relative].result()
            print(json.dumps({"source": relative, "phase": "校验与展开"}, ensure_ascii=False), flush=True)
            actual_kind = archive_kind(path)
            item["actual_archive_kind"] = actual_kind
            if declared_kind and not actual_kind:
                raise ValueError("标称归档未识别为有效 ZIP/TAR 容器")
            item["archive_type_mismatch"] = bool(actual_kind and declared_kind != actual_kind)
            if actual_kind:
                item["kind"] = actual_kind
            checksum = digest(path)
            content_identity = slug(path, checksum)
            identity = content_identity + "-" + source_identity
            item.update({"id": identity, "bytes": path.stat().st_size, "sha256": checksum})
            item["source_sha256"] = checksum
            item["input_provenance"] = {"mode": "original"}
            if depth == 0:
                metadata_path = cache / "original-manifests" / (hashlib.sha256(relative.encode("utf-8")).hexdigest() + ".json")
                if metadata_path.exists():
                    original_metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                    if original_metadata.get("input_provenance"):
                        item["input_provenance"] = original_metadata["input_provenance"]
                        item["source_sha256"] = None
                attempts_path = cache / "read-attempts" / (hashlib.sha256(relative.encode("utf-8")).hexdigest() + ".json")
                item["read_attempts"] = json.loads(attempts_path.read_text(encoding="utf-8")) if attempts_path.exists() else []
        except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
            item["errors"].append({"error": str(error)})
        if checksum in seen:
            existing = seen[checksum]
            item.update({"duplicate_of": existing["source"], "extracted_path": existing["extracted_path"], "evidence_path": existing["evidence_path"], "scan": existing["scan"], "errors": existing["errors"], "status": existing["status"]})
        elif checksum:
            destination = cache / "sources" / content_identity
            evidence = cache / "evidence" / (content_identity + ".jsonl")
            item["extracted_path"] = str(destination)
            item["evidence_path"] = str(evidence)
            try:
                if archive_kind(path):
                    stamp = destination / ".analysis-extraction.json"
                    if stamp.exists():
                        extraction = json.loads(stamp.read_text(encoding="utf-8"))
                        validate_extracted_cache(destination, stamp, extraction)
                    else:
                        if destination.exists():
                            raise ValueError("发现无完成记录的缓存，请更换 --cache 或检查后清理对应目录")
                        extraction = extract(path, destination, 8 * 1024 * 1024 * 1024)
                        write_json(stamp, extraction)
                    item["errors"].extend(extraction["errors"])
                    files = sorted(value for value in destination.rglob("*") if value.is_file() and value != stamp)
                else:
                    destination.mkdir(parents=True, exist_ok=True)
                    target = destination / path.name
                    if not target.exists():
                        shutil.copyfile(path, target)
                    if target.stat().st_size != item["bytes"] or digest(target) != checksum:
                        raise ValueError("独立文件缓存摘要不一致，拒绝复用")
                    files = [target]
                summary_path = cache / "summaries" / (content_identity + ".json")
                summary = json.loads(summary_path.read_text(encoding="utf-8")) if summary_path.exists() else None
                if summary and summary.get("input_sha256") == checksum and summary.get("scan_rules_sha256") == SCAN_RULES_SHA256 and evidence.exists() and digest(evidence) == summary.get("evidence_sha256") and not summary.get("scan", {}).get("errors"):
                    item["scan"] = summary["scan"]
                    print(json.dumps({"source": relative, "phase": "复用已核验的全文扫描", "scan_rules_sha256": SCAN_RULES_SHA256}, ensure_ascii=False), flush=True)
                else:
                    item["scan"] = scan_files(destination, files, evidence)
                    if not item["errors"] and not item["scan"].get("errors"):
                        write_json(summary_path, {"input_sha256": checksum, "scan_rules_sha256": SCAN_RULES_SHA256, "evidence_sha256": digest(evidence), "scan": item["scan"]})
                item["scan_rules_sha256"] = SCAN_RULES_SHA256
                for nested in files:
                    if archive_kind(nested):
                        if depth >= 8:
                            item["errors"].append({"member": str(nested.relative_to(destination)), "error": "嵌套超过 8 层，未继续展开"})
                        else:
                            queue.append((nested, relative + "!" + str(nested.relative_to(destination)), identity, depth + 1))
                seen[checksum] = item
            except (OSError, ValueError, RuntimeError, zipfile.BadZipFile, tarfile.TarError) as error:
                item["errors"].append({"error": str(error)})
                item.setdefault("scan", {})
        if item["errors"] or item["scan"].get("errors"):
            item["status"] = "存在异常，见明细"
        items.append(item)
        write_json(cache / "catalog.json", {"source_root": str(source), "items": items, "pending": len(queue) + len(pending)})
        render_detail(item, docs)
        print(json.dumps({"source": relative, "status": item["status"], "files": item.get("scan", {}).get("counts", {}).get("files", 0), "pending": len(queue) + len(pending)}, ensure_ascii=False), flush=True)
    pool.shutdown(wait=True)
    items.sort(key=lambda item: item["source"])
    canonical = {}
    for item in items:
        if item["sha256"] is None:
            continue
        if item["sha256"] in canonical:
            item["duplicate_of"] = canonical[item["sha256"]]
        else:
            item.pop("duplicate_of", None)
            canonical[item["sha256"]] = item["source"]
    for item in items:
        render_detail(item, docs)
    unique = [item for item in items if not item.get("duplicate_of")]
    totals = collections.Counter()
    for item in unique:
        totals.update(item.get("scan", {}).get("counts", {}))
    problems = [item for item in items if item["status"] != "解析完成"]
    result = {"source_root": str(source), "complete": not problems, "top_level_source_sha256_complete": all(item.get("source_sha256") for item in items if item["depth"] == 0), "problem_records": len(problems), "method": "实际输入逐文件 SHA-256 + 安全归档展开 + 全文本静态特征扫描；本地替代归档须逐成员对账；不等同逐行语义审计", "top_level_files": len(top_files), "records_including_nested": len(items), "unique_content_records": len(unique), "totals_unique_content": dict(totals), "items": items}
    write_json(docs / "inventory.json", result)
    write_json(cache / "catalog.json", result)
    lines = ["# 插件资料全量解析清单", "", "架构判据见 [AGENTS.md](../../AGENTS.md)。人工迁入结论见本目录电商、流量及构建器专项报告。", "", f"原始资料 {len(top_files)} 个文件；含嵌套归档共 {len(items)} 条记录；按 SHA-256 去重后 {len(unique)} 份内容。", "", f"去重后展开/独立文件共 {totals['files']:,} 个，{totals['bytes']:,} 字节；实际全文扫描文本 {totals['text_files']:,} 个，{totals['text_bytes']:,} 字节，{totals['text_lines']:,} 行。其余为已校验的二进制或另行展开的归档。", "", "这是可复现的全量资料解析与结构索引，不代表逐行人工代码审计或全部功能已经迁入。动态钩子、运行时加载、远程服务和浏览器效果仍需专项验证。", "", "复跑：", "", "```bash", "python3 scripts/plugin-research/analyze.py --source /home/sky/115open/资料备份/wp插件/", "```", "", "临时源码与逐文件证据在 `/tmp/gowp-plugin-research/`；源码不进入 go_wp 分发。`inventory.json` 保留完整结构特征和来源映射。", "", "| 资料 | 层级 | 状态 | 本级文本文件 | 分析 |", "|---|---:|---|---:|---|"]
    lines[8:8] = ["去重单位是整份归档或独立资料；不同版本中的相同源码分别计入各版本覆盖，不是逐文件内容去重后的数量。原件整包摘要与本地成员对账来源的区别见 [入口说明](README.md)。", ""]
    for item in items:
        lines.append(f"| {item['source'].replace('|', '&#124;')} | {item['depth']} | {item['status']}" + ("（重复内容）" if item.get("duplicate_of") else "") + f" | {item.get('scan', {}).get('counts', {}).get('text_files', 0)} | [明细](source-analysis/{item['id']}.md) |")
    problems = [item for item in items if item["status"] != "解析完成"]
    lines += ["", "## 异常汇总", "", f"有异常的资料记录：{len(problems)}。", ""]
    for item in problems:
        for error in item.get("errors", []) + item.get("scan", {}).get("errors", []):
            lines.append("- `" + item["source"] + "` / `" + str(error.get("member", error.get("path", "归档"))) + "`：" + error["error"])
    lines += ["", "## 能力归组", "", "按实际源码特征初筛，次数不能等同功能数：", "", "| 特征组 | 命中的资料记录 |", "|---|---:|"]
    groups = collections.Counter(key for item in unique for key in item.get("scan", {}).get("signals", {}))
    for key, value in groups.most_common():
        lines.append(f"| `{key}` | {value} |")
    lines.append("")
    (docs / "inventory.md").write_text("\n".join(lines), encoding="utf-8")
    print(json.dumps({"completed": not problems, "top_level_files": len(top_files), "records": len(items), "totals": dict(totals), "problem_records": len(problems)}, ensure_ascii=False), flush=True)
    return 2 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main())
