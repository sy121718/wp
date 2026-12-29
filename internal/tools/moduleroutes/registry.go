// Package moduleroutes 供接线体检和架构门禁静态读取主路由，不启动应用。
package moduleroutes

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

const File = "internal/routers/modules.go"

// Registered 只认 moduleRoutes 返回列表中的显式登记，忽略旁路引用和注释。
func Registered(root string) (map[string]bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(root, File), nil, 0)
	if err != nil {
		return nil, err
	}
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		const prefix = "go_wp/internal/module/"
		if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, "/http") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, prefix), "/http")
		alias := name + "http"
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		aliases[alias] = name
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "moduleRoutes" || fn.Body == nil {
			continue
		}
		for _, stmt := range fn.Body.List {
			ret, ok := stmt.(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			list, ok := ret.Results[0].(*ast.CompositeLit)
			if !ok {
				continue
			}
			names := map[string]bool{}
			for _, entry := range list.Elts {
				name := registeredName(entry, aliases)
				if name == "" {
					return nil, fmt.Errorf("%s 未识别的主路由登记", fset.Position(entry.Pos()))
				}
				if names[name] {
					return nil, fmt.Errorf("%s 模块 %s 重复登记", fset.Position(entry.Pos()), name)
				}
				names[name] = true
			}
			return names, nil
		}
	}
	return nil, fmt.Errorf("%s 未找到 moduleRoutes 返回的模块列表", File)
}

func registeredName(expr ast.Expr, aliases map[string]string) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return ""
	}
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || (fn.Name != "admin" && fn.Name != "module" && fn.Name != "mounted") {
		return ""
	}
	sel, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Manifest" {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return aliases[pkg.Name]
}
