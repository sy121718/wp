package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// 只检查静态可识别的请求参数。原生 *http.Request 和业务对象可以有同名方法。
func controllerForwarding(f *ast.File, report func(ast.Node, string)) {
	webName := importAlias(f, "go_wp/pkg/web")
	bindName := importAlias(f, "go_wp/pkg/binding")
	responseName := importAlias(f, "go_wp/pkg/response")
	from := func(x ast.Expr, name string) bool {
		id, ok := x.(*ast.Ident)
		return ok && id.Obj == nil && id.Name == name
	}
	params := map[*ast.Object]bool{}
	bound := map[*ast.Object]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Field:
			ptr, ok := node.Type.(*ast.StarExpr)
			if !ok {
				break
			}
			typ, ok := ptr.X.(*ast.SelectorExpr)
			if ok && from(typ.X, webName) && typ.Sel.Name == "Ctx" {
				for _, id := range node.Names {
					if id.Obj != nil && id.Obj.Kind == ast.Var {
						params[id.Obj] = true
					}
				}
			}
		case *ast.FuncDecl:
			if node.Body != nil && node.Type.Params.NumFields() == 1 && len(node.Type.Params.List[0].Names) == 1 {
				arg := node.Type.Params.List[0]
				ptr, ok := arg.Type.(*ast.StarExpr)
				if !ok {
					break
				}
				typ, ok := ptr.X.(*ast.SelectorExpr)
				if ok && from(typ.X, webName) && typ.Sel.Name == "Ctx" && controllerPassThrough(node) {
					report(node, "直接返回服务结果或错误")
				}
			}
		case *ast.BlockStmt:
			// 只在同一请求、相邻语句、完全相同的缓存策略下判重；查询和提前返回另行处理。
			for i, stmt := range node.List {
				set, ok := stmt.(*ast.ExprStmt)
				if !ok {
					continue
				}
				call, ok := set.X.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					continue
				}
				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != "SetHeader" {
					continue
				}
				arg, ok := method.X.(*ast.Ident)
				if !ok || !params[arg.Obj] {
					continue
				}
				key, k := call.Args[0].(*ast.BasicLit)
				value, v := call.Args[1].(*ast.BasicLit)
				if !k || !v || key.Value != `"Cache-Control"` || value.Value != `"no-store"` {
					continue
				}
				for _, j := range []int{i - 1, i + 1} {
					if j < 0 || j >= len(node.List) {
						continue
					}
					assign, ok := node.List[j].(*ast.AssignStmt)
					if !ok || len(assign.Rhs) != 1 {
						continue
					}
					bind, ok := assign.Rhs[0].(*ast.CallExpr)
					if !ok || len(bind.Args) != 1 {
						continue
					}
					request, ok := bind.Args[0].(*ast.Ident)
					if !ok || request.Obj != arg.Obj {
						continue
					}
					index, ok := bind.Fun.(*ast.IndexExpr)
					if !ok {
						continue
					}
					sel, ok := index.X.(*ast.SelectorExpr)
					if !ok || !from(sel.X, bindName) {
						continue
					}
					switch sel.Sel.Name {
					case "Form", "JSON":
						report(stmt, "请求体绑定已经设置 no-store")
					}
				}
			}
		case *ast.AssignStmt:
			for _, x := range node.Lhs {
				if id, ok := x.(*ast.Ident); ok {
					delete(bound, id.Obj)
				}
			}
			if len(node.Lhs) != 2 || len(node.Rhs) != 1 {
				break
			}
			id, ok := node.Lhs[0].(*ast.Ident)
			if !ok || id.Obj == nil {
				break
			}
			call, ok := node.Rhs[0].(*ast.CallExpr)
			if !ok {
				break
			}
			index, ok := call.Fun.(*ast.IndexExpr)
			if !ok {
				break
			}
			sel, ok := index.X.(*ast.SelectorExpr)
			if ok && from(sel.X, bindName) {
				switch sel.Sel.Name {
				case "Query", "JSON", "Form":
					bound[id.Obj] = true
				}
			}
		case *ast.CallExpr:
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				break
			}
			switch sel.Sel.Name {
			case "Success":
				if from(sel.X, responseName) {
					report(node, "使用路由声明的数据出口")
				}
			case "Validate":
				if id, ok := sel.X.(*ast.Ident); ok && bound[id.Obj] && len(node.Args) == 0 {
					report(node, "绑定已经执行 DTO 校验")
				}
			case "Get", "Context":
				// 仅收口单值读取。保留验签用的完整查询串及读取 Cookie 属性的请求。
				receiver, msg := sel.X, "使用请求上下文 Context()"
				if sel.Sel.Name == "Get" {
					want := "Header"
					if query, ok := receiver.(*ast.CallExpr); ok {
						want = "URL"
						method, ok := query.Fun.(*ast.SelectorExpr)
						if !ok || method.Sel.Name != "Query" {
							break
						}
						receiver, msg = method.X, "使用 QueryValue 读取单个查询值"
					} else {
						msg = "使用 GetHeader 读取单个请求头"
					}
					field, ok := receiver.(*ast.SelectorExpr)
					if !ok || field.Sel.Name != want {
						break
					}
					receiver = field.X
				}
				req, ok := receiver.(*ast.CallExpr)
				if !ok {
					break
				}
				method, ok := req.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != "Request" {
					break
				}
				if id, ok := method.X.(*ast.Ident); ok && params[id.Obj] {
					report(node, msg)
				}
			}
		}
		return true
	})
}

// 仅限制共享分派的两种签名，分派先检查 err。包含回退值、字段加工、错误翻译、
// 清理、命名返回或额外副作用的控制器不能按末尾直传处理。
func controllerPassThrough(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil {
		return false
	}
	results := fn.Type.Results.List
	if len(results) < 1 || len(results) > 2 {
		return false
	}
	data := len(results) == 2
	for i, f := range results {
		want := "error"
		if i == 0 && data {
			want = "any"
		}
		if len(f.Names) != 0 || !isIdent(f.Type, want) {
			return false
		}
	}
	body := fn.Body.List
	if len(body) < 2 {
		return false
	}
	guard, ok := body[len(body)-2].(*ast.IfStmt)
	if !ok || guard.Else != nil || len(guard.Body.List) != 1 {
		return false
	}
	assign, ok := guard.Init.(*ast.AssignStmt)
	if guard.Init == nil && len(body) >= 3 {
		assign, ok = body[len(body)-3].(*ast.AssignStmt)
	}
	if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) > 2 {
		return false
	}
	if _, ok := assign.Rhs[0].(*ast.CallExpr); !ok {
		return false
	}
	cond, ok := guard.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ || !isIdent(cond.Y, "nil") {
		return false
	}
	fail, ok := guard.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(fail.Results) != len(results) {
		return false
	}
	done, ok := body[len(body)-1].(*ast.ReturnStmt)
	if !ok || len(done.Results) != len(results) {
		return false
	}
	same := func(x, y ast.Expr) bool {
		a, aok := x.(*ast.Ident)
		b, bok := y.(*ast.Ident)
		return aok && bok && a.Obj != nil && a.Obj == b.Obj
	}
	end := len(results) - 1
	errID := assign.Lhs[len(assign.Lhs)-1]
	if !same(cond.X, errID) || !same(fail.Results[end], errID) || !isIdent(done.Results[end], "nil") {
		return false
	}
	discard := len(assign.Lhs) == 2 && isIdent(assign.Lhs[0], "_")
	if !data {
		return len(assign.Lhs) == 1 || discard
	}
	if !isIdent(fail.Results[0], "nil") {
		return false
	}
	if len(assign.Lhs) == 1 || discard {
		return isIdent(done.Results[0], "nil")
	}
	return same(assign.Lhs[0], done.Results[0])
}

func TestControllerForwarding(t *testing.T) {
	for _, dir := range controllerDirs(t) {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") || strings.Contains(filepath.Base(path), "openapi") {
				continue
			}
			fs := token.NewFileSet()
			f, err := parser.ParseFile(fs, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			controllerForwarding(f, func(node ast.Node, msg string) { t.Errorf("%s %s", fs.Position(node.Pos()), msg) })
		}
	}
}

func TestControllerForwardingSamples(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		count     int
	}{
		{"重复写缓存头", `func save(c *w.Ctx){c.SetHeader("Cache-Control","no-store");q,_:=b.Form[Q](c)}`, 1},
		{"保留查询缓存头", `func list(c *w.Ctx){c.SetHeader("Cache-Control","no-store");q,_:=b.Query[Q](c)}`, 0},
		{"提前返回", `func save(c *w.Ctx){c.SetHeader("Cache-Control","no-store");if !ok{return};q,_:=b.Form[Q](c)}`, 0},
		{"显式特殊缓存策略", `func save(c *w.Ctx){q,_:=b.Form[Q](c);c.SetHeader("Cache-Control","private, no-store")}`, 0},
		{"纯数据透传", "func list(c *w.Ctx)(any,error){x,e:=svc.Read();if e!=nil{return nil,e};return x,nil}", 1},
		{"数据接口无业务返回值", "func write(c *w.Ctx)(any,error){if e:=svc.Write();e!=nil{return nil,e};return nil,nil}", 1},
		{"数据接口额外返回值", "func write(c *w.Ctx)(any,error){if e:=svc.Write();e!=nil{return nil,e};return result,nil}", 0},
		{"忽略值后透传错误", "func write(c *w.Ctx)error{_,e:=svc.Write();if e!=nil{return e};return nil}", 1},
		{"纯写透传", "func write(c *w.Ctx)error{if e:=svc.Write();e!=nil{return e};return nil}", 1},
		{"保留错误处理", "func write(c *w.Ctx)error{e:=svc.Write();if e!=nil{log(e);return e};return nil}", 0},
		{"保留有类型返回值的辅助函数", "func read(c *w.Ctx)(*T,error){x,e:=svc.Read();if e!=nil{return nil,e};return x,nil}", 0},
		{"普通对象及同名变量", "func read(c *http.Request){q:=svc.Load(); q.Validate(); r:=svc; r.Success(c); _=c.Request().Context()}", 0},
		{"重复校验", "func read(c *w.Ctx){q,_:=b.Query[Q](c); q.Validate()}", 1},
		{"重名局部变量", "func read(c *w.Ctx){q,_:=b.Query[Q](c); if q:=other; q!=nil {q.Validate()}}", 0},
		{"单值读取", `func read(c *w.Ctx){_=c.Request().URL.Query().Get("id");_=c.Request().Header.Get("Accept-Language")}`, 2},
		{"完整查询与Cookie属性", `func read(c *w.Ctx){sign(c.Request().URL.Query());ck,_:=c.Request().Cookie("key");_=ck.Path}`, 0},
		{"请求上下文和直接写出", "func read(c *w.Ctx){r.Success(c,svc.Read(c.Request().Context()))}", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "probe.go", `package probe
 import w "go_wp/pkg/web"
 import b "go_wp/pkg/binding"
 import r "go_wp/pkg/response"
 //nolint
 `+tc.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			got := 0
			controllerForwarding(f, func(ast.Node, string) { got++ })
			if got != tc.count {
				t.Errorf("命中 %d，预期 %d", got, tc.count)
			}
		})
	}
}
