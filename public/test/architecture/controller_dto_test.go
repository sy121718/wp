package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestControllerBusinessStructsLiveInDTO 守住控制器与 DTO 的边界：
// 请求体由 binding.ParseJSON/ParseForm/ParseQuery 绑定的类型必须声明在 dto；
// 带 view tag 的模板视图类型也不得留在 inbound/http。
func TestControllerBusinessStructsLiveInDTO(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			localStructs := map[string]string{}
			bound := map[string]string{}
			viewTagged := map[string]string{}
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				imports := map[string]string{}
				for _, spec := range file.Imports {
					name, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						continue
					}
					alias := filepath.Base(name)
					if spec.Name != nil {
						alias = spec.Name.Name
					}
					imports[alias] = name
				}
				for _, decl := range file.Decls {
					gen, ok := decl.(*ast.GenDecl)
					if !ok || gen.Tok != token.TYPE {
						continue
					}
					for _, spec := range gen.Specs {
						ts, ok := spec.(*ast.TypeSpec)
						if !ok {
							continue
						}
						st, ok := ts.Type.(*ast.StructType)
						if !ok || st.Fields == nil {
							continue
						}
						localStructs[ts.Name.Name] = rel
						for _, field := range st.Fields.List {
							if field.Tag != nil && strings.Contains(field.Tag.Value, `view:"`) {
								viewTagged[ts.Name.Name] = rel
							}
						}
					}
				}
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if idx, ok := call.Fun.(*ast.IndexExpr); ok {
						if sel, ok := idx.X.(*ast.SelectorExpr); ok {
							if pkgIdent, ok := sel.X.(*ast.Ident); ok && pkgIdent.Name == "binding" {
								switch sel.Sel.Name {
								case "JSON", "Form", "Query", "ParseJSON", "ParseForm", "ParseQuery":
									if id, ok := idx.Index.(*ast.Ident); ok {
										bound[id.Name] = rel
									}
								}
							}
						}
					}
					return true
				})
			}
			for name, rel := range bound {
				if declFile, ok := localStructs[name]; ok {
					t.Errorf("%s:%s 请求体 %s 必须声明在 dto，不能留在控制器", rel, declFile, name)
				}
			}
			for name, rel := range viewTagged {
				if strings.HasSuffix(name, "Handle") || strings.HasSuffix(name, "Module") ||
					strings.HasSuffix(name, "Config") || strings.HasSuffix(name, "Deps") ||
					strings.HasSuffix(name, "Ports") {
					continue
				}
				t.Errorf("%s 模板视图 %s 必须声明在 dto，控制器只保留 handler/module 装配类型", rel, name)
			}
		}
	}
}
