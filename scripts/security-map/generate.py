#!/usr/bin/env python3
"""从固定 Natural Earth 国家边界快照生成离线 SVG；不联网、不生成事件坐标。"""

import argparse
import hashlib
import html
import json
import math
from pathlib import Path

SOURCE_SHA256 = "3e458fc036ad0a66411f2c1e6cac49c5d7bfb81cb1123bc513b22511a2b7fdeb"
COMMIT = "ca96624a56bd078437bca8184e78163e5039ad19"


def distance(point, start, end):
    dx, dy = end[0] - start[0], end[1] - start[1]
    if dx == dy == 0:
        return math.hypot(point[0] - start[0], point[1] - start[1])
    t = max(0, min(1, ((point[0] - start[0]) * dx + (point[1] - start[1]) * dy) / (dx * dx + dy * dy)))
    return math.hypot(point[0] - start[0] - t * dx, point[1] - start[1] - t * dy)


def simplify(points, tolerance=0.045):
    if len(points) <= 2:
        return points
    distances = [distance(point, points[0], points[-1]) for point in points[1:-1]]
    greatest = max(distances, default=0)
    if greatest <= tolerance:
        return [points[0], points[-1]]
    index = distances.index(greatest) + 1
    return simplify(points[: index + 1], tolerance)[:-1] + simplify(points[index:], tolerance)


def project(point):
    return round((point[0] + 180) * 1000 / 360, 2), round((90 - point[1]) * 500 / 180, 2)


def number(value):
    return f"{value:.2f}".rstrip("0").rstrip(".")


def ring_path(ring):
    points = []
    for point in simplify(ring):
        projected = project(point)
        if not points or points[-1] != projected:
            points.append(projected)
    if len(set(points)) < 3:
        return ""
    return "M" + "L".join(number(x) + "," + number(y) for x, y in points) + "Z"


def marker(x, y, radius=2.8):
    # 小地区的标签位置是 Natural Earth 显示几何，绝非访客或攻击位置。
    return f"M{number(x-radius)},{number(y)}a{radius},{radius} 0 1,0 {2*radius},0a{radius},{radius} 0 1,0 {-2*radius},0Z"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("source", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    raw = args.source.read_bytes()
    if hashlib.sha256(raw).hexdigest() != SOURCE_SHA256:
        raise SystemExit("来源摘要不符，拒绝生成地图")
    data = json.loads(raw)
    groups = {}
    neutral = []
    for feature in data["features"]:
        properties = feature["properties"]
        country = properties.get("ISO_A2_EH", properties.get("ISO_A2", ""))
        name = properties.get("NAME_EN", properties["ADMIN"])
        polygons = feature["geometry"]["coordinates"]
        if feature["geometry"]["type"] == "Polygon":
            polygons = [polygons]
        paths = [ring_path(ring) for polygon in polygons for ring in polygon]
        points = [project(point) for polygon in polygons for ring in polygon for point in ring]
        width = max(p[0] for p in points) - min(p[0] for p in points)
        height = max(p[1] for p in points) - min(p[1] for p in points)
        label = project((properties["LABEL_X"], properties["LABEL_Y"]))
        if width < 5 and height < 5:
            paths.append(marker(*label))
        path = "".join(paths)
        if len(country) != 2 or not country.isascii() or not country.isalpha() or country != country.upper():
            neutral.append((name, path))
            continue
        group = groups.setdefault(country, {"name": name, "label": label, "paths": []})
        group["paths"].append(path)
    lines = ['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 500">',
             f'<!-- Natural Earth 1:50m; source commit {COMMIT}; public domain. -->']
    for code, group in sorted(groups.items()):
        name = html.escape(group["name"], quote=True)
        x, y = group["label"]
        lines.append(f'<path data-country="{code}" data-name="{name}" data-label-x="{number(x)}" data-label-y="{number(y)}" fill-rule="evenodd" d="{"".join(group["paths"])}"/>')
    for name, path in neutral:
        lines.append(f'<path data-country="" data-name="{html.escape(name, quote=True)}" fill-rule="evenodd" d="{path}"/>')
    lines.append("</svg>")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text("\n".join(lines) + "\n")
    print(f"国家/地区代码 {len(groups)} 个，未分配代码几何 {len(neutral)} 个，SVG {args.output.stat().st_size} 字节")


if __name__ == "__main__":
    main()
