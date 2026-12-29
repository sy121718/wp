package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemplate(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}
}

func TestRunReportsParseError(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "bad.html", "{{if}}")
	issues, checked, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if checked != 1 {
		t.Fatalf("检查数量 = %d，期望 1", checked)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "bad.html:1:") {
		t.Fatalf("期望一条带行号的解析错误，得到 %v", issues)
	}
}

func TestRunReportsMissingReference(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "page.html", `{{include "missing.html"}}`)
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], `引用的模板 "missing.html" 不存在`) {
		t.Fatalf("期望引用缺失问题，得到 %v", issues)
	}
}

func TestRunResolvesRootAndSharedReferences(t *testing.T) {
	dir := t.TempDir()
	shared := t.TempDir()
	writeTemplate(t, dir, "admin/page.html", `{{include "/admin/partials/shell.html"}}{{include "partials/shell.html"}}`)
	writeTemplate(t, shared, "admin/partials/shell.html", "<div>shell</div>")
	issues, _, err := run(dir, []string{dir, shared}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("根路径与共享根引用都应解析成功，得到 %v", issues)
	}
}

func TestRunIgnoresCommentExamples(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "doc.html", "{* 用法：{{include \"missing.html\"}} {{badTag()}} *}\n<p>ok</p>")
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("注释里的示例不应被检查，得到 %v", issues)
	}
}

func TestRunReportsUnregisteredShortTag(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "tag.html", "{{notRegisteredTag()}}")
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], `未注册的模板函数 "notRegisteredTag"`) {
		t.Fatalf("期望未注册函数问题，得到 %v", issues)
	}
}

func TestRunHonoursAllowList(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "tag.html", "{{notRegisteredTag()}}")
	allowed := map[string]struct{}{"notRegisteredTag": {}}
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, allowed, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("允许清单内的函数不应报警，得到 %v", issues)
	}
}

func TestRunAcceptsBuiltinAndInjectedFunctions(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "ok.html", `{{if len(x) > 0}}{{t("k", "v")}}{{range _, v := x}}{{v}}{{end}}{{end}}`)
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("内置函数与请求级取词不应报警，得到 %v", issues)
	}
}

func TestRunReportsMissingTranslationKey(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "i18n.html", `{{t("navHome", "首页")}}`)
	dicts := map[string]map[string]string{"zh-CN": {"navHome": "首页"}}
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, dicts)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("词条存在时不应报警，得到 %v", issues)
	}

	issues, _, err = run(dir, []string{dir}, false, []string{".html"}, nil, map[string]map[string]string{"zh-CN": {}})
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], `词条 "navHome" 在 public/lang 下不存在`) {
		t.Fatalf("期望缺词报错，得到 %v", issues)
	}
}

func TestRunReportsPlaceholderDrift(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "ph.html", `{{t("seoClean", "扫描完成")}}`)
	dicts := map[string]map[string]string{"zh-CN": {"seoClean": "已扫描 {scanned} 个页面"}}
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, dicts)
	if err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "兜底缺少 {scanned}") {
		t.Fatalf("期望占位符漂移报错，得到 %v", issues)
	}
}
