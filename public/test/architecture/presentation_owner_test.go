package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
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

var pendingDTOPresentation = map[string]int{}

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
	assertBudget(t, hits, pendingDTOPresentation, "dto 不带展示字段")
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

var pendingModuleText = map[string]int{}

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
	assertBudget(t, hits, pendingModuleText, "模块内不取词")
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
	"actor": {}, "auth": {}, "backpath": {}, "binding": {}, "bulkids": {}, "cache": {},
	"captcha": {}, "casbin": {}, "crypto": {}, "database": {}, "datarule": {},
	"enums": {}, "facing": {}, "i18n": {}, "jsonx": {}, "l10n": {}, "logger": {}, "sqlsplit": {},
	"mailer": {}, "money": {}, "pagination": {}, "pathkit": {}, "queue": {},
	"reqparams": {}, "response": {}, "rls": {}, "safepath": {}, "sitehttps": {},
	"sitetz": {}, "ssrf": {}, "tree": {}, "upload": {}, "utils": {}, "validate": {},
	"view": {}, "middleware": {}, "seo": {}, "uispec": {}, "builder": {}, "lifecycle": {}, "mcp": {}, "publish": {}, "richtext": {},
	"wiring": {}, "readyz": {}, "platform": {}, "clock": {}, "reqscope": {},
	"assignment": {}, "staticasset": {},
	"modulekit":  {}, // T38 模块脚手架
	"task":       {}, // T47 结构化并发与提交后异步排空
	"schedule":   {}, // T48-B 声明式定时调度器（平台基础设施，无业务语义）
	"event":      {}, // T49-A 强类型事务感知事件总线（平台基础设施，无业务语义）
	"notify":     {}, // T49-B 多通道通知中心（平台基础设施，无业务语义）
	"realtime":   {}, // T50 多工程隔离频道广播与 SSE/WebSocket 传输层
	"httpclient": {}, // T51-A 统一安全出站 HTTP 客户端
	"workflow":   {}, // T51-B 持久化长周期工作流引擎
	"feature":    {}, // T52-A 工程与用户级特性开关
	"storage":    {}, // T52-B 多磁盘文件存储抽象
	"openapi":    {}, // T52-C 契约即文档：Go 类型驱动的 OpenAPI 生成
	"testkit":    {}, // T53-A 实例级隔离测试套件（只服务测试，见 testkit_boundary_test.go）
	"web":        {}, // T56 HTTP 底座（标准库 net/http，见 web_base_test.go）
}

var pendingPkgDirs = map[string]int{}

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
	assertBudget(t, hits, pendingPkgDirs, "pkg 不长出页面助手包")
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
