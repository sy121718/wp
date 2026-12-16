package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// 页面 GET 的视图出口形状门禁（原 scripts/check-page-view-dto.sh +
// scripts/page-view-scan.py 的 Go 测试版）。
//
// 目标形态（product / masterdata 已走完）：
//
//	路由：adminui.PageSlot(<模板名>)      —— 模板名与渲染实现在装配点声明
//	handler：pageview.Render(c, view)     —— 控制器不持模板名、不 import 渲染层
//	视图：dto 里的强类型结构体             —— 字段名就是模板契约
//
// ## 为什么是文件级台账而不是全局总量
//
// 第一版只守两个全局数字（gin.H 总数、c.HTML 总数）。它能挡住“整体变多”，但挡不住
// 最要紧的一类漂移：A 文件少写 5 处、B 文件多写 5 处 —— 总量不变，而新代码已经
// 搬到不该去的地方。总量是收敛节奏的度量，文件级是“不要往新文件里搬”的守卫。
//
// 台账格式（public/test/architecture/testdata/page-view-dto-allow.txt）：
//
//	<文件相对路径> gin=<n> html=<n>     —— 该文件当前容许的 gin.H / c.HTML 数量
//	--total gin=<n> html=<n>            —— 全仓总量上限（收敛节奏的度量）
//
// 判据（四条，全过才绿）：
//  1. 每个文件的 gin.H / c.HTML 不得超过台账里它自己的数（往已知文件里加也拦）；
//  2. 不在台账里的文件出现 gin.H / c.HTML → 红灯（新文件不许引入）；
//  3. 全仓总量不得超过 --total（整体只能往下走）；
//  4. 双向精确匹配：低于台账（总量或逐文件）也失败，减了必须同步记账。
//
// 判据只认「页面 GET 的出口」：gin.H 用在片段出口与 JSON 响应里不算违规
// （那里的键不是模板契约），所以扫描范围限定在 inbound/http 的控制器文件。
const pageViewDTOAllowFile = "public/test/architecture/testdata/page-view-dto-allow.txt"

var (
	// pageViewJSONEgressRe 是 JSON 出口与 type 别名声明：整条语句出现即不计 gin.H。
	pageViewJSONEgressRe = regexp.MustCompile(
		`response\.Success|response\.Error|response\.OK|SuccessWithMessage` +
			`|web\.OK\(|web\.OKMsg\(|web\.Created\(` +
			`|\.JSON\(|writeRPCResult|writeJSON|json\.Marshal` +
			`|^type [A-Za-z]+ gin\.H`,
	)
	// pageViewContainerRe 是容器类型与空字面量，按语句内前缀判断。
	pageViewContainerRe = regexp.MustCompile(`(\[\]|map\[string\])gin\.H|gin\.H\{\}`)
	// pageViewRenderExitRe 是渲染出口：出现时不能再按内部结构构造器豁免函数体。
	pageViewRenderExitRe = regexp.MustCompile(
		`pageview\.Render|adminui\.RenderPage|adminui\.RenderBare|view\.Render\(` +
			`|c\.View\(|c\.ViewStatus\(|c\.Fragment\(|c\.FragmentStatus\(|c\.BareView\(|c\.Block\(`,
	)
	// pageViewNonViewReturnRe 是返回内部结构（map / []gin.H）的函数签名。
	pageViewNonViewReturnRe = regexp.MustCompile(
		`^func\b[^{]*\b(map\[string\](any|interface\{\})|\[\]gin\.H|map\[string\]gin\.H)\s*\{`,
	)
	pageViewTopLevelDeclRe  = regexp.MustCompile(`^(func|type|var|const)\b`)
	pageViewGinLiteralRe    = regexp.MustCompile(`gin\.H\{`)
	pageViewEmptyGinLiteral = regexp.MustCompile(`^gin\.H\{\s*\}`)
	pageViewAppendArgEndRe  = regexp.MustCompile(`append\([^)]*,\s*$`)
)

// stripPageViewLineComment 去掉一行里的 `//` 行尾注释（与扫描脚本的 `//.*$` 同口径）。
func stripPageViewLineComment(line string) string {
	if i := strings.Index(line, "//"); i >= 0 {
		return line[:i]
	}
	return line
}

// pageViewStatements 按括号深度切语句。
//
// 两条边界：
//   - 括号深度归零（一条完整的表达式 / 调用结束）；
//   - 顶格开始的 func / type / var / const（Go 的顶层声明）。
//
// 第二条是必须的：函数体内“深度先归零、紧跟一串无括号的语句”如果只按深度切，
// 会把整个函数黏成一条语句 —— 于是函数体里任意一处 gin.H 都会被整条语句上的
// JSON 出口顺带豁免（或顺带计入）。
func pageViewStatements(src string) []string {
	var out, cur []string
	depth := 0
	for _, line := range strings.Split(src, "\n") {
		code := stripPageViewLineComment(line)
		startsToplevel := pageViewTopLevelDeclRe.MatchString(line)
		if startsToplevel && depth == 0 && len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur = nil
		}
		cur = append(cur, line)
		depth += strings.Count(code, "(") + strings.Count(code, "{") + strings.Count(code, "[")
		depth -= strings.Count(code, ")") + strings.Count(code, "}") + strings.Count(code, "]")
		if depth <= 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur = nil
			depth = 0
		}
	}
	if len(cur) > 0 {
		out = append(out, strings.Join(cur, "\n"))
	}
	return out
}

// pageViewRunePrefix 返回 s 在字节位置 end 之前最多 maxRunes 个字符的前缀。
// Python 切片按字符计窗口；这里按 rune 回退保持等价，避免中文把窗口截短。
func pageViewRunePrefix(s string, end, maxRunes int) string {
	if end > len(s) {
		end = len(s)
	}
	start := end
	count := 0
	for start > 0 && count < maxRunes {
		_, size := utf8.DecodeLastRuneInString(s[:start])
		start -= size
		count++
	}
	return s[start:end]
}

// countPageViewDTOs 在源码字符串上跑一遍判据，返回 (gin.H 页面视图数, c.HTML 数)。
//
// 一条 gin.H 算页面视图，当且仅当它所在的那条语句最终交给模板。不计入的四类：
//   - JSON 出口语句里的 gin.H（不是模板契约）；
//   - 空字面量 gin.H{}（没有键，不可能是视图）；
//   - []gin.H / map[string]gin.H（容器类型与 append）；
//   - 内部结构构造器：函数签名返回 map[string]any / []gin.H / map[string]gin.H 时，
//     函数体里攒的 gin.H 是中间产物；但语句里出现渲染出口时不豁免。
//
// 注释里提到的 gin.H 不是代码，先剔掉注释行再数；c.HTML 按原文出现次数计。
func countPageViewDTOs(src string) (int, int) {
	gin := 0
	for _, st := range pageViewStatements(src) {
		if pageViewJSONEgressRe.MatchString(st) {
			continue
		}
		if pageViewNonViewReturnRe.MatchString(strings.TrimSpace(st)) && !pageViewRenderExitRe.MatchString(st) {
			continue
		}
		// 注释里提到的 gin.H（技术说明）不是代码：先把注释行剔掉再数。
		lines := strings.Split(st, "\n")
		for i, line := range lines {
			lines[i] = stripPageViewLineComment(line)
		}
		codeOnly := strings.Join(lines, "\n")
		for _, loc := range pageViewGinLiteralRe.FindAllStringIndex(codeOnly, -1) {
			start := loc[0]
			// 前缀要在整条语句里往前看，不能只看当前位置（`[]gin.H {` 的 `{` 是函数体）。
			prefix := pageViewRunePrefix(codeOnly, start, 24)
			if pageViewContainerRe.MatchString(prefix) || pageViewAppendArgEndRe.MatchString(prefix) {
				continue
			}
			// 赋值形式的空字面量（`data := gin.H{}` / `data = gin.H{}`）是临时容器，不是拼好的视图。
			if pageViewEmptyGinLiteral.MatchString(codeOnly[start:]) {
				continue
			}
			gin++
		}
	}
	return gin, strings.Count(src, "c.HTML(")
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
		gin, html := countPageViewDTOs(string(raw))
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
			"新页面请用 dto 强类型视图 + adminui.PageSlot + pageview.Render（照 product / masterdata）",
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
func handler(c *Ctx, id int) {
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
func pageMap(c *Ctx) map[string]any {
    c.BareView("demo.html", gin.H{"Title": "t"})
    return nil
}
`,
			wantGin: 1,
		},
		{
			name: "c.HTML 直出按出现次数统计",
			src: `package x
func handler(c *Ctx) {
    c.HTML(200, "a.html", nil)
    c.HTML(200, "b.html", nil)
}
`,
			wantHTML: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotGin, gotHTML := countPageViewDTOs(tc.src)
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
