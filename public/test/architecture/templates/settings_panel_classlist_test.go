package templates

import (
	"strings"
	"testing"
)

// TestT61AdminTemplatesUseClassList 核对被改文件里确实是该写法，且旧追加写法已清空。
func TestT61AdminTemplatesUseClassList(t *testing.T) {
	for _, c := range []struct {
		file  string
		stale string
		want  []string
	}{
		{
			"admin/order/order_pending.html",
			`class="btn btn-sm{{if`,
			[]string{
				`:class='classList("btn btn-sm", "btn-primary", .Status == "")'`,
				`:class='classList("btn btn-sm", "btn-primary", .Status == "shipped")'`,
			},
		},
		{
			"admin/dashboard.html",
			`class="gran-btn{{if`,
			[]string{
				`class="{{ classList("gran-btn", "is-active", r.Granularity == g) }}"`,
				`class="{{ classList("stat-delta", "is-up", .Overview.KPI.SalesChg.Pct >= 0, "is-down", .Overview.KPI.SalesChg.Pct < 0) }}"`,
			},
		},
		{
			"admin/order/orders.html",
			`class="badge badge-success{{if`,
			[]string{
				`class="{{yield enumBadgeClass(statusKind="orderStatus", statusValue=sv, active=(sv == .FilterStatus))}}"`,
			},
		},
	} {
		t.Run(c.file, func(t *testing.T) {
			body := readTemplateFile(t, c.file)
			if strings.Contains(body, c.stale) {
				t.Errorf("%s 仍残留条件 class 追加写法 %q", c.file, c.stale)
			}
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("%s 缺少 classList 写法：%s", c.file, want)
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
	for _, want := range []string{`<select x-segmented name="status"`, `:selected='q.Status == "requested"'`, `value="rejected" selected`} {
		if !strings.Contains(body, want) {
			t.Errorf("售后状态筛选缺少 %s", want)
		}
	}
}
