package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

type primitiveGateHit struct {
	line int
	msg  string
}

func importAliases(file *ast.File, suffix string) map[string]bool {
	out := map[string]bool{}
	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, "`\"")
		if path != suffix && !strings.HasSuffix(path, suffix) {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != "_" && name != "." {
			out[name] = true
		}
	}
	return out
}

func isEnumErrSelector(expr ast.Expr, enumAliases map[string]bool) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && enumAliases[id.Name] && strings.HasPrefix(sel.Sel.Name, "Err")
}

func isBcryptMinCost(expr ast.Expr, bcryptAliases map[string]bool) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && bcryptAliases[id.Name] && sel.Sel.Name == "MinCost"
}

func firstEnumErrInAdd(expr ast.Expr, enumAliases map[string]bool) bool {
	if isEnumErrSelector(expr, enumAliases) {
		return true
	}
	bin, ok := expr.(*ast.BinaryExpr)
	return ok && bin.Op == token.ADD && firstEnumErrInAdd(bin.X, enumAliases)
}

func scanDirectBcrypt(fset *token.FileSet, file *ast.File) []primitiveGateHit {
	bcryptAliases := importAliases(file, "golang.org/x/crypto/bcrypt")
	if len(bcryptAliases) == 0 {
		return nil
	}
	var hits []primitiveGateHit
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || !bcryptAliases[id.Name] {
			return true
		}
		switch sel.Sel.Name {
		case "CompareHashAndPassword":
			hits = append(hits, primitiveGateHit{
				line: fset.Position(call.Pos()).Line,
				msg:  "禁止直接调用 bcrypt.CompareHashAndPassword，请改用 pkg/crypto.ComparePasswordContext",
			})
		case "GenerateFromPassword":
			if len(call.Args) >= 2 && !isBcryptMinCost(call.Args[1], bcryptAliases) {
				hits = append(hits, primitiveGateHit{
					line: fset.Position(call.Pos()).Line,
					msg:  "高成本口令哈希必须走 pkg/crypto.HashPasswordContext（显式 bcrypt.MinCost 例外）",
				})
			}
		}
		return true
	})
	return hits
}

func scanServiceConcatEnumErr(fset *token.FileSet, file *ast.File) []primitiveGateHit {
	fmtAliases := importAliases(file, "fmt")
	errAliases := importAliases(file, "errors")
	enumAliases := importAliases(file, "/enums")
	if len(enumAliases) == 0 {
		return nil
	}
	var hits []primitiveGateHit
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkgID, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if fmtAliases[pkgID.Name] && sel.Sel.Name == "Errorf" {
			if len(call.Args) == 1 && isEnumErrSelector(call.Args[0], enumAliases) {
				hits = append(hits, primitiveGateHit{
					line: fset.Position(call.Pos()).Line,
					msg:  "禁止 fmt.Errorf(enums.Err*)，请直接返回 enums.Err(...)",
				})
			} else if len(call.Args) >= 2 && isEnumErrSelector(call.Args[1], enumAliases) {
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.HasPrefix(strings.Trim(lit.Value, "`\""), "%s") {
					hits = append(hits, primitiveGateHit{
						line: fset.Position(call.Pos()).Line,
						msg:  "禁止 fmt.Errorf(\"%s...\", enums.Err*) 丢失错误事实与状态码，请改用 fmt.Errorf(\"%w...\", enums.Err(...), ...)",
					})
				}
			}
		}
		if errAliases[pkgID.Name] && sel.Sel.Name == "New" && firstEnumErrInAdd(call.Args[0], enumAliases) {
			hits = append(hits, primitiveGateHit{
				line: fset.Position(call.Pos()).Line,
				msg:  "禁止 errors.New(enums.Err* + ...) 丢失错误事实与状态码，请改用 fmt.Errorf(\"%w...\", enums.Err(...), ...)",
			})
		}
		return true
	})
	return hits
}

func scanModelManualLikeAndArray(fset *token.FileSet, file *ast.File) []primitiveGateHit {
	strAliases := importAliases(file, "strings")
	var hits []primitiveGateHit
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(strAliases) > 0 {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewReplacer" {
				if id, ok := sel.X.(*ast.Ident); ok && strAliases[id.Name] {
					var hasPct, hasUnderscore bool
					for _, arg := range call.Args {
						if isStringLit(arg, "%") {
							hasPct = true
						}
						if isStringLit(arg, "_") {
							hasUnderscore = true
						}
					}
					if hasPct && hasUnderscore {
						hits = append(hits, primitiveGateHit{
							line: fset.Position(call.Pos()).Line,
							msg:  "禁止手写 LIKE 通配符转义，请复用 pkg/database.EscapeLikePattern",
						})
					}
				}
			}
		}
		if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == "textArrayParam" {
			hits = append(hits, primitiveGateHit{
				line: fset.Position(ts.Pos()).Line,
				msg:  "禁止重复定义 textArrayParam，请复用 pkg/database.TextArray",
			})
		}
		if fd, ok := n.(*ast.FuncDecl); ok && fd.Name.Name == "encodePGTextArray" {
			hits = append(hits, primitiveGateHit{
				line: fset.Position(fd.Pos()).Line,
				msg:  "禁止重复定义 encodePGTextArray，请复用 pkg/database.EncodeTextArray",
			})
		}
		return true
	})
	return hits
}

func walkNonTestGo(t *testing.T, dir string, fn func(rel string, fset *token.FileSet, file *ast.File)) {
	t.Helper()
	root := repoRoot(t)
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", path, perr)
		}
		rel, _ := filepath.Rel(root, path)
		fn(filepath.ToSlash(rel), fset, file)
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", dir, err)
	}
}

func TestBackendPrimitivesGate(t *testing.T) {
	root := repoRoot(t)
	walkNonTestGo(t, filepath.Join(root, "internal"), func(rel string, fset *token.FileSet, file *ast.File) {
		for _, h := range scanDirectBcrypt(fset, file) {
			t.Errorf("%s:%d：%s", rel, h.line, h.msg)
		}
		if strings.Contains(rel, "/service/") {
			for _, h := range scanServiceConcatEnumErr(fset, file) {
				t.Errorf("%s:%d：%s", rel, h.line, h.msg)
			}
		}
		if strings.Contains(rel, "/model/") {
			for _, h := range scanModelManualLikeAndArray(fset, file) {
				t.Errorf("%s:%d：%s", rel, h.line, h.msg)
			}
		}
	})
}

func TestBackendPrimitivesGateProbes(t *testing.T) {
	fset := token.NewFileSet()
	srcBcrypt := `package p; import bc "golang.org/x/crypto/bcrypt"; func f() {
		_, _ = bc.GenerateFromPassword([]byte("x"), bc.DefaultCost)
		_ = bc.CompareHashAndPassword(nil, nil)
		_, _ = bc.GenerateFromPassword([]byte("x"), bc.MinCost)
	}`
	f1, err := parser.ParseFile(fset, "b.go", srcBcrypt, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scanDirectBcrypt(fset, f1)); got != 2 {
		t.Fatalf("scanDirectBcrypt 应命中 2 次，实际 %d", got)
	}

	srcErr := `package p; import ("errors"; "fmt"; me "go_wp/internal/module/x/enums"); func f() {
		_ = fmt.Errorf("%s: bad", me.ErrFoo)
		_ = fmt.Errorf(me.ErrFoo)
		_ = errors.New(me.ErrFoo + "|1m")
		_ = fmt.Errorf("%w: bad", me.Err(me.ErrFoo))
	}`
	f2, err := parser.ParseFile(fset, "e.go", srcErr, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scanServiceConcatEnumErr(fset, f2)); got != 3 {
		t.Fatalf("scanServiceConcatEnumErr 应命中 3 次，实际 %d", got)
	}

	srcModel := `package m; import s "strings"; func f() { _ = s.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_") }; type textArrayParam []string; func encodePGTextArray() {}`
	f3, err := parser.ParseFile(fset, "m.go", srcModel, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scanModelManualLikeAndArray(fset, f3)); got != 3 {
		t.Fatalf("scanModelManualLikeAndArray 应命中 3 次，实际 %d", got)
	}
}
