package templates

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/view"
	"regexp"
	"strings"
	"testing"
)

func TestMailEmptyStatesByFilter(t *testing.T) {
	cases := []struct {
		name, tpl string
		data      map[string]any
		index     int
		title     string
		clear     bool
	}{
		{"templates", "admin/mail/mail_templates", view.ViewMap(&maildto.TemplatesPageResp{}), 0,
			"还没有邮件模板", false},

		{"contacts/no-filter", "admin/mail/mail_contacts", view.ViewMap(&maildto.ContactsPageResp{}), 0,
			"还没有联系人", false},
		{"contacts/keyword", "admin/mail/mail_contacts", view.ViewMap(&maildto.ContactsPageResp{Keyword: "nobody", HasFilter: true}), 0,
			"没有匹配的联系人", true},
		{"contacts/status", "admin/mail/mail_contacts", view.ViewMap(&maildto.ContactsPageResp{Statuses: []string{"pending"}, HasFilter: true}), 0,
			"没有匹配的联系人", true},
	}
	block := regexp.MustCompile(`(?s)<p class="empty-title">(.*?)</p>`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := renderAdminEmptyProbe(t, tc.tpl, tc.data)
			matches := block.FindAllStringSubmatch(out, -1)
			if len(matches) < 1 {
				t.Fatalf("空态数量 = %d，期望至少 1", len(matches))
			}
			if got := strings.TrimSpace(matches[tc.index][1]); got != tc.title {
				t.Errorf("标题 = %q，期望 %q", got, tc.title)
			}
			if strings.Contains(out, `class="empty-desc"`) {
				t.Error("空态不应再渲染说明文字")
			}

			if strings.HasPrefix(tc.tpl, "admin/mail/mail_contacts") {
				clear := strings.Contains(out, `href="/admin/mail/contacts">清空筛选看全部</a>`)
				if clear != tc.clear {
					t.Errorf("清空筛选动作 = %t，期望 %t", clear, tc.clear)
				}
			}
		})
	}
}
