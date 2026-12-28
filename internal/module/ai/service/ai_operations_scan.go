package aiservice

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

const (
	operationSales     = "/api/v1/orders/metrics/daily"
	operationTraffic   = "/api/v1/analytics/summary"
	operationSEO       = "/api/v1/seo/audit"
	operationProducts  = "/api/v1/products"
	operationInventory = "/api/v1/inventory/alerts"
	productSample      = 50
)

var operationReadPaths = map[string]string{
	"orders":    operationSales,
	"analytics": operationTraffic,
	"seo":       operationSEO,
	"products":  operationProducts,
	"inventory": operationInventory,
}

// OperationSignal 仅包含可归档和比较的汇总证据。缺失值与真实零分开，日期按 UTC 闭区间。
type OperationSignal struct {
	Source        string  `json:"source"`
	Metric        string  `json:"metric"`
	Status        string  `json:"status"`
	Goal          string  `json:"goal"`
	Unit          string  `json:"unit"`
	Currency      string  `json:"currency,omitempty"`
	From          string  `json:"from,omitempty"`
	To            string  `json:"to,omitempty"`
	PreviousFrom  string  `json:"previousFrom,omitempty"`
	PreviousTo    string  `json:"previousTo,omitempty"`
	Value         int64   `json:"value"`
	HasValue      bool    `json:"hasValue"`
	Previous      int64   `json:"previous"`
	HasPrevious   bool    `json:"hasPrevious"`
	Difference    int64   `json:"difference"`
	HasDifference bool    `json:"hasDifference"`
	Percent       float64 `json:"percent"`
	HasPercent    bool    `json:"hasPercent"`
	Sample        int64   `json:"sample"`
	HasSample     bool    `json:"hasSample"`
	Partial       bool    `json:"partial"`
	Direction     string  `json:"direction,omitempty"`
	Priority      string  `json:"priority"`
	Advice        string  `json:"advice,omitempty"`
	Actionable    bool    `json:"actionable"`
}

// 所有指标共享同一个来源清单，单项复查不接受调用者传入的路径。
var operationMetrics = []struct{ source, metric, unit, goal, advice string }{
	{"orders", "orders", "orders", "increase", "checkOrders"},
	{"orders", "paidOrders", "orders", "increase", "checkPayment"},
	{"orders", "netSalesCents", "cents", "increase", "checkRevenue"},
	{"analytics", "views", "views", "increase", "checkTraffic"},
	{"analytics", "visitors", "", "increase", "checkTraffic"},
	{"seo", "notIndexed", "urls", "decrease", "checkIndex"},
	{"products", "draftProducts", "products", "decrease", "reviewDrafts"},
	{"inventory", "outOfStock", "stockRows", "decrease", "replenish"},
	{"inventory", "lowStock", "stockRows", "decrease", "checkReserved"},
}

func readOperation(ctx context.Context, tools ToolProvider, scope overviewScope, path string, query map[string]any) (ToolRunResult, error) {
	if err := ctx.Err(); err != nil {
		return ToolRunResult{}, err
	}
	data, err := json.Marshal(callAPIArgs{Method: http.MethodGet, ProjectID: scope.Project, Path: path, Query: query})
	if err != nil {
		return ToolRunResult{}, err
	}
	return tools.Run(ctx, scope.Owner, "call_api", string(data))
}

func decodeOperation(res ToolRunResult, dst any) bool {
	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	return json.Unmarshal([]byte(res.Text), &env) == nil && env.Code == http.StatusOK && len(env.Data) > 0 && string(env.Data) != "null" && json.Unmarshal(env.Data, dst) == nil
}

func scanOperations(ctx context.Context, tools ToolProvider, uid int64, project, site string) []OperationSignal {
	return scanOperationSources(ctx, tools, overviewScope{uid, project, site}, "")
}

func rescanOperation(ctx context.Context, tools ToolProvider, uid int64, project, site, metric string) OperationSignal {
	if metric != "" {
		one := scanOperationSources(ctx, tools, overviewScope{uid, project, site}, metric)
		if len(one) == 1 {
			return one[0]
		}
	}
	return OperationSignal{Status: "forbidden", Priority: "normal"}
}

func scanOperationSources(ctx context.Context, tools ToolProvider, scope overviewScope, metric string) []OperationSignal {
	now := time.Now().UTC()
	today := now.Format(time.DateOnly)
	out := make([]OperationSignal, 0, len(operationMetrics))
	source := ""
	for _, spec := range operationMetrics {
		if metric != "" {
			if metric != spec.metric {
				continue
			}
			source = spec.source
		}
		out = append(out, OperationSignal{Source: spec.source, Metric: spec.metric, Unit: spec.unit, Goal: spec.goal, Priority: "normal", Status: "forbidden"})
	}
	bound, hasScope := ctx.Value(overviewKey{}).(overviewScope)
	if len(out) == 0 || scope.Owner <= 0 || scope.Project == "" || strings.TrimSpace(scope.Project) != scope.Project || strings.TrimSpace(scope.Site) != scope.Site || hasScope && bound != scope {
		return out
	}
	ctx = WithToolExecutionMode(WithOverview(ctx, scope.Owner, scope.Project, scope.Site), ExecModeReadOnly)
	var report businessReport
	if tools != nil && (source == "" || source == "orders" || source == "analytics") {
		// 检测按来源返回部分结果。调用异常已映射为对应来源的 failed，不向外传内部错误原文。
		report, _ = readBusinessReport(ctx, tools, scope, now.AddDate(0, 0, -1), 7, source)
	}
	// 同一轮的缺货与预留预警共用一次授权、一个时点的库存统计，不跨轮缓存。
	results := map[string]ToolRunResult{}
	for i := range out {
		s := &out[i]
		s.Status = "failed"
		period := s.Source == "orders" || s.Source == "analytics"
		if !period && scope.Site != "" {
			s.Status = "skipped"
			continue
		}
		if tools == nil || ctx.Err() != nil {
			continue
		}
		if period {
			s.fromReport(report)
			continue
		}
		res, ok := results[s.Source]
		if !ok {
			var query map[string]any
			if s.Source == "products" {
				query = map[string]any{"page": 1, "size": productSample + 1}
			}
			var err error
			res, err = readOperation(ctx, tools, scope, operationReadPaths[s.Source], query)
			if err != nil || ctx.Err() != nil {
				res = ToolRunResult{Status: aienums.ToolCallStatusFailed}
			}
			results[s.Source] = res
		}
		if res.Status == aienums.ToolCallStatusForbidden {
			s.Status = "forbidden"
			continue
		}
		if res.Status != aienums.ToolCallStatusOK {
			continue
		}
		switch s.Source {
		case "seo":
			s.fromIndex(res, scope.Project, today)
		case "products":
			s.fromProducts(res, today)
		case "inventory":
			var a stockAlert
			if decodeOperation(res, &a) && a.valid(scope.Project) {
				s.fromStock(a, today)
			}
		}
	}
	return out
}

func (s *OperationSignal) classify(alert, high bool) {
	s.Status, s.HasValue = "success", true
	s.Advice = "watch"
	if !alert {
		return
	}
	s.Actionable = !s.Partial
	s.Priority = "medium"
	if high {
		s.Priority = "high"
	}
	for _, spec := range operationMetrics {
		if s.Metric == spec.metric {
			s.Advice = spec.advice
			return
		}
	}
}

func (s *OperationSignal) fromReport(r businessReport) {
	status := r.SalesStatus
	if s.Source == "analytics" {
		status = r.TrafficStatus
	}
	if status == aienums.ToolCallStatusForbidden {
		s.Status = "forbidden"
		return
	}
	if status != aienums.ToolCallStatusOK {
		return
	}
	c, p := r.Current, r.Previous
	s.From, s.To = c.From, c.To
	s.PreviousFrom, s.PreviousTo = p.From, p.To
	var base int64
	if s.Source == "orders" {
		if c.Sales.Orders == 0 && p.Sales.Orders == 0 {
			s.Status, s.Advice = "empty", "collectSales"
			return
		}
		base = p.Sales.Orders
		switch s.Metric {
		case "orders":
			s.Value, s.Previous = c.Sales.Orders, p.Sales.Orders
		case "paidOrders":
			s.Value, s.Previous = c.Sales.Paid, p.Sales.Paid
		case "netSalesCents":
			s.Value, s.Previous, s.Currency = c.Sales.Net, p.Sales.Net, r.Currency
		}
	} else {
		if c.Traffic.Views == 0 && p.Traffic.Views == 0 {
			s.Status, s.Advice = "empty", "collectTraffic"
			return
		}
		base = p.Traffic.Views
		if s.Metric == "visitors" {
			s.Unit, s.Value = c.Metric, c.Traffic.Visitors
			if c.Metric != p.Metric {
				s.PreviousFrom, s.PreviousTo = "", ""
				s.classify(false, false)
				return
			}
			s.Previous = p.Traffic.Visitors
		} else {
			s.Value, s.Previous = c.Traffic.Views, p.Traffic.Views
		}
	}
	s.HasPrevious = true
	if change, ok := r.Changes[s.Metric]; ok {
		s.Difference, s.HasDifference = change.Difference, true
		if change.Percent != nil {
			s.Percent, s.HasPercent = *change.Percent, true
		}
	}
	s.Direction = "flat"
	if s.Value > s.Previous {
		s.Direction = "up"
	} else if s.Value < s.Previous {
		s.Direction = "down"
	}
	// 周环比降幅达到两成需要核查；归零或在较大样本下腰斩优先处理。
	// 两期成交都为零时也能发现有订单却未成交，不能因变化率未定义而漏报。
	noPaid := s.Metric == "paidOrders" && c.Sales.Orders >= 3 && c.Sales.Paid == 0
	// 阈值按原始整数比较，不用已经四舍五入的展示百分比。至少下降 ceil(基期/5)。
	drop := s.HasPercent && s.Value <= s.Previous-(1+(s.Previous-1)/5)
	s.classify(drop || noPaid, s.Value == 0 || base >= 5 && s.Value <= s.Previous/2)
}

type stockAlert struct {
	Project string `json:"projectId"`
	Total   *int64 `json:"total"`
	Out     *int64 `json:"outOfStock"`
	Low     *int64 `json:"lowStock"`
	Alert   *int64 `json:"alert"`
}

func (a stockAlert) valid(project string) bool {
	return a.Project == project && a.Total != nil && a.Out != nil && a.Low != nil && a.Alert != nil && *a.Out >= 0 && *a.Low >= 0 && *a.Low <= *a.Total && *a.Out <= *a.Total-*a.Low && *a.Out+*a.Low == *a.Alert
}

func (s *OperationSignal) fromStock(a stockAlert, day string) {
	s.From, s.To = day, day
	if *a.Total == 0 {
		s.Status, s.Advice = "empty", "trackStock"
		return
	}
	s.Sample, s.HasSample = *a.Total, true
	s.Value = *a.Low
	if s.Metric == "outOfStock" {
		s.Value = *a.Out
	}
	s.classify(s.Value > 0, s.Metric == "outOfStock")
}

func (s *OperationSignal) fromIndex(res ToolRunResult, project, today string) {
	var audit struct {
		Project  string `json:"projectId"`
		Indexing *struct {
			HasSnapshot                *bool
			ReportDate                 string
			Indexed, NotIndexed, Total *int64
		} `json:"indexing"`
	}
	if !decodeOperation(res, &audit) || audit.Project != project || audit.Indexing == nil || audit.Indexing.HasSnapshot == nil {
		return
	}
	i := audit.Indexing
	if !*i.HasSnapshot {
		s.Status, s.Advice = "empty", "collectIndex"
		return
	}
	if _, err := utils.ParseDateOnlyUTC(i.ReportDate); err != nil || len(i.ReportDate) != len(time.DateOnly) || i.ReportDate > today || i.Indexed == nil || i.NotIndexed == nil || i.Total == nil ||
		*i.Indexed < 0 || *i.NotIndexed < 0 || *i.Indexed > *i.Total || *i.NotIndexed != *i.Total-*i.Indexed {
		return
	}
	s.From, s.To = i.ReportDate, i.ReportDate
	if *i.Total == 0 {
		s.Status, s.Advice = "empty", "collectIndex"
		return
	}
	s.Value, s.Sample, s.HasSample = *i.NotIndexed, *i.Total, true
	s.classify(s.Value > 0, s.Value >= s.Sample-s.Value)
}

func (s *OperationSignal) fromProducts(res ToolRunResult, day string) {
	s.From, s.To = day, day
	if !res.projectedList {
		var empty []json.RawMessage
		if decodeOperation(res, &empty) && len(empty) == 0 {
			s.Status, s.Advice = "empty", "addProducts"
		}
		return
	}
	// 多取一条判定是否仅覆盖样本，不把分页首屏冒充全工程。
	var data struct {
		Columns []string            `json:"columns"`
		Rows    [][]json.RawMessage `json:"rows"`
	}
	if json.Unmarshal([]byte(res.Text), &data) != nil || len(data.Rows) == 0 || len(data.Rows) > productSample+1 {
		return
	}
	col := slices.Index(data.Columns, "status")
	if col < 0 {
		return
	}
	var drafts int64
	for _, row := range data.Rows[:min(len(data.Rows), productSample)] {
		var status string
		if len(row) != len(data.Columns) || json.Unmarshal(row[col], &status) != nil {
			return
		}
		switch status {
		case "draft":
			drafts++
		case "published", "archived":
		default:
			return
		}
	}
	s.Value, s.Sample, s.HasSample = drafts, int64(min(len(data.Rows), productSample)), true
	s.Partial = len(data.Rows) > productSample
	s.classify(drafts > 0, false)
}
