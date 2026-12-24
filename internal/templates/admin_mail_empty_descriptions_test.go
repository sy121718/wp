package templates

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/view"
	"regexp"
	"strings"
	"testing"
)

// TestMailEmptyStatesKeepTitles 空态只保留标题，不再渲染说明文字。
func TestMailEmptyStatesKeepTitles(t *testing.T) {
	cases := []struct {
		name, tpl string
		data      map[string]any
		titles    []string
	}{
		{
			name: "contacts", tpl: "admin/mail/mail_contacts",
			data: view.ViewMap(&maildto.ContactsPageResp{Keyword: "nobody", HasFilter: true}),
			titles: []string{
				"没有匹配的联系人",
			},
		},
		{
			name: "campaigns", tpl: "admin/mail/mail_campaigns",
			data: withKeys(view.ViewMap(&maildto.CampaignsPageResp{}), map[string]any{
				"canAccess": func(path string, method ...string) bool { return path == "/api/mail/campaign/save" },
			}),
			titles: []string{"还没有活动"},
		},
		{
			name: "campaign", tpl: "admin/mail/mail_campaign",
			data: view.ViewMap(&maildto.CampaignReportPageResp{R: &maildto.CampaignReport{
				Campaign: maildto.CampaignItem{Name: "活动", Status: "draft", Subject: "主题"},
			}}),
			titles: []string{
				"还没有点击数据",
				"还没有投递记录",
			},
		},
		{
			name: "automation", tpl: "admin/mail/mail_automation",
			data:   view.ViewMap(&maildto.AutomationListResp{}),
			titles: []string{"还没有流程"},
		},
		{
			name: "automation_runs", tpl: "admin/mail/mail_automation_runs",
			data:   view.ViewMap(&maildto.AutomationRunListResp{Counts: map[string]int64{}}),
			titles: []string{"还没有实例"},
		},
	}
	block := regexp.MustCompile(`(?s)<p class="empty-title">(.*?)</p>`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := renderAdminEmptyProbe(t, tc.tpl, tc.data)
			matches := block.FindAllStringSubmatch(out, -1)
			if len(matches) != len(tc.titles) {
				t.Fatalf("空态数量 = %d，期望 %d", len(matches), len(tc.titles))
			}
			for i, want := range tc.titles {
				if got := strings.TrimSpace(matches[i][1]); got != want {
					t.Errorf("空态 %d 标题 = %q，期望 %q", i, got, want)
				}
			}
			if strings.Contains(out, `class="empty-desc"`) {
				t.Error("空态不应再渲染说明文字")
			}
		})
	}
}
