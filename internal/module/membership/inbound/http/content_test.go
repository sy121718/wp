package membershiphttp

import (
	"strings"
	"testing"

	membershipdto "go_wp/internal/module/membership/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
)

func TestMemberContentCatalogRender(t *testing.T) {
	data := tiersPageFixture(nil)
	data["ProjectID"] = "p-1"
	data["SiteID"] = "s"
	data["Sites"] = []projectcontract.SiteResp{{ProjectID: "p-1", ID: "s", Name: "站点甲"}}
	data["Tiers"] = []membershipdto.ContentAudience{{Audience: "tier:42", Name: "金卡"}}
	data["Products"] = []membershipdto.ContentAudience{{Audience: "product:v", Name: "测试课程"}}
	data["Pagination"] = pagination.NewPage(1, 1, 20)
	data["Current"] = membershipdto.ContentSaveReq{ID: "d", Title: "课程", Body: "私有文稿<script>alert(1)</script>", Revision: 1, Audience: "product:v"}
	data["Contents"] = []membershipdto.ContentSummary{{ID: "d", Title: "课程", ProductName: "测试课程"}}
	for _, write := range []bool{false, true} {
		data["canAccess"] = func(_ string, method ...string) bool { return len(method) == 0 || method[0] == "GET" || write }
		data["resource"] = func(u, m string) *pageview.Resource {
			if m == "GET" || write {
				return &pageview.Resource{URL: u, Title: u}
			}
			return nil
		}
		html := renderMembershipPage(t, "admin/membership/content.html", data)
		if strings.Contains(html, "<script>alert(") || !strings.Contains(html, "私有文稿") || strings.Contains(html, `action="/admin/membership/content/save"`) != write {
			t.Fatalf("内容转义或写权限异常 write=%v 非转义=%v 正文=%v 表单=%v", write, strings.Contains(html, "<script>alert("), strings.Contains(html, "私有文稿"), strings.Contains(html, `action="/admin/membership/content/save"`))
		}
		if write && (!strings.Contains(html, `value="product:v"`) || !strings.Contains(html, `value="tier:42"`) || !strings.Contains(html, `name="enabled"`) || !strings.Contains(html, `name="revision"`)) {
			t.Fatal("编辑商品或版本缺失")
		}
	}
}
