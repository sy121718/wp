package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var depsMutatingPrefixes = []string{
	"Create", "Update", "Delete", "Save", "Set", "Write", "Put", "Patch",
	"Remove", "Add", "Insert", "Upsert", "Assign", "Unlock", "Mark",
	"Start", "Stop", "Cancel", "Retry", "Purge", "Retire",
}

// TestModuleDepsContract 守住 AGENTS.md 不变量 8 的模块构造边界：
//   - internal/module/*/inbound/http/*_router.go 只保留单一导出的 *Deps，不留 *Config / *SetupDeps；
//   - *Deps 必须声明 Platform *platform.Platform，不得单独声明 DB 字段（一律走 Platform.DB），
//     也不得再出现 Core / *appcore.Core；
//   - *Deps 上的 contract 只读接口（如 Projects）递归展开后不得含写方法。
func TestModuleDepsContract(t *testing.T) {
	root := repoRoot(t)

	if _, err := os.Stat(filepath.Join(root, "internal/appcore")); err == nil {
		t.Fatal("internal/appcore 仍存在：工程读口应直接作为模块 Deps 的 Projects 字段传入")
	}

	routers, err := filepath.Glob(filepath.Join(root, "internal/module/*/inbound/http/*_router.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(routers) == 0 {
		t.Fatal("未找到任何模块 *_router.go —— 判据成了空转")
	}
	fset := token.NewFileSet()
	for _, rpath := range routers {
		rf, err := parser.ParseFile(fset, rpath, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", rpath, err)
		}
		rel, _ := filepath.Rel(root, rpath)
		imports := map[string]string{}
		for _, imp := range rf.Imports {
			p := strings.Trim(imp.Path.Value, "\"")
			name := filepath.Base(p)
			if imp.Name != nil && imp.Name.Name != "" && imp.Name.Name != "_" {
				name = imp.Name.Name
			}
			imports[name] = p
		}
		for _, decl := range rf.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok || !ts.Name.IsExported() {
					continue
				}
				name := ts.Name.Name
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				if strings.HasSuffix(name, "Config") && name != "CORSConfig" {
					t.Errorf("%s 仍存在 %s：请统一合并为单一 Deps（T36）", rel, name)
				}
				if strings.HasSuffix(name, "SetupDeps") {
					t.Errorf("%s 仍存在 %s：请合并为单一 Deps 与零参 Setup()（T36）", rel, name)
				}
				if !strings.HasSuffix(name, "Deps") || strings.HasSuffix(name, "LinkDeps") {
					continue
				}
				hasPlatform := false
				for _, field := range st.Fields.List {
					isProjects := false
					for _, fname := range field.Names {
						switch fname.Name {
						case "DB":
							t.Errorf("%s 的 %s 不应单独声明 DB 字段：一律走 Platform.DB", rel, name)
						case "Core":
							t.Errorf("%s 的 %s 不应再声明 Core 字段：平台句柄走 Platform，工程读口走 Projects", rel, name)
						case "Platform":
							if !isPlatformPtr(field.Type, imports) {
								t.Errorf("%s 的 %s.Platform 必须是 *platform.Platform", rel, name)
								continue
							}
							hasPlatform = true
						case "Projects":
							isProjects = true
						}
					}
					if !isProjects {
						continue
					}
					sel, ok := field.Type.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok {
						continue
					}
					pkgPath := imports[id.Name]
					if !strings.HasPrefix(pkgPath, "go_wp/internal/module/") || !strings.HasSuffix(pkgPath, "/contract") {
						continue
					}
					methods := collectContractInterfaceMethods(t, root, pkgPath, sel.Sel.Name, map[string]bool{})
					for _, m := range methods {
						for _, prefix := range depsMutatingPrefixes {
							if strings.HasPrefix(m, prefix) {
								t.Errorf("%s 的 %s 引用 %s.%s 含写方法 %q：Deps 只允许只读契约", rel, name, pkgPath, sel.Sel.Name, m)
							}
						}
					}
				}
				if !hasPlatform {
					t.Errorf("%s 的 %s 缺少 Platform *platform.Platform：模块 Setup 与构造统一从平台句柄取基础设施", rel, name)
				}
			}
		}
	}
}

func isPlatformPtr(expr ast.Expr, imports map[string]string) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return imports[id.Name] == "go_wp/pkg/platform" && sel.Sel.Name == "Platform"
}
func collectContractInterfaceMethods(t *testing.T, root, pkgImport, ifaceName string, seen map[string]bool) []string {
	t.Helper()
	key := pkgImport + "." + ifaceName
	if seen[key] {
		return nil
	}
	seen[key] = true

	relDir := strings.TrimPrefix(pkgImport, "go_wp/")
	files, err := filepath.Glob(filepath.Join(root, relDir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	ifaces := map[string]*ast.InterfaceType{}
	for _, fpath := range files {
		if strings.HasSuffix(fpath, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, fpath, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", fpath, err)
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if it, ok := ts.Type.(*ast.InterfaceType); ok {
					ifaces[ts.Name.Name] = it
				}
			}
		}
	}
	target, ok := ifaces[ifaceName]
	if !ok {
		return nil
	}
	var out []string
	for _, m := range target.Methods.List {
		if len(m.Names) > 0 {
			for _, n := range m.Names {
				out = append(out, n.Name)
			}
			continue
		}
		if id, ok := m.Type.(*ast.Ident); ok {
			out = append(out, collectContractInterfaceMethods(t, root, pkgImport, id.Name, seen)...)
		}
	}
	return out
}
