package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 页面可由路由绑定模板，或在需要显式选择时返回 web.Result。
// web.Data 和 DTO 都能传递业务事实。这里仅防止旧框架的视图字面量与
// web.Ctx.HTML 直写重新进入控制器，普通 JSON、片段和内部数据构造保持独立。
const pageViewDTOAllowFile = "public/test/architecture/testdata/page-view-dto-allow.txt"

// 对每个字面量单独判定最近的出口，同一函数中的 JSON 返回不豁免页面分支。
func legacyViewLiteral(parents []ast.Node) bool {
	for i := len(parents) - 1; i >= 0; i-- {
		switch n := parents[i].(type) {
		case *ast.CallExpr:
			var name string
			switch fn := n.Fun.(type) {
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			case *ast.Ident:
				name = fn.Name
			}
			switch name {
			case "View", "BareView", "Block", "Fragment", "FragmentStatus", "HTML", "Render", "RenderPage", "RenderBare", "RenderFragment", "Assign", "AssignMap":
				return true
			case "JSON", "OK", "OKMsg", "Created", "Success", "SuccessWithMessage", "Marshal", "writeRPCResult", "writeJSON", "append":
				return false
			}
		case *ast.FuncDecl:
			// 返回集合的内部数据构造器，显式渲染由上面的分支优先识别。
			if n.Type.Results != nil && len(n.Type.Results.List) == 1 {
				switch n.Type.Results.List[0].Type.(type) {
				case *ast.MapType, *ast.ArrayType:
					return false
				}
			}
			return true
		}
	}
	return true
}

func countPageViewDTOs(file *ast.File) (legacy, html int) {
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		switch v := node.(type) {
		case *ast.CallExpr:
			// HTML(status, template, data) 与单参数的安全 HTML 类型转换分开。
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "HTML" && len(v.Args) == 3 {
				html++
			}
		case *ast.CompositeLit:
			sel, ok := v.Type.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "H" && len(v.Elts) > 0 {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "gin" && legacyViewLiteral(stack) {
					legacy++
				}
			}
		}
		stack = append(stack, node)
		return true
	})
	return legacy, html
}

// pageViewCounts 是单个文件或台账总量的页面视图计数。
type pageViewCounts struct {
	Gin  int
	HTML int
}

// pageViewLedger 是台账解析结果：逐文件额度 + 全仓 --total 上限。
type pageViewLedger struct {
	Files map[string]pageViewCounts
	Total pageViewCounts
}

// scanPageViewDTOFiles 扫描 internal/module/*/inbound/http/*.go 非测试文件，
// 按仓库相对斜杠路径汇总每个文件的页面视图与 c.HTML 计数。
func scanPageViewDTOFiles(root string) (map[string]pageViewCounts, error) {
	modulesRoot := filepath.Join(root, "internal", "module")
	counts := make(map[string]pageViewCounts)
	err := filepath.WalkDir(modulesRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if !strings.Contains(rel, "/inbound/http/") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return fmt.Errorf("读取 %s 失败：%w", rel, rerr)
		}
		file, err := parser.ParseFile(token.NewFileSet(), rel, raw, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		gin, html := countPageViewDTOs(file)
		counts[rel] = pageViewCounts{Gin: gin, HTML: html}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// parsePageViewLedgerKV 解析一行里的 gin=N / html=N 字段；缺失字段按 0，
// 非负整数以外的值、未知字段与缺少等号的字段一律报错。
func parsePageViewLedgerKV(fields []string) (pageViewCounts, error) {
	var c pageViewCounts
	for _, field := range fields {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return c, fmt.Errorf("字段格式错误（需要 gin=<n> 或 html=<n>）：%q", field)
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return c, fmt.Errorf("%s 必须是非负整数：%q", key, field)
		}
		switch key {
		case "gin":
			c.Gin = n
		case "html":
			c.HTML = n
		default:
			return c, fmt.Errorf("未知字段：%q", field)
		}
	}
	return c, nil
}

// parsePageViewDTOLedger 解析页面视图台账。空行与 # 注释跳过；
// `--total` 设定全仓总量，其余行设定逐文件额度；文件重复登记报错。
func parsePageViewDTOLedger(content string) (pageViewLedger, error) {
	ledger := pageViewLedger{Files: make(map[string]pageViewCounts)}
	for i, raw := range strings.Split(content, "\n") {
		lineNo := i + 1
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if fields[0] == "--total" {
			c, err := parsePageViewLedgerKV(fields[1:])
			if err != nil {
				return ledger, fmt.Errorf("第 %d 行：%w", lineNo, err)
			}
			ledger.Total = c
			continue
		}
		path := fields[0]
		if strings.HasPrefix(path, "--") {
			return ledger, fmt.Errorf("第 %d 行未知指令：%q", lineNo, path)
		}
		c, err := parsePageViewLedgerKV(fields[1:])
		if err != nil {
			return ledger, fmt.Errorf("第 %d 行（%s）：%w", lineNo, path, err)
		}
		if _, dup := ledger.Files[path]; dup {
			return ledger, fmt.Errorf("第 %d 行文件重复登记：%s", lineNo, path)
		}
		ledger.Files[path] = c
	}
	return ledger, nil
}

// evaluatePageViewDTOLedger 按四条判据比对扫描结果与台账，返回全部违规描述。
// 与原 shell 门禁一致：超额度/新文件/超总量时直接失败；全部未超时再检查
// 双向精确匹配（总量或逐文件低于台账也算漂移）。逐文件双向检查同时覆盖
// gin 与 html 两种计数。
func evaluatePageViewDTOLedger(counts map[string]pageViewCounts, ledger pageViewLedger) []string {
	var violations []string
	var totalGin, totalHTML int
	paths := make([]string, 0, len(counts))
	for path := range counts {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		c := counts[path]
		totalGin += c.Gin
		totalHTML += c.HTML
		if c.Gin == 0 && c.HTML == 0 {
			continue
		}
		allow, ok := ledger.Files[path]
		if !ok {
			violations = append(violations, fmt.Sprintf("新文件引入了页面视图存量：%s（gin.H=%d c.HTML=%d）", path, c.Gin, c.HTML))
			continue
		}
		if c.Gin > allow.Gin {
			violations = append(violations, fmt.Sprintf("%s：gin.H 从 %d 涨到 %d", path, allow.Gin, c.Gin))
		}
		if c.HTML > allow.HTML {
			violations = append(violations, fmt.Sprintf("%s：c.HTML 从 %d 涨到 %d", path, allow.HTML, c.HTML))
		}
	}
	if totalGin > ledger.Total.Gin {
		violations = append(violations, fmt.Sprintf("全仓 gin.H 总量 %d，台账上限 %d", totalGin, ledger.Total.Gin))
	}
	if totalHTML > ledger.Total.HTML {
		violations = append(violations, fmt.Sprintf("全仓 c.HTML 总量 %d，台账上限 %d", totalHTML, ledger.Total.HTML))
	}
	if len(violations) == 0 {
		if totalGin < ledger.Total.Gin {
			violations = append(violations, fmt.Sprintf(
				"全仓 gin.H 已清到 %d 处，台账还是 %d；请把 %s 的 --total 改成 %d",
				totalGin, ledger.Total.Gin, pageViewDTOAllowFile, totalGin))
		}
		if totalHTML < ledger.Total.HTML {
			violations = append(violations, fmt.Sprintf(
				"全仓 c.HTML 已清到 %d 处，台账还是 %d；请把 %s 的 --total 改成 %d",
				totalHTML, ledger.Total.HTML, pageViewDTOAllowFile, totalHTML))
		}
		filePaths := make([]string, 0, len(ledger.Files))
		for path := range ledger.Files {
			filePaths = append(filePaths, path)
		}
		sort.Strings(filePaths)
		for _, path := range filePaths {
			allow := ledger.Files[path]
			cur := counts[path]
			if cur.Gin < allow.Gin {
				violations = append(violations, fmt.Sprintf(
					"%s：台账写 gin=%d，实际已降到 %d —— 请同步下调该行", path, allow.Gin, cur.Gin))
			}
			if cur.HTML < allow.HTML {
				violations = append(violations, fmt.Sprintf(
					"%s：台账写 html=%d，实际已降到 %d —— 请同步下调该行", path, allow.HTML, cur.HTML))
			}
		}
	}
	return violations
}

// TestPageViewDTOGate 对当前仓库运行页面视图出口台账门禁。
func TestPageViewDTOGate(t *testing.T) {
	root := repoRoot(t)
	ledgerPath := filepath.Join(root, filepath.FromSlash(pageViewDTOAllowFile))
	raw, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatalf("读取页面视图台账失败：%v（本门禁的全部判据都在那张表里）", err)
	}
	ledger, err := parsePageViewDTOLedger(string(raw))
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", pageViewDTOAllowFile, err)
	}
	if ledger.Total != (pageViewCounts{}) || len(ledger.Files) != 0 {
		t.Fatal("已退役的视图入口不得重新登记额度")
	}
	counts, err := scanPageViewDTOFiles(root)
	if err != nil {
		t.Fatalf("扫描页面视图出口失败：%v", err)
	}
	if len(counts) == 0 {
		t.Fatal("未扫描到任何 internal/module/*/inbound/http 非测试文件（目录结构变了？）")
	}
	var total pageViewCounts
	for _, c := range counts {
		total.Gin += c.Gin
		total.HTML += c.HTML
	}
	if violations := evaluatePageViewDTOLedger(counts, ledger); len(violations) > 0 {
		t.Fatalf("页面视图出口台账未通过：\n  %s\n台账：%s\n"+
			"固定页面或片段用模板 @route、路由 .Page / .Fragment 绑定；需显式选模板时返回 c.View、c.Fragment、c.BareView 或 c.Block",
			strings.Join(violations, "\n  "), pageViewDTOAllowFile)
	}
	t.Logf("✓ 页面视图出口台账精确匹配（扫描范围：internal/module/*/inbound/http · %d 个控制器文件 · gin.H %d · c.HTML %d）",
		len(counts), total.Gin, total.HTML)
}

// TestPageViewDTOScanCases 用正反例锁住扫描器判据：移植自
// scripts/tests/test_page_view_scan.py，并补充 Go 侧的边界用例。
func TestPageViewDTOScanCases(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantGin  int
		wantHTML int
	}{
		{
			name: "路由绑定与显式选择允许 web.Data 和 DTO",
			src: `package x
 func bound(ctx *web.Ctx) (any,error){return web.Data{"Items":items},nil}
 func explicit(ctx *web.Ctx)(web.Result,error){return ctx.View("page.html",dto),nil}
 func fragment(ctx *web.Ctx)(web.Result,error){return ctx.Fragment("row.html",web.Data{"Item":row}),nil}
 `,
		}, {
			name: "重命名请求变量仍识别直写，注释和字符串不计",
			src: `package x
 func handler(ctx *web.Ctx){
  // c.HTML(200, "page.html", nil)
  _="c.HTML("
  _=template.HTML(value)
  ctx.HTML(200,"page.html",nil)
 }
 `, wantHTML: 1,
		}, {
			name: "同一函数中的数据返回不能掩盖旧视图出口",
			src: `package x
 func handler(c *web.Ctx)(web.Result,error){
  if api { return web.OK(gin.H{"ok":true}),nil }
  return c.View("page.html",gin.H{"Item":item}),nil
 }
 `, wantGin: 1,
		}, {
			name: "交给模板的 gin.H 计为页面视图",
			src: `package x
func handler() {
    pageview.Render(c, gin.H{"Title": "t"})
}
`,
			wantGin: 1,
		},
		{
			name: "JSON 出口语句里的 gin.H 不计",
			src: `package x
func handler() {
    response.Success(c, gin.H{"ok": true})
}
`,
		},
		{
			name: "空字面量与容器不计",
			src: `package x
func handler() {
    data := gin.H{}
    rows := make([]gin.H, 0)
    _ = data
    _ = rows
}
`,
		},
		{
			name: "返回 map[string]any 的内部结构构造器不计",
			src: `package x
func meta() map[string]any {
    entry := gin.H{"value": 1}
    return map[string]any{"nodeTypes": entry}
}
`,
		},
		{
			name: "返回 []gin.H 的选项构造器不计",
			src: `package x
func options() []gin.H {
    out := append(make([]gin.H, 0), gin.H{"Value": 1})
    return out
}
`,
		},
		{
			name: "容器构造器内部的 gin.H 也不计（append 形态）",
			src: `package x
func palette(raw any) []gin.H {
    list, _ := raw.([]gin.H)
    out := make([]gin.H, 0, len(list))
    for _, t := range list {
        out = append(out, gin.H{"Value": t})
    }
    return out
}
`,
		},
		{
			name: "返回 map[string]any 但内部有渲染出口时仍计入",
			src: `package x
func pageMap() map[string]any {
    pageview.Render(c, gin.H{"Title": "t"})
    return nil
}
`,
			wantGin: 1,
		},
		{
			name: "同一文件里，视图与内部构造器分别判定",
			src: `package x
func meta() map[string]any {
    return map[string]any{"a": gin.H{"k": 1}}
}
func handler() {
    pageview.Render(c, gin.H{"Title": "t"})
}
`,
			wantGin: 1,
		},
		{
			name: "web.OK 语句里的 gin.H 不计",
			src: `package x
func handler(c *web.Ctx) (web.Result, error) {
    return web.OK(gin.H{"ok": true}), nil
}
`,
		},
		{
			name: "c.View 里的 gin.H 仍计为页面视图",
			src: `package x
func handler(c *web.Ctx) (web.Result, error) {
    return c.View("admin/demo.html", gin.H{"Title": "t"}), nil
}
`,
			wantGin: 1,
		},
		{
			name: "type 别名声明本身不计，后续视图语句仍计",
			src: `package x
type pageView gin.H
func handler() {
    pageview.Render(c, gin.H{"Title": "t"})
}
`,
			wantGin: 1,
		},
		{
			name: "注释里提到的 gin.H 不计",
			src: `package x
func handler() {
    // gin.H{"ignored": true}
    pageview.Render(c, gin.H{"Title": "t"})
}
`,
			wantGin: 1,
		},
		{
			name: "跨行 JSON-RPC 载荷里的 gin.H 不计",
			src: `package x
func handler(c *web.Ctx, id int) {
    writeRPCResult(c, id,
        gin.H{"ok": true},
    )
}
`,
		},
		{
			name: "json.Marshal 语句里的 gin.H 不计",
			src: `package x
func handler() {
    raw, _ := json.Marshal(gin.H{"ok": true})
    _ = raw
}
`,
		},
		{
			name: "同一渲染语句里多个 gin.H 分别计数",
			src: `package x
func handler() {
    pageview.Render(c, gin.H{"Title": "t", "Meta": gin.H{"K": 1}})
}
`,
			wantGin: 2,
		},
		{
			name: "带空白的空字面量不计",
			src: `package x
func handler() {
    data := gin.H{ }
    _ = data
}
`,
		},
		{
			name: "返回 map[string]gin.H 的内部构造器不计",
			src: `package x
func meta() map[string]gin.H {
    return map[string]gin.H{"a": gin.H{"k": 1}}
}
`,
		},
		{
			name: "返回 map[string]interface{} 的内部构造器不计",
			src: `package x
func meta() map[string]interface{} {
    return map[string]interface{}{"a": gin.H{"k": 1}}
}
`,
		},
		{
			name: "返回内部结构但含 c.BareView 渲染出口时仍计入",
			src: `package x
func pageMap(c *web.Ctx) map[string]any {
    c.BareView("demo.html", gin.H{"Title": "t"})
    return nil
}
`,
			wantGin: 1,
		},
		{
			name: "c.HTML 直出按出现次数统计",
			src: `package x
func handler(c *web.Ctx) {
    c.HTML(200, "a.html", nil)
    c.HTML(200, "b.html", nil)
}
`,
			wantHTML: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", tc.src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			gotGin, gotHTML := countPageViewDTOs(file)
			if gotGin != tc.wantGin || gotHTML != tc.wantHTML {
				t.Fatalf("计数不符：got gin.H=%d c.HTML=%d，want gin.H=%d c.HTML=%d\n源码：\n%s",
					gotGin, gotHTML, tc.wantGin, tc.wantHTML, tc.src)
			}
		})
	}
}

// TestPageViewDTOGateCriteria 用合成数据覆盖四条台账判据的正反例。
func TestPageViewDTOGateCriteria(t *testing.T) {
	const fileA = "internal/module/a/inbound/http/a_handle.go"

	cases := []struct {
		name      string
		counts    map[string]pageViewCounts
		ledger    pageViewLedger
		wantError string
	}{
		{
			name:   "精确匹配通过",
			counts: map[string]pageViewCounts{fileA: {Gin: 1, HTML: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {Gin: 1, HTML: 1}},
				Total: pageViewCounts{Gin: 1, HTML: 1},
			},
		},
		{
			name:   "零计数与零台账通过",
			counts: map[string]pageViewCounts{fileA: {}},
			ledger: pageViewLedger{Files: map[string]pageViewCounts{}},
		},
		{
			name:   "逐文件 gin.H 超额度失败",
			counts: map[string]pageViewCounts{fileA: {Gin: 2}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {Gin: 1}},
				Total: pageViewCounts{Gin: 1},
			},
			wantError: "gin.H 从 1 涨到 2",
		},
		{
			name:   "逐文件 c.HTML 超额度失败",
			counts: map[string]pageViewCounts{fileA: {HTML: 2}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {HTML: 1}},
				Total: pageViewCounts{HTML: 1},
			},
			wantError: "c.HTML 从 1 涨到 2",
		},
		{
			name:   "未登记新文件失败",
			counts: map[string]pageViewCounts{fileA: {Gin: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{},
				Total: pageViewCounts{Gin: 1},
			},
			wantError: "新文件引入了页面视图存量",
		},
		{
			name:   "全仓 gin.H 总量超上限失败",
			counts: map[string]pageViewCounts{fileA: {Gin: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {Gin: 1}},
				Total: pageViewCounts{Gin: 0},
			},
			wantError: "全仓 gin.H 总量 1，台账上限 0",
		},
		{
			name:   "全仓 c.HTML 总量超上限失败",
			counts: map[string]pageViewCounts{fileA: {HTML: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {HTML: 1}},
				Total: pageViewCounts{HTML: 0},
			},
			wantError: "全仓 c.HTML 总量 1，台账上限 0",
		},
		{
			name:   "全仓 gin.H 低于台账失败（减了没记账）",
			counts: map[string]pageViewCounts{fileA: {}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {Gin: 2}},
				Total: pageViewCounts{Gin: 2},
			},
			wantError: "已清到 0 处，台账还是 2",
		},
		{
			name:   "全仓 c.HTML 低于台账失败（减了没记账）",
			counts: map[string]pageViewCounts{fileA: {}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {HTML: 2}},
				Total: pageViewCounts{HTML: 2},
			},
			wantError: "已清到 0 处，台账还是 2",
		},
		{
			name:   "逐文件 gin.H 低于台账失败",
			counts: map[string]pageViewCounts{fileA: {Gin: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {Gin: 2}},
				Total: pageViewCounts{Gin: 2},
			},
			wantError: "台账写 gin=2，实际已降到 1",
		},
		{
			name:   "逐文件 c.HTML 低于台账失败",
			counts: map[string]pageViewCounts{fileA: {HTML: 1}},
			ledger: pageViewLedger{
				Files: map[string]pageViewCounts{fileA: {HTML: 2}},
				Total: pageViewCounts{HTML: 2},
			},
			wantError: "台账写 html=2，实际已降到 1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations := evaluatePageViewDTOLedger(tc.counts, tc.ledger)
			if tc.wantError == "" {
				if len(violations) > 0 {
					t.Fatalf("期望通过，实际违规：%v", violations)
				}
				return
			}
			if len(violations) == 0 {
				t.Fatalf("期望失败并包含 %q，实际通过", tc.wantError)
			}
			if !strings.Contains(strings.Join(violations, "\n"), tc.wantError) {
				t.Fatalf("违规描述未包含 %q：%v", tc.wantError, violations)
			}
		})
	}
}

// TestParsePageViewDTOLedger 用正反例覆盖台账解析规则。
func TestParsePageViewDTOLedger(t *testing.T) {
	t.Run("正例：注释空行、逐文件额度与总量", func(t *testing.T) {
		content := "# 头注释\n\n" +
			"internal/module/a/inbound/http/a_handle.go gin=2 html=1\r\n" +
			"--total gin=5 html=3\n"
		ledger, err := parsePageViewDTOLedger(content)
		if err != nil {
			t.Fatalf("合法台账解析失败：%v", err)
		}
		const fileA = "internal/module/a/inbound/http/a_handle.go"
		if got := ledger.Files[fileA]; got.Gin != 2 || got.HTML != 1 {
			t.Fatalf("逐文件额度不对：%+v", got)
		}
		if ledger.Total.Gin != 5 || ledger.Total.HTML != 3 {
			t.Fatalf("总量不对：%+v", ledger.Total)
		}
	})

	t.Run("正例：缺失字段按零、无文件条目合法", func(t *testing.T) {
		ledger, err := parsePageViewDTOLedger("--total gin=0 html=0\nfoo.go html=2\n")
		if err != nil {
			t.Fatalf("合法台账解析失败：%v", err)
		}
		if got := ledger.Files["foo.go"]; got.Gin != 0 || got.HTML != 2 {
			t.Fatalf("逐文件额度不对：%+v", got)
		}
		if ledger.Total.Gin != 0 || ledger.Total.HTML != 0 {
			t.Fatalf("总量不对：%+v", ledger.Total)
		}
	})

	negative := []struct {
		name    string
		content string
		want    string
	}{
		{name: "gin 非数字", content: "foo.go gin=abc html=0\n", want: "非负整数"},
		{name: "html 负数", content: "foo.go gin=0 html=-1\n", want: "非负整数"},
		{name: "html 空值", content: "foo.go gin=0 html=\n", want: "非负整数"},
		{name: "缺少等号", content: "foo.go gin html=0\n", want: "字段格式错误"},
		{name: "未知字段", content: "foo.go gin=1 unknown=2\n", want: "未知字段"},
		{name: "总量非数字", content: "--total gin=x html=0\n", want: "非负整数"},
		{name: "未知指令", content: "--budget gin=1 html=0\n", want: "未知指令"},
		{name: "文件重复登记", content: "foo.go gin=1 html=0\nfoo.go gin=2 html=0\n", want: "重复登记"},
	}
	for _, tc := range negative {
		t.Run("反例："+tc.name, func(t *testing.T) {
			if _, err := parsePageViewDTOLedger(tc.content); err == nil {
				t.Fatalf("期望解析失败，实际通过：%q", tc.content)
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误信息未包含 %q：%v", tc.want, err)
			}
		})
	}
}
