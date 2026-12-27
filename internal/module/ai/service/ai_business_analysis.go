package aiservice

import (
	"context"
	"errors"
	"math"
	"regexp"
	"time"

	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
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
	out, err := readBusinessReport(ctx, p, scope, end, input.Days, "")
	if err != nil {
		return ToolRunResult{}, err
	}
	if out.Current.Sales == nil && out.Current.Traffic == nil {
		status := aienums.ToolCallStatusFailed
		if out.SalesStatus == aienums.ToolCallStatusForbidden && out.TrafficStatus == aienums.ToolCallStatusForbidden {
			status = aienums.ToolCallStatusForbidden
		}
		return ToolRunResult{Status: status, Text: "未取得授权范围内的订单或流量指标，不能当作零值。"}, nil
	}
	data, err := json.Marshal(out)
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: string(data)}, err
}

// 对话分析和经营检测共用相同的完整日、来源校验和比较规则。单项复查只访问对应来源。
func readBusinessReport(ctx context.Context, tools ToolProvider, scope overviewScope, end time.Time, n int, source string) (businessReport, error) {
	date := func(offset int) string { return end.AddDate(0, 0, offset).Format(time.DateOnly) }
	out := businessReport{Project: scope.Project, Site: scope.Site, Current: businessPeriod{From: date(1 - n), To: date(0)}, Previous: businessPeriod{From: date(1 - 2*n), To: date(-n)}, Daily: make([]businessDay, n)}
	for i := range out.Daily {
		out.Daily[i].Day = date(1 - n + i)
	}
	read := func(path, from, to string, dst any) (aienums.ToolCallStatus, error) {
		query := map[string]any{"from": from, "to": to}
		if path == operationTraffic {
			query["pathLimit"], query["rankLimit"] = 1, 1
		}
		r, err := readOperation(ctx, tools, scope, path, query)
		if err != nil {
			return aienums.ToolCallStatusFailed, err
		}
		if r.Status != aienums.ToolCallStatusOK {
			return r.Status, nil
		}
		if !decodeOperation(r, dst) {
			return aienums.ToolCallStatusFailed, nil
		}
		return r.Status, nil
	}
	var salesErr, trafficErr error
	if source == "" || source == "orders" {
		var sales dailySales
		out.SalesStatus, salesErr = read(operationSales, out.Previous.From, out.Current.To, &sales)
		if out.SalesStatus == aienums.ToolCallStatusOK && !out.includeSales(sales) {
			out.SalesStatus = aienums.ToolCallStatusFailed
		}
	}
	if source == "" || source == "analytics" {
		var current, previous trafficPeriod
		out.TrafficStatus, trafficErr = read(operationTraffic, out.Current.From, out.Current.To, &current)
		// 两个窗口分别统计访客，绝不将每天的 UV 相加冒充窗口内去重数。
		if out.TrafficStatus == aienums.ToolCallStatusOK {
			out.TrafficStatus, trafficErr = read(operationTraffic, out.Previous.From, out.Previous.To, &previous)
			if out.TrafficStatus == aienums.ToolCallStatusOK && !out.includeTraffic(current, previous) {
				out.TrafficStatus = aienums.ToolCallStatusFailed
			}
		}
	}
	out.comparePeriods()
	return out, errors.Join(salesErr, trafficErr)
}

var operationCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

type dailySales struct {
	Project  string `json:"projectId"`
	Site     string `json:"sourceSiteId"`
	Currency string `json:"currency"`
	From     string `json:"from"`
	To       string `json:"to"`
	Points   []struct {
		Day    string `json:"day"`
		Orders *int64 `json:"orderCount"`
		Paid   *int64 `json:"paidOrderCount"`
		Net    *int64 `json:"netSales"`
	} `json:"points"`
}

func (out *businessReport) includeSales(s dailySales) bool {
	n := len(out.Daily)
	if s.Project != out.Project || s.Site != out.Site || s.From != out.Previous.From || s.To != out.Current.To || len(s.Points) != 2*n || !operationCurrency.MatchString(s.Currency) {
		return false
	}
	var previous, current saleMetrics
	first, err := utils.ParseDateOnlyUTC(s.From)
	if err != nil {
		return false
	}
	for i, v := range s.Points {
		if v.Day != first.AddDate(0, 0, i).Format(time.DateOnly) || v.Orders == nil || v.Net == nil || v.Paid == nil || *v.Orders < 0 || *v.Paid < 0 || *v.Paid > *v.Orders {
			return false
		}
		period := &previous
		if i >= n {
			period = &current
			if v.Day != out.Daily[i-n].Day {
				return false
			}
		}
		if period.Orders > math.MaxInt64-*v.Orders || *v.Net > 0 && period.Net > math.MaxInt64-*v.Net || *v.Net < 0 && period.Net < math.MinInt64-*v.Net {
			return false
		}
		period.Orders += *v.Orders
		period.Paid += *v.Paid
		period.Net += *v.Net
	}
	out.Currency = s.Currency
	out.Previous.Sales, out.Current.Sales = &previous, &current
	for i, v := range s.Points[n:] {
		out.Daily[i].Sales = &saleMetrics{*v.Orders, *v.Paid, *v.Net}
	}
	return true
}

type trafficPeriod struct {
	Project  string `json:"projectId"`
	Site     string `json:"siteId"`
	From     string `json:"from"`
	To       string `json:"to"`
	Views    *int64 `json:"total"`
	Visitors *int64 `json:"visitors"`
	Metric   string `json:"visitorsMetric"`
	Daily    []struct {
		Day      string `json:"day"`
		Views    *int64 `json:"views"`
		Visitors *int64 `json:"visitors"`
	} `json:"daily"`
}

func (out *businessReport) includeTraffic(c, p trafficPeriod) bool {
	// 流量接口允许没有访问的日期不返回日行，但两个窗口的已返回行都必须与汇总吻合。
	period := func(r trafficPeriod, w businessPeriod) (map[string]trafficMetrics, bool) {
		if r.Project != out.Project || r.Site != out.Site || r.From != w.From || r.To != w.To || (r.Metric != "unique" && r.Metric != "visitor_days") ||
			r.Views == nil || r.Visitors == nil || *r.Views < 0 || *r.Visitors < 0 || *r.Visitors > *r.Views || r.Daily == nil || len(r.Daily) > len(out.Daily) {
			return nil, false
		}
		days := make(map[string]trafficMetrics, len(r.Daily))
		var total int64
		for _, d := range r.Daily {
			if _, err := utils.ParseDateOnlyUTC(d.Day); err != nil || d.Day < r.From || d.Day > r.To || d.Views == nil || d.Visitors == nil || *d.Views < 0 || *d.Visitors < 0 || *d.Visitors > *d.Views || total > math.MaxInt64-*d.Views {
				return nil, false
			}
			if _, exists := days[d.Day]; exists {
				return nil, false
			}
			total += *d.Views
			days[d.Day] = trafficMetrics{*d.Views, *d.Visitors}
		}
		return days, total == *r.Views
	}
	days, ok := period(c, out.Current)
	if !ok {
		return false
	}
	if _, ok = period(p, out.Previous); !ok {
		return false
	}
	out.Current.Traffic, out.Current.Metric = &trafficMetrics{*c.Views, *c.Visitors}, c.Metric
	out.Previous.Traffic, out.Previous.Metric = &trafficMetrics{*p.Views, *p.Visitors}, p.Metric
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
