package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// 绑定错误携带请求体限制、字段明细和业务状态。检查有 error 返回值的控制器及其私有函数，
// 允许可选输入降级为成功结果，独立流协议不走这些出口。
func TestControllerPreservesBindingFailure(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(repoRoot(t), "internal/module/*/inbound/http/*.go"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("未找到控制器 %v", err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, pos := range rewrittenBindingFailures(file) {
			t.Errorf("%s 绑定失败应直接传递错误，额外业务校验单独处理", fs.Position(pos))
		}
	}
}

func rewrittenBindingFailures(file *ast.File) []token.Pos {
	alias := ""
	for _, imp := range file.Imports {
		if imp.Path.Value == `"go_wp/pkg/binding"` {
			alias = "binding"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
		}
	}
	if alias == "" {
		return nil
	}
	var hits []token.Pos
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Type.Results == nil {
			continue
		}
		results := fn.Type.Results.List
		if !bindingIdent(results[len(results)-1].Type, "error") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			block, ok := n.(*ast.BlockStmt)
			if !ok {
				return true
			}
			for i, stmt := range block.List {
				guard, ok := stmt.(*ast.IfStmt)
				if !ok {
					continue
				}
				init := guard.Init
				if init == nil && i > 0 {
					init = block.List[i-1]
				}
				name := boundErrorName(init, alias)
				if name == "" || !checksBindErr(guard.Cond, name) {
					continue
				}
				for _, branch := range guard.Body.List {
					ret, ok := branch.(*ast.ReturnStmt)
					if !ok || len(ret.Results) == 0 {
						continue
					}
					last := ret.Results[len(ret.Results)-1]
					if !bindingIdent(last, name) && !bindingIdent(last, "nil") {
						hits = append(hits, ret.Pos())
					}
				}
			}
			return true
		})
	}
	return hits
}

func boundErrorName(stmt ast.Stmt, alias string) string {
	a, ok := stmt.(*ast.AssignStmt)
	if !ok || len(a.Lhs) != 2 || len(a.Rhs) != 1 {
		return ""
	}
	id, ok := a.Lhs[1].(*ast.Ident)
	if !ok {
		return ""
	}
	call, ok := a.Rhs[0].(*ast.CallExpr)
	if !ok {
		return ""
	}
	idx, ok := call.Fun.(*ast.IndexExpr)
	if !ok {
		return ""
	}
	sel, ok := idx.X.(*ast.SelectorExpr)
	if !ok || !bindingIdent(sel.X, alias) {
		return ""
	}
	switch sel.Sel.Name {
	case "Form", "Query", "JSON":
		return id.Name
	}
	return ""
}

func bindingIdent(e ast.Expr, name string) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == name
}

func checksBindErr(e ast.Expr, name string) bool {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if b.Op == token.LOR {
		return checksBindErr(b.X, name) || checksBindErr(b.Y, name)
	}
	return b.Op == token.NEQ && (bindingIdent(b.X, name) && bindingIdent(b.Y, "nil") || bindingIdent(b.Y, name) && bindingIdent(b.X, "nil"))
}

func TestBindingFailureDetector(t *testing.T) {
	const src = `package example
 import input "go_wp/pkg/binding"
 func save() error { _, parseErr:=input.Form[Req](c); if parseErr!=nil {return invalid()}; return nil }
 func read() (any,error) { if q,e:=input.Query[Req](c); nil!=e || q.ID==0 {return nil, bad}; return nil,nil }
 func data() (any,error) { q,err:=input.JSON[Req](c); if err!=nil {return nil,err}; if q.ID==0 {return nil,bad}; return q,nil }
 func optional() (any,error) { q,err:=input.Query[Req](c); if err!=nil {return empty(),nil}; return q,nil }
 `
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	hits := rewrittenBindingFailures(file)
	if len(hits) != 2 || fs.Position(hits[0]).Line != 3 || fs.Position(hits[1]).Line != 4 {
		t.Fatalf("误判错误分支 %v", hits)
	}
}
