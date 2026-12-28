package aiservice

import (
	"strings"
	"testing"
	"time"

	aimodel "go_wp/internal/module/ai/model"
	json "go_wp/pkg/jsonx"
)

func TestReviewToolScopeAndInputs(t *testing.T) {
	for _, raw := range []string{"null", "", "{", "[]", `{"projectId":"foreign"}`, `{"siteId":"other"}`, `{"metric":"views"}`, `{"code":"unexpected"}`, `{}{}`} {
		if emptyToolArgs(raw) {
			t.Fatalf("未拒绝额外参数 %q", raw)
		}
	}
	if !emptyToolArgs(" { } ") {
		t.Fatal("未接受空对象")
	}
	for _, bad := range []string{"my_pages", "my_review_", "my_review_arbitrary", "my_review_views/other", "views", "my_review_VIEWS"} {
		if _, metric := reviewMetric(bad); metric != "" {
			t.Fatal("未拒绝未知键", bad)
		}
	}
	m := ToolManager{}
	for _, def := range operationMetrics {
		key := reviewPrefix + def.metric
		src, metric := reviewMetric(key)
		if src != def.source || metric != def.metric || len(key) > 48 {
			t.Fatal("指标清单无效", key)
		}
		m.Tools = append(m.Tools, ManagedTool{ReusableTool: aimodel.ReusableTool{ToolKey: key, State: "suggested"}, Metric: metric, Allowed: true})
	}
	if len(m.specs()) != 0 {
		t.Fatal("未经启用就对模型暴露")
	}
	m.Tools[0].State = "enabled"
	m.Tools[1].State = "enabled"
	m.Tools[1].Allowed = false
	if specs := m.specs(); len(specs) != 1 || specs[0].Name != m.Tools[0].ToolKey || !strings.Contains(string(specs[0].Parameters), `"properties":{}`) {
		t.Fatalf("模型工具权限或输入错误 %+v", specs)
	}
}

func TestReviewToolLiveEvidence(t *testing.T) {
	k := aimodel.ToolScope{OwnerID: 5, ProjectID: "p", SiteID: "s"}
	now := time.Date(2026, 9, 20, 1, 0, 0, 0, time.UTC)
	handled := now.AddDate(0, 0, -10)
	base := OperationSignal{Source: "orders", Metric: "netSalesCents", Unit: "cents", Currency: "USD", Goal: "increase", Status: "success", HasValue: true, Value: 20, From: "2026-09-01", To: "2026-09-07"}
	live := base
	live.From, live.To, live.Value = "2026-09-13", "2026-09-19", 30
	encode := func(s OperationSignal) string {
		b, e := json.Marshal(s)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	last := encode(live)
	item := aimodel.Operation{ID: "id", OwnerID: 5, ProjectID: "p", SiteID: "s", Source: base.Source, Metric: base.Metric, IsCurrent: true, State: "reviewed", Comparison: "improved", Baseline: encode(base), Latest: &last, HandledAt: &handled, Lesson: "检查支付入口", Note: "不可传入模型"}
	if !activeReview(k, &item) {
		t.Fatal("已认可改善经验被过滤")
	}
	for _, key := range []aimodel.ToolScope{{OwnerID: 6, ProjectID: "p", SiteID: "s"}, {OwnerID: 5, ProjectID: "other", SiteID: "s"}, {OwnerID: 5, ProjectID: "p"}} {
		if activeReview(key, &item) {
			t.Fatal("跨范围读取", key)
		}
	}
	for _, change := range []func(*aimodel.Operation){
		func(i *aimodel.Operation) { i.IsCurrent = false },
		func(i *aimodel.Operation) { i.Comparison = "worse" },
		func(i *aimodel.Operation) { i.Lesson = "" },
		func(i *aimodel.Operation) { i.Lesson = "密码详情" },
		func(i *aimodel.Operation) { i.Source = "analytics" },
	} {
		c := item
		change(&c)
		if activeReview(k, &c) {
			t.Fatal("失效经验仍可用", c)
		}
	}
	evidence, err := reviewEvidence(&item, live, now)
	encoded, marshalErr := json.Marshal(evidence)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	raw := string(encoded)
	if err != nil || !strings.Contains(raw, item.Lesson) || strings.Contains(raw, item.Note) || !strings.Contains(raw, `"value":20`) {
		t.Fatalf("未给出可验证的改善依据 %q %v", raw, err)
	}
	for _, change := range []func(*OperationSignal){
		func(s *OperationSignal) { s.Value = 20 },
		func(s *OperationSignal) { s.Value = 15 },
		func(s *OperationSignal) { s.Currency = "EUR" },
		func(s *OperationSignal) { s.Partial = true },
		func(s *OperationSignal) { s.Status = "empty" },
		func(s *OperationSignal) { s.From = "2026-09-10" },
	} {
		c := live
		change(&c)
		evidence, err = reviewEvidence(&item, c, now)
		encoded, marshalErr = json.Marshal(evidence)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		raw = string(encoded)
		if err != nil || strings.Contains(raw, item.Lesson) || strings.Contains(raw, "baseline") || !strings.Contains(raw, "current") {
			t.Fatalf("现场不再改善仍引用旧经验 %s %v", raw, err)
		}
	}
}

func TestManagedToolActionEligibility(t *testing.T) {
	for _, tc := range []struct {
		state                           string
		allowed                         bool
		metric                          string
		enable, ignore, disable, review bool
	}{
		{"suggested", true, "", true, true, false, false},
		{"suggested", false, "", false, true, false, false},
		{"enabled", true, "outOfStock", false, false, true, true},
		{"enabled", false, "outOfStock", false, false, true, false},
		{"enabled", true, "", false, false, true, false},
		{"disabled", true, "", true, false, false, false},
		{"ignored", true, "", false, false, false, false},
		{"unknown", true, "", false, false, false, false},
	} {
		item := ManagedTool{ReusableTool: aimodel.ReusableTool{State: tc.state}, Allowed: tc.allowed, Metric: tc.metric}
		item.resolveActions()
		if item.CanEnable != tc.enable || item.CanIgnore != tc.ignore || item.CanDisable != tc.disable || item.CanReview != tc.review {
			t.Errorf("工具资格与预期不符，输入 %+v，结果 %+v", tc, item)
		}
	}
}
