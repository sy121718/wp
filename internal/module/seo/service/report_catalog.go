package seoservice

import seodto "go_wp/internal/module/seo/dto"

var seoReportCatalog = []seodto.ReportCard{
	{
		ID: "search-performance-overview", Category: "overview",
		TitleKey: "rptOverview", TitleFallback: "搜索表现总览",
		DescKey: "rptOverviewDesc", DescFallback: "查看当前采集窗口的合计指标，并指向下一步报告。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "quick-wins", Category: "opportunity",
		TitleKey: "rptQuickWins", TitleFallback: "首页 CTR 机会",
		DescKey: "rptQuickDesc", DescFallback: "筛选平均位置 4–10、CTR 低于位置基准的查询与页面。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "striking-distance", Category: "opportunity",
		TitleKey: "rptStriking", TitleFallback: "接近首页的查询",
		DescKey: "rptStrikeDesc", DescFallback: "筛选平均位置 10–20 的查询与页面。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "second-page", Category: "opportunity",
		TitleKey: "rptSecondPage", TitleFallback: "第二页机会",
		DescKey: "rptSecondDesc", DescFallback: "按页面聚合平均位置 10–20 的查询机会。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "ctr-underperformers", Category: "opportunity",
		TitleKey: "rptCtrUnder", TitleFallback: "CTR 低于基准",
		DescKey: "rptCtrDesc", DescFallback: "筛选平均位置低于 4、CTR 明显低于位置基准的查询与页面。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "cannibalisation", Category: "opportunity",
		TitleKey: "rptCannibal", TitleFallback: "查询与 URL 重叠",
		DescKey: "rptCannDesc", DescFallback: "找出同一查询下出现多个 URL 的重叠候选。",
		NeedsSearch: true, DefaultLimit: 20, DefaultMinImpr: 100,
	},
	{
		ID: "index-coverage", Category: "monitoring",
		TitleKey: "rptIndexCov", TitleFallback: "索引覆盖信号",
		DescKey: "rptIndexDesc", DescFallback: "对比收录快照、Sitemap 与 GSC 页面曝光，生成复核候选。",
		DefaultLimit: 20, DefaultMinImpr: 0,
	},
	{
		ID: "audit-page", Category: "technical",
		TitleKey: "rptAuditPage", TitleFallback: "单页 SEO 体检",
		DescKey: "rptAuditDesc", DescFallback: "抓取一个 URL，检查响应、元数据、canonical 与页面规则。",
		NeedsURL: true, DefaultLimit: 20, DefaultMinImpr: 0,
	},
}

// ReportCatalog 返回报告目录副本。
func ReportCatalog() []seodto.ReportCard {
	out := make([]seodto.ReportCard, len(seoReportCatalog))
	copy(out, seoReportCatalog)
	return out
}

func reportCardOf(id string) (seodto.ReportCard, bool) {
	for _, card := range seoReportCatalog {
		if card.ID == id {
			return card, true
		}
	}
	return seodto.ReportCard{}, false
}
