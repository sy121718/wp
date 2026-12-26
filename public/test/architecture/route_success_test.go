package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// 对每个函数分别判定，允许同一请求入口按实际结果选择不同的响应。
func fixedSuccessIssues(f *ast.File, report func(ast.Node, string)) {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path != "go_wp/pkg/web" {
			continue
		}
		name := "web"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names[name] = true
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			switch x.Sel.Name {
			case "Scene", "Page", "Fragment", "SuccessFragment", "JSON", "Action", "Stream", "WithMeta":
				group, ok := ast.Unparen(x.X).(*ast.CallExpr)
				if !ok || len(group.Args) != 1 {
					break
				}
				method, ok := group.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != "Group" {
					break
				}
				if lit, ok := group.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if prefix, err := strconv.Unquote(lit.Value); err == nil && prefix == "" {
						report(x, "路由声明已经复制组配置，无需再建空组")
					}
				}
			}
		case *ast.FuncDecl:
			if x.Body != nil {
				checkFixedSuccessBody(x.Body, names, report)
			}
		case *ast.FuncLit:
			checkFixedSuccessBody(x.Body, names, report)
		}
		return true
	})
}

func checkFixedSuccessBody(body *ast.BlockStmt, names map[string]bool, report func(ast.Node, string)) {
	var fixed *ast.CallExpr
	var first string
	dynamic := false
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok || len(ret.Results) == 0 {
			return true
		}
		expr := ast.Unparen(ret.Results[0])
		if id, ok := expr.(*ast.Ident); ok && id.Name == "nil" {
			return true
		}
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			dynamic = true
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			dynamic = true
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || !names[pkg.Name] {
			dynamic = true
			return true
		}
		key := sel.Sel.Name
		switch key {
		case "OKMsg", "Success":
			report(call, "已退役的固定成功包装")
		case "OK", "Done":
		case "SuccessMessage":
			for _, arg := range call.Args {
				switch v := arg.(type) {
				case *ast.BasicLit:
					key += v.Value
				case *ast.SelectorExpr:
					id, ok := v.X.(*ast.Ident)
					if !ok || id.Obj != nil || v.Sel.Name == "Key" || v.Sel.Name == "Fallback" {
						dynamic = true
					}
					key += v.Sel.Name
				default:
					dynamic = true
				}
			}
		default:
			dynamic = true
		}
		if first != "" && first != key {
			dynamic = true
		}
		first = key
		fixed = call
		return true
	})
	if fixed != nil && !dynamic {
		report(fixed, "固定成功结果由处理器签名和路由声明，不在控制器手工包装")
	}
}

func TestRouteSuccessDeclarations(t *testing.T) {
	fs := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		for _, p := range goFiles(t, dir) {
			f, err := parser.ParseFile(fs, p, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			fixedSuccessIssues(f, func(n ast.Node, msg string) { t.Errorf("%s %s", fs.Position(n.Pos()), msg) })
		}
	}
}

func TestRouteSuccessDeclarationSamples(t *testing.T) {
	for _, tc := range []struct {
		src string
		bad bool
	}{
		{`return w.OK(result),nil`, true},
		{`return w.Done(svc.Save())`, true},
		{`return w.SuccessMessage(enums.Saved,"完成"),nil`, true},
		{`if fast{return w.SuccessMessage("saved","完成"),nil};return c.Fragment("drawer",data),nil`, false},
		{`return w.SuccessMessage("saved","已保存 %s",count),nil`, false},
		{`if batch{return w.Done(svc.Save())};return w.SuccessMessage("saved","完成"),nil`, false},
		{`if hidden{return c.Fragment("form",data),nil};return w.OK(data),nil`, false},
		{`g.Group("").SuccessFragment().POST("/save",h.Save)`, true},
		{`g.Group("").WithMeta("k",1)`, true},
		{`g.Group("",guard).JSON().GET("/list",h.List)`, false},
		{`g.Group("/docs").Scene("doc")`, false},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "sample.go", `package sample;import w "go_wp/pkg/web";func example(){`+tc.src+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		bad := false
		fixedSuccessIssues(f, func(ast.Node, string) { bad = true })
		if bad != tc.bad {
			t.Errorf("判定错误 %s", tc.src)
		}
	}
}
