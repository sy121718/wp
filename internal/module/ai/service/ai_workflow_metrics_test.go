package aiservice

import (
	"context"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	json "go_wp/pkg/jsonx"
)

func TestTeamMetricsWeekAndScope(t *testing.T) {
	// UTC 仍在 1 月 1 日，覆盖跨月、跨年以及服务器时区差异。
	w := completeTeamWeek(time.Date(2027, 1, 2, 1, 0, 0, 0, time.FixedZone("east", 8*3600)))
	if w.From != "2026-12-25" || w.To != "2026-12-31" {
		t.Fatalf("完整 UTC 日计算错误：%+v", w)
	}
	for _, site := range []string{"", "s"} {
		ctx := WithOverview(context.Background(), 7, "p", site)
		tools := &operationFixture{t: t, site: site}
		tools.modify = func(path string, data map[string]any) {
			if path == operationSales {
				data["points"] = data["points"].([]any)[:7]
				data["countsAll"] = 98765
				data["counts"] = map[string]int{"pending": 98765}
			} else {
				data["visitorsMetric"] = "visitor_days"
				data["paths"] = []string{"private"}
			}
		}
		req := aidto.SendMessageReq{Team: true, UserID: 7, UserText: "对比上月订单与流量"}
		r := newWorkflowRun(ctx, &SessionService{tools: tools}, req, taskTurn{}, 0, 0, nil)
		if r.metrics == nil || !strings.Contains(r.researchGuide, "范围不同") || !strings.Contains(r.researchGuide, "转化率") || !strings.Contains(r.researchGuide, "visitor_days") {
			t.Fatalf("缺少日期和指标口径：%s", r.researchGuide)
		}
		r.metrics = w
		for source, field := range map[string]string{"orders": "sourceSiteId", "analytics": "siteId"} {
			name, raw := r.workflowTool(source, req.UserText)
			args := raw.(callAPIArgs)
			if name != "call_api" || args.Path != operationReadPaths[source] || args.ProjectID != "p" || args.Query["from"] != w.From || args.Query["to"] != w.To {
				t.Fatalf("查询参数错误：%+v", args)
			}
			val, hasSite := args.Query[field]
			if (site != "") != hasSite || hasSite && val != site {
				t.Fatalf("站点范围错误：%+v", args)
			}
			result := r.inspect(ctx, source)
			if result.status != "success" || !strings.Contains(result.text, w.From) || !strings.Contains(result.text, w.To) || strings.Contains(result.text, "private") || strings.Contains(result.text, "98765") {
				t.Fatalf("证据范围或字段越界：%+v", result)
			}
			var facts map[string]any
			if err := json.Unmarshal([]byte(result.text), &facts); err != nil {
				t.Fatal(err)
			}
			if source == "orders" && (!strings.Contains(result.text, `"orderCount":8`) || !strings.Contains(result.text, `"paidOrderCount":8`)) {
				t.Fatalf("订单计算有误：%+v", facts)
			}
			if source == "analytics" && (facts["visitorsMetric"] != "visitor_days" || facts["pageViews"] == nil || facts["visitors"] == nil) {
				t.Fatalf("访客指标有误：%+v", facts)
			}
		}
		if got := r.inspect(WithOverview(context.Background(), 7, "p", "other"), "orders"); got.status != "forbidden" || len(tools.calls) != 2 {
			t.Fatalf("跨站点或额外调用：%+v %v", got, tools.calls)
		}
	}
}

func TestTeamMetricsRejectInvalidEvidence(t *testing.T) {
	for _, tc := range []struct {
		source, key string
		value       any
		status      string
	}{
		{"orders", "points", []any{}, "empty"},
		{"orders", "points", []any{map[string]any{"day": "2024-01-01", "orderCount": 1}}, "failed"},
		{"orders", "sourceSiteId", "", "failed"},
		{"orders", "projectId", "p2", "failed"},
		{"orders", "from", "2024-01-01", "failed"},
		{"analytics", "to", "2024-01-01", "failed"},
		{"analytics", "projectId", "p2", "failed"},
		{"analytics", "siteId", "", "failed"},
		{"analytics", "visitorsMetric", "unknown", "failed"},
		{"analytics", "daily", nil, "failed"},
		{"analytics", "visitors", nil, "failed"},
	} {
		t.Run(tc.source+"_"+tc.key, func(t *testing.T) {
			ctx := WithOverview(context.Background(), 7, "p", "s")
			tools := &operationFixture{t: t, site: "s", modify: func(path string, data map[string]any) {
				if path == operationSales {
					data["points"] = data["points"].([]any)[:7]
				}
				data[tc.key] = tc.value
			}}
			r := newWorkflowRun(ctx, &SessionService{tools: tools}, aidto.SendMessageReq{Team: true, UserID: 7, Specialist: "analyst"}, taskTurn{}, 0, 0, nil)
			if got := r.inspect(ctx, tc.source); got.status != tc.status || got.text != "" {
				t.Fatalf("不合格证据被采用：%+v", got)
			}
		})
	}
}

func TestTeamMetricsOrdinaryWorkflowUnchanged(t *testing.T) {
	ctx := WithOverview(context.Background(), 7, "p", "s")
	ordinary := newWorkflowRun(ctx, nil, aidto.SendMessageReq{Workflow: "operations", UserID: 7}, taskTurn{}, 0, 0, nil)
	_, oldOrders := ordinary.workflowTool("orders", "")
	_, oldTraffic := ordinary.workflowTool("analytics", "")
	if ordinary.metrics != nil || oldOrders.(callAPIArgs).Path != "/api/v1/orders" || oldTraffic.(callAPIArgs).Query["from"] != nil {
		t.Fatal("普通流程不应改变默认查询")
	}
	supply := newWorkflowRun(ctx, nil, aidto.SendMessageReq{Team: true, UserID: 7, Specialist: "supply"}, taskTurn{}, 0, 0, nil)
	_, orders := supply.workflowTool("orders", "")
	if supply.metrics == nil || orders.(callAPIArgs).Path != operationSales {
		t.Fatal("供应链顾问应按同一口径取订单")
	}
}

func TestTeamMetricsEmptyAndExplicitZero(t *testing.T) {
	ctx := WithOverview(context.Background(), 7, "p", "s")
	tools := &operationFixture{t: t, site: "s"}
	r := newWorkflowRun(ctx, &SessionService{tools: tools}, aidto.SendMessageReq{Team: true, UserID: 7, Specialist: "analyst"}, taskTurn{}, 0, 0, nil)
	for _, dataPresent := range []bool{false, true} {
		tools.modify = func(path string, data map[string]any) {
			data["total"], data["visitors"] = 0, 0
			data["daily"] = []any{}
			if dataPresent {
				data["daily"] = []any{map[string]any{"day": data["from"], "views": 0, "visitors": 0}}
			}
		}
		got := r.inspect(ctx, "analytics")
		if dataPresent {
			if got.status != "success" || !strings.Contains(got.text, `"pageViews":0`) {
				t.Fatalf("合法零值丢失：%+v", got)
			}
		} else if got.status != "empty" || got.text != "" {
			t.Fatalf("缺失样本被当作零：%+v", got)
		}
	}
}
