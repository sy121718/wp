package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// 只处理真实的表单入口。JSON 请求和其它包中的同名类型互不影响。
func TestWriteDTOsHaveFormTag(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	structs := map[string]*ast.StructType{}
	custom := map[string]bool{}
	used := map[string]bool{}
	for _, dir := range []string{"internal/module", "pkg/view"} {
		for _, path := range goFilesUnder(t, filepath.Join(root, dir), func(path string) bool { return !strings.HasSuffix(path, "_test.go") }) {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			pkg := relDir(root, path)
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if ts, ok := spec.(*ast.TypeSpec); ok {
							if st, ok := ts.Type.(*ast.StructType); ok {
								structs[pkg+":"+ts.Name.Name] = st
							}
						}
					}
				case *ast.FuncDecl:
					if d.Recv != nil && d.Name.Name == "BindForm" {
						custom[pkg+":"+recvTypeName(d.Recv.List[0].Type)] = true
					}
				}
			}
			for _, key := range boundFormTypes(f, pkg) {
				used[key] = true
			}
		}
	}
	if len(used) == 0 {
		t.Fatal("未识别任何表单绑定入口")
	}
	for key := range used {
		st, ok := structs[key]
		if !ok {
			t.Errorf("未找到表单绑定类型 %s", key)
			continue
		}
		if structLacksFormTag(st, custom[key]) {
			t.Errorf("%s 的表单字段缺少 form 标签", key)
		}
	}
}

// 以导入路径和声明名定位 binding.Form[T]、binding.ParseForm[T]，不按裸类型名跨模块匹配。
func boundFormTypes(f *ast.File, pkg string) []string {
	imports := map[string]string{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = path
	}
	var used []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		idx, ok := call.Fun.(*ast.IndexExpr)
		if !ok {
			return true
		}
		sel, ok := idx.X.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "Form" && sel.Sel.Name != "ParseForm") {
			return true
		}
		owner, ok := sel.X.(*ast.Ident)
		if !ok || imports[owner.Name] != "go_wp/pkg/binding" {
			return true
		}
		switch typ := idx.Index.(type) {
		case *ast.Ident:
			used = append(used, pkg+":"+typ.Name)
		case *ast.SelectorExpr:
			if alias, ok := typ.X.(*ast.Ident); ok {
				used = append(used, strings.TrimPrefix(imports[alias.Name], "go_wp/")+":"+typ.Sel.Name)
			}
		}
		return true
	})
	return used
}

func TestBoundFormTypesDistinguishProtocols(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "test.go", `package test
 import (
 bind "go_wp/pkg/binding"
 media "go_wp/internal/module/media/dto"
 nav "go_wp/internal/module/navigation/dto"
 )
 func save(){ bind.JSON[media.DeleteReq](c); bind.Form[nav.DeleteReq](c);bind.ParseForm[LocalReq](c) }`, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := boundFormTypes(f, "test")
	if !reflect.DeepEqual(got, []string{"internal/module/navigation/dto:DeleteReq", "test:LocalReq"}) {
		t.Fatalf("错误的表单绑定范围 %v", got)
	}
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

func relDir(root, path string) string {
	dir := filepath.Dir(path)
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return dir
	}
	return filepath.ToSlash(rel)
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
