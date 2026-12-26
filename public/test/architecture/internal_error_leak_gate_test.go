package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"go_wp/public/test/support"
)

// 后台 handler 直出内部错误门禁（原 scripts/check-no-internal-error-leak.sh，审计 CQ-009）。
//
// 判据：各模块 inbound/http 与平台组合根 internal/routers 的非测试 Go 文件中，
// err.Error() 被送进以下三种出口即失败：
//   ① 响应写入：`*.ErrorWithMessage(` / `*.ParamError(` / `c.String(` / `c.JSON(` 的实参里带 `.Error()`；
//   ② 重定向 / 查询串：`url.QueryEscape(...)` / `Redirect(...)` / `RedirectWith*(...)`
//      或拼出含 `?err=` 的字符串时带 `.Error()`；
//   ③ 模板数据：赋值给 `Errors` 字段 / `Errors:` 键时带 `.Error()`。
//
// 模块 service 与 handler 也检查直接将 .Error() 写入 LoadError、LoadErr、ProbeError 的赋值和字面量。
//
// 豁免按 **文件 + 形态** 记账：只放行某文件的某一种形态，条目不再命中即失败，
// 逼着清理清单（只增不减的豁免清单与没有门禁等价）。
// 扫描用 Go AST：跨行的调用、嵌套实参、任意接收方链都能按「形状」抓住，
// 注释与不含上述出口的 `.Error()`（比较 / 包装 / 日志参数）不会被误报。

// internalErrorExempt 登记允许直出 err.Error() 的既有例外（文件 + 形态记账）。
// 当前为空：最后 3 条已随 2026-09 批次删除 —— admin / navigation / inventory 货源页的批量
// 超限此前直传 shell.BulkIDs 的 err.Error()，现在 shell.BulkIDs 返回带 sentinel 的类型
// （shell.ErrBulkIDsTooMany / *shell.BulkIDsError），三个页面统一走 shell.BulkIDsFacingText。
// 更早收敛的：navigation 的 5 处与 shell.BulkIDs 原豁免批，消息统一走
// internal/module/navigation/inbound/http/navigation_err.go 的归口助手。
// 新增条目的纪律：只允许「点位移交不在当前批次范围内」的既有泄漏，必须写明理由与移交对象，
// 不允许「因为难改」。
type internalErrorExempt struct {
	File   string // 仓库相对路径，如 internal/module/admin/inbound/http/admin_err.go
	Shape  string // 形态："1" 响应写入 / "2" 重定向 query / "3" 模板数据
	Reason string // 理由与移交对象
}

var internalErrorExemptions = []internalErrorExempt{}

// internalErrorLeakFinding 是一条未豁免的直出内部错误命中（按文件 + 行聚合）。
type internalErrorLeakFinding struct {
	File    string
	Line    int
	Shapes  string // 该行命中的全部形态，升序拼接，如 "13"
	Blocked string // 未被豁免的形态，升序拼接
}

var internalErrorShapeLabels = map[string]string{
	"1": "响应写入",
	"2": "重定向/查询串",
	"3": "模板数据",
	"4": "装载错误原文",
}

func internalErrorExemptKey(file, shape string) string {
	return file + "|" + shape
}

// scanInternalErrorSource 扫描单个 Go 源文件，返回未豁免命中与命中的豁免 key。
// exempt 为 nil 表示无豁免。filename 用于豁免记账与报告（仓库相对路径）。
func scanInternalErrorSource(filename string, src []byte, exempt map[string]bool) ([]internalErrorLeakFinding, []string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, nil, err
	}

	// 行号 → 形态集合（同一行的多个 .Error() 调用合并，与脚本按行报告一致）。
	lineShapes := map[int]map[string]bool{}

	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		call, ok := node.(*ast.CallExpr)
		if ok && isErrorMethodCall(call) {
			var shapes []string
			if !strings.Contains(filepath.ToSlash(filename), "/service/") {
				shapes = internalErrorCallShapes(call, stack)
			}
			if writesRawLoadError(call, stack) {
				shapes = append(shapes, "4")
			}
			if len(shapes) > 0 {
				line := fset.Position(call.Pos()).Line
				if lineShapes[line] == nil {
					lineShapes[line] = map[string]bool{}
				}
				for _, s := range shapes {
					lineShapes[line][s] = true
				}
			}
		}
		stack = append(stack, node)
		return true
	})

	lines := make([]int, 0, len(lineShapes))
	for line := range lineShapes {
		lines = append(lines, line)
	}
	sort.Ints(lines)

	hitSet := map[string]bool{}
	var findings []internalErrorLeakFinding
	for _, line := range lines {
		var shapes, blocked []string
		for shape := range lineShapes[line] {
			shapes = append(shapes, shape)
		}
		sort.Strings(shapes)
		for _, shape := range shapes {
			key := internalErrorExemptKey(filename, shape)
			if exempt[key] {
				hitSet[key] = true
				continue
			}
			blocked = append(blocked, shape)
		}
		if len(blocked) == 0 {
			continue
		}
		findings = append(findings, internalErrorLeakFinding{
			File:    filename,
			Line:    line,
			Shapes:  strings.Join(shapes, ""),
			Blocked: strings.Join(blocked, ""),
		})
	}

	hits := make([]string, 0, len(hitSet))
	for key := range hitSet {
		hits = append(hits, key)
	}
	sort.Strings(hits)
	return findings, hits, nil
}

// staleInternalErrorExemptions 返回登记了却未命中的豁免 key（已排序）。
func staleInternalErrorExemptions(exempt map[string]bool, hit map[string]bool) []string {
	var stale []string
	for key := range exempt {
		if !hit[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	return stale
}

func isErrorMethodCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error" && len(call.Args) == 0
}

// internalErrorCallShapes 根据 errorCall 的语法祖先判定它落进哪些直出形态。
func internalErrorCallShapes(errorCall *ast.CallExpr, ancestors []ast.Node) []string {
	shapes := map[string]bool{}
	for i := len(ancestors) - 1; i >= 0; i-- {
		switch node := ancestors[i].(type) {
		case *ast.CallExpr:
			if !nodeContainsInArgs(node, errorCall) {
				continue
			}
			if isResponseWriteCall(node) {
				shapes["1"] = true
			}
			if isRedirectOrQueryEscapeCall(node) {
				shapes["2"] = true
			}
			if callArgsContainURLErrLiteral(node) {
				shapes["2"] = true
			}
		case *ast.BinaryExpr:
			if exprTreeContainsURLErrLiteral(node) {
				shapes["2"] = true
			}
		case *ast.KeyValueExpr:
			if keyExprName(node.Key) == "Errors" && nodeContainsInValue(node, errorCall) {
				shapes["3"] = true
			}
		case *ast.AssignStmt:
			if nodeContainsInRhs(node, errorCall) && lhsHasErrorsTarget(node.Lhs) {
				shapes["3"] = true
			}
		}
	}
	out := make([]string, 0, len(shapes))
	for shape := range shapes {
		out = append(out, shape)
	}
	sort.Strings(out)
	return out
}

// isResponseWriteCall 对应脚本 RESPONSE_CALL_RE：
// 任意 `x.ErrorWithMessage(` / `x.ParamError(` 与 `c.String(`。
// AST 版不限制接收方必须是单个标识符（链式接收方也拦住）。
func isResponseWriteCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "ErrorWithMessage", "ParamError":
		return true
	case "String", "JSON":
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == "c"
	}
	return false
}

// isRedirectOrQueryEscapeCall 对应脚本形态 ② 的调用名判据：
// `QueryEscape(` / `Redirect(` / `RedirectWith`。
func isRedirectOrQueryEscapeCall(call *ast.CallExpr) bool {
	name := callFuncName(call)
	if name == "" {
		return false
	}
	return name == "QueryEscape" || name == "Redirect" || strings.HasPrefix(name, "RedirectWith")
}

func callFuncName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	}
	return ""
}

func callArgsContainURLErrLiteral(call *ast.CallExpr) bool {
	for _, arg := range call.Args {
		if exprTreeContainsURLErrLiteral(arg) {
			return true
		}
	}
	return false
}

func exprTreeContainsURLErrLiteral(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if strings.Contains(lit.Value, "?err=") {
				found = true
			}
		}
		return true
	})
	return found
}

func keyExprName(key ast.Expr) string {
	switch k := key.(type) {
	case *ast.Ident:
		return k.Name
	case *ast.SelectorExpr:
		return k.Sel.Name
	case *ast.BasicLit:
		if k.Kind == token.STRING {
			if unquoted, err := strconv.Unquote(k.Value); err == nil {
				return unquoted
			}
		}
	}
	return ""
}

func lhsHasErrorsTarget(lhs []ast.Expr) bool {
	for _, target := range lhs {
		if keyExprName(target) == "Errors" {
			return true
		}
	}
	return false
}

func nodeContainsInArgs(call *ast.CallExpr, target ast.Node) bool {
	for _, arg := range call.Args {
		if nodeContains(arg, target) {
			return true
		}
	}
	return false
}

func nodeContainsInValue(kv *ast.KeyValueExpr, target ast.Node) bool {
	return nodeContains(kv.Value, target)
}

func nodeContainsInRhs(assign *ast.AssignStmt, target ast.Node) bool {
	for _, rhs := range assign.Rhs {
		if nodeContains(rhs, target) {
			return true
		}
	}
	return false
}

func nodeContains(container ast.Node, target ast.Node) bool {
	if container == nil || target == nil {
		return false
	}
	return target.Pos() >= container.Pos() && target.End() <= container.End()
}

func buildInternalErrorExemptMap(t *testing.T, entries []internalErrorExempt) map[string]bool {
	t.Helper()
	exempt := map[string]bool{}
	for _, entry := range entries {
		if entry.File == "" || entry.Reason == "" {
			t.Fatalf("豁免条目必须写明文件与理由：%+v", entry)
		}
		if _, ok := internalErrorShapeLabels[entry.Shape]; !ok {
			t.Fatalf("豁免条目形态必须是 1/2/3/4：%+v", entry)
		}
		key := internalErrorExemptKey(entry.File, entry.Shape)
		if exempt[key] {
			t.Fatalf("豁免条目重复：%s", key)
		}
		exempt[key] = true
	}
	return exempt
}

func internalErrorFindingMessage(f internalErrorLeakFinding) string {
	if strings.Contains(f.Blocked, "4") {
		return fmt.Sprintf("%s:%d 将错误原文写入页面字段，请返回错误并交共享失败出口处理", f.File, f.Line)
	}
	var labels []string
	seen := map[string]bool{}
	for _, r := range f.Blocked {
		s := string(r)
		if seen[s] {
			continue
		}
		seen[s] = true
		labels = append(labels, fmt.Sprintf("形态 %s（%s）", s, internalErrorShapeLabels[s]))
	}
	return fmt.Sprintf(
		"后台 handler 或平台路由直出了内部错误：%s:%d 命中 %s —— 改用 adminui.PageErrorBadRequest(c, scene, err)（页面）、模块归口助手（JSON，如 internal/module/admin/inbound/http/admin_err.go）或 pkg/response.ErrorAuto（JSON）；详情记日志，对外只给模块 enums 文案或固定对外文案。若确属移交范围外的存量泄漏，在 internalErrorExemptions 按「文件+形态」登记并写明理由与移交对象",
		f.File, f.Line, strings.Join(labels, "、"),
	)
}

func TestInternalErrorLeakGate(t *testing.T) {
	root := support.RepoRoot(t)
	moduleRoot := filepath.Join(root, "internal", "module")

	var targets []string
	walkErr := filepath.Walk(moduleRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(moduleRoot, path)
		if relErr != nil {
			return relErr
		}
		if strings.HasSuffix(filepath.ToSlash(rel), "/inbound/http") || strings.HasSuffix(filepath.ToSlash(rel), "/service") {
			targets = append(targets, path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("枚举后台 handler 目录失败：%v", walkErr)
	}
	routersRoot := filepath.Join(root, "internal", "routers")
	if info, statErr := os.Stat(routersRoot); statErr != nil || !info.IsDir() {
		t.Fatalf("枚举平台组合根目录失败（internal/routers）：%v", statErr)
	}
	targets = append(targets, routersRoot)
	sort.Strings(targets)
	if len(targets) == 0 {
		t.Fatalf("没有枚举到任何后台 handler 或平台组合根目录（internal/module/*/inbound/http、internal/routers）：目录结构变了？")
	}

	exempt := buildInternalErrorExemptMap(t, internalErrorExemptions)
	hit := map[string]bool{}

	for _, dir := range targets {
		dirWalkErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			relSlash := filepath.ToSlash(rel)
			findings, hits, scanErr := scanInternalErrorSource(relSlash, src, exempt)
			if scanErr != nil {
				t.Errorf("解析后台 handler 失败：%s: %v", relSlash, scanErr)
				return nil
			}
			for _, key := range hits {
				hit[key] = true
			}
			for _, finding := range findings {
				t.Error(internalErrorFindingMessage(finding))
			}
			return nil
		})
		if dirWalkErr != nil {
			t.Fatalf("扫描目录失败 %s: %v", dir, dirWalkErr)
		}
	}

	for _, key := range staleInternalErrorExemptions(exempt, hit) {
		t.Errorf("豁免清单里的 %s 已经不再命中（修好了 / 行被删了）—— 请把这条从 internalErrorExemptions 删掉，清单只增不减会掩盖回归", key)
	}
}

func TestInternalErrorLeakScannerCatchesThreeShapesAndStaleExemption(t *testing.T) {
	const leakSource = `package http

func broken(c *web.Ctx, data map[string]any, err error) {
	c.String(500, err.Error())
	response.ParamError(c, err.Error())
	c.Redirect(302, "/list?err="+url.QueryEscape(err.Error()))
	data.Errors = []string{"失败：" + err.Error()}
	_ = map[string]any{"Errors": err.Error()}
	c.JSON(503, response.Response{Code: 503, Message: err.Error()})
}
`
	findings, _, err := scanInternalErrorSource("internal/module/demo/inbound/http/leak.go", []byte(leakSource), nil)
	if err != nil {
		t.Fatalf("解析探针失败：%v", err)
	}
	want := map[int]string{4: "1", 5: "1", 6: "2", 7: "3", 8: "3", 9: "1"}
	if len(findings) != len(want) {
		t.Fatalf("命中数量应为 %d，实际 %d：%+v", len(want), len(findings), findings)
	}
	for _, finding := range findings {
		if want[finding.Line] != finding.Shapes {
			t.Errorf("第 %d 行形态应为 %q，实际 %q（blocked=%q）", finding.Line, want[finding.Line], finding.Shapes, finding.Blocked)
		}
	}

	// 合法统一错误出口、比较/包装/日志参数、注释与不含 err.Error() 的响应都不应误报。
	const cleanSource = `package http

// c.String(500, err.Error()) 只是注释里的说明
func clean(c *web.Ctx, err error) {
	adminui.PageErrorBadRequest(c, scene, err)
	response.ErrorAuto(c, err)
	logger.Error(err, "failed")
	logger.Scene("readyz").With("err", err).Warn("failed")
	c.JSON(200, response.Response{Code: 200, Message: "ok", Data: map[string]any{"status": "ready"}})
	if err.Error() == "x" {
		_ = fmt.Errorf("wrap: %w", err)
	}
	c.String(200, "ok")
}
`
	cleanFindings, _, cleanErr := scanInternalErrorSource("internal/module/demo/inbound/http/clean.go", []byte(cleanSource), nil)
	if cleanErr != nil {
		t.Fatalf("解析合法探针失败：%v", cleanErr)
	}
	if len(cleanFindings) != 0 {
		t.Errorf("合法统一错误出口被误报：%+v", cleanFindings)
	}

	// 跨行调用与链式接收方（脚本行级正则的盲区，AST 更严格）。
	const multilineSource = `package http

func brokenMultiline(c *web.Ctx, err error) {
	c.String(
		500,
		err.Error(),
	)
	svc.Response.
		ErrorWithMessage(400, err.Error())
}
`
	multiFindings, _, multiErr := scanInternalErrorSource("internal/module/demo/inbound/http/multi.go", []byte(multilineSource), nil)
	if multiErr != nil {
		t.Fatalf("解析跨行探针失败：%v", multiErr)
	}
	if len(multiFindings) != 2 {
		t.Errorf("跨行调用应命中 2 处，实际 %+v", multiFindings)
	} else {
		for _, finding := range multiFindings {
			if finding.Shapes != "1" {
				t.Errorf("跨行探针形态应为 1，实际 %q", finding.Shapes)
			}
		}
	}

	// 豁免按文件+形态记账：只放行登记的形态；未命中的条目必须报告过期。
	const mixedSource = `package http

func mixed(c *web.Ctx, data map[string]any, err error) {
	c.String(500, err.Error())
	data.Errors = []string{err.Error()}
}
`
	file := "internal/module/demo/inbound/http/mixed.go"
	exempt := map[string]bool{
		internalErrorExemptKey(file, "1"):              true,
		internalErrorExemptKey(file, "3"):              true,
		internalErrorExemptKey(file, "2"):              true, // 该文件没有形态 2，属于过期豁免
		internalErrorExemptKey("missing/gone.go", "1"): true, // 整个文件不存在，过期豁免
	}
	mixedFindings, hits, mixedErr := scanInternalErrorSource(file, []byte(mixedSource), exempt)
	if mixedErr != nil {
		t.Fatalf("解析豁免探针失败：%v", mixedErr)
	}
	if len(mixedFindings) != 0 {
		t.Errorf("已登记的形态不应再拦截，实际 %+v", mixedFindings)
	}
	hitSet := map[string]bool{}
	for _, key := range hits {
		hitSet[key] = true
	}
	stale := staleInternalErrorExemptions(exempt, hitSet)
	if len(stale) != 2 {
		t.Fatalf("应报告 2 条过期豁免，实际 %v", stale)
	}
	if !slices.Contains(stale, internalErrorExemptKey(file, "2")) ||
		!slices.Contains(stale, internalErrorExemptKey("missing/gone.go", "1")) {
		t.Errorf("过期豁免列表不符：%v", stale)
	}

	// 只豁免形态 1 时，同文件未豁免的形态 3 仍应被拦截（不能整文件放行）。
	partialExempt := map[string]bool{internalErrorExemptKey(file, "1"): true}
	partialFindings, _, partialErr := scanInternalErrorSource(file, []byte(mixedSource), partialExempt)
	if partialErr != nil {
		t.Fatalf("解析部分豁免探针失败：%v", partialErr)
	}
	if len(partialFindings) != 1 || partialFindings[0].Blocked != "3" || partialFindings[0].Shapes != "3" {
		t.Errorf("按形态记账失效：期望仅形态 3 被拦截，实际 %+v", partialFindings)
	}
}

// 只检查直接写入，按赋值位置配对，避免把另一个返回值或日志调用误判为页面错误。
func writesRawLoadError(call *ast.CallExpr, ancestors []ast.Node) bool {
	isTarget := func(expr ast.Expr) bool {
		if idx, ok := expr.(*ast.IndexExpr); ok {
			expr = idx.Index
		}
		switch keyExprName(expr) {
		case "LoadError", "LoadErr", "ProbeError":
			return true
		}
		return false
	}
	for i := len(ancestors) - 1; i >= 0; i-- {
		switch node := ancestors[i].(type) {
		case *ast.ParenExpr:
			continue
		case *ast.KeyValueExpr:
			return ast.Unparen(node.Value) == call && isTarget(node.Key)
		case *ast.AssignStmt:
			for j, rhs := range node.Rhs {
				if ast.Unparen(rhs) == call && j < len(node.Lhs) {
					return isTarget(node.Lhs[j])
				}
			}
		}
		break
	}
	return false
}

func TestInternalErrorLoadFields(t *testing.T) {
	src := []byte(`package example
func read(err error) {
	out.LoadError = err.Error()
	data["LoadErr"] = (err.Error())
	_ = Page{ProbeError: err.Error()}
	_ = map[string]string{"LoadError": err.Error()}
	out.LoadErr, out.Name = err.Error(), ""
	out.LoadErr, logLine = "", err.Error()
	logger.Warn("LoadError", err.Error())
	out.LoadErr = sanitized(err.Error())
	out.LoadErr = err
}`)
	for _, file := range []string{"internal/module/demo/service/read.go", "internal/module/demo/inbound/http/read.go"} {
		found, _, err := scanInternalErrorSource(file, src, nil)
		if err != nil || len(found) != 5 {
			t.Fatalf("%s 命中错误 %v %v", file, found, err)
		}
		for i, f := range found {
			if f.Line != i+3 || f.Blocked != "4" {
				t.Fatalf("%s 行定位错误 %+v", file, f)
			}
		}
	}
}
