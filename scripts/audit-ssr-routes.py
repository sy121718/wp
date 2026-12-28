#!/usr/bin/env python3
"""对照 TestDumpRoutesForAudit 的真实导出，列出 JSON 入口、共享授权及仓内调用线索。"""

import argparse
from collections import Counter, defaultdict
from pathlib import Path
import re
import sys


def routes(source):
    protocols, handlers, names = {}, {}, {}
    guards, delegates, additional = defaultdict(set), defaultdict(set), defaultdict(set)
    complete = False
    for line in source:
        fields = line.split()
        if not fields:
            continue
        if line.startswith("--- PASS: TestDumpRoutesForAudit "):
            complete = True
        tag = fields[0]
        if tag in {"HANDLER", "PROTOCOL", "NAMED"}:
            _, method, path, value = fields
            table = {"HANDLER": handlers, "PROTOCOL": protocols, "NAMED": names}[tag]
            table[method, path] = value
        elif tag == "AUTHZ":
            _, method, path, obj, *acts = fields
            guards[acts[0] if acts else method, obj].add((method, path))
        elif tag == "RESOURCE":
            _, method, path, act, obj, _ = fields
            guards[act, obj].add((method, path))
        elif tag == "ADDITIONAL":
            _, method, path, act, obj = fields
            additional[act, obj].add((method, path))
        elif tag in {"DELEGATE", "ACTING_AS"}:
            _, method, path, act, obj = fields
            delegates[act, obj].add((method, path))

    if not complete or not protocols or handlers.keys() != protocols.keys():
        raise ValueError("请提供完整的 TestDumpRoutesForAudit -v 导出")
    return protocols, handlers, names, guards, delegates, additional


def evidence(root, targets, names):
    # 仅定位线索。忽略生成契约、打包产物和用例，防止生成物给入口自己制造消费者。
    literals = defaultdict(set)
    for key in targets:
        literals[key[1]].add(key)
        if key in names:
            literals[names[key]].add(key)
    if not literals:
        return defaultdict(set)
    pattern = re.compile(r"(?<![\w./-])(?:" + "|".join(map(re.escape, sorted(literals, reverse=True))) + r")(?![\w./-])")
    found = defaultdict(set)
    for folder in ("internal", "pkg", "browser-extension", "cmd", "scripts"):
        for path in (root / folder).rglob("*"):
            if path.suffix not in {".html", ".ts", ".js", ".go", ".sh", ".py"}:
                continue
            rel = path.relative_to(root)
            if set(rel.parts) & {"static", "node_modules", "vendor", "test", "tests", "fixtures"}:
                continue
            if path.name.endswith(("_test.go", "_test.py", "_router.go", ".min.js", ".d.ts")) or ".test." in path.name:
                continue
            for i, line in enumerate(path.read_text().splitlines(), 1):
                if line.lstrip().startswith(("//", "#", "{*", "<!--")):
                    continue
                for match in pattern.finditer(line):
                    kind = "引用"
                    if path.suffix == ".html" and re.search(r"(?:canAccess\(|x-can=)[^)]*$", line[:match.start()]):
                        kind = "授权"
                    for key in literals[match[0]]:
                        found[key].add(f"{kind} {rel}:{i}")
    return found


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dump", type=argparse.FileType("r"), help="完整路由导出日志")
    parser.add_argument("--shared", action="store_true", help="仅列出与后台界面共享授权的 JSON 入口")
    args = parser.parse_args()
    protocols, handlers, names, guards, delegates, additional = routes(args.dump)
    json_routes = {key for key, value in protocols.items() if value == "json"}
    shared = {k: {r for r in guards[k] if protocols[r] in {"html_page", "html_fragment", "action"}} for k in json_routes}
    keys = sorted(k for k in json_routes if not args.shared or shared[k])
    refs = evidence(Path(__file__).resolve().parents[1], keys, names)
    print("JSON 入口\t处理器\t显式引用该授权的界面入口\t代调依赖\t路径或路由名线索\t分类\t作为附加守卫的入口")
    categories = Counter()
    for key in keys:
        if shared[key]:
            if delegates[key]:
                category = "代调依赖"
            elif any(x.startswith("引用 ") for x in refs[key]):
                category = "另有引用线索"
            elif "{" in key[1]:
                category = "动态路径"
            elif len(shared[key]) > 1:
                category = "多个界面入口"
            else:
                category = "单个界面入口"
            categories[category] += 1
        else:
            category = "未发现共享"
        print(" ".join(key), handlers[key],
              "; ".join(" ".join(x) for x in sorted(shared[key])),
              "; ".join(" ".join(x) for x in sorted(delegates[key])),
              "; ".join(sorted(refs[key])), category, "; ".join(" ".join(x) for x in sorted(additional[key])), sep="\t")
    print(dict(categories), file=sys.stderr)
    print(f"协议 {dict(Counter(protocols.values()))}，共享授权的 JSON 入口 {sum(map(bool, shared.values()))}，输出 {len(keys)} 条", file=sys.stderr)


if __name__ == "__main__":
    main()
