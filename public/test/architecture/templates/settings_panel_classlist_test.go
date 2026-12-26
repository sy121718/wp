package templates

import (
	"strings"
	"testing"
)

// TestAdminFilterSelectionDeclaredOnce 检查筛选状态归属，具体样式和选中结果由渲染用例覆盖。
func TestAdminFilterSelectionDeclaredOnce(t *testing.T) {
	for _, c := range []struct {
		file  string
		stale string
		want  []string
	}{
		{
			"admin/order/order_pending.html",
			`queryURL(pendingURL, "status",`,
			[]string{
				`x-filter-links name="status"`,
				`:value=".Status"`,
			},
		},
		{
			"admin/dashboard.html",
			`class="gran-btn{{if`,
			[]string{
				`classList("gran-btn", "is-active",`,
				`class="{{ classList("stat-delta", "is-up", .Overview.KPI.SalesChg.Pct >= 0, "is-down", .Overview.KPI.SalesChg.Pct < 0) }}"`,
			},
		},
		{
			"admin/order/orders.html",
			`class="badge badge-success{{if`,
			[]string{
				`enumBadgeClass(statusKind="orderStatus", statusValue=sv, active=`,
			},
		},
	} {
		t.Run(c.file, func(t *testing.T) {
			body := readTemplateFile(t, c.file)
			if strings.Contains(body, c.stale) {
				t.Errorf("%s 仍残留重复的筛选声明 %q", c.file, c.stale)
			}
			for _, expr := range []string{"r.Granularity == g", "sv == .FilterStatus"} {
				if strings.Count(body, expr) > 1 {
					t.Errorf("%s 多次判断 %q，样式和读屏状态应共用判断结果", c.file, expr)
				}
			}
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("%s 缺少筛选或样式声明：%s", c.file, want)
				}
			}
		})
	}
}

func TestAftersaleStatusSingleSelection(t *testing.T) {
	body := readTemplateFile(t, "admin/order/aftersales.html")
	if strings.Count(body, `name="status"`) != 1 || strings.Contains(body, `class="btn btn-sm{{if`) {
		t.Fatal("售后筛选必须由同一个控件提交状态")
	}
	for _, want := range []string{`<select x-segmented name="status"`, `:value="q.Status"`, `value="rejected"`} {
		if !strings.Contains(body, want) {
			t.Errorf("售后状态筛选缺少 %s", want)
		}
	}
}
