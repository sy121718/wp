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

func TestOpenAPIControllersUseSharedDispatch(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "internal/module/*/inbound/http/*.go"))
	if err != nil || len(files) == 0 {
		t.Fatal("未找到控制器", err)
	}
	set := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, pos := range openAPIExitViolations(file) {
			t.Errorf("%s OpenAPI 端点应按统一入口绑定、转交结果和错误，由共享出口生成信封", set.Position(pos))
		}
	}
}

func openAPIExitViolations(file *ast.File) []token.Pos {
	imports := map[string]string{}
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = path
	}
	var hits []token.Pos
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		openAPI := false
		if fn.Recv != nil {
			recv := fn.Recv.List[0].Type
			if star, ok := recv.(*ast.StarExpr); ok {
				recv = star.X
			}
			if id, ok := recv.(*ast.Ident); ok {
				openAPI = strings.HasSuffix(id.Name, "OpenAPIHandle")
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			switch imports[id.Name] {
			case "go_wp/pkg/response":
				switch sel.Sel.Name {
				case "OpenAPIBindError", "OpenAPIError", "OpenAPIInvalidParams", "OpenAPIErrorAuto", "OpenAPIFailure":
					hits = append(hits, sel.Pos())
				default:
					if openAPI && strings.HasPrefix(sel.Sel.Name, "Success") {
						hits = append(hits, sel.Pos())
					}
				}
			case "go_wp/pkg/binding":
				if sel.Sel.Name == "ParseQuery" || sel.Sel.Name == "ParseForm" || sel.Sel.Name == "ParseJSON" {
					hits = append(hits, sel.Pos())
				}
			}
			return true
		})
	}
	return hits
}

func TestOpenAPIExitGateExamples(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{"r.OpenAPIBindError(c,e); r.Success(c,v)", 2},
		{"q,e:=b.ParseJSON[Req](c); return q,e", 1},
		{"return b.JSON[Req](c)", 0},
		{"return h.svc.Get(c.Context(),q)", 0},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "case.go", `package http; import r "go_wp/pkg/response";import b "go_wp/pkg/binding";func(h *sampleOpenAPIHandle) Run(c *web.Ctx)(any,error){`+tc.body+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(openAPIExitViolations(file)); got != tc.want {
			t.Errorf("%s 命中 %d，期望 %d", tc.body, got, tc.want)
		}
	}
}

func TestBindingRetiresRawEntrances(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "pkg/binding/*.go"))
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				switch fn.Name.Name {
				case "ParseJSON", "ParseForm", "ParseQuery":
					t.Errorf("%s 禁止恢复 %s，原始原因可从绑定错误链获取", path, fn.Name.Name)
				}
			}
		}
	}
}
