package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestAllModuleBackgroundTasksAreWired 守卫所有定义了 Tasks() 的业务模块都已在组合根接入 a.tasks，
// 防止新增后台任务或启动期补齐逻辑后漏接。
func TestAllModuleBackgroundTasksAreWired(t *testing.T) {
	root := repoRoot(t)
	modDir := filepath.Join(root, "internal", "module")
	entries, err := os.ReadDir(modDir)
	if err != nil {
		t.Fatalf("读取模块目录失败：%v", err)
	}

	required := map[string]bool{}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		mod := entry.Name()
		httpDir := filepath.Join(modDir, mod, "inbound", "http")
		httpFiles, err := filepath.Glob(filepath.Join(httpDir, "*.go"))
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", httpDir, err)
		}
		for _, f := range httpFiles {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			af, err := parser.ParseFile(fset, f, nil, 0)
			if err != nil {
				t.Fatalf("解析 %s 失败：%v", f, err)
			}
			for _, decl := range af.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || fn.Name.Name != "Tasks" {
					continue
				}
				required[mod] = true
			}
		}
	}

	// 收集 internal/routers/*.go 中 append(a.tasks, <recv>.Tasks()...) 对应的模块名。
	routersDir := filepath.Join(root, "internal", "routers")
	routerFiles, err := filepath.Glob(filepath.Join(routersDir, "*.go"))
	if err != nil {
		t.Fatalf("扫描 internal/routers 失败：%v", err)
	}

	// 先建 moduleWiring 字段名 -> 模块名映射，再结合局部变量赋值 -> 模块名。
	fieldToMod := map[string]string{}
	localToMod := map[string]string{}
	wired := map[string]bool{}

	for _, f := range routerFiles {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", f, err)
		}
		aliasToMod := map[string]string{}
		for _, imp := range af.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			const prefix = "go_wp/internal/module/"
			const suffix = "/inbound/http"
			if strings.HasPrefix(p, prefix) && strings.HasSuffix(p, suffix) {
				mod := strings.TrimSuffix(strings.TrimPrefix(p, prefix), suffix)
				alias := mod + "http"
				if imp.Name != nil && imp.Name.Name != "" && imp.Name.Name != "." {
					alias = imp.Name.Name
				}
				aliasToMod[alias] = mod
			}
		}

		ast.Inspect(af, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if ok && ts.Name.Name == "moduleWiring" {
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						if mod := extractModuleFromExpr(field.Type, aliasToMod); mod != "" {
							for _, name := range field.Names {
								fieldToMod[name.Name] = mod
							}
						}
					}
				}
			}
			as, ok := n.(*ast.AssignStmt)
			if ok && len(as.Lhs) == len(as.Rhs) {
				for i := range as.Lhs {
					if id, ok := as.Lhs[i].(*ast.Ident); ok {
						if mod := extractModuleFromExpr(as.Rhs[i], aliasToMod); mod != "" {
							localToMod[id.Name] = mod
						}
					}
				}
			}
			return true
		})
	}

	for _, f := range routerFiles {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", f, err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "append" || len(call.Args) != 2 {
				return true
			}
			innerCall, ok := call.Args[1].(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := innerCall.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Tasks" {
				return true
			}
			switch recv := sel.X.(type) {
			case *ast.SelectorExpr:
				if mod, ok := fieldToMod[recv.Sel.Name]; ok {
					wired[mod] = true
				}
			case *ast.Ident:
				if mod, ok := localToMod[recv.Name]; ok {
					wired[mod] = true
				}
			}
			return true
		})
	}

	var missing []string
	for mod := range required {
		if !wired[mod] {
			missing = append(missing, mod)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("以下模块定义了 Tasks() 但未在 internal/routers 注册到 a.tasks：%s", strings.Join(missing, ", "))
	}
}

func extractModuleFromExpr(expr ast.Expr, aliasToMod map[string]string) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return extractModuleFromExpr(e.X, aliasToMod)
	case *ast.SelectorExpr:
		if pkgIdent, ok := e.X.(*ast.Ident); ok {
			return aliasToMod[pkgIdent.Name]
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			if pkgIdent, ok := sel.X.(*ast.Ident); ok {
				return aliasToMod[pkgIdent.Name]
			}
		}
	}
	return ""
}
