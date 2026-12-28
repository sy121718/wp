package templates

import (
	"strings"
	"testing"

	knowledgedto "go_wp/internal/module/knowledge/dto"
	pageview "go_wp/pkg/view"
)

func TestKnowledgeAccountTemplates(t *testing.T) {
	for _, publish := range []bool{false, true} {
		data := adminShellData()
		data["canAccess"] = func(path string, _ ...string) bool {
			return publish || !strings.HasPrefix(path, "/admin/knowledge/platform/")
		}
		data["resource"] = func(path, method string) *pageview.Resource { return &pageview.Resource{URL: path, Title: "文档"} }
		data["Selected"] = ""
		data["Projects"] = []knowledgedto.ProjectOption{}
		data["Documents"] = []knowledgedto.DocumentRow{
			{ID: "personal-id", Scope: "personal", DocKey: "manual", Title: "私人手册", VersionNo: 1},
			{ID: "public-id", Scope: "platform", DocKey: "manual", Title: "平台手册", VersionNo: 2},
		}
		out, err := render(t, newAdminTestSet(), "admin/knowledge/index.html", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"导入个人文档", "平台公共", "私人手册", "平台手册", `name="content"`, `name="csrf_token"`} {
			if !strings.Contains(out, marker) {
				t.Fatalf("未选工程页面缺少 %q", marker)
			}
		}
		if strings.Contains(out, "/admin/knowledge/vectors") || strings.Contains(out, `id="kb-project"`) {
			t.Fatal("无工程页面展示了工程专用入口")
		}
		_, del := findFormByAction(t, out, "/admin/knowledge/documents/delete")
		if !strings.Contains(del, "personal-id") || strings.Contains(del, "public-id") {
			t.Fatal("本人删除目标错误")
		}
		for _, marker := range []string{"/admin/knowledge/platform/delete", "/admin/knowledge/platform/save", "发布平台文档", "public-id"} {
			if strings.Contains(out, marker) != publish {
				t.Fatalf("平台管理权限 %v 与 %q 不一致", publish, marker)
			}
		}
		if publish {
			_, del := findFormByAction(t, out, "/admin/knowledge/platform/delete")
			if !strings.Contains(del, "public-id") || strings.Contains(del, "personal-id") {
				t.Fatal("平台撤下目标错误")
			}
			_, save := findFormByAction(t, out, "/admin/knowledge/platform/save")
			if !strings.Contains(save, `name="csrf_token"`) || !strings.Contains(save, `type="checkbox"`) {
				t.Fatal("平台发布缺少 CSRF 或确认")
			}
		}
		assertUniqueFormIDs(t, out)
		data["VectorAvailable"] = false
		out, err = render(t, newAdminTestSet(), "admin/knowledge/retrieval.html", data)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, `value="hybrid"`) || !strings.Contains(out, `action="/admin/knowledge/search"`) {
			t.Fatal("无工程检索不应暴露向量模式")
		}
	}
	resp := &knowledgedto.KnowledgeSearchResp{Query: "问答", Hits: []knowledgedto.SearchHitRow{{Scope: "platform", Title: "问答", Snippet: "共享片段"}, {Scope: "personal", Title: "问答", Snippet: "个人片段"}}}
	out, err := render(t, newAdminTestSet(), "admin/knowledge/components/search.html", resp)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"平台公共", "个人", "个人片段", "共享片段"} {
		if !strings.Contains(out, marker) {
			t.Fatalf("检索片段缺少 %s", marker)
		}
	}
}
