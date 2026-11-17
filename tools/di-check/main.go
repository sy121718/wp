// Command di-check 静态检查 pkg/app 的依赖图。
//
// 它扫描 Provide/ProvideOptional/Bind/Get/MustGet 调用，检查：
//   - 依赖是否都有 provider；
//   - 是否重复注册；
//   - 是否存在依赖环；
//   - Bind 的具体类型是否实现接口。
//
// 用法：
//
//	go run . -root ../.. -app go_wp/pkg/app ./...
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"golang.org/x/tools/go/packages"
)

func main() {
	appPath := flag.String("app", "go_wp/pkg/app", "依赖容器包的 import path")
	root := flag.String("root", ".", "加载包时的工作目录")
	flag.Parse()

	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir: *root,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载包失败:", err)
		os.Exit(1)
	}
	if packages.PrintErrors(pkgs) > 0 {
		os.Exit(1)
	}

	g := newGraph(*appPath)
	for _, pkg := range pkgs {
		g.collect(pkg)
	}
	diags := g.check()
	sort.Slice(diags, func(i, j int) bool {
		a, b := diags[i], diags[j]
		if a.pos.Filename != b.pos.Filename {
			return a.pos.Filename < b.pos.Filename
		}
		if a.pos.Line != b.pos.Line {
			return a.pos.Line < b.pos.Line
		}
		return a.pos.Column < b.pos.Column
	})
	for _, d := range diags {
		pos := d.pos
		if pos.Filename == "" {
			fmt.Fprintln(os.Stderr, "✗", d.msg)
			continue
		}
		fmt.Fprintf(os.Stderr, "%s:%d:%d: %s\n", pos.Filename, pos.Line, pos.Column, d.msg)
	}
	if len(diags) > 0 {
		fmt.Fprintf(os.Stderr, "\n✗ DI 依赖图检查失败：%d 个问题\n", len(diags))
		os.Exit(1)
	}
	fmt.Printf("✓ DI 依赖图检查通过：%d 个 provider\n", g.providerCount())
}
