package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

var appCoreMutatingPrefixes = []string{
	"Create", "Update", "Delete", "Save", "Set", "Write", "Put", "Patch",
	"Remove", "Add", "Insert", "Upsert", "Assign", "Unlock", "Mark",
	"Start", "Stop", "Cancel", "Retry", "Purge", "Retire",
}

// TestAppCoreBoundaries 守住 AGENTS.md 不变量 8 中关于 internal/appcore.Core 的边界：
//   - Core 结构体字段总数不超过 5 个（嵌入字段计 1 个）；
//   - 每个字段只能是 *platform.Platform，或来自 */contract 包且递归展开后全为只读方法的接口；
//   - internal/module/*/inbound/http/*_router.go 中不允许再保留 *Config / *SetupDeps 结构体，
//     导出的 *Deps 不得再单独声明 DB / Projects 字段（统一从 Core 取）。
func TestAppCoreBoundaries(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()

	coreFile, err := parser.ParseFile(fset, filepath.Join(root, "internal/appcore/core.go"), nil, 0)
	if err != nil {
		t.Fatalf("解析 internal/appcore/core.go 失败: %v", err)
	}
	imports := map[string]string{}
	for _, imp := range coreFile.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		name := filepath.Base(path)
		if imp.Name != nil && imp.Name.Name != "" && imp.Name.Name != "_" {
			name = imp.Name.Name
		}
		imports[name] = path
	}

	var coreStruct *ast.StructType
	for _, decl := range coreFile.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, sp := range gd.Specs {
			ts, ok := sp.(*ast.TypeSpec)
			if ok && ts.Name.Name == "Core" {
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					t.Fatalf("appcore.Core 必须是结构体")
				}
				coreStruct = st
			}
		}
	}
	if coreStruct == nil {
		t.Fatal("未找到 appcore.Core 结构体")
	}
	if len(coreStruct.Fields.List) > 5 {
		t.Fatalf("appcore.Core 字段数量=%d，超出上限 5", len(coreStruct.Fields.List))
	}

	for _, field := range coreStruct.Fields.List {
		// 允许嵌入 *platform.Platform
		if star, ok := field.Type.(*ast.StarExpr); ok {
			if sel, ok := star.X.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && imports[id.Name] == "go_wp/pkg/platform" && sel.Sel.Name == "Platform" {
					continue
				}
			}
		}
		sel, ok := field.Type.(*ast.SelectorExpr)
		if !ok {
			t.Fatalf("appcore.Core 出现非允许字段类型 %T（只允许 *platform.Platform 或 */contract 只读接口）", field.Type)
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			t.Fatalf("appcore.Core 字段选择符异常: %v", sel)
		}
		pkgPath := imports[id.Name]
		if !strings.HasPrefix(pkgPath, "go_wp/internal/module/") || !strings.HasSuffix(pkgPath, "/contract") {
			t.Fatalf("appcore.Core 字段 %s 类型来自 %q，只允许来自 internal/module/*/contract 包", id.Name, pkgPath)
		}
		methods := collectContractInterfaceMethods(t, root, pkgPath, sel.Sel.Name, map[string]bool{})
		if len(methods) == 0 {
			t.Fatalf("appcore.Core 字段接口 %s.%s 未解析出任何方法（或不是接口）", pkgPath, sel.Sel.Name)
		}
		for _, m := range methods {
			for _, prefix := range appCoreMutatingPrefixes {
				if strings.HasPrefix(m, prefix) {
					t.Errorf("appcore.Core 接口 %s.%s 包含写方法 %q（前缀 %q）：Core 只允许放只读窄接口", pkgPath, sel.Sel.Name, m, prefix)
				}
			}
		}
	}

	// 校验所有模块 router：统一单一 *Deps，不留 *Config / *SetupDeps，且不单独声明 DB / Projects。
	routers, err := filepath.Glob(filepath.Join(root, "internal/module/*/inbound/http/*_router.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(routers) == 0 {
		t.Fatal("未找到任何模块 *_router.go —— 判据成了空转")
	}
	for _, rpath := range routers {
		rf, err := parser.ParseFile(fset, rpath, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", rpath, err)
		}
		rel, _ := filepath.Rel(root, rpath)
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
				if strings.HasSuffix(name, "Deps") && !strings.HasSuffix(name, "LinkDeps") {
					for _, field := range st.Fields.List {
						for _, fname := range field.Names {
							if fname.Name == "DB" || fname.Name == "Projects" {
								t.Errorf("%s 的 %s 不应再单独声明 %s 字段：请统一从 Core (*appcore.Core) 取用", rel, name, fname.Name)
							}
						}
					}
				}
			}
		}
	}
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
