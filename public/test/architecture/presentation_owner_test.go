package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// dtoPresentationFields 是「后端替界面拼好的成品展示」字段。
//
// 判据是是否已取词：`StatusLabel`（成品译文）算违规；`LabelKey` / `LabelFallback`
// 是「词条 key + 缺词兜底」，交给模板按请求语言取词，属于正确形态，不在名单内。
// DisplayName 可承载用户录入的名称或供应商的模型名，单凭字段名不能判定其为成品展示文案。
var dtoPresentationFields = map[string]struct{}{
	"Tone": {}, "Class": {}, "StatusClass": {}, "StatusLabel": {},
	"TypeLabel": {}, "KindLabel": {},
	"LabelText": {}, "DisplayText": {},
}

func TestDTOsCarryNoPresentationFields(t *testing.T) {
	hits := map[string]int{}
	root := repoRoot(t)
	for _, path := range goFilesUnder(t, filepath.Join(root, "internal", "module"), func(p string) bool {
		return strings.Contains(p, string(filepath.Separator)+"dto"+string(filepath.Separator)) && !strings.HasSuffix(p, "_test.go")
	}) {
		if count := presentationFieldsIn(t, path); count > 0 {
			hits[relToRoot(t, root, path)] = count
		}
	}
	assertBudget(t, hits, nil, "dto 不带展示字段")
}

func presentationFieldsIn(t *testing.T, path string) int {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("解析失败 %s: %v", path, err)
	}
	count := 0
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Field:
			for _, name := range node.Names {
				if _, bad := dtoPresentationFields[name.Name]; bad {
					count++
				}
			}
		case *ast.FuncDecl:
			if node.Recv != nil && (node.Name.Name == "PageStatus" || node.Name.Name == "PageNoStore") {
				count++
			}
		}
		return true
	})
	return count
}

var moduleTextFuncs = map[string]struct{}{
	"Translate": {}, "TranslateFunc": {}, "FillTranslate": {}, "TranslateArgs": {},
}

func TestModulesDoNotTranslate(t *testing.T) {
	hits := map[string]int{}
	root := repoRoot(t)
	for _, path := range goFilesUnder(t, filepath.Join(root, "internal", "module"), func(p string) bool {
		return !strings.HasSuffix(p, "_test.go")
	}) {
		if count := moduleTranslationsIn(t, path); count > 0 {
			hits[relToRoot(t, root, path)] = count
		}
	}
	assertBudget(t, hits, nil, "模块内不取词")
}

func moduleTranslationsIn(t *testing.T, path string) int {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("解析失败 %s: %v", path, err)
	}
	count := 0
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if ok && ident.Name == "i18n" {
			if _, bad := moduleTextFuncs[sel.Sel.Name]; bad {
				count++
			}
		}
		return true
	})
	return count
}

// 取词只认执行期 t；旧 .["t"] / .["tf"] / .["tn"] 与 tr 别名已退役。
var templateTranslateCall = regexp.MustCompile(`\["tf?"\]\(|\["tn"\]\(|\btr\(|\btf?\(|\btn\(`)

// templateNotWholePage 识别**片段**：它们由写出端点单独渲染，不经整页布局，
// 取词由发起页面统一负责。`_result` 一类是写操作的结果片段，同属此列。
var templateNotWholePage = regexp.MustCompile(`(^|/)(partials|fragments|components|drawers)/|_(form|drawer|options|fields|text|rows|panel|notice|hits|card|values|group|result|saved|created|appended|switch|switch_result|row)\.html$`)

func TestWholePageTemplatesOwnTheirText(t *testing.T) {
	hits := map[string]int{}
	walkTemplates(t, filepath.Join(repoRoot(t), "internal", "templates", "admin"), func(rel, body string) {
		if templateNotWholePage.MatchString(rel) {
			return
		}
		if len(templateTranslateCall.FindAllString(body, -1)) == 0 {
			hits[rel] = 0
		}
	})
	assertBudget(t, hits, nil, "整页模板自己取词")
}

var allowedPkgDirs = map[string]struct{}{
	"auth": {}, "binding": {}, "cache": {},
	"captcha": {}, "casbin": {}, "crypto": {}, "database": {}, "datarule": {},
	"enums": {}, "facing": {}, "i18n": {}, "jsonx": {}, "l10n": {}, "logger": {},
	"mailer": {}, "pagination": {}, "queue": {},
	"response": {}, "rls": {},
	"utils": {}, "validate": {},
	"view": {}, "middleware": {}, "seo": {}, "uispec": {}, "builder": {}, "lifecycle": {}, "publish": {}, "richtext": {},
	"wiring": {}, "platform": {}, "clock": {},
	"assignment": {}, "staticasset": {},
	"modulekit":  {}, // T38 模块脚手架
	"task":       {}, // T47 结构化并发与提交后异步排空
	"schedule":   {}, // T48-B 声明式定时调度器（平台基础设施，无业务语义）
	"event":      {}, // T49-A 强类型事务感知事件总线（平台基础设施，无业务语义）
	"realtime":   {}, // T50 多工程隔离频道广播与 SSE/WebSocket 传输层
	"httpclient": {}, // T51-A 统一安全出站 HTTP 客户端
	"feature":    {}, // T52-A 工程与用户级特性开关
	"storage":    {}, // T52-B 多磁盘文件存储抽象
	"openapi":    {}, // T52-C 契约即文档：Go 类型驱动的 OpenAPI 生成
	"test":       {}, // 实例级隔离测试与浏览器基座（见 testkit_boundary_test.go）
	"web":        {}, // T56 HTTP 底座（标准库 net/http，见 web_base_test.go）
	"risk":       {}, // 请求内短期行为关联与决策，不依赖存储或页面
	"ratelimit":  {}, // T70 限流桶存储（无业务语义、无页面语义，从 pkg/middleware 下沉）
	"csp":        {}, // CSP 策略拼装与请求级 nonce 传递（安全头与视图渲染共享，无业务语义）
	"geoip":      {}, // 本地 MMDB 国家查询
	"waf":        {}, // Coraza 与 CRS 请求观察引擎
	"lighthouse": {}, // 浏览器性能检测与报告解析
	"skillrepo":  {}, // 公开技能仓库归档解析及文本读取
	"im":         {}, // IM 长连接与开放平台消息协议驱动（飞书/钉钉/企微智能机器人，无业务语义）
}

// 纯请求观察、地理定位和归档解析不负责页面或模板渲染。
func pageRendererImport(path string) bool {
	for _, base := range []string{"html/template", "go_wp/pkg/view", "go_wp/internal/templates"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

func TestInfrastructurePackagesDoNotRenderPages(t *testing.T) {
	for _, path := range []string{"html/template", "go_wp/pkg/view/jet", "go_wp/internal/templates"} {
		if !pageRendererImport(path) {
			t.Errorf("未识别页面渲染依赖 %q", path)
		}
	}
	for _, dir := range []string{"geoip", "waf", "risk", "skillrepo", "lighthouse"} {
		for _, file := range goFilesUnder(t, filepath.Join(repoRoot(t), "pkg", dir), func(path string) bool { return !strings.HasSuffix(path, "_test.go") }) {
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				path, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if pageRendererImport(path) {
					t.Errorf("%s 不应依赖页面渲染包 %s", file, path)
				}
			}
		}
	}
}

func TestPkgHasNoPageHelperPackages(t *testing.T) {
	hits := map[string]int{}
	entries, err := os.ReadDir(filepath.Join(repoRoot(t), "pkg"))
	if err != nil {
		t.Fatalf("读取 pkg 失败: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, ok := allowedPkgDirs[entry.Name()]; !ok {
			hits["pkg/"+entry.Name()] = 1
		}
	}
	assertBudget(t, hits, nil, "pkg 不长出页面助手包")
}

func goFilesUnder(t *testing.T, root string, keep func(string) bool) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || !keep(path) {
			return nil
		}
		out = append(out, path)
		return nil
	})
	if err != nil {
		t.Fatalf("遍历失败 %s: %v", root, err)
	}
	return out
}

func relToRoot(t *testing.T, root, path string) string {
	t.Helper()
	rel, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatalf("相对路径失败 %s: %v", path, err)
	}
	return filepath.ToSlash(rel)
}

// 行为桶仅使用纯计算、时钟和内存同步。新增依赖先核验是否引入远程调用或持久化。
func TestRiskDetectorLocalOnly(t *testing.T) {
	for _, file := range goFilesUnder(t, filepath.Join(repoRoot(t), "pkg", "risk"), func(p string) bool { return !strings.HasSuffix(p, "_test.go") }) {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			switch path {
			case "context", "crypto/hmac", "crypto/rand", "crypto/sha256", "encoding/binary", "encoding/hex", "net/netip", "strings", "sync", "sync/atomic", "time":
			default:
				t.Errorf("%s 风控检测器不应直接引入未经核验的依赖 %q", file, path)
			}
		}
	}
}
