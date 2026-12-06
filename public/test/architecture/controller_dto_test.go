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
					// pkg/view 场景写入口把绑定收在泛型方法里：类型实参、转换函数
					// 接收者与回调的 *Req 形参同样是「请求体类型」，必须留在 dto。
					for _, name := range viewWriteBoundTypeNames(call, imports) {
						bound[name] = rel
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

var viewWriteBoundMethods = map[string]bool{
	"BindForm": true, "RunForm": true, "RunFormErr": true,
	"BindJSON": true, "RunJSON": true, "RunJSONErr": true,
	"ConvertAndRunForm": true, "ConvertAndRunFormErr": true,
}

// viewWriteBoundTypeNames 收集 pkg/view 场景写入口绑定的请求类型名（仅未限定标识符）。
//
// 只收未限定名：gate 关心的是「请求体类型被声明在本控制器包里」，
// 外部 dto 包的类型天然合规。
func viewWriteBoundTypeNames(call *ast.CallExpr, imports map[string]string) []string {
	fun := call.Fun
	var typeArgs []ast.Expr
	switch node := fun.(type) {
	case *ast.IndexExpr:
		fun, typeArgs = node.X, []ast.Expr{node.Index}
	case *ast.IndexListExpr:
		fun, typeArgs = node.X, node.Indices
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok || !viewWriteBoundMethods[sel.Sel.Name] {
		return nil
	}
	if !viewSceneReceiver(sel.X, imports) {
		return nil
	}
	var out []string
	if len(typeArgs) > 0 {
		if id, ok := typeArgs[0].(*ast.Ident); ok {
			out = append(out, id.Name)
		}
	}
	for _, arg := range call.Args {
		// 转换函数 (*Form).Method：接收者类型是线上字段属主。
		if sel, ok := arg.(*ast.SelectorExpr); ok {
			if paren, ok := sel.X.(*ast.ParenExpr); ok {
				if star, ok := paren.X.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok {
						out = append(out, id.Name)
					}
				}
			}
		}
		// 回调形参 *Req：推断写法下的请求类型。
		if lit, ok := arg.(*ast.FuncLit); ok && lit.Type != nil && lit.Type.Params != nil {
			for _, field := range lit.Type.Params.List {
				if star, ok := field.Type.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok {
						out = append(out, id.Name)
					}
				}
			}
		}
	}
	return out
}

// viewSceneReceiver 判断接收者是否是 pkg/view 的场景动作：
// 直接链式 OnScene(...)，或持有该值的包级变量（保守按 view 导入放行）。
func viewSceneReceiver(expr ast.Expr, imports map[string]string) bool {
	if call, ok := expr.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "OnScene" {
			if id, ok := sel.X.(*ast.Ident); ok && imports[id.Name] == "go_wp/pkg/view" {
				return true
			}
		}
		return false
	}
	if id, ok := expr.(*ast.Ident); ok {
		for _, path := range imports {
			if path == "go_wp/pkg/view" {
				return id.Name != "c"
			}
		}
	}
	return false
}
