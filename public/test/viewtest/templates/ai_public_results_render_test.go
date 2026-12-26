package templates

import (
	"strings"
	"testing"

	"go_wp/pkg/httpclient/reference"
)

func TestWorkbenchPublicSourcesRender(t *testing.T) {
	data := adminShellData()
	data["Provider"] = "Wikipedia"
	data["Degraded"] = true
	data["Articles"] = []reference.Article{{Title: "查证资料", Snippet: "<script>alert(1)</script>", Source: "https://example.org/guide"}}
	out, err := render(t, newAdminTestSet(), "admin/ai/components/public_results", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Wikipedia") || !strings.Contains(out, "通用搜索失败") || !strings.Contains(out, "https://example.org/guide") || !strings.Contains(out, "&lt;script&gt;") || strings.Contains(out, "<script>alert(1)</script>") || !strings.Contains(out, "data-wb-cite disabled") {
		t.Fatalf("来源、降级提示或不可信文本显示异常 %s", out)
	}
}
