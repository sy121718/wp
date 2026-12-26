package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 枚举状态与调用方直接比对，允许同一错误在不同授权或校验场景显式覆盖状态。
func TestErrorDispatchUsesDeclaredFacts(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal/module")
	fset := token.NewFileSet()
	declared := map[string]string{}
	enums, err := filepath.Glob(filepath.Join(root, "*/enums/*.go"))
	if err != nil || len(enums) == 0 {
		t.Fatalf("查找枚举：%v", err)
	}
	common, err := filepath.Glob(filepath.Join(repoRoot(t), "pkg/enums/*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(enums, common...) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		collectEnumStatuses(file, declared)
	}
	if len(declared) == 0 {
		t.Fatal("未读取到状态声明")
	}
	err = filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		src := string(body)
		if !strings.Contains(src, ".Error(") && !strings.Contains(src, "WithStatus") && !strings.Contains(src, "response.MsgText") && !strings.Contains(src, "response.ArgsText") {
			return nil
		}
		file, err := parser.ParseFile(fset, name, body, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, pos := range errorDispatchViolations(file, declared) {
			t.Errorf("%s 请用错误身份、声明的状态或共享请求取词入口", fset.Position(pos))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func errorSymbol(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return errorSymbol(v.X) + "." + v.Sel.Name
	case *ast.BasicLit:
		return v.Value
	}
	return ""
}

// 只采集能直接确认的枚举声明，忽略运行期表达式。
func collectEnumStatuses(file *ast.File, declared map[string]string) {
	add := func(key, status ast.Expr) {
		s := errorSymbol(status)
		if strings.HasPrefix(s, "http.Status") {
			declared[file.Name.Name+"."+errorSymbol(key)] = s
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.FuncDecl:
			// 无参工厂也可以直接声明固定状态。带实参的入口仍按枚举键判定。
			if v.Recv != nil || v.Type.Params.NumFields() != 0 || v.Body == nil || len(v.Body.List) != 1 {
				return true
			}
			ret, ok := v.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			if call, ok := ret.Results[0].(*ast.CallExpr); ok && errorSymbol(call.Fun) == "facing.WithStatus" && len(call.Args) == 2 {
				add(v.Name, call.Args[1])
			}
		case *ast.KeyValueExpr:
			add(v.Key, v.Value)
		case *ast.CaseClause:
			if len(v.Body) != 1 {
				return true
			}
			if assign, ok := v.Body[0].(*ast.AssignStmt); ok && len(assign.Rhs) == 1 {
				for _, key := range v.List {
					add(key, assign.Rhs[0])
				}
				return true
			}
			ret, ok := v.Body[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			status := ret.Results[0]
			if call, ok := status.(*ast.CallExpr); ok && errorSymbol(call.Fun) == "facing.WithStatus" && len(call.Args) == 2 {
				status = call.Args[1]
			}
			for _, key := range v.List {
				add(key, status)
			}
		}
		return true
	})
}

func errorDispatchViolations(file *ast.File, declared map[string]string) []token.Pos {
	var out []token.Pos
	errorText := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		return ok && strings.HasSuffix(errorSymbol(call.Fun), ".Error") && len(call.Args) == 0
	}
	ast.Inspect(file, func(n ast.Node) bool {
		bad := false
		switch v := n.(type) {
		case *ast.BinaryExpr:
			bad = (v.Op == token.EQL || v.Op == token.NEQ) && errorSymbol(v.X) != "nil" && errorSymbol(v.Y) != "nil" && (errorText(v.X) || errorText(v.Y))
		case *ast.SwitchStmt:
			bad = errorText(v.Tag)
		case *ast.CallExpr:
			if len(v.Args) != 2 {
				return true
			}
			switch errorSymbol(v.Fun) {
			case "strings.Contains", "strings.EqualFold":
				bad = errorText(v.Args[0]) && strings.Contains(errorSymbol(v.Args[1]), "Err")
			case "facing.WithStatus":
				ctor, ok := v.Args[0].(*ast.CallExpr)
				if !ok {
					return true
				}
				name := errorSymbol(ctor.Fun)
				switch len(ctor.Args) {
				case 0:
				case 1:
					if name != "facing.New" && !strings.HasSuffix(name, ".Err") {
						return true
					}
					name = errorSymbol(ctor.Args[0])
				default:
					return true
				}
				want := declared[strings.Replace(name, "pkgenums.", "enums.", 1)]
				bad = want != "" && want == errorSymbol(v.Args[1])
			}
		case *ast.FuncLit:
			if len(v.Body.List) != 1 {
				return true
			}
			ret, ok := v.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			call, ok := ret.Results[0].(*ast.CallExpr)
			if ok {
				name := errorSymbol(call.Fun)
				bad = name == "response.MsgText" || name == "response.ArgsText"
			}
		}
		if bad {
			out = append(out, n.Pos())
		}
		return true
	})
	return out
}

func TestErrorDispatchGateDistinguishesOverrides(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "probe.go", `package probe
 func write(){
  if err.Error()==domainenums.Missing{}
  if rows.Error()!=nil{}
  switch err.Error(){}
  if strings.Contains(err.Error(),domainenums.ErrMissing){}
  facing.WithStatus(domainenums.Err(domainenums.Missing),http.StatusNotFound)
  facing.WithStatus(facing.New(domainenums.Missing),http.StatusForbidden)
  _=func(key, fallback string) string{return response.ArgsText(c,key,fallback,nil)}
 }`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(errorDispatchViolations(f, map[string]string{"domainenums.Missing": "http.StatusNotFound"})); got != 5 {
		t.Fatalf("应命中 5 处，实际 %d", got)
	}
}

func TestErrorDispatchNoArgFactory(t *testing.T) {
	fset := token.NewFileSet()
	decl, err := parser.ParseFile(fset, "enums.go", `package domainenums
 func BadRequest() error {return facing.WithStatus(facing.New(Invalid),http.StatusBadRequest)}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	collectEnumStatuses(decl, statuses)
	for status, want := range map[string]int{"http.StatusBadRequest": 1, "http.StatusNotFound": 0} {
		f, err := parser.ParseFile(fset, "probe.go", "package probe; func write(){facing.WithStatus(domainenums.BadRequest(),"+status+")}", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(errorDispatchViolations(f, statuses)); got != want {
			t.Errorf("%s 命中 %d 处，期望 %d", status, got, want)
		}
	}
}
