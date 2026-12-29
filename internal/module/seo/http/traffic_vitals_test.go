package seohttp

import (
	"strings"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	seodto "go_wp/internal/module/seo/dto"
)

func TestTrafficVitalsPage(t *testing.T) {
	page := &seodto.TrafficPageResp{Selected: "project1", ViewMode: "vitals", Vitals: analyticscontract.VitalsSummary{From: "2026-12-01", To: "2026-12-28", Days: 28}}
	render := func() string {
		return renderTrafficTemplate(t, "/admin/traffic?view=vitals", "admin/traffic/overview.html", true, page)
	}
	empty := render()
	if !strings.Contains(empty, "暂无访客性能样本") || strings.Contains(empty, "trf-panel-paths") {
		t.Fatal("空报告应显示采样说明，隐藏流量榜单")
	}
	row := analyticscontract.VitalsRow{Device: "mobile", Samples: 8,
		LCP: analyticscontract.VitalsMetric{P75: 2510, Samples: 8, Rating: "needs-improvement"},
		CLS: analyticscontract.VitalsMetric{P75: 0, Samples: 6, Rating: "good"},
	}
	page.Vitals.Devices = []analyticscontract.VitalsRow{row}
	row.Path = "/news/<script>alert(1)</script>"
	row.INP = analyticscontract.VitalsMetric{P75: 510, Samples: 2, Rating: "poor"}
	page.Vitals.Paths = []analyticscontract.VitalsRow{row}
	page.Vitals.Device = "mobile"
	page.Vitals.Path = "/news"
	body := render()
	for _, s := range []string{"2026-12-01", "2026-12-28", "2510 ms", "510 ms", "需改进", "较差", "良好", "暂无样本", "6 个样本", "2 个样本", "/news/&lt;script&gt;", `name="view" value="vitals"`, `value="/news"`} {
		if !strings.Contains(body, s) {
			t.Errorf("报告缺少 %q", s)
		}
	}
	if strings.Contains(body, row.Path) || strings.Contains(body, "暂无访客性能样本") {
		t.Error("出现未转义的路径或错误空状态")
	}
	page.ViewMode = "paths"
	if normal := render(); !strings.Contains(normal, "view=vitals") || strings.Contains(normal, "2510 ms") {
		t.Error("总览只应提供性能报告入口")
	}
}
