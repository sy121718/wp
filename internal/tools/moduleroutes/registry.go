// Package moduleroutes 供接线生成、体检和架构门禁静态读取主路由，不启动应用。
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

func Registered(root string) (map[string]bool, error) {
	ordered, err := Ordered(root)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(ordered))
	for _, name := range ordered {
		names[name] = true
	}
	return names, nil
}

// Ordered 按主路由顺序返回模块目录名。仅识别 ModuleManifests 直接返回的清单，
// 避免从旁路调用、动态分支或无关导入推断登记。
func Ordered(root string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(root, File), nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		name, ok := strings.CutPrefix(path, "go_wp/internal/module/")
		if !ok {
			continue
		}
		name, ok = strings.CutSuffix(name, "/http")
		if !ok || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
			continue
		}
		alias := name + "http"
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		if _, dup := aliases[alias]; dup {
			return nil, fmt.Errorf("%s 模块导入名 %s 重复", fset.Position(imp.Pos()), alias)
		}
		aliases[alias] = name
	}
	var list *ast.CompositeLit
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "ModuleManifests" || fn.Recv != nil {
			continue
		}
		if list != nil {
			return nil, fmt.Errorf("%s 重复声明 ModuleManifests", fset.Position(fn.Pos()))
		}
		list = manifestList(fn)
		if list == nil {
			return nil, fmt.Errorf("%s ModuleManifests 必须直接返回 []modulekit.Manifest 字面量", fset.Position(fn.Pos()))
		}
	}
	if list == nil {
		return nil, fmt.Errorf("%s 未找到 ModuleManifests 返回的模块列表", File)
	}
	ordered := make([]string, 0, len(list.Elts))
	seen := map[string]token.Pos{}
	for _, entry := range list.Elts {
		name := registeredName(entry, aliases)
		if name == "" {
			return nil, fmt.Errorf("%s 未识别的主路由登记，请用 模块包.Manifest()", fset.Position(entry.Pos()))
		}
		if prev, dup := seen[name]; dup {
			return nil, fmt.Errorf("%s 模块 %s 重复登记，首次登记在 %s", fset.Position(entry.Pos()), name, fset.Position(prev))
		}
		seen[name] = entry.Pos()
		ordered = append(ordered, name)
	}
	return ordered, nil
}

func manifestList(fn *ast.FuncDecl) *ast.CompositeLit {
	if fn.Body == nil || len(fn.Body.List) != 1 || fn.Type.Params.NumFields() != 0 || fn.Type.TypeParams != nil {
		return nil
	}
	if fn.Type.Results.NumFields() != 1 || !manifestSlice(fn.Type.Results.List[0].Type) {
		return nil
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}
	list, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok || !manifestSlice(list.Type) {
		return nil
	}
	return list
}

func manifestSlice(expr ast.Expr) bool {
	typ, ok := expr.(*ast.ArrayType)
	if !ok || typ.Len != nil {
		return false
	}
	sel, ok := typ.Elt.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Manifest" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "modulekit"
}

func registeredName(expr ast.Expr, aliases map[string]string) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Manifest" {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return aliases[pkg.Name]
}
