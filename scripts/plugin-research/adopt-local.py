#!/usr/bin/env python3
"""以逐成员对账的本地 ZIP 加速研究；不冒充云端整包摘要校验。"""

import argparse
import concurrent.futures
import hashlib
import json
from pathlib import Path
import shutil
import zipfile

from analyze import digest, write_json


def directory(path):
    with zipfile.ZipFile(path) as archive:
        return [(item.filename, item.file_size, item.compress_size, item.CRC, item.flag_bits, item.compress_type, item.header_offset, item.external_attr) for item in archive.infolist()]


def adopt(source, candidate, root, cache):
    relative = str(source.relative_to(root))
    metadata = source.stat()
    if metadata.st_size != candidate.stat().st_size:
        raise ValueError("原件和候选归档大小不同")
    if directory(source) != directory(candidate):
        raise ValueError("中央目录逐成员不一致")
    with zipfile.ZipFile(candidate) as archive:
        failed = archive.testzip()
        if failed:
            raise ValueError("本地归档成员校验失败：" + failed)
    target = cache / "originals" / relative
    target.parent.mkdir(parents=True, exist_ok=True)
    temporary = target.with_name(target.name + ".local-copy")
    shutil.copyfile(candidate, temporary)
    checksum = digest(temporary)
    temporary.replace(target)
    provenance = {"mode": "local-archive-member-matched", "local_archive": str(candidate), "original_archive_sha256": None, "directory_fields": ["filename", "file_size", "compress_size", "CRC32", "flag_bits", "compress_type", "header_offset", "external_attr"], "local_all_members_crc_verified": True}
    write_json(cache / "original-manifests" / (hashlib.sha256(relative.encode("utf-8")).hexdigest() + ".json"), {"source": relative, "source_bytes": metadata.st_size, "source_mtime_ns": metadata.st_mtime_ns, "sha256": checksum, "input_provenance": provenance})
    return {"source": relative, "matched_local_archive": str(candidate), "original_archive_sha256": None, "parsed_local_archive_sha256": checksum}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--local-archive-list", type=Path, required=True, help="每行 大小<TAB>绝对路径")
    parser.add_argument("--cache", type=Path, default=Path("/tmp/gowp-plugin-research"))
    args = parser.parse_args()
    candidates = {}
    for line in args.local_archive_list.read_text(encoding="utf-8").splitlines():
        size, path = line.split("\t", 1)
        if path.lower().endswith(".zip"):
            candidates.setdefault(int(size), []).append(Path(path))
    pairs = []
    for source in args.source.rglob("*.zip"):
        matches = candidates.get(source.stat().st_size, [])
        if matches:
            pairs.append((source, matches[0]))
    results = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        futures = {pool.submit(adopt, source, candidate, args.source, args.cache): source for source, candidate in pairs}
        for future in concurrent.futures.as_completed(futures):
            try:
                result = future.result()
            except (OSError, ValueError, zipfile.BadZipFile, RuntimeError) as error:
                result = {"source": str(futures[future].relative_to(args.source)), "error": str(error)}
            results.append(result)
            print(json.dumps(result, ensure_ascii=False), flush=True)
    write_json(args.cache / "local-archive-matches.json", results)
    return 2 if any("error" in item for item in results) else 0


if __name__ == "__main__":
    raise SystemExit(main())
