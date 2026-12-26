package aiservice

import (
	"strings"

	json "go_wp/pkg/jsonx"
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
