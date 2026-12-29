#!/usr/bin/env python3
"""架构依赖审计（只读，不改任何文件）。

用途：把「模块之间到底怎么互相依赖」量化出来，给重构提供可复核的数字。
用法：
    python3 scripts/audit-architecture.py            # 输出 JSON 到 stdout
    python3 scripts/audit-architecture.py --md       # 输出人读摘要

数据来源：go list（真实 import）、源码正则（接口/结构体/setter）、git ls-files。
模块数包括无跨模块引用的包所属模块。导入图不包含运行时回调。
"""
import json
import os
import re
import subprocess
import sys
from collections import defaultdict

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MOD = "go_wp"
MP = MOD + "/internal/module/"


def run(*cmd):
    return subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True, check=True).stdout


def go_list():
    out = run("go", "list", "-json", "./internal/...", "./pkg/...")
    dec, i, pkgs = json.JSONDecoder(), 0, []
    while i < len(out):
        while i < len(out) and out[i].isspace():
            i += 1
        if i >= len(out):
            break
        o, i = dec.raw_decode(out, i)
        pkgs.append(o)
    return pkgs


def split_module(path):
    """go_wp/internal/module/<mod>/<layer>/... -> (mod, layer)"""
    if not path.startswith(MP):
        return None, None
    rest = path[len(MP):].split("/")
    return rest[0], (rest[1] if len(rest) > 1 else "")


def sccs(graph):
    index, low, on, stack, res, idx = {}, {}, set(), [], [], [0]

    def strong(v):
        index[v] = low[v] = idx[0]
        idx[0] += 1
        stack.append(v)
        on.add(v)
        for w in graph.get(v, ()):
            if w not in index:
                strong(w)
                low[v] = min(low[v], low[w])
            elif w in on:
                low[v] = min(low[v], index[w])
        if low[v] == index[v]:
            comp = []
            while True:
                w = stack.pop()
                on.discard(w)
                comp.append(w)
                if w == v:
                    break
            if len(comp) > 1:
                res.append(sorted(comp))

    sys.setrecursionlimit(10000)
    for v in list(graph):
        if v not in index:
            strong(v)
    return res


def module_graph(pkgs):
    """A 模块的生产代码 import B 模块哪一层。同时按「源包所在层」分图。"""
    edges = defaultdict(lambda: defaultdict(set))  # (A,B) -> layer -> {A的包}
    src_edges = defaultdict(lambda: defaultdict(set))  # 源层 -> A -> {B}
    src_detail = defaultdict(set)  # (源层, A, B) -> {"A/layer -> B/layer"}
    for p in pkgs:
        a, src_layer = split_module(p["ImportPath"])
        if not a:
            continue
        for imp in p.get("Imports", []):
            b, layer = split_module(imp)
            if b and b != a:
                edges[(a, b)][layer].add(p["ImportPath"].replace(MP, ""))
                src_edges[src_layer or "(root)"][a].add(b)
                src_detail[(src_layer or "(root)", a, b)].add(
                    f"{p['ImportPath'].replace(MP, '')} -> {imp.replace(MP, '')}")
    module_graph.src_edges = src_edges
    module_graph.src_detail = src_detail
    return edges


def contract_widths():
    res = []
    for mod in sorted(os.listdir(os.path.join(ROOT, "internal/module"))):
        cdir = os.path.join(ROOT, "internal/module", mod, "contract")
        if not os.path.isdir(cdir):
            continue
        for fn in sorted(os.listdir(cdir)):
            if not fn.endswith(".go") or fn.endswith("_test.go"):
                continue
            src = open(os.path.join(cdir, fn), encoding="utf-8").read()
            for m in re.finditer(r"type (\w+) interface \{(.*?)\n\}", src, re.S):
                body = m.group(2)
                methods = [
                    ln for ln in body.split("\n")
                    if re.match(r"\s*[A-Z]\w*\(", ln)
                ]
                embedded = [
                    ln.strip() for ln in body.split("\n")
                    if re.match(r"\s*[A-Za-z_.]+\s*$", ln) and ln.strip()
                ]
                res.append({"module": mod, "name": m.group(1), "methods": len(methods),
                            "embeds": len(embedded), "file": f"internal/module/{mod}/contract/{fn}"})
    return res


def iface_usage(edges):
    """对最宽的几个契约接口：每个消费方模块实际用到其中多少方法（按方法名文本匹配，是上界）。"""
    base = os.path.join(ROOT, "internal/module")
    targets = {}
    for it in contract_widths():
        if it["methods"] >= 15 and it["name"].endswith("Service"):
            cdir = os.path.join(ROOT, it["file"])
            src = open(cdir, encoding="utf-8").read()
            m = re.search(r"type %s interface \{(.*?)\n\}" % it["name"], src, re.S)
            names = re.findall(r"^\s*([A-Z]\w*)\(", m.group(1), re.M)
            targets[(it["module"], it["name"])] = names
    cache = {}

    def code_of(mod):
        if mod not in cache:
            buf = []
            for dp, _, fns in os.walk(os.path.join(base, mod)):
                for fn in fns:
                    if fn.endswith(".go") and not fn.endswith("_test.go"):
                        buf.append(open(os.path.join(dp, fn), encoding="utf-8").read())
            cache[mod] = "\n".join(buf)
        return cache[mod]

    res = []
    for (prov, name), names in targets.items():
        for (a, b), layers in edges.items():
            if b != prov or "contract" not in layers:
                continue
            code = code_of(a)
            used = sorted(n for n in names if re.search(r"\.%s\(" % n, code))
            res.append({"provider": prov, "interface": name, "consumer": a,
                        "interface_methods": len(names), "used_upper_bound": len(used), "used": used})
    return sorted(res, key=lambda x: (x["provider"], -x["used_upper_bound"]))


STRUCT_RE = re.compile(r"^type (\w*(?:Config|LinkDeps|SetupDeps|WriteDeps|Deps)) struct \{(.*?)^\}", re.S | re.M)


def deps_structs():
    res = []
    base = os.path.join(ROOT, "internal/module")
    for dp, _, fns in os.walk(base):
        for fn in fns:
            if not fn.endswith(".go") or fn.endswith("_test.go"):
                continue
            path = os.path.join(dp, fn)
            src = open(path, encoding="utf-8").read()
            for m in STRUCT_RE.finditer(src):
                fields = []
                for ln in m.group(2).split("\n"):
                    ln = ln.strip()
                    if not ln or ln.startswith("//") or ln.startswith("*"):
                        continue
                    fm = re.match(r"(\w+)\s+(.+)", ln)
                    if fm:
                        fields.append((fm.group(1), fm.group(2)))
                mod = os.path.relpath(path, base).split(os.sep)[0]
                res.append({"module": mod, "struct": m.group(1), "layer": os.path.relpath(path, base).split(os.sep)[1],
                            "file": os.path.relpath(path, ROOT), "fields": fields})
    return res


def duplicated_fields(structs):
    """同一模块内，多个依赖结构体里声明了同名字段（A 类重复）。"""
    by_mod = defaultdict(lambda: defaultdict(list))
    for s in structs:
        for name, typ in s["fields"]:
            by_mod[s["module"]][name].append((s["struct"], typ))
    out = []
    for mod, fm in by_mod.items():
        for name, uses in fm.items():
            if len({u[0] for u in uses}) > 1 and name not in ("DB", "Platform"):
                out.append({"module": mod, "field": name, "structs": sorted({u[0] for u in uses})})
    return sorted(out, key=lambda x: (x["module"], x["field"]))


def copy_mappings():
    """`X: c.X,` / `X: d.X,` 这类逐字段搬运（B 类重复）。"""
    res = defaultdict(int)
    base = os.path.join(ROOT, "internal/module")
    pat = re.compile(r"\b(\w+):\s+[cd]\.(\w+),")
    for dp, _, fns in os.walk(base):
        for fn in fns:
            if not fn.endswith("_router.go") and not fn.endswith("_service.go"):
                continue
            path = os.path.join(dp, fn)
            src = open(path, encoding="utf-8").read()
            n = sum(1 for m in pat.finditer(src) if m.group(1) == m.group(2))
            if n:
                res[os.path.relpath(path, ROOT)] += n
    return dict(sorted(res.items(), key=lambda kv: -kv[1]))


def duplicate_link_types():
    """http 层与 service 层各有一份同名 *LinkDeps（C 类重复）。"""
    names = defaultdict(set)
    for s in deps_structs():
        if s["struct"].endswith("LinkDeps"):
            names[(s["module"], s["struct"])].add(s["layer"])
    return sorted([f"{m}:{n}" for (m, n), ls in names.items() if len(ls) > 1])


def setters():
    res = defaultdict(list)
    base = os.path.join(ROOT, "internal/module")
    pat = re.compile(r"^func \(\w+ \*?\w+\) (Set[A-Z]\w*)\(", re.M)
    for dp, _, fns in os.walk(base):
        for fn in fns:
            if not fn.endswith(".go") or fn.endswith("_test.go"):
                continue
            path = os.path.join(dp, fn)
            for m in pat.finditer(open(path, encoding="utf-8").read()):
                mod = os.path.relpath(path, base).split(os.sep)[0]
                res[mod].append(f"{os.path.relpath(path, ROOT)}:{m.group(1)}")
    return dict(res)


def init_funcs():
    res = []
    base = os.path.join(ROOT, "internal/module")
    for dp, _, fns in os.walk(base):
        for fn in fns:
            if not fn.endswith(".go") or fn.endswith("_test.go"):
                continue
            path = os.path.join(dp, fn)
            if re.search(r"^func init\(\)", open(path, encoding="utf-8").read(), re.M):
                res.append(os.path.relpath(path, ROOT))
    return res


def routes_fanout():
    path = os.path.join(ROOT, "internal/routers/routes.go")
    src = open(path, encoding="utf-8").read()
    start = src.find("func (a *assembly) installModules()")
    body = src[start:]
    defs = re.findall(r"^\t(\w+)(?:Mod)?(?:, err)? :?= ", body, re.M)
    cnt = {}
    for v in ["projects", "pageSvc", "products", "templates", "inventories", "instances",
              "settings", "blocks", "orders", "users", "members", "navigation", "media",
              "builds", "collections", "entities", "masterdata", "mail", "webhooks",
              "artifacts", "publications", "blueprints", "admins", "knowledge"]:
        cnt[v] = len(re.findall(r"[ :(\t]%s[,)}\s]" % v, body))
    repeat = {}
    for ctor in ["assignables.New(adminMod.Service)", "purchasestock.New(inventories, inventories, inventories)",
                 "orderstock.NewWarehouseSource(inventories)", "orderstock.New(inventories)"]:
        repeat[ctor] = body.count(ctor)
    return {"lines": src.count("\n"), "imports": len(re.findall(r'^\t(?:\w+ )?"go_wp/', src, re.M)),
            "var_pass_count": dict(sorted(cnt.items(), key=lambda kv: -kv[1])), "repeat_ctor": repeat}


def adapters():
    res = []
    base = os.path.join(ROOT, "internal/module")
    for mod in sorted(os.listdir(base)):
        odir = os.path.join(base, mod, "outbound")
        if not os.path.isdir(odir):
            continue
        for sub in sorted(os.listdir(odir)):
            d = os.path.join(odir, sub)
            if not os.path.isdir(d):
                continue
            loc = 0
            for fn in os.listdir(d):
                if fn.endswith(".go") and not fn.endswith("_test.go"):
                    loc += open(os.path.join(d, fn), encoding="utf-8").read().count("\n")
            res.append({"pkg": f"{mod}/outbound/{sub}", "loc": loc})
    return res


def big_files(limit=1500):
    res = []
    for top in ("internal", "pkg", "cmd"):
        for dp, _, fns in os.walk(os.path.join(ROOT, top)):
            for fn in fns:
                if fn.endswith(".go") and not fn.endswith("_test.go"):
                    p = os.path.join(dp, fn)
                    n = open(p, encoding="utf-8", errors="ignore").read().count("\n")
                    if n >= limit:
                        res.append({"file": os.path.relpath(p, ROOT), "lines": n})
    return sorted(res, key=lambda x: -x["lines"])


def tracked_heavy():
    out = run("git", "ls-files", "-z").split("\0")
    heavy = []
    for f in out:
        if not f:
            continue
        p = os.path.join(ROOT, f)
        try:
            sz = os.path.getsize(p)
        except OSError:
            continue
        if sz >= 400_000:
            heavy.append({"file": f, "bytes": sz})
    gen = [f for f in out if re.search(r"(\.min\.js|\.gz|/assets/js/|/static/js/|generated)", f)]
    return {"heavy": sorted(heavy, key=lambda x: -x["bytes"]), "generated_tracked_count": len(gen)}


def mutual_pairs():
    """同一层里 A 依赖 B 且 B 依赖 A 的模块对（直接的双向依赖）。"""
    res = {}
    for layer in ("service", "http", "tasks"):
        g = module_graph.src_edges[layer]
        det = module_graph.src_detail
        pairs = sorted({tuple(sorted((a, b))) for a in g for b in g[a] if a in g.get(b, ())})
        res[layer] = [{"a": a, "b": b,
                       "a_to_b": sorted(det[(layer, a, b)]), "b_to_a": sorted(det[(layer, b, a)])}
                      for a, b in pairs]
    return res


def feedback_arc_analysis(layer="service"):
    """对某层最大强连通分量做最小反馈弧集的精确求解（子集 DP，节点数需 <= 20）。

    把模块排成一个顺序，依赖「指向顺序上更早的模块」的边算回边；回边最少的顺序即最优。
    对每条边分别强制它为回边/正向边再求最优，判断它是 *每个* 最优解都必须断、
    *部分* 最优解里会断、还是 *从不* 需要断。这样不依赖某一个具体排序。
    """
    g = module_graph.src_edges[layer]
    comps = sccs(g)
    if not comps:
        return {}
    comp = max(comps, key=len)
    n = len(comp)
    if n > 20:
        return {"skipped": f"分量过大({n})"}
    idx = {m: i for i, m in enumerate(comp)}
    edges = [(a, b) for a in comp for b in g[a] if b in idx]
    adj = [[0] * n for _ in range(n)]
    for a, b in edges:
        adj[idx[a]][idx[b]] = 1
    INF = 10 ** 9

    def solve(force_back=None, force_fwd=None):
        dp = [INF] * (1 << n)
        dp[0] = 0
        for mask in range(1 << n):
            if dp[mask] >= INF:
                continue
            for v in range(n):
                if mask >> v & 1:
                    continue
                if force_back and force_back[0] == v and not (mask >> force_back[1] & 1):
                    continue
                if force_fwd and force_fwd[1] == v and not (mask >> force_fwd[0] & 1):
                    continue
                cost = sum(adj[v][u] for u in range(n) if mask >> u & 1)
                nm = mask | 1 << v
                if dp[mask] + cost < dp[nm]:
                    dp[nm] = dp[mask] + cost
        return dp[(1 << n) - 1]

    opt = solve()
    always, some, never = [], [], 0
    for a, b in edges:
        u, v = idx[a], idx[b]
        back, fwd = solve(force_back=(u, v)), solve(force_fwd=(u, v))
        if back == opt and fwd > opt:
            always.append([a, b])
        elif back == opt:
            some.append([a, b])
        else:
            never += 1
    return {"layer": layer, "modules": comp, "edges": len(edges), "optimum_cut": opt,
            "must_cut_in_every_optimal_solution": always,
            "cut_in_some_optimal_solutions": some, "never_needs_cut": never}


def main():
    pkgs = go_list()
    edges = module_graph(pkgs)
    mods = {mod for pkg in pkgs if (mod := split_module(pkg["ImportPath"])[0])}
    allowed_layers = {"contract"}
    soft_layers = {"dto", "enums"}  # 契约旁的数据类型：不是调用，但属于隐含耦合
    all_g, contract_g = defaultdict(set), defaultdict(set)
    viol, soft = [], []
    for (a, b), layers in sorted(edges.items()):
        all_g[a].add(b)
        if "contract" in layers:
            contract_g[a].add(b)
        for layer, pk in layers.items():
            rec = {"from": a, "to": b, "layer": layer, "packages": sorted(pk)}
            if layer in allowed_layers:
                continue
            if layer in soft_layers:
                soft.append(rec)
            else:
                viol.append(rec)
    fan_in, fan_out = defaultdict(int), defaultdict(int)
    for a, bs in all_g.items():
        fan_out[a] = len(bs)
        for b in bs:
            fan_in[b] += 1
    structs = deps_structs()
    data = {
        "module_count": len(mods),
        "edge_count": sum(len(v) for v in all_g.values()),
        "edges_via_contract": sum(len(v) for v in contract_g.values()),
        "non_contract_violations": viol,
        "dto_enums_only_edges": [s for s in soft if s["to"] not in contract_g.get(s["from"], ())],
        "dto_enums_mixed_edges": [s for s in soft if s["to"] in contract_g.get(s["from"], ())],
        "cycles_by_source_layer": {k: sccs(v) for k, v in module_graph.src_edges.items()},
        "edges_by_source_layer": {k: sum(len(x) for x in v.values()) for k, v in module_graph.src_edges.items()},
        "mutual_pairs": mutual_pairs(),
        "feedback_arc_analysis_service": feedback_arc_analysis("service"),
        "cycles_all": sccs(all_g),
        "cycles_contract_only": sccs(contract_g),
        "fan_in": dict(sorted(fan_in.items(), key=lambda kv: -kv[1])),
        "fan_out": dict(sorted(fan_out.items(), key=lambda kv: -kv[1])),
        "iface_usage": iface_usage(edges),
        "contract_interfaces": sorted(contract_widths(), key=lambda x: -x["methods"]),
        "deps_structs": [{"module": s["module"], "struct": s["struct"], "layer": s["layer"],
                          "fields": len(s["fields"]), "file": s["file"]} for s in structs],
        "dup_field_across_structs": duplicated_fields(structs),
        "copy_mappings": copy_mappings(),
        "duplicate_link_types": duplicate_link_types(),
        "setters": setters(),
        "init_funcs": init_funcs(),
        "routes": routes_fanout(),
        "adapters": adapters(),
        "big_files": big_files(),
        "tracked": tracked_heavy(),
    }
    if "--md" in sys.argv:
        print_md(data)
    else:
        json.dump(data, sys.stdout, ensure_ascii=False, indent=1)


def print_md(d):
    print(f"模块 {d['module_count']} 个；跨模块依赖边 {d['edge_count']} 条，其中经 contract {d['edges_via_contract']} 条")
    for key, title in (("dto_enums_only_edges", "直接导入 dto/enums 且未引入 contract"),
                       ("dto_enums_mixed_edges", "同时导入 contract 与 dto/enums"),
                       ("non_contract_violations", "导入 contract、dto、enums 以外的层")):
        print(f"{title}，模块对共 {len({(r['from'], r['to']) for r in d[key]})} 组")
    print("全量环：", d["cycles_all"])
    print("仅 contract 环：", d["cycles_contract_only"])


if __name__ == "__main__":
    main()
