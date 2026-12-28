package aiservice

import (
	"fmt"
	"math"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

// 工作流只消费网关授权后的统计值。即使后端增加订单明细、来源地址、抓取记录等字段，
// 也不会随数据响应整体进入模型。保留字段缺失和合法零值的区别。
func projectWorkflowData(source string, res ToolRunResult) workflowFinding {
	failed := workflowFinding{status: "failed"}
	empty := workflowFinding{status: "empty"}
	if source == "pages" && res.projectedList {
		return workflowFinding{"success", res.Text}
	}
	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal([]byte(res.Text), &env) != nil || env.Code != 200 || len(env.Data) == 0 {
		return failed
	}
	if source == "pages" {
		if string(env.Data) == "[]" || string(env.Data) == "null" {
			return empty
		}
		return failed
	}
	var projection any
	switch source {
	case "orders":
		var totals struct {
			Total     *int64           `json:"total"`
			Counts    map[string]int64 `json:"counts"`
			CountsAll *int64           `json:"countsAll"`
			From      string           `json:"from"`
			To        string           `json:"to"`
		}
		if json.Unmarshal(env.Data, &totals) != nil || totals.Total == nil {
			return failed
		}
		projection = totals
	case "analytics":
		var visits struct {
			From     string `json:"from"`
			To       string `json:"to"`
			Total    *int64 `json:"total"`
			Visitors *int64 `json:"visitors"`
			Daily    []struct {
				Day             string
				Views, Visitors int64
			} `json:"daily"`
		}
		if json.Unmarshal(env.Data, &visits) != nil || visits.Total == nil || visits.Visitors == nil {
			return failed
		}
		if len(visits.Daily) > 14 {
			visits.Daily = visits.Daily[len(visits.Daily)-14:]
		}
		projection = visits
	case "overview":
		var data struct {
			Range                                       struct{ From, To string }
			OrdersReady, CustomersReady, AnalyticsReady bool
			CurrencySymbol                              string
			KPI                                         map[string]json.RawMessage
		}
		if json.Unmarshal(env.Data, &data) != nil || data.KPI == nil || !(data.OrdersReady || data.CustomersReady || data.AnalyticsReady) {
			return failed
		}
		keep := make(map[string]json.RawMessage)
		include := func(keys string) {
			for _, key := range strings.Fields(keys) {
				if raw, ok := data.KPI[key]; ok {
					keep[key] = raw
				}
			}
		}
		if data.OrdersReady {
			include("RangeOrders RangeSalesCents AOVCents RangeItems ShipPendingCount PendingCount PaidOrders TotalOrders")
		}
		if data.AnalyticsReady {
			include("PageViews UniqueVisitors ArticleViews")
		}
		if data.AnalyticsReady && data.OrdersReady {
			include("ConversionRatePct")
		}
		if data.CustomersReady {
			include("OrderingCustomers NewCustomers ReturningCustomers RepurchaseRatePct")
		}
		if len(keep) == 0 {
			return failed
		}
		data.KPI = keep
		projection = data
	case "seo":
		var audit struct {
			Indexing *struct {
				HasSnapshot                          bool
				ReportDate                           string
				Indexed, NotIndexed, Total, URLCount int64
			} `json:"indexing"`
			Sitemap *struct {
				HasSync            bool
				Status, ObservedAt string
				URLCount           int64
			} `json:"sitemap"`
			Crawl *struct{ HasRun, HasFindings, Running bool } `json:"crawl"`
		}
		if json.Unmarshal(env.Data, &audit) != nil || (audit.Indexing == nil && audit.Sitemap == nil && audit.Crawl == nil) {
			return failed
		}
		if audit.Indexing != nil && !audit.Indexing.HasSnapshot {
			audit.Indexing = nil
		}
		if audit.Sitemap != nil && !audit.Sitemap.HasSync {
			audit.Sitemap = nil
		}
		if audit.Crawl != nil && !audit.Crawl.HasRun && !audit.Crawl.Running {
			audit.Crawl = nil
		}
		if audit.Indexing == nil && audit.Sitemap == nil && audit.Crawl == nil {
			return empty
		}
		projection = audit
	default:
		return failed
	}
	raw, err := json.Marshal(projection)
	if err != nil {
		return failed
	}
	return workflowFinding{"success", string(raw)}
}

// teamMetricWindow 是同一轮团队取证的 UTC 日期闭区间，不接收模型指定的范围。
type teamMetricWindow struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func completeTeamWeek(now time.Time) *teamMetricWindow {
	today := now.UTC()
	return &teamMetricWindow{From: today.AddDate(0, 0, -7).Format(time.DateOnly), To: today.AddDate(0, 0, -1).Format(time.DateOnly)}
}

func (w *teamMetricWindow) policy(scope overviewScope) string {
	target := "当前工程（未限定站点）"
	if scope.Site != "" {
		target = "当前选定站点（订单按来源站点）"
	}
	return fmt.Sprintf("订单与流量的取证范围为%s，UTC %s 至 %s（含首尾，最近七个完整日）。只引用成功来源，注明实际日期。若用户指定范围不同，明确该范围尚未查询，不能用默认七日回答或外推。总览另有日期，仅作背景。订单数按创建日统计，成交订单按当前状态归到创建日，均不代表转化人数。pageViews 是浏览量，visitors 按 visitorsMetric 区分窗口去重访客 unique 和访客人日 visitor_days。不能把日访客相加当作独立访客，缺少日期样本时不能填零。不得用 PV 当访客、订单数当转化量或计算转化率。", target, w.From, w.To)
}

func (w *teamMetricWindow) project(source string, scope overviewScope, res ToolRunResult) workflowFinding {
	failed := workflowFinding{status: "failed"}
	empty := workflowFinding{status: "empty"}
	var projection any
	switch source {
	case "orders":
		var sales dailySales
		if !decodeOperation(res, &sales) || sales.Project != scope.Project || sales.Site != scope.Site || sales.From != w.From || sales.To != w.To {
			return failed
		}
		if len(sales.Points) == 0 {
			return empty
		}
		start, err := utils.ParseDateOnlyUTC(w.From)
		if err != nil || len(w.From) != len(time.DateOnly) || len(sales.Points) != 7 {
			return failed
		}
		type orderDay struct {
			Day    string `json:"day"`
			Orders int64  `json:"orderCount"`
			Paid   int64  `json:"paidOrderCount"`
		}
		daily := make([]orderDay, 0, len(sales.Points))
		var orders, paid int64
		for i, d := range sales.Points {
			if d.Day != start.AddDate(0, 0, i).Format(time.DateOnly) || d.Orders == nil || d.Paid == nil || *d.Orders < 0 || *d.Paid < 0 || *d.Paid > *d.Orders || orders > math.MaxInt64-*d.Orders {
				return failed
			}
			orders += *d.Orders
			paid += *d.Paid
			daily = append(daily, orderDay{d.Day, *d.Orders, *d.Paid})
		}
		projection = struct {
			*teamMetricWindow
			Orders int64      `json:"orderCount"`
			Paid   int64      `json:"paidOrderCount"`
			Daily  []orderDay `json:"daily"`
		}{w, orders, paid, daily}
	case "analytics":
		var visits trafficPeriod
		if !decodeOperation(res, &visits) || visits.Project != scope.Project || visits.Site != scope.Site || visits.From != w.From || visits.To != w.To || visits.Views == nil || visits.Visitors == nil || *visits.Views < 0 || *visits.Visitors < 0 || *visits.Visitors > *visits.Views || (visits.Metric != "unique" && visits.Metric != "visitor_days") {
			return failed
		}
		// 汇总可能没有可用明细；没有日期样本时不能将默认零值当成已验证流量。
		if len(visits.Daily) == 0 && *visits.Views == 0 {
			return empty
		}
		if len(visits.Daily) > 7 {
			return failed
		}
		var total int64
		seen := make(map[string]bool)
		for _, d := range visits.Daily {
			if _, err := utils.ParseDateOnlyUTC(d.Day); err != nil || len(d.Day) != len(time.DateOnly) || d.Day < w.From || d.Day > w.To || seen[d.Day] || d.Views == nil || d.Visitors == nil || *d.Views < 0 || *d.Visitors < 0 || *d.Visitors > *d.Views || total > math.MaxInt64-*d.Views {
				return failed
			}
			seen[d.Day] = true
			total += *d.Views
		}
		if total != *visits.Views {
			return failed
		}
		projection = map[string]any{
			"from": w.From, "to": w.To, "pageViews": *visits.Views, "visitors": *visits.Visitors,
			"visitorsMetric": visits.Metric, "daily": visits.Daily,
		}
	default:
		return failed
	}
	raw, err := json.Marshal(projection)
	if err != nil {
		return failed
	}
	return workflowFinding{"success", string(raw)}
}
