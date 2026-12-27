#!/usr/bin/env python3
"""用临时资料验证展开边界、异常状态与缓存完整性。"""

import contextlib
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
from unittest import mock
import zipfile


SCRIPT = Path(__file__).with_name("analyze.py").resolve()


def run_cli(source, cache, output, expected):
    result = subprocess.run([sys.executable, str(SCRIPT), "--source", str(source), "--cache", str(cache), "--output", str(output)], capture_output=True, text=True, check=False)
    assert result.returncode == expected, (result.returncode, result.stderr, result.stdout)
    return json.loads((output / "inventory.json").read_text())


def main():
    with tempfile.TemporaryDirectory(prefix="gowp-plugin-parser-check-") as temporary:
        root = Path(temporary)
        source = root / "source"
        source.mkdir()
        nested = io.BytesIO()
        with zipfile.ZipFile(nested, "w") as archive:
            archive.writestr("plugin/example.php", "<?php add_action('example_event', 'handler'); class ExamplePlugin {}\n")
        with tarfile.open(source / "outer.tar", "w") as archive:
            data = nested.getvalue()
            member = tarfile.TarInfo("inner.zip")
            member.size = len(data)
            archive.addfile(member, io.BytesIO(data))
        (source / "duplicate.tar").write_bytes((source / "outer.tar").read_bytes())
        (source / "notes.md").write_text("# 本地说明\n", encoding="utf-8")
        cache, output = root / "cache", root / "output"
        inventory = run_cli(source, cache, output, 0)
        assert inventory["complete"]
        assert inventory["top_level_files"] == 3
        assert inventory["records_including_nested"] == 4
        assert len([item for item in inventory["items"] if item.get("duplicate_of")]) == 1
        assert any(item["depth"] == 1 and item["scan"]["features"]["hooks"]["unique"] == 1 for item in inventory["items"])
        second = run_cli(source, cache, output, 0)
        assert second["totals_unique_content"] == inventory["totals_unique_content"]
        standalone = next(item for item in inventory["items"] if item["source"] == "notes.md")
        (Path(standalone["extracted_path"]) / "notes.md").write_text("残片", encoding="utf-8")
        corrupt = run_cli(source, cache, output, 2)
        assert not corrupt["complete"] and corrupt["problem_records"] == 1
        (Path(standalone["extracted_path"]) / "notes.md").write_bytes((source / "notes.md").read_bytes())
        nested_item = next(item for item in inventory["items"] if item["depth"] == 1)
        (Path(nested_item["extracted_path"]) / "plugin/example.php").write_text("被改写", encoding="utf-8")
        corrupt = run_cli(source, cache, output, 2)
        assert any("摘要不一致" in str(item["errors"]) for item in corrupt["items"])

        hostile_source = root / "hostile"
        hostile_source.mkdir()
        with zipfile.ZipFile(hostile_source / "hostile.zip", "w") as archive:
            archive.writestr("../escape.php", "<?php")
            link = zipfile.ZipInfo("link.php")
            link.create_system = 3
            link.external_attr = 0o120777 << 16
            archive.writestr(link, "../outside")
            archive.writestr("okay.php", "<?php function okay() {}")
        (hostile_source / "duplicate.zip").write_bytes((hostile_source / "hostile.zip").read_bytes())
        hostile = run_cli(hostile_source, root / "hostile-cache", root / "hostile-output", 2)
        assert hostile["problem_records"] == 2
        assert all(item["status"] != "解析完成" for item in hostile["items"])
        assert all(len(item["errors"]) == 2 for item in hostile["items"])
        assert not (root / "escape.php").exists()

        spec = importlib.util.spec_from_file_location("plugin_analysis", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        unread_source = root / "unread-source"
        unread_source.mkdir()
        (unread_source / "unread.php").write_text("<?php")
        (unread_source / "read.php").write_text("<?php class Readable {}")
        original_stage = module.stage_original

        def stage(path, relative, cache):
            if relative == "unread.php":
                raise OSError("夹具模拟原件读取失败")
            return original_stage(path, relative, cache)

        unread_output = root / "unread-output"
        arguments = [str(SCRIPT), "--source", str(unread_source), "--cache", str(root / "unread-cache"), "--output", str(unread_output)]
        with mock.patch.object(module, "stage_original", side_effect=stage), mock.patch.object(sys, "argv", arguments), contextlib.redirect_stdout(io.StringIO()):
            code = module.main()
        unread = json.loads((unread_output / "inventory.json").read_text())
        assert code == 2 and not unread["complete"]
        assert unread["top_level_files"] == len(unread["items"]) == 2
        assert unread["problem_records"] == 1
        local_source = root / "local-source"
        local_source.mkdir()
        with zipfile.ZipFile(local_source / "reference.zip", "w") as archive:
            archive.writestr("plugin.php", "<?php class LocallyMatched {}")
        candidate = root / "candidate.zip"
        candidate.write_bytes((local_source / "reference.zip").read_bytes())
        archive_list = root / "archives.tsv"
        archive_list.write_text(str(candidate.stat().st_size) + "\t" + str(candidate) + "\n")
        local_cache = root / "local-cache"
        adopted = subprocess.run([sys.executable, str(SCRIPT.with_name("adopt-local.py")), "--source", str(local_source), "--local-archive-list", str(archive_list), "--cache", str(local_cache)], capture_output=True, text=True, check=False)
        assert adopted.returncode == 0, adopted.stderr
        locally_matched = run_cli(local_source, local_cache, root / "local-output", 0)
        assert not locally_matched["top_level_source_sha256_complete"]
        assert locally_matched["items"][0]["source_sha256"] is None
        assert locally_matched["items"][0]["input_provenance"]["mode"] == "local-archive-member-matched"
        mislabeled_source = root / "mislabeled-source"
        mislabeled_source.mkdir()
        (mislabeled_source / "actually-zip.tar").write_bytes(candidate.read_bytes())
        mislabeled = run_cli(mislabeled_source, root / "mislabeled-cache", root / "mislabeled-output", 0)
        assert mislabeled["items"][0]["declared_archive_kind"] == "tar"
        assert mislabeled["items"][0]["actual_archive_kind"] == "zip"
        assert mislabeled["items"][0]["archive_type_mismatch"]
        resume_file = root / "resume.bin"
        resume_file.write_bytes(b"prefix-and-remaining-body")
        resume_cache = root / "resume-cache"
        partial = resume_cache / "originals/resume.bin.part"
        partial.parent.mkdir(parents=True)
        partial.write_bytes(b"prefix-")
        resume_stat = resume_file.stat()
        resume_key = hashlib.sha256(b"resume.bin").hexdigest()
        module.write_json(resume_cache / "original-manifests" / (resume_key + ".part.json"), {"source_bytes": resume_stat.st_size, "source_mtime_ns": resume_stat.st_mtime_ns, "partial_bytes": partial.stat().st_size, "partial_sha256": module.digest(partial)})
        with contextlib.redirect_stdout(io.StringIO()):
            resumed = module.stage_original(resume_file, "resume.bin", resume_cache)
        assert resumed.read_bytes() == resume_file.read_bytes()
        attempts = json.loads((resume_cache / "read-attempts" / (resume_key + ".json")).read_text())
        assert attempts[0]["resume_offset"] == len(b"prefix-")
    print("通过：嵌套归档、摘要去重、重复异常继承、越界与软链接拒绝、原件读取失败继续、异常退出码、正常复跑、独立文件与展开缓存篡改拒绝、本地ZIP逐成员对账及原始摘要留空。")


if __name__ == "__main__":
    main()
