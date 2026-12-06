package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var pendingFormTagDTOs = map[string]int{}

var intentionallyJSONOnlyDTOs = map[string]bool{
	"internal/module/ai/inbound/http:sessionAppendBody":           true,
	"internal/module/ai/inbound/http:sessionFoldBody":             true,
	"internal/module/ai/inbound/http:sessionFoldPlanBody":         true,
	"internal/module/ai/inbound/http:sessionRenameBody":           true,
	"internal/module/ai/inbound/http:tokenCreateBody":             true,
	"internal/module/ai/inbound/http:tokenRevokeBody":             true,
	"internal/module/build/dto:RetryReq":                          true,
	"internal/module/product/inbound/http:productPricingApplyReq": true,
}

func TestWriteDTOsHaveFormTag(t *testing.T) {
	root := repoRoot(t)
	roots := []string{
		filepath.Join(root, "internal", "module"),
		// 后台页面渲染入口已并入 pkg/view：它现在持有页面/片段出口，
		// 与模块同属「写端点绑定 DTO」的扫描面。
		filepath.Join(root, "pkg", "view"),
	}

	used := map[string]bool{}

	fset := token.NewFileSet()
	for _, dir := range roots {
		files := goFilesUnder(t, dir, func(string) bool { return true })
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				// 表单协议的唯一来源已是显式表单入口：
				//   binding.ParseForm[T](c)      —— 泛型显式表单
				//   c.BindFormInto(&req) —— 原生表单
				// 兼容入口 binding.Query / Form / JSON 已删除，写入口只剩 ParseForm 与原生 FormPost。
				// 只看兼容入口会让本判据在迁移完成后空转，因此按真实表单入口收面。
				call, okCall := n.(*ast.CallExpr)
				if okCall {
					for _, name := range formEntryTypeNamesOf(call) {
						used[name] = true
					}
					return true
				}
				return true
			})
		}
	}

	hits := map[string]int{}
	for _, dir := range roots {
		files := goFilesUnder(t, dir, func(string) bool { return true })
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			rel := relDir(root, path)
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				ts, ok := n.(*ast.TypeSpec)
				if !ok {
					return true
				}
				if !used[ts.Name.Name] {
					return true
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					return true
				}
				if !structLacksFormTag(st, implementsBindForm(fset, used, ts.Name.Name, roots, root)) {
					return true
				}
				key := rel + ":" + ts.Name.Name
				if intentionallyJSONOnlyDTOs[key] {
					return true
				}
				hits[key] = 1
				return true
			})
		}
	}

	assertBudget(t, hits, pendingFormTagDTOs, "写 DTO 的字段都带 form tag（htmx 表单靠它绑定）")
}

func structLacksFormTag(st *ast.StructType, hasBindForm bool) bool {
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			continue
		}
		if !field.Names[0].IsExported() {
			continue
		}
		if field.Tag == nil {
			continue
		}
		tag := reflect.StructTag(strings.Trim(field.Tag.Value, "`"))
		jsonTag := tag.Get("json")
		if jsonTag == "" || jsonTag == "-" {
			continue
		}
		if tag.Get("form") != "" {
			continue
		}

		if isRawMessageField(field.Type) && hasBindForm {
			continue
		}
		return true
	}
	return false
}

func isRawMessageField(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "RawMessage"
}

func typeNameOf(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.StarExpr:
		return typeNameOf(e.X)
	}
	return ""
}

func relDir(root, path string) string {
	dir := filepath.Dir(path)
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return dir
	}
	return filepath.ToSlash(rel)
}

func implementsBindForm(_ *token.FileSet, _ map[string]bool, typeName string, roots []string, root string) bool {
	dirs := make([]string, 0, len(roots))
	dirs = append(dirs, roots...)
	for _, dir := range dirs {
		files := make([]string, 0, 64)
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			files = append(files, path)
			return nil
		})
		for _, path := range files {
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				continue
			}
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || fn.Name.Name != "BindForm" {
					continue
				}
				if len(fn.Recv.List) == 0 {
					continue
				}
				if recvTypeName(fn.Recv.List[0].Type) == typeName {
					return true
				}
			}
		}
	}
	return false
}

func recvTypeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return recvTypeName(e.X)
	case *ast.Ident:
		return e.Name
	case *ast.IndexExpr:
		return recvTypeName(e.X)
	}
	return ""
}

// formEntryTypeNamesOf 识别显式表单绑定涉及的请求类型名。
//
//	binding.ParseForm[T](c)                     → "T"
//	c.BindFormInto(&req)  → req 的声明类型名
//	pkg/view 场景写入口的 BindForm/RunForm/...   → 类型实参、转换接收者与回调 *Req
//
// 兼容入口已删除，判据只从显式表单入口取；JSON 入口不属于本判据。
func formEntryTypeNamesOf(call *ast.CallExpr) []string {
	if call == nil {
		return nil
	}
	var out []string
	// binding.Form[T](c) / binding.ParseForm[T](c) / c.Form[T]()：泛型调用的被调方是 IndexExpr。
	if idx, ok := call.Fun.(*ast.IndexExpr); ok {
		if sel, okSel := idx.X.(*ast.SelectorExpr); okSel && (sel.Sel.Name == "Form" || sel.Sel.Name == "ParseForm") {
			if name := typeNameOf(idx.Index); name != "" {
				out = append(out, name)
			}
		}
	}
	out = append(out, viewFormEntryTypeNames(call)...)
	// c.ShouldBindWith(&req, FormPost|FormMultipart)：第二参数是表单 binder。
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ShouldBindWith" && len(call.Args) == 2 {
		if binder, okBinder := call.Args[1].(*ast.SelectorExpr); okBinder &&
			(binder.Sel.Name == "FormPost" || binder.Sel.Name == "FormMultipart") {
			if name := typeNameOf(call.Args[0]); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

var viewFormEntryMethods = map[string]bool{
	"BindForm": true, "RunForm": true, "RunFormErr": true,
	"ConvertAndRunForm": true, "ConvertAndRunFormErr": true,
}

// viewFormExplicitDTOMethods 是 typeArgs[0] 已明确给出绑定/表单类型的方法：
// 它们的成功回调形参（*Resp）不是表单 DTO，不能参与 form tag 核对。
var viewFormExplicitDTOMethods = map[string]bool{
	"RunForm": true, "RunFormErr": true,
	"ConvertAndRunForm": true, "ConvertAndRunFormErr": true,
}

// viewFormEntryTypeNames 从 pkg/view 表单写入口收集 DTO 类型名。
func viewFormEntryTypeNames(call *ast.CallExpr) []string {
	fun := call.Fun
	var typeArgs []ast.Expr
	switch node := fun.(type) {
	case *ast.IndexExpr:
		fun, typeArgs = node.X, []ast.Expr{node.Index}
	case *ast.IndexListExpr:
		fun, typeArgs = node.X, node.Indices
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok || !viewFormEntryMethods[sel.Sel.Name] {
		return nil
	}
	if !isViewSceneShape(sel.X) {
		return nil
	}
	var out []string
	if len(typeArgs) > 0 {
		if name := typeNameOf(typeArgs[0]); name != "" {
			out = append(out, name)
		}
	}
	for _, arg := range call.Args {
		// 转换函数 (*Form).Method 的接收者类型。
		if sel, ok := arg.(*ast.SelectorExpr); ok {
			if paren, ok := sel.X.(*ast.ParenExpr); ok {
				if star, ok := paren.X.(*ast.StarExpr); ok {
					if name := typeNameOf(star.X); name != "" {
						out = append(out, name)
					}
				}
			}
		}
		// RunForm/RunFormErr/ConvertAndRunForm/ConvertAndRunFormErr 的 typeArgs[0] 已是
		// 绑定类型；其回调形参 (c *gin.Context, resp *Resp) 里的 *Resp 是成功响应，
		// 不读表单、不需要 form tag，不能当 DTO 收集。
		if viewFormExplicitDTOMethods[sel.Sel.Name] {
			continue
		}
		// BindForm 只收类型参数，没有回调；走到这里说明是其它入口，仍按原有
		// 「回调形参 *Req」口径收集（保留对新增入口的兜底识别）。
		if lit, ok := arg.(*ast.FuncLit); ok && lit.Type != nil && lit.Type.Params != nil {
			for _, field := range lit.Type.Params.List {
				if star, ok := field.Type.(*ast.StarExpr); ok {
					if name := typeNameOf(star.X); name != "" && name != "Context" {
						out = append(out, name)
					}
				}
			}
		}
	}
	return out
}

// isViewSceneShape 判断接收者形状：链式 OnScene(...) 或持有它的局部/包级变量。
func isViewSceneShape(expr ast.Expr) bool {
	if call, ok := expr.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			return sel.Sel.Name == "OnScene"
		}
		return false
	}
	_, ok := expr.(*ast.Ident)
	return ok
}
