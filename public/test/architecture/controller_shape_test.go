package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var pendingControllerNormalize = map[string]bool{}

// pendingControllerFiles 已清零：全模块 inbound/http 已按 <mod>_router.go / <域>_handle.go 重组。
var pendingControllerFiles = map[string]bool{}

// pendingControllerBinding 是「仍用手工逐字段读表单」的存量文件（棘轮：只减不增）。
var pendingControllerBinding = map[string]bool{}

// pendingControllerQuery 是「仍直读查询串」的存量文件（棘轮：只减不增）。
var pendingControllerQuery = map[string]bool{}

var (
	// 路由入口 Setup<Mod>Routes 不处理请求，只接收成品服务、构造句柄并挂载路由。
	// 服务构造与跨模块接线由启动组合根负责。
	controllerFileName = regexp.MustCompile(`^[a-z0-9_]+_(router|handle)\.go$`)
	// 控制器不直接使用 web.Ctx 的底层绑定方法。严格文件上传保留 FormMultipart。
	controllerRawBindMethods = map[string]bool{
		"Bind": true, "ShouldBind": true, "ShouldBindWith": true, "ShouldBindJSON": true, "ShouldBindQuery": true,
		"BindJSONInto": true, "BindFormInto": true, "BindQueryInto": true, "BindJSON": true, "BindQuery": true,
	}
	// 手工逐字段读表单：按文件棘轮，只减不增。
	controllerManualFormMethods = map[string]bool{
		"PostForm": true, "GetPostForm": true, "PostFormArray": true, "GetPostFormArray": true,
	}

	// 只约束查询串。c.Param 是路径参数（路由段），不属于「入参走 Query[T]」的范围。
	controllerQueryMethods = map[string]bool{
		"Query": true, "DefaultQuery": true,
	}
)

func controllerDirs(t *testing.T) []string {
	t.Helper()
	root := repoRoot(t)
	dirs, err := filepath.Glob(filepath.Join(root, "internal/module/*/inbound/http"))
	if err != nil {
		t.Fatalf("枚举控制器目录失败: %v", err)
	}
	return dirs
}

func TestControllerFileNames(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	for _, dir := range controllerDirs(t) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", dir, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel, _ := filepath.Rel(root, filepath.Join(dir, name))
			rel = filepath.ToSlash(rel)
			if controllerFileName.MatchString(name) || name == "manifest.go" {
				continue // manifest.go 是 T38 模块自包含清单，与 router/handle 并列合法
			}
			seen[rel] = true
			if !pendingControllerFiles[rel] {
				t.Errorf("%s：控制器文件只允许 <模块>_router.go / <域>_handle.go", rel)
			}
		}
	}
	for rel := range pendingControllerFiles {
		if !seen[rel] {
			t.Errorf("pendingControllerFiles 登记了 %s，但该文件已合规或已不存在 —— 请删掉这条登记", rel)
		}
	}
}

// controllerBindingBypasses 检查方法选择器，覆盖泛型调用、方法值和重命名的请求变量。
func controllerBindingBypasses(file *ast.File) []*ast.SelectorExpr {
	bindingNames := map[string]bool{}
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, "`\"") != "go_wp/pkg/binding" {
			continue
		}
		name := "binding"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		bindingNames[name] = true
	}
	var bad []*ast.SelectorExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if index, ok := n.(*ast.IndexExpr); ok {
			if sel, ok := index.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Form" {
				if id, ok := sel.X.(*ast.Ident); !ok || !bindingNames[id.Name] || id.Obj != nil {
					bad = append(bad, sel)
				}
			}
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if controllerRawBindMethods[sel.Sel.Name] {
			bad = append(bad, sel)
			return true
		}

		return true
	})
	return bad
}

// TestControllerNoAutoBinding 要求通过 pkg/binding 分离正文与查询串并执行 DTO 校验。
func TestControllerNoAutoBinding(t *testing.T) {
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
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				for _, sel := range controllerBindingBypasses(file) {
					t.Errorf("%s:%d：%s 绕过统一绑定，请按协议使用 binding.Form[T](c)、binding.JSON[T](c) 或 binding.Query[T](c)，文件上传使用 c.FormMultipart", rel, fset.Position(sel.Pos()).Line, sel.Sel.Name)
				}
			}
		}
	}
}

// TestControllerNoManualFormReads 是手工逐字段读表单的棘轮：存量只减不增。
func TestControllerNoManualFormReads(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || !controllerManualFormMethods[sel.Sel.Name] {
						return true
					}
					seen[rel] = true
					if !pendingControllerBinding[rel] {
						t.Errorf("%s:%d：控制器不手工逐字段读表单 %s —— 用 binding.Form[T](c) 绑定并校验 DTO",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerBinding {
		if !seen[rel] {
			t.Errorf("pendingControllerBinding 登记了 %s，但该文件已无手工读表单 —— 请删掉这条登记", rel)
		}
	}
}

func TestControllerQueryBinding(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || !controllerQueryMethods[sel.Sel.Name] {
						return true
					}

					if id, isIdent := sel.X.(*ast.Ident); !isIdent || id.Name != "c" {
						return true
					}
					seen[rel] = true
					if !pendingControllerQuery[rel] {
						t.Errorf("%s:%d：控制器不直读查询串 %s —— 入参走 pkg/binding 的 Query[T]（键名写在 dto 的 form tag）",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerQuery {
		if !seen[rel] {
			t.Errorf("pendingControllerQuery 登记了 %s，但该文件已无手工读查询串 —— 请删掉这条登记", rel)
		}
	}
}

// 页面出口判据：控制器可以选真实模板并交业务事实（AGENTS.md 两种合法出口形状），
// 但只能用共享渲染入口——它们注入请求语言、CSRF 与后台请求事实；不得直连模板引擎。

// controllerRawRenderEntries 是绕过共享接线的直连出口：控制器不得使用。
var controllerRawRenderEntries = map[string]bool{
	"RenderHTML":      true,
	"HTMLRender":      true,
	"ExecuteTemplate": true,
}

func controllerIsRouter(name string) bool {
	return name == "router.go" || strings.HasSuffix(name, "_router.go")
}

func TestControllerRenderExit(t *testing.T) {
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
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if controllerRawRenderEntries[sel.Sel.Name] {
						t.Errorf("%s:%d：控制器不经共享渲染入口直接调用 %s —— 用 c.View / c.Fragment / c.BareView / c.Block 或 pkg/view 共享入口，由底座注入请求语言与后台请求事实",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
}

// controllerUIRetiredPath 是已清退的旧后台渲染包：它不存在，控制器也不得再 import。
const controllerUIRetiredPath = "go_wp/internal/adminui"

// TestControllerNoUILineImport 是终局断言：旧后台渲染包已删除，
// 控制器不能再依赖它取词 / 读请求 / 写响应 —— 对应职责分别在
// pkg/view/jet、pkg/binding、pkg/response。
func TestControllerNoUILineImport(t *testing.T) {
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
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				for _, imp := range file.Imports {
					if imp.Path == nil || imp.Path.Value != "\""+controllerUIRetiredPath+"\"" {
						continue
					}
					t.Errorf("%s:%d：旧后台渲染包已删除，控制器不得再 import %s —— "+
						"取词走 pkg/view/jet、读请求走 pkg/binding、响应走 pkg/response",
						rel, fset.Position(imp.Pos()).Line, controllerUIRetiredPath)
				}
			}
		}
	}
}

func TestControllerNoNormalization(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					pkgIdent, ok := sel.X.(*ast.Ident)
					if !ok || pkgIdent.Name != "bulkids" || sel.Sel.Name != "Normalize" {
						return true
					}
					seen[rel] = true
					if !pendingControllerNormalize[rel] {
						t.Errorf("%s:%d：控制器不做批量 id 归一 —— 归一（去重 / 上限）搬进 service，"+
							"控制器只绑请求、调用例、写响应",
							rel, fset.Position(call.Pos()).Line)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerNormalize {
		if !seen[rel] {
			t.Errorf("pendingControllerNormalize 登记了 %s，但该文件已不做归一 —— 请删掉这条登记", rel)
		}
	}
}

func TestControllerBindingBypasses(t *testing.T) {
	for expr, want := range map[string]int{
		"req.Form[Input]()": 1, "req.BindJSON[Input]()": 1, "req.BindQuery[Input]()": 1, "req.BindFormInto(&dst)": 1,
		"req.BindQueryInto(&dst)": 1, "req.BindJSONInto(&dst)": 1, "req.ShouldBind(&dst)": 1, "req.ShouldBindWith(&dst, binder)": 1,
		"req.FormMultipart(&file)": 0, "input.Form[Input](req)": 0, "input.JSON[Input](req)": 0, "input.Query[Input](req)": 0,
		"input.ParseForm[Input](req)": 0, "svc.BindDomain(ctx, req)": 0,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "probe.go", `package demo;import input "go_wp/pkg/binding";func handle(req *web.Ctx){`+expr+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(controllerBindingBypasses(f)); got != want {
			t.Errorf("%s 应命中 %d 次，实际 %d", expr, want, got)
		}
	}
}

type retiredControllerHit struct {
	line int
	msg  string
}

func isStringLit(expr ast.Expr, want string) bool {
	lit, ok := expr.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && strings.Trim(lit.Value, "`\"") == want
}

func isCallToMethod(expr ast.Expr, method string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == method
}

func controllerCtxParamNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		var params *ast.FieldList
		switch fn := n.(type) {
		case *ast.FuncDecl:
			params = fn.Type.Params
		case *ast.FuncLit:
			params = fn.Type.Params
		}
		if params == nil {
			return true
		}
		for _, field := range params.List {
			star, ok := field.Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			sel, ok := star.X.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Ctx" {
				continue
			}
			for _, id := range field.Names {
				if id.Name != "_" {
					names[id.Name] = true
				}
			}
		}
		return true
	})
	return names
}

func controllerRetiredPrimitives(fset *token.FileSet, file *ast.File) []retiredControllerHit {
	ctxNames := controllerCtxParamNames(file)
	var hits []retiredControllerHit
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		line := fset.Position(call.Pos()).Line
		if sel.Sel.Name == "HandleWithProtocol" && len(call.Args) >= 3 {
			if p, ok := call.Args[2].(*ast.SelectorExpr); ok && p.Sel.Name == "ProtocolStream" {
				hits = append(hits, retiredControllerHit{line: line, msg: "HandleWithProtocol(..., ProtocolStream) 已退役，请改用 .Stream().GET/POST(...)"})
			}
		}
		if sel.Sel.Name == "Header" && isCallToMethod(sel.X, "Writer") {
			if inner, ok := sel.X.(*ast.CallExpr).Fun.(*ast.SelectorExpr); ok {
				if id, ok := inner.X.(*ast.Ident); ok && ctxNames[id.Name] {
					hits = append(hits, retiredControllerHit{line: line, msg: "Writer().Header() 已退役，请改用 Header()"})
				}
			}
		}
		if sel.Sel.Name == "Context" && isCallToMethod(sel.X, "Request") {
			if inner, ok := sel.X.(*ast.CallExpr).Fun.(*ast.SelectorExpr); ok {
				if id, ok := inner.X.(*ast.Ident); ok && ctxNames[id.Name] {
					hits = append(hits, retiredControllerHit{line: line, msg: "Request().Context() 已退役，请改用 Context()"})
				}
			}
		}
		if id, ok := sel.X.(*ast.Ident); ok && ctxNames[id.Name] {
			switch sel.Sel.Name {
			case "Respond":
				hits = append(hits, retiredControllerHit{line: line, msg: "c.Respond 已退役，请直接返回 (any, error) 或 error，或使用 c.View / c.Fragment / c.Block"})
			case "Get", "GetInt64":
				if len(call.Args) == 1 && isStringLit(call.Args[0], "user_id") {
					hits = append(hits, retiredControllerHit{line: line, msg: "读取会话 user_id 请改用 builtin.CurrentUserID(c) / builtin.CurrentUserIDText(c)"})
				}
			}
		}
		return true
	})
	return hits
}

// TestControllerRetiredCallPrimitives 防止控制器与路由回退到已退役的旧底座调用。
func TestControllerRetiredCallPrimitives(t *testing.T) {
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
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				for _, hit := range controllerRetiredPrimitives(fset, file) {
					t.Errorf("%s:%d：%s", rel, hit.line, hit.msg)
				}
			}
		}
	}
}

func TestControllerRetiredPrimitivesProbe(t *testing.T) {
	for expr, want := range map[string]int{
		`req.Respond(data, nil)`:                                    1,
		`req.Writer().Header().Set("X-A", "1")`:                     1,
		`_ = req.Request().Context()`:                               1,
		`_, _ = req.Get("user_id")`:                                 1,
		`_ = req.GetInt64("user_id")`:                               1,
		`r.HandleWithProtocol("GET", "/s", web.ProtocolStream, fn)`: 1,
		`req.Header().Set("X-A", "1")`:                              0,
		`_ = req.Context()`:                                         0,
		`_, _ = req.Get("other")`:                                   0,
		`r.Stream().GET("/s", fn)`:                                  0,
	} {
		fset := token.NewFileSet()
		src := `package demo; func handle(req *web.Ctx, r *web.Router){` + expr + `}`
		f, err := parser.ParseFile(fset, "probe.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(controllerRetiredPrimitives(fset, f)); got != want {
			t.Errorf("%s 应命中 %d 次，实际 %d", expr, want, got)
		}
	}
}
