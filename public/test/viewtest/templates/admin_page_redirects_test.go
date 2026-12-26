package templates

import (
	"strings"
	"testing"

	"go_wp/public/test/support/htmltest"
)

func TestRedirectCreateEntryPointsToPage(t *testing.T) {
	out := renderAdminEmptyProbe(t, "admin/page/page_redirects", redirectProbeData(nil))
	htmltest.PostForm(t, out, "/admin/page-redirects/bulk-delete?project=pr1")
	for _, want := range []string{
		`data-drawer-src="/admin/page-redirects/form?project=pr1"`,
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

func TestRedirectBulkRequiresUnambiguousSiteAndDeletePermission(t *testing.T) {
	sites := []any{map[string]any{"ID": "a", "Code": "a", "Name": "A"}, map[string]any{"ID": "b", "Code": "b", "Name": "B"}}
	for _, tc := range []struct {
		site      string
		canDelete bool
		want      bool
	}{{"", true, false}, {"a", true, true}, {"b", false, false}} {
		out := renderAdminEmptyProbe(t, "admin/page/page_redirects", redirectProbeData(map[string]any{
			"Sites": sites, "SelectedSiteID": tc.site,
			"canAccess": func(path string, _ ...string) bool { return path != "/api/page/redirect/delete" || tc.canDelete },
		}))
		if strings.Contains(out, "/admin/page-redirects/bulk-delete") != tc.want || tc.want && !strings.Contains(out, `name="siteId" value="a"`) {
			t.Fatalf("批量表单站点或权限不符，场景 %+v", tc)
		}
	}
}
