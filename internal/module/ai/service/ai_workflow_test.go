package aiservice

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
)

func TestWorkflowGraphParallelIsolation(t *testing.T) {
	build := workflowGraphs[workflowPlan{"seo", false}]
	graph, err := build()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			token := fmt.Sprintf("独占测试资料%d", i)
			var start atomic.Int32
			release := make(chan struct{})
			digest, err := graph.Invoke(ctx, func(ctx context.Context, source string) (workflowFinding, error) {
				if start.Add(1) == 4 {
					close(release)
				}
				select {
				case <-ctx.Done():
					return workflowFinding{}, ctx.Err()
				case <-release:
				}
				return workflowFinding{"success", token + source}, nil
			})
			if err != nil || strings.Count(digest.context, token) != 4 || strings.Count(digest.context, "独占测试资料") != 4 {
				t.Errorf("并行或编译缓存串用 %+v %v", digest, err)
			}
		})
	}
	wg.Wait()
}

func TestWorkflowGraphSources(t *testing.T) {
	for plan, build := range workflowGraphs {
		graph, err := build()
		if err != nil {
			t.Fatal(err)
		}
		digest, err := graph.Invoke(context.Background(), func(ctx context.Context, source string) (workflowFinding, error) {
			switch source {
			case "knowledge":
				return workflowFinding{status: "forbidden"}, nil
			case "reviewer":
				return workflowFinding{status: "failed"}, nil
			default:
				return workflowFinding{"success", source + "已提供"}, nil
			}
		})
		if err != nil || digest.context == "" || plan.team != strings.Contains(digest.advice, "planner已提供") || strings.Contains(digest.advice, "reviewer已提供") {
			t.Fatalf("%+v %+v %v", plan, digest, err)
		}
		if (plan.kind == "reference" || plan.kind == "seo") && !strings.Contains(digest.context, "knowledge: forbidden") {
			t.Fatal(digest.context)
		}
	}
}

func TestWorkflowInputAndBudget(t *testing.T) {
	if validWorkflow("operations", "", "", 0) || validWorkflow("seo", "", "", 0) || validWorkflow("bad", "p", "", 0) || validWorkflow("reference", "p", "", 0) || !validWorkflow("reference", "", "", 1) || !validWorkflow("reference", "", "请参考 https://example.test/landing", 0) {
		t.Fatal("输入约束不符")
	}
	run := newWorkflowRun(context.Background(), nil, aidto.SendMessageReq{}, taskTurn{Budget: aidto.TaskBudgetConfig{MaxConcurrency: 12, MaxModelRounds: 2, MaxToolCalls: 1}, Usage: &aidto.TaskUsage{}}, 0, 0, nil)
	if cap(run.slots) != 3 || !run.reserve("planner") || run.reserve("reviewer") || !run.reserve("knowledge") || run.reserve("pages") || run.turn.Usage.ModelRounds != 1 || run.turn.Usage.ToolCalls != 1 || run.turn.Usage.UnknownCostCount != 1 {
		t.Fatal("预算或并发上限不符")
	}
}

func TestWorkflowDataMinimization(t *testing.T) {
	for _, tc := range []struct{ source, raw, status, marker string }{
		{"overview", `{"OrdersReady":false,"AnalyticsReady":true,"KPI":{"PageViews":20,"RangeSalesCents":98765}}`, "success", "PageViews"},
		{"seo", `{"indexing":{"HasSnapshot":true,"Indexed":42},"crawl":{"HasRun":true,"Findings":[{"url":"98765"}]}}`, "success", "Indexed"},
		{"seo", `{"indexing":{"HasSnapshot":false,"Indexed":98765}}`, "empty", ""},
		{"orders", `{"total":0,"list":[{"phone":"98765"}]}`, "success", "total"},
		{"analytics", `{"total":0,"visitors":0,"paths":[{"path":"98765"}]}`, "success", "visitors"},
		{"pages", `[]`, "empty", ""},
		{"pages", `[{"draftDocument":"98765"}]`, "failed", ""},
		{"orders", `{"message":"98765"}`, "failed", ""},
	} {
		got := projectWorkflowData(tc.source, ToolRunResult{Text: `{"code":200,"data":` + tc.raw + `}`})
		if got.status != tc.status || strings.Contains(got.text, "98765") || !strings.Contains(got.text, tc.marker) {
			t.Errorf("%s %+v", tc.source, got)
		}
	}
}

func TestWorkflowEvidenceNeverCached(t *testing.T) {
	ctx := WithOverview(context.Background(), 1, "p", "a")
	s := SessionService{prefixes: newPrefixes()}
	req := aidto.SendMessageReq{Workflow: "seo", ExecutionMode: ExecModeReadOnly, UserID: 1, ProviderKey: "self", Model: "model", Input: "需求", MemoryContext: "巡检偏好-426", TurnAdvice: "巡检附加说明-519"}
	items := []aidto.SessionItem{{Seq: 1, Kind: roleUser, Content: req.Input}}
	history, plan := s.turnHistory(ctx, req, 10, 1, items, nil)
	if !plan.reusable {
		t.Fatal("工作流不应禁用本地结构复用")
	}
	msgs := append(history[:len(history):len(history)], aidto.ChatMessage{Role: roleTool, Content: "本轮工具"})
	wire := plan.requestMessages(msgs, len(history)-1, req, "巡检临时证据-625")
	if wire[len(wire)-1].Content != "本轮工具" || wire[len(wire)-2].Content != "巡检临时证据-625" {
		t.Fatal(wire)
	}
	s.rememberPrefix(plan, 2, "", history, &aidto.ChatResult{Output: "报告"})
	saved, ok := s.prefixes.Get(plan.key)
	if !ok {
		t.Fatal("未保留可复用消息")
	}
	for _, m := range saved.messages {
		if strings.Contains(m.Content, "巡检临时证据-625") || strings.Contains(m.Content, "巡检偏好-426") || strings.Contains(m.Content, "巡检附加说明-519") {
			t.Fatal("临时资料进入本地消息缓存")
		}
	}
}

func BenchmarkWorkflowGraph(b *testing.B) {
	graph, err := workflowGraphs[workflowPlan{"seo", false}]()
	if err != nil {
		b.Fatal(err)
	}
	read := func(_ context.Context, source string) (workflowFinding, error) {
		return workflowFinding{"success", source}, nil
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := graph.Invoke(b.Context(), read); err != nil {
			b.Fatal(err)
		}
	}
}
