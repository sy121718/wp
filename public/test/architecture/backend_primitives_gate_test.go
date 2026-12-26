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

// rawTxAllowlist 仅登记确实无法改用 database.WithTx 的存量例外：
// - 需传自定义 *sql.TxOptions 的事务
// - 事务内按工程循环切换 rls.ScopeTx 的跨工程批量聚合
// - 本轮并行未提交文件（禁止触碰）
var rawTxAllowlist = map[string]string{
	"internal/module/admin/model/rule_model.go":               "需传 *sql.TxOptions",
	"internal/module/ai/model/ai_session_model.go":            "需传 *sql.TxOptions",
	"internal/module/build/model/build_model.go":              "跨工程循环切换 rls.ScopeTx",
	"internal/module/order/model/coupon_model.go":             "跨工程循环切换 rls.ScopeTx",
	"internal/module/presentation/model/presentation_model.go": "跨工程循环切换 rls.ScopeTx",
	"internal/module/presentation/model/site_form_model.go":   "跨工程循环切换 rls.ScopeTx",
	"internal/module/product/model/product_ref_batch_model.go": "跨工程循环切换 rls.ScopeTx",
	"internal/module/product/model/product_ref_scan_model.go":  "跨工程循环切换 rls.ScopeTx",
	"internal/module/product/model/product_related_scope_model.go": "跨工程循环切换 rls.ScopeTx",
	"internal/module/ai/service/ai_pending_action.go":         "并行未提交文件",
	"internal/module/page/model/page_model.go":                "并行未提交文件",
	"internal/module/skill/service/skill_service.go":          "并行未提交文件",
}

func scanRawGormTransaction(fset *token.FileSet, file *ast.File) []primitiveGateHit {
	var hits []primitiveGateHit
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Transaction" {
			return true
		}
		if isCallToMethod(sel.X, "WithContext") {
			hits = append(hits, primitiveGateHit{
				line: fset.Position(call.Pos()).Line,
				msg:  "禁止绕过 database.WithTx 直接调用 WithContext(...).Transaction(...)",
			})
		}
		return true
	})
	return hits
}

func TestNoRawModelOrServiceTransaction(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	walkNonTestGo(t, filepath.Join(root, "internal/module"), func(rel string, fset *token.FileSet, file *ast.File) {
		if !strings.Contains(rel, "/model/") && !strings.Contains(rel, "/service/") {
			return
		}
		hits := scanRawGormTransaction(fset, file)
		if len(hits) == 0 {
			return
		}
		seen[rel] = true
		if _, ok := rawTxAllowlist[rel]; ok {
			return
		}
		for _, h := range hits {
			t.Errorf("%s:%d：%s", rel, h.line, h.msg)
		}
	})
	for rel := range rawTxAllowlist {
		if !seen[rel] {
			t.Errorf("rawTxAllowlist 中的 %s 已不再直调 WithContext(...).Transaction，请删除该豁免", rel)
		}
	}
}

func scanServiceUTCDateParse(fset *token.FileSet, file *ast.File) []primitiveGateHit {
	timeAlias := ""
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, "`\"") != "time" {
			continue
		}
		if imp.Name != nil {
			timeAlias = imp.Name.Name
		} else {
			timeAlias = "time"
		}
	}
	if timeAlias == "" {
		return nil
	}
	isDateOnlyLayout := func(e ast.Expr) bool {
		if isStringLit(e, "2006-01-02") {
			return true
		}
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "DateOnly" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == timeAlias
	}
	isUTCLoc := func(e ast.Expr) bool {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "UTC" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == timeAlias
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
		if !ok || id.Name != timeAlias || len(call.Args) == 0 {
			return true
		}
		switch sel.Sel.Name {
		case "Parse":
			if len(call.Args) >= 2 && isDateOnlyLayout(call.Args[0]) {
				hits = append(hits, primitiveGateHit{
					line: fset.Position(call.Pos()).Line,
					msg:  "禁止 service 手工 time.Parse(\"2006-01-02\"/time.DateOnly, ...)，请复用 utils.ParseDateOnlyUTC / utils.ParseDateRangeUTC",
				})
			}
		case "ParseInLocation":
			if len(call.Args) >= 3 && isDateOnlyLayout(call.Args[0]) && isUTCLoc(call.Args[2]) {
				hits = append(hits, primitiveGateHit{
					line: fset.Position(call.Pos()).Line,
					msg:  "禁止 service 手工 time.ParseInLocation(\"2006-01-02\"/time.DateOnly, ..., time.UTC)，请复用 utils.ParseDateOnlyUTC / utils.ParseDateRangeUTC",
				})
			}
		}
		return true
	})
	return hits
}

func TestNoServiceManualUTCDateParse(t *testing.T) {
	root := repoRoot(t)
	walkNonTestGo(t, filepath.Join(root, "internal/module"), func(rel string, fset *token.FileSet, file *ast.File) {
		if !strings.Contains(rel, "/service/") {
			return
		}
		for _, h := range scanServiceUTCDateParse(fset, file) {
			t.Errorf("%s:%d：%s", rel, h.line, h.msg)
		}
	})
}

func TestBackendPrimitivesGateProbes(t *testing.T) {
	fset := token.NewFileSet()
	srcDate := `package p; import ("time"; "go_wp/pkg/utils"); func f(s string) {
		_, _ = time.Parse("2006-01-02", s)
		_, _ = time.Parse(time.DateOnly, s)
		_, _ = time.ParseInLocation(time.DateOnly, s, time.UTC)
		_, _ = time.ParseInLocation(time.DateOnly, s, time.Local)
		_, _ = utils.ParseDateOnlyUTC(s)
	}`
	f0, err := parser.ParseFile(fset, "d.go", srcDate, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scanServiceUTCDateParse(fset, f0)); got != 3 {
		t.Fatalf("scanServiceUTCDateParse 应命中 3 次，实际 %d", got)
	}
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
