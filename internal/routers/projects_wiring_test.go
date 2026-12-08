package routers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestModuleConstructorsWireProjects 防止组合根漏传 Projects 读口：
// 只要模块入口声明了 Projects 字段且在 install_*.go 通过 New*Module 构造，
// 构造字面量里就必须显式传入 Projects（否则运行时读取 h.projects 会 nil panic 500）。
func TestModuleConstructorsWireProjects(t *testing.T) {
	fset := token.NewFileSet()

	routerFiles, err := filepath.Glob(filepath.Join("..", "module", "*", "inbound", "http", "*_router.go"))
	if err != nil {
		t.Fatalf("扫描模块路由文件失败: %v", err)
	}
	if len(routerFiles) < 10 {
		t.Fatalf("扫描到的模块路由文件过少（%d），口径可能失效", len(routerFiles))
	}

	// importPath -> 需要 Projects 的 Deps 结构体名集合
	needProjects := map[string]map[string]bool{}
	for _, rf := range routerFiles {
		file, perr := parser.ParseFile(fset, rf, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", rf, perr)
		}
		mod := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(rf))))
		pkgPath := "go_wp/internal/module/" + mod + "/inbound/http"
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || !strings.HasSuffix(ts.Name.Name, "Deps") {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, field := range st.Fields.List {
					for _, name := range field.Names {
						if name.Name == "Projects" {
							if needProjects[pkgPath] == nil {
								needProjects[pkgPath] = map[string]bool{}
							}
							needProjects[pkgPath][ts.Name.Name] = true
						}
					}
				}
			}
		}
	}
	if !needProjects["go_wp/internal/module/masterdata/inbound/http"]["MasterDataDeps"] {
		t.Fatal("未能识别 MasterDataDeps.Projects，测试扫描已空转")
	}

	installFiles, err := filepath.Glob("install_*.go")
	if err != nil {
		t.Fatalf("扫描 install_*.go 失败: %v", err)
	}
	if len(installFiles) == 0 {
		t.Fatal("未找到 install_*.go")
	}

	checked := 0
	for _, inf := range installFiles {
		file, perr := parser.ParseFile(fset, inf, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", inf, perr)
		}
		aliases := map[string]string{}
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			name := filepath.Base(p)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			aliases[name] = p
		}

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, "New") || !strings.HasSuffix(sel.Sel.Name, "Module") {
				return true
			}
			pkgIdent, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			pkgPath := aliases[pkgIdent.Name]
			depsMap := needProjects[pkgPath]
			if len(depsMap) == 0 {
				return true
			}
			lit, ok := call.Args[0].(*ast.CompositeLit)
			if !ok {
				return true
			}
			typeSel, ok := lit.Type.(*ast.SelectorExpr)
			if !ok || !depsMap[typeSel.Sel.Name] {
				return true
			}
			checked++
			hasProjects := false
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Projects" {
					hasProjects = true
					break
				}
			}
			if !hasProjects {
				pos := fset.Position(lit.Pos())
				t.Errorf("%s:%d 构造 %s.%s 漏传 Projects 依赖（该模块 Deps 已声明 Projects）",
					filepath.Base(pos.Filename), pos.Line, pkgIdent.Name, typeSel.Sel.Name)
			}
			return true
		})
	}
	if checked < 15 {
		t.Fatalf("只校验了 %d 处模块构造（预期 >= 15），扫描可能空转", checked)
	}
}
