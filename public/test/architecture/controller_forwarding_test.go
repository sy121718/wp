package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 只检查静态可识别的请求参数。原生 *http.Request 和业务对象可以有同名方法。
func controllerForwarding(f *ast.File, report func(ast.Node, string)) {
	controllerCachePolicy(f, report)
	webName := importAlias(f, "go_wp/pkg/web")
	bindName := importAlias(f, "go_wp/pkg/binding")
	responseName := importAlias(f, "go_wp/pkg/response")
	httpName := importAlias(f, "net/http")
	exportName := importAlias(f, "go_wp/pkg/utils/export")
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
		case *ast.AssignStmt:
			for _, x := range node.Lhs {
				if id, ok := x.(*ast.Ident); ok {
					delete(bound, id.Obj)
				}
			}
			if len(node.Lhs) != 2 || len(node.Rhs) != 1 {
				break
			}
			// 禁止丢弃错误读取 Cookie：用 c.CookieValue 代替 v, _ := c.Cookie(...)。
			if isIdent(node.Lhs[1], "_") {
				if call, ok := node.Rhs[0].(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Cookie" {
						if id, ok := sel.X.(*ast.Ident); ok && params[id.Obj] {
							report(call, "使用 c.CookieValue 读取可选 Cookie")
						}
					}
				}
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
			case "SetCookie":
				if from(sel.X, httpName) {
					report(node, "使用 c.WriteCookie 设置响应 Cookie")
				}
			case "SetDownloadHeaders", "ClearDownloadHeaders", "WriteXLSX", "WriteJSON", "WriteCSV":
				if from(sel.X, exportName) {
					report(node, "表格导出统一使用 export.Serve")
				}
			case "Redirect", "Bytes", "String", "JSON":
				if id, ok := sel.X.(*ast.Ident); ok && params[id.Obj] {
					report(node, "返回 web.Redirect / web.Bytes / web.Attachment / web.Text 或路由声明的数据出口")
				}
			case "SetHeader":
				if id, ok := sel.X.(*ast.Ident); ok && params[id.Obj] && len(node.Args) == 2 {
					if lit, ok := node.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if k, err := strconv.Unquote(lit.Value); err == nil && strings.EqualFold(k, "Set-Cookie") {
							report(node, "使用 c.WriteCookie 设置响应 Cookie")
						}
					}
				}
			case "Header", "WriteHeader":
				if call, ok := sel.X.(*ast.CallExpr); ok {
					if m, ok := call.Fun.(*ast.SelectorExpr); ok && m.Sel.Name == "Writer" {
						if id, ok := m.X.(*ast.Ident); ok && params[id.Obj] {
							report(node, "使用 c.Header() / c.SetHeader() / c.WriteHeader()")
						}
					}
				}
			case "Add":
				if len(node.Args) == 2 {
					if lit, ok := node.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if k, err := strconv.Unquote(lit.Value); err == nil && strings.EqualFold(k, "Set-Cookie") {
							if hdr, ok := sel.X.(*ast.CallExpr); ok {
								if m, ok := hdr.Fun.(*ast.SelectorExpr); ok && m.Sel.Name == "Header" {
									if id, ok := m.X.(*ast.Ident); ok && params[id.Obj] {
										report(node, "使用 c.WriteCookie 设置响应 Cookie")
									}
								}
							}
						}
					}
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
			if strings.HasSuffix(path, "_test.go") {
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
		{"查询缓存策略归路由", `func list(c *w.Ctx){c.SetHeader("Cache-Control","no-store");q,_:=b.Query[Q](c)}`, 1},
		{"提前返回", `func save(c *w.Ctx){c.SetHeader("Cache-Control","no-store");if !ok{return};q,_:=b.Form[Q](c)}`, 1},
		{"显式特殊缓存策略", `func save(c *w.Ctx){q,_:=b.Form[Q](c);c.SetHeader("Cache-Control","private, no-store")}`, 1},
		{"写入者别名", `func read(c *w.Ctx){ out:=c.Writer(); headers:=out.Header(); headers.Add("cache-control","private, No-Store, must-revalidate") }`, 1},
		{"请求别名与常量", `const policy="private, "+"no-store";func read(c *w.Ctx){ other:=c; other.SetHeader("Cache-"+"Control",policy) }`, 1},
		{"响应头方法别名", `func read(c *w.Ctx){ set:=c.Writer().Header().Set; set("Cache-Control","no-store") }`, 2},
		{"直接写响应头", `func read(c *w.Ctx){ c.Writer().Header().Set("Cache-Control","no-store") }`, 2},
		{"直接使用头", `func read(c *w.Ctx){ headers:=c.Header(); headers.Set("CACHE-CONTROL", "no-store") }`, 1},
		{"响应头下标", `func read(c *w.Ctx){ c.Header()["Cache-Control"]=[]string{"no-store"} }`, 1},
		{"HTTP 响应头", `func read(writer http.ResponseWriter){ writer.Header().Add("Cache-Control","no-store") }`, 1},
		{"请求头不拦截", `func read(c *w.Ctx){ c.Request().Header.Set("Cache-Control","no-store") }`, 0},
		{"业务处理器调用方法", `func read(c *w.Ctx){ c.NoStore();c.PrivateNoStore() }`, 2},
		{"响应头包装", `func read(c *w.Ctx){ h:=c.Header(); w.SetNoStore(h) }`, 1},
		{"错误直接调用路由中间件", `func read(c *w.Ctx){ w.NoStore(c);w.PrivateNoStore(c);w.StrictNoStore(c) }`, 3},
		{"提前保护认证请求", `func guard() w.Middleware {return func(c *w.Ctx){c.NoStore(); if !ok {c.Abort();return};c.Next()}}`, 0},
		{"路由挂载", `func routes(g *w.Router){g.GET("/data",w.NoStore,read);g.Group("/pages",w.PrivateNoStore)}`, 0},
		{"普通同名方法", `func read(c *record){c.NoStore();c.PrivateNoStore();w:=record{};w.SetNoStore(c.Header())}`, 0},
		{"页面缓存标记", `func (result) PageNoStore() bool{return true}`, 1},
		{"下载失败清理", `func clear(out http.ResponseWriter){header:=out.Header();header.Del("Content-Type");header.Del("Content-Disposition");header.Del("Cache-Control")}`, 1},
		{"保留流与删除", `func stream(c *w.Ctx){h:=c.Header();h.Del("Cache-Control");h.Set("Cache-Control","no-cache");c.SetHeader("Cache-Control","");h.Add("X-Example","no-store")}`, 0},
		{"同名业务对象", `func read(c *record){c.SetHeader("Cache-Control","no-store");c.Writer().Header().Set("Cache-Control","no-store")};func (record) PageNoStore(id int) bool{return true}`, 0},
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
		{"直写响应原语拦截", `func write(c *w.Ctx){c.Redirect(302,"/a");c.Bytes(200,"text/plain",nil);c.String(200,"ok");c.JSON(200,nil)}`, 4},
		{"Writer 冗余绕道拦截", `func stream(c *w.Ctx){c.Writer().Header().Set("Content-Type","text/plain");c.Writer().WriteHeader(200)}`, 2},
		{"手写 SetCookie 和忽略错误读 Cookie", `func ck(c *w.Ctx){http.SetCookie(c.Writer(),nil);c.SetHeader("Set-Cookie","a=1");c.Header().Add("Set-Cookie","b=2");v,_:=c.Cookie("a");_=v}`, 4},
		{"导出样板拦截", `func exp(c *w.Ctx){e.SetDownloadHeaders(c.Writer(),"a","csv");e.ClearDownloadHeaders(c.Writer());_=e.WriteXLSX(c.Writer(),"s",nil,nil);_=e.WriteJSON(c.Writer(),nil,nil);_=e.WriteCSV(c.Writer(),nil,nil)}`, 5},
		{"统一原语放行", `func ok(c *w.Ctx)(w.Result,error){c.SetHeader("Content-Type","text/plain");c.WriteHeader(200);c.WriteCookie(nil);_=c.CookieValue("a");_=w.Redirect(302,"/a");_=w.Attachment("a.csv","text/csv",nil);_=w.Text(200,"ok");return e.Serve(c,"s","a","s","csv",nil,nil)}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "probe.go", `package probe
 import w "go_wp/pkg/web"
 import "net/http"
 import b "go_wp/pkg/binding"
 import r "go_wp/pkg/response"
 import e "go_wp/pkg/utils/export"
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

// 控制器不自行指定 no-store。只跟踪响应端及其局部别名，
// 不限制来自请求的同名字段、清除缓存头和流式响应的 no-cache。
func controllerCachePolicy(f *ast.File, report func(ast.Node, string)) {
	webName, httpName := importAlias(f, "go_wp/pkg/web"), importAlias(f, "net/http")
	type value struct{ kind, text string }
	values := map[*ast.Object]value{}
	var resolve func(ast.Expr) value
	resolve = func(expr ast.Expr) value {
		switch e := ast.Unparen(expr).(type) {
		case *ast.Ident:
			if e.Obj == nil && e.Name == webName {
				return value{kind: "web"}
			}
			return values[e.Obj]
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				s, _ := strconv.Unquote(e.Value)
				return value{text: s}
			}
		case *ast.BinaryExpr:
			if e.Op == token.ADD {
				return value{text: resolve(e.X).text + resolve(e.Y).text}
			}
		case *ast.SelectorExpr:
			switch resolve(e.X).kind + "." + e.Sel.Name {
			case "context.NoStore", "context.PrivateNoStore", "web.SetNoStore", "web.NoStore", "web.PrivateNoStore", "web.StrictNoStore":
				return value{kind: "policy"}
			case "header.Del":
				return value{kind: "delete"}
			case "context.SetHeader", "header.Set", "header.Add":
				return value{kind: "set"}
			case "context.Writer":
				return value{kind: "writerFunc"}
			case "context.Header", "writer.Header":
				return value{kind: "headerFunc"}
			}
		case *ast.CallExpr:
			switch resolve(e.Fun).kind {
			case "writerFunc":
				return value{kind: "writer"}
			case "headerFunc":
				return value{kind: "header"}
			}
		}
		return value{}
	}
	check := func(n ast.Node, key, val ast.Expr) {
		if !strings.EqualFold(resolve(key).text, "Cache-Control") {
			return
		}
		for _, directive := range strings.Split(resolve(val).text, ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "no-store") {
				report(n, "由绑定入口或路由声明 no-store 缓存策略")
				return
			}
		}
	}
	// 认证中间件在鉴权及提前拒绝之前保护请求。只放行明确返回的中间件首条语句。
	early := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			if node.Body != nil && node.Type.Results.NumFields() == 1 {
				result, ok := node.Type.Results.List[0].Type.(*ast.SelectorExpr)
				if ok && isIdent(result.X, webName) && result.Sel.Name == "Middleware" {
					for _, stmt := range node.Body.List {
						ret, ok := stmt.(*ast.ReturnStmt)
						if !ok || len(ret.Results) != 1 {
							continue
						}
						fn, ok := ret.Results[0].(*ast.FuncLit)
						if !ok || len(fn.Body.List) == 0 {
							continue
						}
						if first, ok := fn.Body.List[0].(*ast.ExprStmt); ok {
							early[first.X] = true
						}
					}
				}
			}
			if node.Name.Name == "PageNoStore" && node.Recv != nil && node.Type.Params.NumFields() == 0 && node.Type.Results.NumFields() == 1 && isIdent(node.Type.Results.List[0].Type, "bool") {
				report(node, "页面缓存策略由路由声明")
			}
		case *ast.Field:
			typ := node.Type
			if ptr, ok := typ.(*ast.StarExpr); ok {
				typ = ptr.X
			}
			sel, ok := typ.(*ast.SelectorExpr)
			if !ok {
				break
			}
			var kind string
			switch {
			case isIdent(sel.X, webName) && sel.Sel.Name == "Ctx":
				kind = "context"
			case isIdent(sel.X, httpName) && sel.Sel.Name == "ResponseWriter":
				kind = "writer"
			default:
				return true
			}
			for _, id := range node.Names {
				if id.Obj != nil {
					values[id.Obj] = value{kind: kind}
				}
			}
		case *ast.ValueSpec:
			for i, id := range node.Names {
				if id.Obj != nil && len(node.Values) == len(node.Names) {
					values[id.Obj] = resolve(node.Values[i])
				}
			}
		case *ast.AssignStmt:
			for i, x := range node.Lhs {
				if len(node.Rhs) != len(node.Lhs) {
					break
				}
				switch lhs := x.(type) {
				case *ast.Ident:
					if lhs.Obj != nil {
						values[lhs.Obj] = resolve(node.Rhs[i])
					}
				case *ast.IndexExpr:
					if resolve(lhs.X).kind == "header" {
						if list, ok := node.Rhs[i].(*ast.CompositeLit); ok {
							for _, el := range list.Elts {
								check(node, lhs.Index, el)
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			switch resolve(node.Fun).kind {
			case "delete":
				if len(node.Args) == 1 && strings.EqualFold(resolve(node.Args[0]).text, "Content-Disposition") {
					report(node, "下载失败由 export.ClearDownloadHeaders 统一清理响应头")
				}
			case "policy":
				if !early[node] {
					report(node, "在路由挂载缓存策略，不在控制器中手动调用")
				}
			case "set":
				if len(node.Args) == 2 {
					check(node, node.Args[0], node.Args[1])
				}
			}
		}
		return true
	})
}
