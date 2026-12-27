package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 控制器不得写 i18n 词条 key 字面量：后台是 Go 渲染、词条真源在 sys_i18n 表里，
// key 的归属是各模块的 enums（展示标签形状为 XxxLabel(value) (key, fallback)）。
// 控制器里直接写字面量没有编译期保护，改名/删词条时静默失配，且与 seed 对账面
// 多出一层手工同步。控制器只负责校验请求、编排业务层、把结果返回给用户。
//
// 判据：internal/module/<模块>/inbound/http/*.go（非 _test.go）里 i18n 词条 key
// 字面量（形如 "<命名空间>.<子域>.<...>"）的出现次数，按模块聚合为 "lit:<模块>"。
//   - 超过基线 → 违规；低于基线 → 通过并提示可下调基线（只减不增）；
//   - 计数归零的基线行未删 → 僵尸基线违规；
//   - 未登记模块出现字面量 → 违规；
//   - 终局零容忍：基线表为空时所有模块都算未登记，任何字面量都判违规。
//
// 统计口径与原脚本一致：计数单位是出现次数，跳过整行注释，行尾注释照计；
// 路由命名声明 `.Name("admin.<mod>.<action>")` 不是词条，剥离后不计。
// 名字空间来自 public/schema/tables/sys_i18n.sql 里 item_key 的首段；新增命名空间时
// 同步本表，否则新命名空间的字面量会从判据里漏掉（假绿）。
const controllerI18nAllowFile = "public/test/architecture/testdata/controller-i18n-literals-allow.txt"

var controllerI18nNamespaces = []string{
	"admin", "site", "workbench", "user", "mail", "order", "ai", "shell", "cart",
	"webhook", "membership", "product", "comment", "page", "inventory", "navigation",
	"project", "content", "block", "plugin", "media", "masterdata", "analytics",
	"contenttemplate", "publication", "presentation", "sysconfig", "datarule", "i18n",
	"security",
}

var (
	controllerI18nNamespacePattern = strings.Join(controllerI18nNamespaces, "|")
	// 用于 AST 字符串字面量解析后的完整值匹配。
	controllerI18nKeyValuePattern = regexp.MustCompile(
		`^(?:` + controllerI18nNamespacePattern + `)\.[a-z][a-z0-9_]*\.[a-zA-Z0-9_.]+$`,
	)
	// 用于行尾注释原文（仍带双引号）的出现次数匹配。
	controllerI18nKeyQuotedPattern = regexp.MustCompile(
		`"(?:` + controllerI18nNamespacePattern + `)\.[a-z][a-z0-9_]*\.[a-zA-Z0-9_.]+"`,
	)
	// 路由名与词条 key 同形（三段点分），但它是 pkg/web 的反查标识，不是 sys_i18n 词条。
	controllerI18nRouteNamePattern = regexp.MustCompile(`\.Name\("(?:[^"\\]|\\.)*"\)`)
)

type controllerI18nAllowEntry struct {
	Key      string
	Baseline int
	Mode     string
	Reason   string
	Line     int
}

type controllerI18nViolation struct {
	Key      string
	Baseline int
	Current  int
	Mode     string
	Reason   string
	Line     int
}

type controllerI18nStaleEntry struct {
	Key      string
	Baseline int
	Line     int
	Reason   string
}

type controllerI18nImprovedEntry struct {
	Key      string
	Baseline int
	Current  int
	Mode     string
}

type controllerI18nUnregisteredEntry struct {
	Key     string
	Current int
}

type controllerI18nCompareResult struct {
	Violations   []controllerI18nViolation
	Stale        []controllerI18nStaleEntry
	Improved     []controllerI18nImprovedEntry
	Unregistered []controllerI18nUnregisteredEntry
}

func (r controllerI18nCompareResult) failed() bool {
	return len(r.Violations) > 0 || len(r.Stale) > 0 || len(r.Unregistered) > 0
}

// countControllerI18nLiteralsInFile 用 go/parser 解析单个控制器文件并统计词条字面量。
// AST 天然跳过注释；为保持与原脚本等价，额外把「行尾注释」里的词条字面量计回。
func countControllerI18nLiteralsInFile(path string) (int, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return 0, fmt.Errorf("解析 %s 失败：%w", path, err)
	}

	// 先标记路由命名声明里的字符串字面量，避免误记为词条。
	routeNameLits := map[*ast.BasicLit]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel == nil || sel.Sel.Name != "Name" {
			return true
		}
		for _, arg := range call.Args {
			if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				routeNameLits[lit] = true
			}
		}
		return true
	})

	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || routeNameLits[lit] {
			return true
		}
		value, uerr := strconv.Unquote(lit.Value)
		if uerr != nil {
			return true
		}
		if controllerI18nKeyValuePattern.MatchString(value) {
			count++
		}
		return true
	})

	lines := strings.Split(string(src), "\n")
	for _, group := range file.Comments {
		for _, comment := range group.List {
			pos := fset.Position(comment.Pos())
			if pos.Line < 1 || pos.Line > len(lines) {
				continue
			}
			line := lines[pos.Line-1]
			col := pos.Column - 1
			if col < 0 || col > len(line) {
				continue
			}
			// 整行注释跳过；只有注释前同一行已有代码时按行尾注释计入。
			if strings.TrimSpace(line[:col]) == "" {
				continue
			}
			stripped := controllerI18nRouteNamePattern.ReplaceAllString(comment.Text, `.Name("")`)
			count += len(controllerI18nKeyQuotedPattern.FindAllString(stripped, -1))
		}
	}
	return count, nil
}

// scanControllerI18nLiterals 扫描全仓模块的 inbound/http 控制器目录，按模块聚合出现次数。
func scanControllerI18nLiterals(root string) (map[string]int, error) {
	modulesDir := filepath.Join(root, "internal", "module")
	info, err := os.Stat(modulesDir)
	if err != nil {
		return nil, fmt.Errorf("找不到 internal/module 目录：%w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("internal/module 不是目录")
	}
	modules, err := os.ReadDir(modulesDir)
	if err != nil {
		return nil, fmt.Errorf("读取 internal/module 失败：%w", err)
	}
	counts := map[string]int{}
	for _, mod := range modules {
		if !mod.IsDir() {
			continue
		}
		httpDir := filepath.Join(modulesDir, mod.Name(), "inbound", "http")
		httpInfo, statErr := os.Stat(httpDir)
		if statErr != nil || !httpInfo.IsDir() {
			continue
		}
		files, readErr := os.ReadDir(httpDir)
		if readErr != nil {
			return nil, fmt.Errorf("读取 %s 失败：%w", httpDir, readErr)
		}
		n := 0
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			c, cerr := countControllerI18nLiteralsInFile(filepath.Join(httpDir, name))
			if cerr != nil {
				return nil, cerr
			}
			n += c
		}
		if n > 0 {
			counts["lit:"+mod.Name()] = n
		}
	}
	return counts, nil
}

// parseControllerI18nAllow 解析基线文件：4 个 TAB 分隔字段 key/count/mode/reason。
func parseControllerI18nAllow(path, content string) ([]controllerI18nAllowEntry, error) {
	entries := make([]controllerI18nAllowEntry, 0)
	seen := map[string]int{}
	for idx, raw := range strings.Split(content, "\n") {
		lineno := idx + 1
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 4 {
			return nil, fmt.Errorf("基线条目格式错误（需要 4 个 TAB 分隔字段：key/count/mode/reason）：%s:%d", path, lineno)
		}
		key, cnt, mode, reason := parts[0], parts[1], parts[2], parts[3]
		if mode != "down" && mode != "keep" {
			return nil, fmt.Errorf("基线条目 mode 非法（只认 down/keep）：%s:%d %s", path, lineno, mode)
		}
		if strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("基线条目缺理由（没有理由的基线等于把判据藏起来）：%s:%d", path, lineno)
		}
		if !controllerI18nAllDigits(cnt) {
			return nil, fmt.Errorf("基线条目 count 不是数字：%s:%d %s", path, lineno, cnt)
		}
		num, aerr := strconv.Atoi(cnt)
		if aerr != nil {
			return nil, fmt.Errorf("基线条目 count 不是数字：%s:%d %s", path, lineno, cnt)
		}
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("基线文件里 key 重复：%s:%d %s（首次出现在 %d 行）", path, lineno, key, prev)
		}
		seen[key] = lineno
		entries = append(entries, controllerI18nAllowEntry{
			Key:      key,
			Baseline: num,
			Mode:     mode,
			Reason:   reason,
			Line:     lineno,
		})
	}
	return entries, nil
}

func controllerI18nAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func loadControllerI18nAllow(path string) ([]controllerI18nAllowEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("找不到基线文件：%s：%w", path, err)
	}
	return parseControllerI18nAllow(path, string(raw))
}

// compareControllerI18nCounts 按基线规则比对实测计数，返回违规、僵尸、可下调与未登记四类结果。
func compareControllerI18nCounts(entries []controllerI18nAllowEntry, counts map[string]int) controllerI18nCompareResult {
	var res controllerI18nCompareResult
	registered := map[string]bool{}
	for _, entry := range entries {
		registered[entry.Key] = true
		cur := counts[entry.Key]
		switch {
		case cur == 0:
			res.Stale = append(res.Stale, controllerI18nStaleEntry{
				Key: entry.Key, Baseline: entry.Baseline, Line: entry.Line, Reason: entry.Reason,
			})
		case cur > entry.Baseline:
			res.Violations = append(res.Violations, controllerI18nViolation{
				Key: entry.Key, Baseline: entry.Baseline, Current: cur,
				Mode: entry.Mode, Reason: entry.Reason, Line: entry.Line,
			})
		case cur < entry.Baseline:
			res.Improved = append(res.Improved, controllerI18nImprovedEntry{
				Key: entry.Key, Baseline: entry.Baseline, Current: cur, Mode: entry.Mode,
			})
		}
	}
	unregisteredKeys := make([]string, 0)
	for key, v := range counts {
		if v > 0 && !registered[key] {
			unregisteredKeys = append(unregisteredKeys, key)
		}
	}
	sort.Strings(unregisteredKeys)
	for _, key := range unregisteredKeys {
		res.Unregistered = append(res.Unregistered, controllerI18nUnregisteredEntry{
			Key: key, Current: counts[key],
		})
	}
	return res
}

// TestControllerI18nLiteralsGate 对当前仓库运行控制器词条 key 字面量门禁。
func TestControllerI18nLiteralsGate(t *testing.T) {
	root := repoRoot(t)
	allowPath := filepath.Join(root, filepath.FromSlash(controllerI18nAllowFile))
	entries, err := loadControllerI18nAllow(allowPath)
	if err != nil {
		t.Fatalf("%v", err)
	}
	counts, err := scanControllerI18nLiterals(root)
	if err != nil {
		t.Fatalf("扫描控制器词条字面量失败：%v", err)
	}
	res := compareControllerI18nCounts(entries, counts)
	if res.failed() {
		var b strings.Builder
		if len(res.Violations) > 0 {
			fmt.Fprintf(&b, "✗ 超过基线的模块（控制器里的词条 key 一律来自模块 enums；要放宽基线必须在\n")
			fmt.Fprintf(&b, "  %s 里改数字并写明理由，让它在 diff 里可见）：\n", controllerI18nAllowFile)
			for _, v := range res.Violations {
				fmt.Fprintf(&b, "    %-24s 基线 %4d → 现在 %4d（%+d，mode=%s）  %s:%d\n",
					v.Key, v.Baseline, v.Current, v.Current-v.Baseline, v.Mode, controllerI18nAllowFile, v.Line)
				fmt.Fprintf(&b, "      理由字段：%s\n", v.Reason)
			}
			fmt.Fprintf(&b, "  修的方向：把 key 提成 internal/module/<模块>/enums/ 的常量，控制器只引用常量。\n")
		}
		if len(res.Stale) > 0 {
			fmt.Fprintf(&b, "✗ 僵尸基线条目（计数已归零 —— 模块已写干净，基线行必须跟着删掉；只增不减等于没有门禁）：\n")
			for _, s := range res.Stale {
				fmt.Fprintf(&b, "    %-24s 基线 %4d → 现在 0  %s:%d\n",
					s.Key, s.Baseline, controllerI18nAllowFile, s.Line)
			}
		}
		if len(res.Unregistered) > 0 {
			fmt.Fprintf(&b, "✗ 未登记的模块出现了词条 key 字面量（新模块要么当场写干净、要么在基线里登记存量）：\n")
			for _, u := range res.Unregistered {
				fmt.Fprintf(&b, "    %-24s 现在 %4d\n", u.Key, u.Current)
			}
		}
		t.Fatalf("%s", b.String())
	}
	if len(entries) == 0 {
		t.Log("✓ 控制器词条 key 字面量门禁通过（终局零容忍：全仓控制器无字面量，基线表为空）")
	} else {
		t.Logf("✓ 控制器词条 key 字面量门禁通过（%d 条基线）", len(entries))
	}
	for _, imp := range res.Improved {
		t.Logf("计数下降，基线可下调：%s %d → %d（mode=%s）", imp.Key, imp.Baseline, imp.Current, imp.Mode)
	}
}

func writeControllerI18nFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录 %s 失败：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("写夹具 %s 失败：%v", path, err)
	}
}

// 正反例：命名空间词条字面量被捕获；整行注释、路由名、非命名空间与非测试文件不算；行尾注释照计。
func TestControllerI18nLiteralScannerCapturesNamespaceLiterals(t *testing.T) {
	root := t.TempDir()
	httpDir := filepath.Join(root, "internal", "module", "probe", "inbound", "http")
	writeControllerI18nFixture(t, filepath.Join(httpDir, "probe_handle.go"), `package http

func handle() {
	// "admin.probe.wholeLineComment"
	_ = "admin.probe.captured"
	_ = router.Name("admin.probe.routeName")
	_ = "admin.Probe.badSecondSegment"
	_ = "notregistered.probe.other"
	_ = "other" // "admin.probe.trailingComment"
}
`)
	writeControllerI18nFixture(t, filepath.Join(httpDir, "probe_handle_test.go"), `package http

func probeTestHelper() {
	_ = "admin.probe.testFile"
}
`)
	counts, err := scanControllerI18nLiterals(root)
	if err != nil {
		t.Fatalf("扫描夹具失败：%v", err)
	}
	if got := counts["lit:probe"]; got != 2 {
		t.Fatalf("应命中 2 个词条字面量（captured + 行尾注释），实际 %d：%v", got, counts)
	}
}

func TestControllerI18nGateRejectsExcessOverBaseline(t *testing.T) {
	entries := []controllerI18nAllowEntry{
		{Key: "lit:probe", Baseline: 1, Mode: "down", Reason: "探针基线", Line: 1},
	}
	counts := map[string]int{"lit:probe": 2}
	res := compareControllerI18nCounts(entries, counts)
	if !res.failed() {
		t.Fatalf("新增一个词条字面量超过基线应判违规，实际未失败：%+v", res)
	}
	if len(res.Violations) != 1 || res.Violations[0].Key != "lit:probe" || res.Violations[0].Current != 2 {
		t.Fatalf("应报 lit:probe 超过基线 1 → 2，实际违规：%+v", res.Violations)
	}
}

func TestControllerI18nGateRejectsUnregisteredModule(t *testing.T) {
	entries := []controllerI18nAllowEntry{
		{Key: "lit:admin", Baseline: 1, Mode: "down", Reason: "已登记存量", Line: 1},
	}
	counts := map[string]int{"lit:admin": 1, "lit:probe": 1}
	res := compareControllerI18nCounts(entries, counts)
	if !res.failed() {
		t.Fatalf("未登记模块出现字面量应判违规，实际未失败：%+v", res)
	}
	if len(res.Unregistered) != 1 || res.Unregistered[0].Key != "lit:probe" {
		t.Fatalf("应只报未登记模块 lit:probe，实际：%+v", res.Unregistered)
	}
}

func TestControllerI18nGateRejectsStaleBaseline(t *testing.T) {
	entries := []controllerI18nAllowEntry{
		{Key: "lit:admin", Baseline: 1, Mode: "down", Reason: "已清零待删行", Line: 1},
	}
	res := compareControllerI18nCounts(entries, map[string]int{})
	if !res.failed() {
		t.Fatalf("计数归零的僵尸基线应判违规，实际未失败：%+v", res)
	}
	if len(res.Stale) != 1 || res.Stale[0].Key != "lit:admin" {
		t.Fatalf("应报 lit:admin 僵尸基线，实际：%+v", res.Stale)
	}
}

func TestControllerI18nGateEmptyBaselineRejectsAnyLiteral(t *testing.T) {
	// 终局零容忍：空基线下任何模块出现字面量都走 unregistered 分支判违规。
	res := compareControllerI18nCounts(nil, map[string]int{"lit:__probe__": 1})
	if !res.failed() {
		t.Fatalf("空基线时任何词条字面量都应判违规，实际未失败：%+v", res)
	}
	if len(res.Unregistered) != 1 || res.Unregistered[0].Key != "lit:__probe__" {
		t.Fatalf("应报未登记模块 lit:__probe__，实际：%+v", res.Unregistered)
	}
	// 空基线 + 零字面量才是合法终局。
	if clean := compareControllerI18nCounts(nil, map[string]int{}); clean.failed() {
		t.Fatalf("空基线且全仓零字面量应通过，实际：%+v", clean)
	}
}

func TestControllerI18nAllowParserValidatesEntries(t *testing.T) {
	entries, err := parseControllerI18nAllow("allow.txt", "# 注释\n\nlit:admin\t1\tdown\t探针理由\n")
	if err != nil {
		t.Fatalf("合法基线解析失败：%v", err)
	}
	if len(entries) != 1 || entries[0].Key != "lit:admin" || entries[0].Baseline != 1 || entries[0].Line != 3 {
		t.Fatalf("合法基线解析结果不对：%+v", entries)
	}

	cases := []struct {
		name    string
		content string
		want    string
	}{
		{name: "字段数不足", content: "lit:admin\t1\tdown\n", want: "格式错误"},
		{name: "非法 mode", content: "lit:admin\t1\tup\t理由\n", want: "mode 非法"},
		{name: "缺理由", content: "lit:admin\t1\tdown\t   \n", want: "缺理由"},
		{name: "非数字 count", content: "lit:admin\tx\tdown\t理由\n", want: "不是数字"},
		{name: "重复 key", content: "lit:admin\t1\tdown\t理由\nlit:admin\t2\tdown\t理由\n", want: "重复"},
	}
	for _, c := range cases {
		_, perr := parseControllerI18nAllow("allow.txt", c.content)
		if perr == nil || !strings.Contains(perr.Error(), c.want) {
			t.Errorf("%s：期望错误包含 %q，实际：%v", c.name, c.want, perr)
		}
	}
}
