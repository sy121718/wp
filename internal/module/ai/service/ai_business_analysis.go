package aiservice

import (
	"context"
	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
	"math"
	"time"
)

type saleMetrics struct {
	Orders int64 `json:"orders"`
	Paid   int64 `json:"paidOrders"`
	Net    int64 `json:"netSalesCents"`
}
type trafficMetrics struct {
	Views    int64 `json:"views"`
	Visitors int64 `json:"visitors"`
}
type businessDay struct {
	Day     string          `json:"day"`
	Sales   *saleMetrics    `json:"sales,omitempty"`
	Traffic *trafficMetrics `json:"traffic,omitempty"`
}
type businessPeriod struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Sales   *saleMetrics    `json:"sales,omitempty"`
	Traffic *trafficMetrics `json:"traffic,omitempty"`
	Metric  string          `json:"visitorsMetric,omitempty"`
}
type metricChange struct {
	Difference int64    `json:"difference"`
	Percent    *float64 `json:"percent,omitempty"`
}
type businessReport struct {
	Changes map[string]metricChange `json:"changes"`

	Project       string                 `json:"projectId"`
	Site          string                 `json:"siteId,omitempty"`
	Currency      string                 `json:"currency,omitempty"`
	Current       businessPeriod         `json:"current"`
	Previous      businessPeriod         `json:"previous"`
	Daily         []businessDay          `json:"daily"`
	SalesStatus   aienums.ToolCallStatus `json:"salesStatus"`
	TrafficStatus aienums.ToolCallStatus `json:"trafficStatus"`
}

// 只取固定的已授权汇总端点，不向模型转发路径、来源排行、客户或订单明细。
func (p *OpenAPIToolProvider) businessAnalysis(ctx context.Context, uid int64, args string) (ToolRunResult, error) {
	scope, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || scope.Owner != uid || uid <= 0 || scope.Project == "" {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "需先选择有权限的工程或站点。"}, nil
	}
	input := struct {
		Days int    `json:"days"`
		End  string `json:"endDate"`
	}{Days: 7}
	bad := ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "days 应为 1 到 31，endDate 应为不晚于今天的 UTC 日期 YYYY-MM-DD。"}
	if json.Unmarshal([]byte(args), &input, json.RejectUnknownMembers(true)) != nil || input.Days < 1 || input.Days > 31 {
		return bad, nil
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	end := today.AddDate(0, 0, -1)
	if input.End != "" {
		var err error
		if end, err = utils.ParseDateOnlyUTC(input.End); err != nil || end.After(today) || end.Year() < 1970 {
			return bad, nil
		}
	}
	n := input.Days
	date := func(offset int) string { return end.AddDate(0, 0, offset).Format(time.DateOnly) }
	out := businessReport{Project: scope.Project, Site: scope.Site, Current: businessPeriod{From: date(1 - n), To: date(0)}, Previous: businessPeriod{From: date(1 - 2*n), To: date(-n)}, Daily: make([]businessDay, n)}
	for i := range out.Daily {
		out.Daily[i].Day = date(1 - n + i)
	}
	read := func(path, from, to string, dst any) (aienums.ToolCallStatus, error) {
		data, err := json.Marshal(callAPIArgs{Method: "GET", Path: path, Query: map[string]any{"from": from, "to": to}})
		if err != nil {
			return aienums.ToolCallStatusFailed, err
		}
		r, err := p.runCallAPI(ctx, uid, string(data))
		if err != nil || r.Status != aienums.ToolCallStatusOK {
			return r.Status, err
		}
		if json.Unmarshal([]byte(r.Text), dst) != nil {
			return aienums.ToolCallStatusFailed, nil
		}
		return r.Status, nil
	}
	var sales struct {
		Data dailySales `json:"data"`
	}
	var err error
	out.SalesStatus, err = read("/api/v1/orders/metrics/daily", out.Previous.From, out.Current.To, &sales)
	if err != nil {
		return ToolRunResult{}, err
	}
	if out.SalesStatus == aienums.ToolCallStatusOK && !out.includeSales(sales.Data) {
		out.SalesStatus = aienums.ToolCallStatusFailed
	}
	var current, previous struct {
		Data trafficPeriod `json:"data"`
	}
	out.TrafficStatus, err = read("/api/v1/analytics/summary", out.Current.From, out.Current.To, &current)
	if err != nil {
		return ToolRunResult{}, err
	}
	// 两个窗口分别统计访客，绝不将每天的 UV 相加冒充窗口内去重数。
	if out.TrafficStatus == aienums.ToolCallStatusOK {
		out.TrafficStatus, err = read("/api/v1/analytics/summary", out.Previous.From, out.Previous.To, &previous)
		if err != nil {
			return ToolRunResult{}, err
		}
		if out.TrafficStatus == aienums.ToolCallStatusOK && !out.includeTraffic(current.Data, previous.Data) {
			out.TrafficStatus = aienums.ToolCallStatusFailed
		}
	}
	if out.Current.Sales == nil && out.Current.Traffic == nil {
		status := aienums.ToolCallStatusFailed
		if out.SalesStatus == aienums.ToolCallStatusForbidden && out.TrafficStatus == aienums.ToolCallStatusForbidden {
			status = aienums.ToolCallStatusForbidden
		}
		return ToolRunResult{Status: status, Text: "未取得授权范围内的订单或流量指标，不能当作零值。"}, nil
	}
	out.comparePeriods()
	data, err := json.Marshal(out)
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: string(data)}, err
}

type dailySales struct {
	Project  string `json:"projectId"`
	Site     string `json:"sourceSiteId"`
	Currency string `json:"currency"`
	From     string `json:"from"`
	To       string `json:"to"`
	Points   []struct {
		Day    string `json:"day"`
		Orders int64  `json:"orderCount"`
		Paid   int64  `json:"paidOrderCount"`
		Net    int64  `json:"netSales"`
	} `json:"points"`
}

func (out *businessReport) includeSales(s dailySales) bool {
	n := len(out.Daily)
	if s.Project != out.Project || s.Site != out.Site || s.From != out.Previous.From || s.To != out.Current.To || len(s.Points) != 2*n || s.Currency == "" {
		return false
	}
	var previous, current saleMetrics
	first, err := utils.ParseDateOnlyUTC(s.From)
	if err != nil {
		return false
	}
	for i, v := range s.Points {
		if v.Day != first.AddDate(0, 0, i).Format(time.DateOnly) || v.Orders < 0 || v.Paid < 0 || v.Paid > v.Orders {
			return false
		}
		period := &previous
		if i >= n {
			period = &current
			if v.Day != out.Daily[i-n].Day {
				return false
			}
		}
		if period.Orders > math.MaxInt64-v.Orders || v.Net > 0 && period.Net > math.MaxInt64-v.Net || v.Net < 0 && period.Net < math.MinInt64-v.Net {
			return false
		}
		period.Orders += v.Orders
		period.Paid += v.Paid
		period.Net += v.Net
	}
	out.Currency = s.Currency
	out.Previous.Sales, out.Current.Sales = &previous, &current
	for i, v := range s.Points[n:] {
		out.Daily[i].Sales = &saleMetrics{v.Orders, v.Paid, v.Net}
	}
	return true
}

type trafficPeriod struct {
	Project  string `json:"projectId"`
	Site     string `json:"siteId"`
	From     string `json:"from"`
	To       string `json:"to"`
	Views    int64  `json:"total"`
	Visitors int64  `json:"visitors"`
	Metric   string `json:"visitorsMetric"`
	Daily    []struct {
		Day      string `json:"day"`
		Views    int64  `json:"views"`
		Visitors int64  `json:"visitors"`
	} `json:"daily"`
}

func (out *businessReport) includeTraffic(c, p trafficPeriod) bool {
	valid := func(r trafficPeriod, w businessPeriod) bool {
		return r.Project == out.Project && r.Site == out.Site && r.From == w.From && r.To == w.To && (r.Metric == "unique" || r.Metric == "visitor_days")
	}
	if !valid(c, out.Current) || !valid(p, out.Previous) {
		return false
	}

	days := make(map[string]trafficMetrics, len(c.Daily))
	var total int64
	for _, d := range c.Daily {
		if _, exists := days[d.Day]; exists || d.Day < c.From || d.Day > c.To || d.Views < 0 || d.Visitors < 0 || total > math.MaxInt64-d.Views {
			return false
		}
		total += d.Views
		days[d.Day] = trafficMetrics{d.Views, d.Visitors}
	}
	if total != c.Views {
		return false
	}
	out.Current.Traffic, out.Current.Metric = &trafficMetrics{c.Views, c.Visitors}, c.Metric
	out.Previous.Traffic, out.Previous.Metric = &trafficMetrics{p.Views, p.Visitors}, p.Metric
	for i, d := range out.Daily {
		v := days[d.Day]
		out.Daily[i].Traffic = &v
	}
	return true
}

// 差额保持整数；基期非正数时省略变化率，去重访客和访客人日不可比较。
func (out *businessReport) comparePeriods() {
	out.Changes = make(map[string]metricChange)
	set := func(key string, current, previous int64) {
		if previous > 0 && current < math.MinInt64+previous || previous < 0 && current > math.MaxInt64+previous {
			return
		}
		change := metricChange{Difference: current - previous}
		if previous > 0 {
			pct := math.Round(float64(change.Difference)/float64(previous)*10000) / 100
			change.Percent = &pct
		}
		out.Changes[key] = change
	}
	current, previous := out.Current, out.Previous
	if a, b := current.Sales, previous.Sales; a != nil && b != nil {
		set("orders", a.Orders, b.Orders)
		set("paidOrders", a.Paid, b.Paid)
		set("netSalesCents", a.Net, b.Net)
	}
	if a, b := current.Traffic, previous.Traffic; a != nil && b != nil {
		set("views", a.Views, b.Views)
		if current.Metric == previous.Metric {
			set("visitors", a.Visitors, b.Visitors)
		}
	}
}
