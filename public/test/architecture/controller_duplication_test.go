package architecture

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// 同接收者的入口可按路由分别声明授权、视图和协议。绑定或服务调用不同的入口不合并。
func TestControllerNoDuplicateHandlers(t *testing.T) {
	fs := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		seen := map[string]*ast.FuncDecl{}
		for _, path := range goFiles(t, dir) {
			file, err := parser.ParseFile(fs, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			checkHandlerBodies(t, file, seen, func(first, second *ast.FuncDecl) {
				t.Errorf("%s %s 与 %s %s 的签名和实现相同，复用同一处理器，路由分别保留守卫和响应协议",
					fs.Position(second.Pos()), second.Name, fs.Position(first.Pos()), first.Name)
			})
		}
	}
}

func checkHandlerBodies(t *testing.T, f *ast.File, seen map[string]*ast.FuncDecl, duplicate func(*ast.FuncDecl, *ast.FuncDecl)) {
	t.Helper()
	web := importAlias(f, "go_wp/pkg/web")
	if web == "" {
		return
	}
	// 同名别名在不同文件可能指向不同的包。只比较该处理器实际使用的导入。
	imports := map[string]string{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		imports[importAlias(f, path)] = path
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !fn.Name.IsExported() || fn.Body == nil || fn.Recv == nil || fn.Type.Params.NumFields() != 1 {
			continue
		}
		ptr, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		ctx, ok := ptr.X.(*ast.SelectorExpr)
		if !ok || ctx.Sel.Name != "Ctx" || !isIdent(ctx.X, web) {
			continue
		}
		var key bytes.Buffer
		key.WriteString(receiverTypeName(fn.Recv.List[0].Type))
		for _, node := range []ast.Node{fn.Type, fn.Body} {
			ast.Inspect(node, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
						key.WriteByte(0)
						key.WriteString(imports[id.Name])
					}
				}
				return true
			})
			// 新文件集去除行距差别，保留表达式、类型与字面量。
			if err := format.Node(&key, token.NewFileSet(), node); err != nil {
				t.Fatal(err)
			}
		}
		if first := seen[key.String()]; first != nil {
			duplicate(first, fn)
		} else {
			seen[key.String()] = fn
		}
	}
}

func TestControllerDuplicatesCompareBehavior(t *testing.T) {
	seen := map[string]*ast.FuncDecl{}
	var got []string
	for _, source := range []string{
		`package sample
		import w "go_wp/pkg/web"
		import d "a/d"
		func(h *Handle) Delete(c *w.Ctx) error { return h.remove(d.Form(c)) }
		func(h *Handle) Batch(c *w.Ctx) error {
			// 注释和换行不改变行为
			return h.remove(d.Form(c))
		}
		func(h *Handle) JSON(c *w.Ctx) error { return h.remove(d.JSON(c)) }
		func(h *Handle) Archive(c *w.Ctx) error { return h.archive(d.Form(c)) }
		func(h *Other) Delete(c *w.Ctx) error { return h.remove(d.Form(c)) }`,
		`package sample
		import w "go_wp/pkg/web"
		import d "b/d"
		func(h *Handle) Unrelated(c *w.Ctx) error { return h.remove(d.Form(c)) }`,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "sample.go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkHandlerBodies(t, f, seen, func(a, b *ast.FuncDecl) {
			got = append(got, a.Name.Name+"/"+b.Name.Name)
		})
	}
	if len(got) != 1 || got[0] != "Delete/Batch" {
		t.Fatalf("重复入口 = %v", got)
	}
}

// 实际注册、守卫和抽屉动作由 admin 模块的 TestAdminSSRRouteProtocolsAndTargets 验证。
// 在这里核对其它消费者，防止模板和新库种子指向没有注册的旧路径。
func TestRetiredAdminDataTargets(t *testing.T) {
	root := repoRoot(t)
	retired := regexp.MustCompile(`/api/(admin/(list|create|edit|delete)|(role|datarule)/(list|create|update|delete)|menu/(create|update|delete))([^[:alnum:]_/-]|$)`)
	for _, rel := range []string{
		"public/schema/tables/sys_resource.sql", "public/schema/tables/sys_casbin_rule.sql",
		"internal/templates/static/js/ui/write-contracts.json", "internal/templates/admin",
	} {
		err := filepath.WalkDir(filepath.Join(root, rel), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || (filepath.Ext(rel) == "" && filepath.Ext(path) != ".html") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if loc := retired.FindIndex(data); loc != nil {
				t.Errorf("%s:%d 仍指向已退役的管理员接口，请核对实际页面或写入目标", path, 1+bytes.Count(data[:loc[0]], []byte("\n")))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
