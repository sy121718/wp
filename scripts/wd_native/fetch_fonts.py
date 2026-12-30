"""预置当前两套来源实际用到的 OFL 字型。下载资产前后均校验摘要。"""

import argparse
import hashlib
from pathlib import Path
from urllib.parse import urlsplit

import requests
from sources import read, save, sha


def obtain(directory, name, url, expected):
    parsed = urlsplit(url)
    if (
        Path(name).name != name
        or parsed.scheme != "https"
        or parsed.netloc not in {"fonts.gstatic.com", "raw.githubusercontent.com"}
        or not name.endswith((".woff2", "-OFL.txt"))
    ):
        raise ValueError(f"无效字体资源 {name}")
    target = directory / name
    if target.exists():
        if sha(target) != expected:
            raise ValueError(f"本地文件版本不同，不覆盖 {target}")
        return
    response = requests.get(url, timeout=40, allow_redirects=False)
    response.raise_for_status()
    raw = response.content
    if hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError(f"字体或许可文件摘要改变，请先检查上游版本 {name}")
    with target.open("xb") as file:
        file.write(raw)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    args = parser.parse_args()
    directory = args.directory.resolve()
    directory.mkdir(exist_ok=True, parents=True)
    manifest = read(Path(__file__).with_name("fonts.json"))
    path = directory / "fonts.json"
    if path.exists() and read(path) != manifest:
        raise ValueError("目标目录已有不同字体清单")
    for item in manifest:
        obtain(directory, item["licenseFile"], item["license"], item["licenseSHA256"])
        for font in item["fonts"]:
            obtain(directory, font["file"], font["url"], font["sha256"])
    if not path.exists():
        save(path, manifest)


if __name__ == "__main__":
    main()
