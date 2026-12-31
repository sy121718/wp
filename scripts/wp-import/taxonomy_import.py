"""分类法导入：商品分类 / 品牌 / 标签 / 属性组。

需设置 GOWP_OPENAPI_TOKEN，授权读取目标工程的商品分类、品牌和标签。
用法：python3 scripts/wp-import/taxonomy_import.py
产物：tmp/wp-import/map/terms.json  {wpTermTaxonomyId: {kind, id, name, slug}}
"""
from __future__ import annotations

import json
import os
import re
import sys
from http.client import HTTPConnection, HTTPSConnection
from urllib.parse import unquote, urlencode, urlsplit

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import common as C  # noqa: E402

P = C.project_id()


def build():
    terms = {t["term_id"]: t for t in C.load("terms.ndjson")}
    tts = C.load("term_taxonomy.ndjson")
    out = []
    for t in tts:
        term = terms.get(t["term_id"])
        if not term:
            continue
        out.append({
            "ttid": str(t["term_taxonomy_id"]),
            "termId": str(t["term_id"]),
            "taxonomy": t["taxonomy"],
            "name": term["name"],
            "slug": term["slug"],
            "parent": str(t["parent"] or 0),
            "description": t.get("description") or "",
            "count": int(t["count"] or 0),
        })
    return out


LISTS = {"category": "categories", "brand": "brands", "tag": "tags"}


def read_terms(kind):
    """省略分页读取整个工程，分类响应是树。Bearer 只发送给配置的源。"""
    token = os.environ.get("GOWP_OPENAPI_TOKEN", "").strip()
    if not token:
        raise RuntimeError("需要 GOWP_OPENAPI_TOKEN 读取目标工程商品分类、品牌和标签")
    base = urlsplit(C.BASE)
    if base.scheme not in ("http", "https") or not base.hostname:
        raise ValueError("GOWP_BASE 必须是 HTTP 或 HTTPS 地址")
    client = HTTPSConnection if base.scheme == "https" else HTTPConnection
    conn = client(base.hostname, base.port, timeout=30)
    path = f"{base.path.rstrip('/')}/api/v1/product-{LISTS[kind]}?" + urlencode({"projectId": P})
    try:
        conn.request("GET", path, headers={"Authorization": "Bearer " + token})
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError(f"读取 {kind} 失败 HTTP {response.status}")
        body = json.load(response)
    finally:
        conn.close()
    if body.get("code") != 200 or not isinstance(body.get("data"), list):
        raise RuntimeError(f"{kind} 列表响应异常")
    rows = body["data"]
    index = {}
    while rows:
        row = rows.pop()
        if row["projectId"] != P or not row["id"] or not row["slug"] or row["slug"] in index:
            raise RuntimeError(f"{kind} 列表工程、ID 或 slug 异常")
        index[row["slug"]] = row
        rows.extend(row.get("children", []))
    return index


def import_terms(kind, terms, mapping):
    if not terms:
        return
    by_term = {t["termId"]: t for t in terms}
    if len(by_term) != len(terms):
        raise ValueError(f"{kind} 的 term_id 重复")
    if kind == "category":
        for term in terms:
            if term["parent"] != "0" and term["parent"] not in by_term:
                raise ValueError(f"找不到分类 {term['ttid']} 的父级 term_id {term['parent']}")
    index = read_terms(kind)
    seen = set()
    for t in terms:
        slug = unquote(t["slug"], errors="strict").strip().lower().replace(" ", "-")
        if (not slug or slug.startswith("-") or slug.endswith("-") or slug in seen
                or re.search(r"[^a-z0-9_\u0080-\U0010ffff-]", slug)):
            raise ValueError(f"{kind} 标识无效或重复，请先核实 {t['ttid']} 的 slug {slug!r}")
        seen.add(slug)
        t["slug"] = slug

    pending = C.load_map("terms-pending.json")
    remaining = terms
    done = set()
    while remaining:
        deferred, ready = [], []
        created = False
        for t in remaining:
            key, slug, name = t["ttid"], t["slug"], t["name"].strip()
            payload = {"projectId": P, "slug": slug, "name": name, "sort": 0}
            if kind == "category":
                payload["description"] = t["description"]
                if t["parent"] != "0":
                    parent = by_term[t["parent"]]["ttid"]
                    if parent not in done:
                        deferred.append(t)
                        continue
                    payload["parentId"] = mapping[parent]["id"]
            elif kind == "tag":
                payload["kind"] = "manual"

            intent = {"kind": kind, "slug": slug, "projectId": P, "name": name,
                      "parentId": payload.get("parentId", "")}
            if key in pending and pending[key] != intent:
                raise RuntimeError(f"{kind} {key} 有待核实的旧请求，请先检查 terms-pending.json")
            existing = mapping.get(key)
            if existing and (existing["kind"] != kind or existing["slug"] != slug
                             or existing.get("projectId", P) != P):
                raise RuntimeError(f"{kind} {key} 与旧映射不符")
            ready.append((key, intent))
            if slug in index:
                continue
            if existing or key in pending:
                raise RuntimeError(f"{kind} {slug} 未查到已登记的记录，请人工核实")
            # 请求超时或写入后进程中断，下次只能先核实。下游仅读取已确认的映射。
            pending[key] = intent
            C.save_map("terms-pending.json", pending)
            path = f"/api/product/{kind}/create"
            if kind == "brand":
                C.ok(path, raw=urlencode(payload).encode(), content_type="application/x-www-form-urlencoded")
            else:
                C.ok(path, payload)
            created = True

        # 同层批量回读，下一层只使用已核实的父级 ID。
        if created:
            index = read_terms(kind)
        for key, intent in ready:
            slug = intent["slug"]
            row = index.get(slug)
            if (not row or row["name"] != intent["name"]
                    or (kind == "category" and row["parentId"] != intent["parentId"])
                    or (kind == "tag" and row["kind"] != "manual")
                    or (key in mapping and mapping[key]["id"] != row["id"])):
                raise RuntimeError(f"{kind} {slug} 无法核实，请检查目标工程记录")
            mapping[key] = {"kind": kind, "id": row["id"], "name": row["name"], "slug": slug, "projectId": P}
            pending.pop(key, None)
            done.add(key)
        C.save_map("terms.json", mapping)
        C.save_map("terms-pending.json", pending)
        if len(deferred) == len(remaining):
            raise ValueError("商品分类存在循环父级")
        remaining = deferred


def main():
    C.login()
    all_terms = build()
    if len({t["ttid"] for t in all_terms}) != len(all_terms):
        raise ValueError("源数据的 term_taxonomy_id 重复")
    m = C.load_map("terms.json")
    for kind in LISTS:
        taxonomy = "product_cat" if kind == "category" else "product_" + kind
        import_terms(kind, [t for t in all_terms if t["taxonomy"] == taxonomy], m)

    # --- 属性组（pa_* 全局属性，值是同一分类法下的术语） ---
    attrs = {}
    for t in all_terms:
        if t["taxonomy"].startswith("pa_"):
            attrs.setdefault(t["taxonomy"], []).append(t)
    for tax, values in attrs.items():
        key = tax[3:]
        holder = f"attr:{tax}"
        if holder in m:
            continue
        vals = [{"key": v["slug"] or v["name"], "label": v["name"], "sort": i, "enabled": True}
                for i, v in enumerate(sorted(values, key=lambda x: x["name"]))]
        data = C.ok("/api/product/attribute/create", {
            "projectId": P, "key": key, "name": key.replace("-", " ").title(),
            "isVariation": True, "sort": 0, "values": vals,
        })
        m[holder] = {"kind": "attribute", "id": data["id"], "key": key, "taxonomy": tax}
        for v in values:
            m[f"attrval:{tax}:{v['termId']}"] = {"kind": "attrvalue", "attrId": data["id"],
                                                 "key": v["slug"] or v["name"], "label": v["name"]}
        print(f"  属性组 {key} → {data['id']}（{len(vals)} 值）")

    # --- 文章分类 / 标签：go_wp content 模块没有分类法字段，仅登记备查 ---
    for t in all_terms:
        if t["taxonomy"] in ("category", "post_tag") and t["ttid"] not in m:
            m[t["ttid"]] = {"kind": "wp-only:" + t["taxonomy"], "name": t["name"], "slug": t["slug"]}

    C.save_map("terms.json", m)
    print(f"完成：{len(m)} 条映射")


if __name__ == "__main__":
    main()
