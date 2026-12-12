package membershiphttp

import (
	"strings"
	"testing"

	membershipdto "go_wp/internal/module/membership/dto"
)

// 会员页面的写入口统一为「HTMX + Jet 片段」：每个写表单声明一个本站端点、
// 一个结果区与一个错误区，信号完整；不再有页面 POST 或 JSON 提交器。
func TestMembershipTemplatesDeclareHTMXWriteAPIs(t *testing.T) {
	tier := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(nil))
	tierNew := renderMembershipFragment(t, "admin/membership/drawers/membership_tier_form.html", tierEditFixture(nil))
	tierEdit := renderMembershipFragment(t, "admin/membership/drawers/membership_tier_form.html", tierEditFixture(map[string]any{
		"IsEdit": true,
		"Tier":   &membershipdto.MembershipTierEdit{ID: 2, Name: "Silver", ThresholdAmount: 100005, SortOrder: -1},
	}))
	assign := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(nil))
	if !strings.Contains(tier, `hx-get="/admin/membership/tiers/new?drawer=1&amp;project=p-1"`) {
		t.Error("等级列表缺少新建抽屉入口")
	}
	if !strings.Contains(tier, `hx-get="/admin/membership/tiers/edit?drawer=1&amp;edit=2&amp;project=p-1"`) {
		t.Error("等级列表缺少行内编辑抽屉入口")
	}
	for _, tc := range []struct {
		name, body string
		apis       []string
		count      int
	}{
		{"tier-new", tierNew, []string{"/api/membership/tier/create"}, 1},
		{"tier-edit", tierEdit, []string{"/api/membership/tier/update"}, 1},
		{"assignments", assign, []string{"/api/membership/assign/set", "/api/membership/assign/unlock"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, api := range tc.apis {
				if !strings.Contains(tc.body, `hx-post="`+api+`"`) {
					t.Errorf("missing API %s", api)
				}
			}
			// hx-target 的目标选择器本身含 data-write-result，所以按真实结果区元素计数。
			results := strings.Count(tc.body, "<div data-write-result>")
			// 页头另有一个页面级提示位，所以错误区按「不少于表单数」判定。
			// 抽屉根表单带 data-drawer-fragment，页面内表单只带 data-write，两种都算。
			forms := strings.Count(tc.body, "data-write ") + strings.Count(tc.body, "data-drawer-fragment data-write")
			if forms < tc.count || strings.Count(tc.body, "data-write-status") < tc.count || results < tc.count {
				t.Errorf("每个写表单要一个端点声明与一个本地结果区（表单 %d / 错误区 %d / 结果区 %d，期望 %d）",
					forms, strings.Count(tc.body, "data-write-status"), results, tc.count)
			}
			for _, stale := range []string{`action="/admin/membership/tier/`, `action="/admin/membership/assign/`, "data-write-url"} {
				if strings.Contains(tc.body, stale) {
					t.Errorf("仍残留旧写通道 %q", stale)
				}
			}
			// 整页表单的 CSRF 来自 <meta name="csrf-token">；抽屉是片段，token 由 wp-htmx
			// 从宿主页面的 body[hx-headers] 继承（片段里的隐藏域不是它的来源），因此只对整页断言。
			if strings.Contains(tc.body, "</html>") && !strings.Contains(tc.body, "test-token") {
				t.Error("整页写表单必须能取到 CSRF token")
			}
		})
	}
	// 表单字段是真实控件：门槛填「元」，权益用勾选与折扣数字，服务端负责映射。
	for _, want := range []string{`name="thresholdYuan"`, `name="tierId" value="2"`, `name="freeShipping"`, `name="discountPercent"`} {
		if !strings.Contains(tierEdit, want) {
			t.Errorf("tier form contract missing %s", want)
		}
	}
	if strings.Contains(tierEdit, "data-write-builder") || strings.Contains(tierEdit, "membership_write.js") {
		t.Error("会员表单已改为真实控件，不应再依赖 JSON 提交器")
	}
}
