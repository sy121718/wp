package unit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/form"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

// 同页再放一张普通表单，以验证两个状态区、标签和写请求互不影响。
func coreFormDocument(t *testing.T, mode builder.CompileMode, variant string) string {
	t.Helper()
	choice := form.FormField{Type: "select", Name: "channel", Label: "联系渠道", Options: []form.FormOption{{Value: "mail", Label: "邮件"}, {Value: "phone", Label: "电话"}}}
	conditional := form.FormField{Type: "tel", Name: "phone", Label: "电话号码", Required: true, ShowIfField: "channel", ShowIfValue: "phone"}
	extension := form.FormField{Type: "text", Name: "extension", Label: "分机号", Required: true, ShowIfField: "phone", ShowIfValue: "1234567"}
	plain := form.FormField{Type: "text", Name: "message", Label: "联系内容", Required: true}
	var fields []form.FormField
	switch variant {
	case "select-first":
		// 被条件收起的下拉即使已有选中值，也不能出现在实际表单编码中。
		slot := form.FormField{Type: "select", Name: "slot", Label: "回电时段", Value: "pm", Required: true, ShowIfField: "channel", ShowIfValue: "phone", Options: []form.FormOption{{Value: "am", Label: "上午"}, {Value: "pm", Label: "下午"}}}
		fields = []form.FormField{choice, conditional, extension, slot}
	case "condition-first":
		fields = []form.FormField{extension, conditional, choice}
	case "condition-only":
		fields = []form.FormField{{Type: "checkbox", Name: "channel", Label: "电话联系", Value: "phone"}, conditional, extension}
	case "select-only":
		fields = []form.FormField{choice}
	case "plain":
	default:
		t.Fatalf("未知夹具 %q", variant)
	}
	makeForm := func(id string, fields []form.FormField) *core.Node {
		props, err := json.Marshal(form.Props{Fields: fields})
		if err != nil {
			t.Fatal(err)
		}
		return &core.Node{ID: id, Type: form.Type, Props: props}
	}
	page := &builder.Page{Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}}, Root: []*core.Node{
		makeForm("contact", append(fields, plain)), makeForm("other", []form.FormField{plain}),
	}}
	manifest := &publish.Manifest{SourceType: "page", SourceID: "68aa3641-64aa-4000-a000-000000000002", CanonicalPath: "/contact", Lang: "zh-CN"}
	compiled, err := compile(t, page, builder.WithCompileMode(mode), builder.WithFormRecorder(manifest.FormRecorder()), builder.WithProjectID("68aa3641-64aa-4000-a000-000000000001"), builder.WithCurrentPath("/contact"), builder.WithLanguage("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	if mode == builder.CompileModePublish {
		if len(manifest.Forms) != len(page.Root) {
			t.Fatalf("实际输出 %d 张表单，却登记 %d 份契约", len(page.Root), len(manifest.Forms))
		}
		for key := range manifest.Forms {
			if count := strings.Count(doc, `name="_form" value="`+key+`"`); count != 1 {
				t.Fatalf("契约 %s 应仅由对应实例携带，实际出现 %d 次", key, count)
			}
		}
	} else if len(manifest.Forms) != 0 || strings.Contains(doc, `name="_form"`) {
		t.Fatal("只读预览不应登记或输出表单契约")
	}
	return doc
}

func TestCoreFormDocumentSelectsOnlyUsedScripts(t *testing.T) {
	for _, variant := range []string{"select-first", "condition-first", "condition-only", "select-only", "plain"} {
		t.Run(variant, func(t *testing.T) {
			doc := coreFormDocument(t, builder.CompileModePublish, variant)
			for file, needed := range map[string]bool{
				"select.js": variant != "plain" && variant != "condition-only",
				"showif.js": variant != "plain" && variant != "select-only",
				"_util.js":  variant != "plain", "index.js": variant != "plain",
				"site-data.js": true, "site-product.js": false, "modal.js": false,
			} {
				count := strings.Count(doc, strings.TrimSpace(realSource(t, "ui/"+file)))
				if (needed && count != 1) || (!needed && count != 0) {
					t.Errorf("%s 需要=%t，实际内联 %d 次", file, needed, count)
				}
			}
		})
	}
}

func TestCoreFormRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_FORM_BROWSER") != "1" {
		t.Skip("设置 GOWP_FORM_BROWSER=1，使用本机 Playwright 和 Chromium 运行")
	}
	dir := t.TempDir()
	for _, mode := range []builder.CompileMode{builder.CompileModePublish, builder.CompileModePreview} {
		for _, variant := range []string{"select-first", "condition-first", "condition-only"} {
			name := string(mode) + "-" + variant + ".html"
			if err := os.WriteFile(filepath.Join(dir, name), []byte(coreFormDocument(t, mode, variant)), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/core_form_browser.py", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("浏览器表单回归失败: %v\n%s", err, out)
	} else {
		t.Logf("%s", out)
	}
}
