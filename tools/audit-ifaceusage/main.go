// 精确统计：模块 A 的生产代码对模块 B 契约接口的方法调用（基于 go/types 的 Selections，不是文本匹配）。
package main

import (
	"encoding/json"
	"fmt"
	"go/types"
	"os"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const mp = "go_wp/internal/module/"

type key struct{ Consumer, Provider, Iface string }

func modOf(path string) (string, string) {
	if !strings.HasPrefix(path, mp) {
		return "", ""
	}
	r := strings.Split(strings.TrimPrefix(path, mp), "/")
	l := ""
	if len(r) > 1 {
		l = r[1]
	}
	return r[0], l
}

func main() {
	cfg := &packages.Config{Dir: os.Args[1], Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps, Tests: false}
	pkgs, err := packages.Load(cfg, "./internal/module/...")
	if err != nil {
		panic(err)
	}
	used := map[key]map[string]int{}
	sites := map[string][]string{} // "Provider.Iface.Method" -> positions
	total := map[string]int{}
	for _, p := range pkgs {
		a, _ := modOf(p.PkgPath)
		if a == "" || p.TypesInfo == nil {
			continue
		}
		for expr, sel := range p.TypesInfo.Selections {
			if sel.Kind() != types.MethodVal && sel.Kind() != types.MethodExpr {
				continue
			}
			recv := sel.Recv()
			if ptr, ok := recv.(*types.Pointer); ok {
				recv = ptr.Elem()
			}
			named, ok := recv.(*types.Named)
			if !ok {
				continue
			}
			obj := named.Obj()
			if obj.Pkg() == nil {
				continue
			}
			b, layer := modOf(obj.Pkg().Path())
			if b == "" || b == a || layer != "contract" {
				continue
			}
			it, ok := named.Underlying().(*types.Interface)
			if !ok {
				continue
			}
			k := key{a, b, obj.Name()}
			if used[k] == nil {
				used[k] = map[string]int{}
			}
			m := sel.Obj().Name()
			used[k][m]++
			total[b+"."+obj.Name()] = it.NumMethods()
			if obj.Name() == "ProjectService" && m == "List" {
				pos := p.Fset.Position(expr.Pos())
				sites[b+"."+obj.Name()+"."+m] = append(sites[b+"."+obj.Name()+"."+m], fmt.Sprintf("%s:%d", strings.TrimPrefix(pos.Filename, os.Args[1]+"/"), pos.Line))
			}
		}
	}
	type row struct {
		Consumer, Provider, Interface string
		InterfaceMethods, UsedMethods int
		Used                          map[string]int
	}
	var rows []row
	for k, m := range used {
		rows = append(rows, row{k.Consumer, k.Provider, k.Iface, total[k.Provider+"."+k.Iface], len(m), m})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider != rows[j].Provider {
			return rows[i].Provider < rows[j].Provider
		}
		if rows[i].Interface != rows[j].Interface {
			return rows[i].Interface < rows[j].Interface
		}
		return rows[i].UsedMethods > rows[j].UsedMethods
	})
	json.NewEncoder(os.Stdout).Encode(map[string]any{"rows": rows, "sites": sites})
}
