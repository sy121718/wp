package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// service 层数据访问边界门禁（审计 CQ-025）——原 scripts/check-service-db-boundary.sh 的 Go/AST 等价实现。
//
// 判据（命中即失败，对 internal/module 下所有 service 目录生效，无模块豁免）：
//  ①b service 在事务/裸句柄上直接拼查询：
//      · 句柄名 = 固定白名单（tx/txn/trx/session/dbtx/dbx/db/t）
//        **加上动态收集**：同一函数内 `<var> :=| = …DB(ctx)` 取到的局部变量名；
//      · 入口为裸查询全族（serviceDBBoundaryEntryOps，对应原脚本 ENTRY）；
//      · `.WithContext(...)` 视为透明的一层。
//  ②  任何模块的 service 直接 import 其它模块的 model / service 包。
//
// 判据 ①b 的豁免清单在 public/test/architecture/testdata/service-db-boundary-allow.txt：
// 每条必须写明理由（键与理由之间一个 TAB），**条目不再命中即失败**（只增不减等于没有门禁）。
//
// 与 public/test/architecture/service_db_type_boundary_test.go 互补：后者按 *gorm.DB 类型识别
// 句柄（覆盖 model 新增的任何返回句柄出口），本测试保留原脚本的启发式判据 ①b、② 与豁免清单语义。

// serviceDBBoundaryFixedHandles 是原脚本的固定句柄名白名单。
// t 是 inventory_change.go 事务回调参数名；testing.T 没有下方 ENTRY 全族方法，误报概率极低。
var serviceDBBoundaryFixedHandles = map[string]bool{
	"tx": true, "txn": true, "trx": true, "session": true,
	"dbtx": true, "dbx": true, "db": true, "t": true,
}

// serviceDBBoundaryEntryOps 是原脚本 ENTRY 的裸查询全族入口。
var serviceDBBoundaryEntryOps = map[string]bool{
	"Model": true, "Where": true, "Create": true, "Delete": true,
	"Update": true, "Updates": true, "Exec": true, "Raw": true,
	"First": true, "Find": true, "Count": true, "Table": true,
	"Clauses": true, "Save": true, "Scan": true, "Pluck": true,
	"Take": true, "Last": true, "Joins": true, "Select": true,
	"Order": true, "Limit": true, "Offset": true, "Group": true,
	"Having": true, "Distinct": true, "Not": true, "Or": true,
}

// serviceDBBoundaryCrossImportRe 匹配 service 跨模块 import 的 model / service 包。
var serviceDBBoundaryCrossImportRe = regexp.MustCompile(`^go_wp/internal/module/(.+)/(model|service)$`)

// serviceDBBoundaryHit 记录一条 ①b 命中：Key 为「仓库相对路径#函数名」（豁免键），Detail 为定位与源码行。
type serviceDBBoundaryHit struct {
	Key    string
	Detail string
}

// serviceDBBoundaryServiceFiles 列出 internal/module 下位于 service 目录（含嵌套子目录）的非测试 Go 文件。
func serviceDBBoundaryServiceFiles(moduleDir string) ([]string, error) {
	if st, err := os.Stat(moduleDir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("找不到目标目录：%s", moduleDir)
	}
	var files []string
	err := filepath.WalkDir(moduleDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, relErr := filepath.Rel(moduleDir, path)
		if relErr != nil {
			return relErr
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for _, seg := range parts[:len(parts)-1] {
			if seg == "service" {
				files = append(files, path)
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// serviceDBBoundaryExprContainsDBContextCall 判定表达式里是否含 `….XxxDB(ctx)` 调用，
// 对应原脚本 handle_assign 的 `\.[A-Za-z0-9_]*DB\s*\(\s*ctx\s*\)`。
func serviceDBBoundaryExprContainsDBContextCall(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		ce, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok || !strings.HasSuffix(sel.Sel.Name, "DB") {
			return true
		}
		if len(ce.Args) != 1 || ce.Ellipsis.IsValid() {
			return true
		}
		id, ok := ce.Args[0].(*ast.Ident)
		if !ok || id.Name != "ctx" {
			return true
		}
		found = true
		return false
	})
	return found
}

// serviceDBBoundaryReceiverIsHandle 判定方法调用的接收者表达式是否为句柄：
// 直接句柄标识符，或 `句柄.WithContext(...)`（透明的一层）。
func serviceDBBoundaryReceiverIsHandle(recv ast.Expr, handles map[string]bool) bool {
	switch e := recv.(type) {
	case *ast.Ident:
		return handles[e.Name]
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "WithContext" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && handles[id.Name]
	}
	return false
}

// scanServiceDBBoundaryBareQueries 对单个源文件执行判据 ①b。
// rel 为仓库相对路径（斜杠分隔），用于命中键与定位描述。
func scanServiceDBBoundaryBareQueries(rel, src string) ([]serviceDBBoundaryHit, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(src, "\n")
	lineText := func(line int) string {
		if line < 1 || line > len(lines) {
			return ""
		}
		return strings.TrimSpace(lines[line-1])
	}

	var hits []serviceDBBoundaryHit
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		// 动态句柄收集：同一函数（含其内嵌套函数字面量）内 `<var> :=| = …DB(ctx)`。
		local := map[string]bool{}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || (as.Tok != token.DEFINE && as.Tok != token.ASSIGN) || len(as.Lhs) != 1 {
				return true
			}
			id, ok := as.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			for _, rhs := range as.Rhs {
				if serviceDBBoundaryExprContainsDBContextCall(rhs) {
					local[id.Name] = true
					break
				}
			}
			return true
		})
		handles := make(map[string]bool, len(serviceDBBoundaryFixedHandles)+len(local))
		for name := range serviceDBBoundaryFixedHandles {
			handles[name] = true
		}
		for name := range local {
			handles[name] = true
		}

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			ce, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := ce.Fun.(*ast.SelectorExpr)
			if !ok || !serviceDBBoundaryEntryOps[sel.Sel.Name] {
				return true
			}
			if !serviceDBBoundaryReceiverIsHandle(sel.X, handles) {
				return true
			}
			line := fset.Position(ce.Pos()).Line
			hits = append(hits, serviceDBBoundaryHit{
				Key:    rel + "#" + fd.Name.Name,
				Detail: fmt.Sprintf("%s:%d: %s", rel, line, lineText(line)),
			})
			return true
		})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Detail < hits[j].Detail })
	return hits, nil
}

// serviceDBBoundaryOwner 从仓库相对路径（如 internal/module/<owner>/…/service/x.go）提取 <owner>。
func serviceDBBoundaryOwner(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	moduleIdx := -1
	for i, p := range parts {
		if p == "module" {
			moduleIdx = i
			break
		}
	}
	if moduleIdx < 0 {
		return ""
	}
	rest := parts[moduleIdx+1:]
	for j, p := range rest {
		if p == "service" {
			return strings.Join(rest[:j], "/")
		}
	}
	return ""
}

// scanServiceDBBoundaryCrossImports 对单个源文件执行判据 ②（go/ast 解析 import）。
func scanServiceDBBoundaryCrossImports(rel, src string) ([]string, error) {
	owner := serviceDBBoundaryOwner(rel)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var hits []string
	for _, spec := range file.Imports {
		pkgPath, uerr := strconv.Unquote(spec.Path.Value)
		if uerr != nil {
			return nil, uerr
		}
		m := serviceDBBoundaryCrossImportRe.FindStringSubmatch(pkgPath)
		if m == nil {
			continue
		}
		other := m[1]
		// 仅相同模块内的 service/model 引用放行；嵌套 owner 按原脚本前后缀规则处理。
		if other == owner || strings.HasPrefix(other, owner+"/") || strings.HasPrefix(owner, other+"/") {
			continue
		}
		hits = append(hits, rel+" -> "+strconv.Quote(pkgPath))
	}
	return hits, nil
}

// parseServiceDBBoundaryAllow 解析豁免清单：忽略空行与 # 注释，键与理由之间必须是一个 TAB。
func parseServiceDBBoundaryAllow(content string) (map[string]string, error) {
	allow := map[string]string{}
	for i, raw := range strings.Split(content, "\n") {
		lineNo := i + 1
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !strings.Contains(line, "\t") {
			return nil, fmt.Errorf("豁免清单第 %d 行格式不对（键与理由之间必须是一个 TAB）：%s", lineNo, line)
		}
		key, reason, _ := strings.Cut(line, "\t")
		key = strings.TrimSpace(key)
		reason = strings.TrimSpace(reason)
		if key == "" || reason == "" {
			return nil, fmt.Errorf("豁免清单第 %d 行的键或理由为空：%s", lineNo, line)
		}
		allow[key] = reason
	}
	return allow, nil
}

// evaluateServiceDBBoundary 按原脚本口径对命中与豁免做账：
// 命中键在豁免表里则放行并记为已命中；未豁免的命中进 problems；
// 豁免表里未被任何命中触达的键进 stale（条目过期必须删除）。
func evaluateServiceDBBoundary(hits []serviceDBBoundaryHit, allow map[string]string) (problems, stale []string) {
	seen := map[string]bool{}
	for _, h := range hits {
		if _, ok := allow[h.Key]; ok {
			seen[h.Key] = true
			continue
		}
		problems = append(problems, h.Detail)
	}
	for key := range allow {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(problems)
	sort.Strings(stale)
	return problems, stale
}

// TestServiceDBBoundaryGateNoBareHandleQuery：全部 service 不得在事务/裸句柄上直接拼 gorm 查询（判据 ①b）。
func TestServiceDBBoundaryGateNoBareHandleQuery(t *testing.T) {
	root := repoRoot(t)
	moduleDir := filepath.Join(root, "internal", "module")
	files, err := serviceDBBoundaryServiceFiles(moduleDir)
	if err != nil {
		t.Fatalf("扫描 service 文件失败：%v", err)
	}
	allowPath := filepath.Join(root, "public", "test", "architecture", "testdata", "service-db-boundary-allow.txt")
	rawAllow, err := os.ReadFile(allowPath)
	if err != nil {
		t.Fatalf("读取豁免清单失败：%v", err)
	}
	allow, err := parseServiceDBBoundaryAllow(string(rawAllow))
	if err != nil {
		t.Fatalf("%v", err)
	}

	var hits []serviceDBBoundaryHit
	for _, path := range files {
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("读取 %s 失败：%v", path, rerr)
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			t.Fatalf("计算相对路径失败：%v", rerr)
		}
		rel = filepath.ToSlash(rel)
		fileHits, serr := scanServiceDBBoundaryBareQueries(rel, string(src))
		if serr != nil {
			t.Fatalf("解析 %s 失败：%v", rel, serr)
		}
		hits = append(hits, fileHits...)
	}

	problems, stale := evaluateServiceDBBoundary(hits, allow)
	for _, p := range problems {
		t.Errorf("service 在事务/裸句柄上直接拼 gorm 查询：%s\n"+
			"  事务回调里的句柄不是 model 的具名方法：给 model 加方法（要落在同一事务里就加 …Tx 变体，句柄由 service 透传），不要在 service 里拼 .Model()/.Where()（AGENTS.md「model 层定位」）。\n"+
			"  确属暂缓的，写进 public/test/architecture/testdata/service-db-boundary-allow.txt 并写明理由。", p)
	}
	for _, s := range stale {
		t.Errorf("豁免清单里的条目已不再命中（已改成具名方法 / 被改名 / 被删）：%s\n"+
			"  请从 public/test/architecture/testdata/service-db-boundary-allow.txt 删掉 —— 清单只增不减会掩盖回归。", s)
	}
}

// TestServiceDBBoundaryGateNoCrossModuleModelServiceImport：service 不得 import 其它模块的 model/service（判据 ②）。
func TestServiceDBBoundaryGateNoCrossModuleModelServiceImport(t *testing.T) {
	root := repoRoot(t)
	moduleDir := filepath.Join(root, "internal", "module")
	files, err := serviceDBBoundaryServiceFiles(moduleDir)
	if err != nil {
		t.Fatalf("扫描 service 文件失败：%v", err)
	}
	seen := map[string]bool{}
	for _, path := range files {
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("读取 %s 失败：%v", path, rerr)
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			t.Fatalf("计算相对路径失败：%v", rerr)
		}
		rel = filepath.ToSlash(rel)
		hits, serr := scanServiceDBBoundaryCrossImports(rel, string(src))
		if serr != nil {
			t.Fatalf("解析 %s 失败：%v", rel, serr)
		}
		for _, h := range hits {
			seen[h] = true
		}
	}
	hits := make([]string, 0, len(seen))
	for h := range seen {
		hits = append(hits, h)
	}
	sort.Strings(hits)
	for _, h := range hits {
		t.Errorf("service 直接 import 了其它模块的 model / service：%s\n"+
			"  跨模块只能用对方 contract 与不可变 dto（internal/module/CLAUDE.md「表隔离约定」）。\n"+
			"  对方的能力不够用就给对方 contract 加方法，不要伸进它的仓储层。", h)
	}
}

// TestServiceDBBoundaryGateBareHandleProbe 用探针源码验证判据 ①b 的正反例。
func TestServiceDBBoundaryGateBareHandleProbe(t *testing.T) {
	t.Run("固定句柄名白名单", func(t *testing.T) {
		src := `package probe

func fixed(ctx context.Context, tx, txn, trx, session, dbtx, dbx, db, t *gorm.DB) {
	tx.Where("a = ?", 1)
	txn.Create(&X{})
	trx.Exec("update x")
	session.Model(&X{})
	dbtx.Delete(&X{}, 1)
	dbx.Update("a", 1)
	db.Raw("select 1")
	t.WithContext(ctx).Find(&x)
}
`
		hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 8 {
			t.Fatalf("固定句柄名应命中 8 处，实际 %d：%v", len(hits), hits)
		}
		for _, h := range hits {
			if h.Key != "internal/module/demo/service/probe.go#fixed" {
				t.Errorf("命中键不对：%q", h.Key)
			}
		}
	})

	t.Run("ENTRY全族与WithContext透明层", func(t *testing.T) {
		for op := range serviceDBBoundaryEntryOps {
			src := fmt.Sprintf("package probe\n\nfunc f(ctx context.Context, tx *gorm.DB) {\n\ttx.%s()\n}\n", op)
			hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
			if err != nil {
				t.Fatalf("%s 探针解析失败：%v", op, err)
			}
			if len(hits) != 1 {
				t.Errorf("ENTRY 入口 %s 未命中或命中数量异常：%v", op, hits)
			}
		}
		src := `package probe

func f(ctx context.Context, tx *gorm.DB) {
	tx.WithContext(ctx).Where("a = ?", 1)
	tx.WithContext(context.WithValue(ctx, k, v)).Model(&X{})
}
`
		hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 2 {
			t.Fatalf("WithContext 透明层应命中 2 处，实际 %d：%v", len(hits), hits)
		}
	})

	t.Run("动态收集局部DB句柄", func(t *testing.T) {
		src := `package probe

func (s *Service) viaLocal(ctx context.Context) error {
	q := s.model.ReceiptDB(ctx)
	q.Where("id = ?", 1)
	var r *gorm.DB
	r = x.RouteDB(ctx)
	r.Create(&X{})
	return nil
}
`
		hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 2 {
			t.Fatalf("动态句柄应命中 2 处（q.Where / r.Create），实际 %d：%v", len(hits), hits)
		}
		for _, h := range hits {
			if h.Key != "internal/module/demo/service/probe.go#viaLocal" {
				t.Errorf("命中键不对：%q", h.Key)
			}
		}
	})

	t.Run("动态句柄仅限所在函数", func(t *testing.T) {
		src := `package probe

func a(ctx context.Context) {
	q := s.model.ReceiptDB(ctx)
	_ = q
}

func b() {
	q.Where("x")
}
`
		hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 0 {
			t.Fatalf("别的函数里的同名变量不应被当作句柄：%v", hits)
		}
	})

	t.Run("合法model方法与无关选择器不误报", func(t *testing.T) {
		src := `package probe

func honest(ctx context.Context, tx *gorm.DB) error {
	if err := s.model.ActivateRouteTx(ctx, tx, 1); err != nil {
		return err
	}
	_ = s.model.MarkReceiptStateTx(ctx, tx, 2)
	other.tx.Where("field selector")
	tax.Where("not a handle")
	return s.repo.List(ctx)
}
`
		hits, err := scanServiceDBBoundaryBareQueries("internal/module/demo/service/probe.go", src)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 0 {
			t.Fatalf("合法调用不应误报：%v", hits)
		}
	})
}

// TestServiceDBBoundaryGateCrossImportProbe 用探针源码验证判据 ② 的正反例。
func TestServiceDBBoundaryGateCrossImportProbe(t *testing.T) {
	src := `package service

import (
	"context"
	"go_wp/internal/module/foo/model"
	"go_wp/internal/module/foo/contract"
	barModel "go_wp/internal/module/bar/model"
	"go_wp/internal/module/bar/service"
	"go_wp/internal/module/baz/service/sub"
)
`
	hits, err := scanServiceDBBoundaryCrossImports("internal/module/foo/service/probe.go", src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		`internal/module/foo/service/probe.go -> "go_wp/internal/module/bar/model"`:   true,
		`internal/module/foo/service/probe.go -> "go_wp/internal/module/bar/service"`: true,
	}
	if len(hits) != len(want) {
		t.Fatalf("跨模块 import 命中数量应为 %d，实际 %d：%v", len(want), len(hits), hits)
	}
	for _, h := range hits {
		if !want[h] {
			t.Errorf("意外命中：%s", h)
		}
	}

	// 嵌套 owner 规则与脚本一致：owner/other 互为前缀关系放行，其余跨模块命中。
	nested := `package service

import (
	"go_wp/internal/module/foo/model"
	"go_wp/internal/module/foo/sub/service"
	"go_wp/internal/module/other/model"
)
`
	hits, err = scanServiceDBBoundaryCrossImports("internal/module/foo/sub/service/probe.go", nested)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0] != `internal/module/foo/sub/service/probe.go -> "go_wp/internal/module/other/model"` {
		t.Fatalf("嵌套 owner 放行规则异常：%v", hits)
	}
}

// TestServiceDBBoundaryGateAllowListProbe 验证豁免清单解析、命中豁免与过期条目失败语义。
func TestServiceDBBoundaryGateAllowListProbe(t *testing.T) {
	t.Run("解析格式校验", func(t *testing.T) {
		content := "# 注释\n\ninternal/module/demo/service/a.go#fn\treason with space\n"
		allow, err := parseServiceDBBoundaryAllow(content)
		if err != nil {
			t.Fatal(err)
		}
		if len(allow) != 1 || allow["internal/module/demo/service/a.go#fn"] != "reason with space" {
			t.Fatalf("解析结果异常：%v", allow)
		}
		if _, err := parseServiceDBBoundaryAllow("internal/module/demo/service/a.go#fn no-tab"); err == nil {
			t.Error("缺少 TAB 应报错")
		}
		if _, err := parseServiceDBBoundaryAllow("internal/module/demo/service/a.go#fn\t"); err == nil {
			t.Error("空理由应报错")
		}
		if _, err := parseServiceDBBoundaryAllow("\t理由"); err == nil {
			t.Error("空键应报错")
		}
	})

	t.Run("豁免命中与过期条目失败", func(t *testing.T) {
		hits := []serviceDBBoundaryHit{
			{Key: "a.go#allowed", Detail: "a.go:1: tx.Where(1)"},
			{Key: "a.go#allowed", Detail: "a.go:2: tx.Create(2)"},
			{Key: "b.go#bad", Detail: "b.go:3: tx.Exec(3)"},
		}
		allow := map[string]string{
			"a.go#allowed": "确认不是违规",
			"c.go#stale":   "已改成具名方法",
		}
		problems, stale := evaluateServiceDBBoundary(hits, allow)
		if len(problems) != 1 || problems[0] != "b.go:3: tx.Exec(3)" {
			t.Fatalf("未豁免命中应只含 b.go:3，实际 %v", problems)
		}
		if len(stale) != 1 || stale[0] != "c.go#stale" {
			t.Fatalf("过期豁免条目应失败并列出 c.go#stale，实际 %v", stale)
		}
	})

	t.Run("命中全部被豁免则无问题且无过期", func(t *testing.T) {
		hits := []serviceDBBoundaryHit{{Key: "a.go#allowed", Detail: "a.go:1: tx.Where(1)"}}
		allow := map[string]string{"a.go#allowed": "确认不是违规"}
		problems, stale := evaluateServiceDBBoundary(hits, allow)
		if len(problems) != 0 || len(stale) != 0 {
			t.Fatalf("豁免命中后不应报错：problems=%v stale=%v", problems, stale)
		}
	})
}
