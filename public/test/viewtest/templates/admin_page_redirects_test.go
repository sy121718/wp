package templates

import (
	"strings"
	"testing"
)

func TestRedirectCreateEntryPointsToPage(t *testing.T) {
	out := renderAdminEmptyProbe(t, "admin/page/page_redirects", redirectProbeData(nil))
	for _, want := range []string{
		`data-drawer-src="/admin/page-redirects/form?project=pr1"`,
		`method="post" action='/admin/page-redirects/bulk-delete?project=pr1'`,
		`data-confirm=`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("重定向页缺少 %q", want)
		}
	}
	if strings.Contains(out, `tpl-redirect-create`) || strings.Contains(out, `/api/page/redirect/create`) {
		t.Error("列表页仍内嵌创建表单")
	}
}

func TestRedirectFormPageRenders(t *testing.T) {
	out := renderAdminPage(t, "page/page_redirect_form.html", groupDData(map[string]any{
		"Projects":        []any{map[string]any{"ID": "pr1", "Name": "官网"}},
		"SelectedProject": "pr1",
		"CancelHref":      "/admin/page-redirects?project=pr1",
	}))
	for _, want := range []string{
		`id="redirect-form"`,
		`method="post" action="/admin/page-redirects/create"`,
		`name="project" value="pr1"`,
		`name="sourcePath"`,
		`name="targetPath"`,
		`href="/admin/page-redirects?project=pr1"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("重定向新建页缺少 %q", want)
		}
	}
}
