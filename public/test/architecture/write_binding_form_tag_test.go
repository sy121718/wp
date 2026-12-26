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
					if d.Recv != nil {
						switch d.Name.Name {
						case "BindForm", "BindQuery":
							t.Errorf("%s 仍在使用请求解码钩子，使用显式字段声明或 HTTP 输入适配", path)
						case "ToReq", "ServiceReq":
							if strings.HasSuffix(pkg, "/dto") {
								t.Errorf("%s 不应在 DTO.%s 内组装业务请求，请由服务处理规则和字段归并", path, d.Name.Name)
							}
						}
					}
					if strings.HasSuffix(pkg, "/dto") && d.Body != nil && uncheckedDecimal(d.Body) {
						t.Errorf("%s:%d 使用手写十进制累积，改用有位宽校验的标准转换", path, fset.Position(d.Pos()).Line)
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
		if structLacksFormTag(st) {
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

func structLacksFormTag(st *ast.StructType) bool {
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

		return true
	}
	return false
}

func relDir(root, path string) string {
	dir := filepath.Dir(path)
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return dir
	}
	return filepath.ToSlash(rel)
}

// 检查形如 n = n*10 + int(r-'0') 的累积写法，普通单位换算不受影响。
func uncheckedDecimal(body *ast.BlockStmt) bool {
	for assignment := range ast.Preorder(body) {
		stmt, ok := assignment.(*ast.AssignStmt)
		if !ok || len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
			continue
		}
		target, ok := stmt.Lhs[0].(*ast.Ident)
		if !ok {
			continue
		}
		sum, ok := ast.Unparen(stmt.Rhs[0]).(*ast.BinaryExpr)
		if !ok || sum.Op != token.ADD {
			continue
		}
		for _, side := range []ast.Expr{sum.X, sum.Y} {
			mul, ok := ast.Unparen(side).(*ast.BinaryExpr)
			if !ok || mul.Op != token.MUL {
				continue
			}
			if (isIdent(mul.X, target.Name) && isTen(mul.Y)) || (isIdent(mul.Y, target.Name) && isTen(mul.X)) {
				return true
			}
		}
	}
	return false
}

func isIdent(expr ast.Expr, name string) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && id.Name == name
}

func isTen(expr ast.Expr) bool {
	lit, ok := ast.Unparen(expr).(*ast.BasicLit)
	return ok && lit.Value == "10"
}

func TestUncheckedDecimalDetectsHandwrittenParsers(t *testing.T) {
	for src, want := range map[string]bool{
		"n = n*10 + int(r-'0')":               true,
		"n = uint64(digit) + (10 * n)":        true,
		"total = price*10 + fee":              false,
		"n = n + 10":                          false,
		"n, err = strconv.ParseUint(s,10,63)": false,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package dto; func parse(){"+src+"}", parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := uncheckedDecimal(file.Decls[0].(*ast.FuncDecl).Body); got != want {
			t.Errorf("%s 判定为 %v，期望 %v", src, got, want)
		}
	}
}
