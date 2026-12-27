package aiservice

import (
	"math"
	"strings"
	"testing"
	"time"

	aimodel "go_wp/internal/module/ai/model"
)

func TestProactiveRiskTransitions(t *testing.T) {
	base := OperationSignal{Metric: "orders", Source: "orders", Status: "success", Unit: "orders", Goal: "increase", Value: 10, HasValue: true, HasPrevious: true, Priority: "medium", Actionable: true, To: "2026-12-20"}
	item := aimodel.Operation{State: "suggested"}
	prev := &OperationNotice{Signal: base, Kind: "risk"}
	check := func(previous *OperationNotice, live OperationSignal, want string, recovered bool) {
		t.Helper()
		kind, healthy := proactiveKind(&item, previous, live, base)
		if kind != want || healthy != recovered {
			t.Fatalf("错误触发 %q %v，预期 %q %v", kind, healthy, want, recovered)
		}
	}
	check(nil, base, "risk", false)
	check(prev, base, "", false)
	item.State = "dismissed"
	check(nil, base, "", false)
	check(prev, base, "", false)
	live := base
	live.Value = 9
	live.To = "2026-12-21"
	check(prev, live, "", false)
	live.Value = 8
	check(prev, live, "worse", false)
	live.Value, live.Priority = 9, "high"
	check(prev, live, "worse", false)
	live.Actionable, live.Priority = false, "normal"
	check(prev, live, "", true)
	check(&OperationNotice{Kind: "review", Signal: live}, live, "", false)
	check(&OperationNotice{Kind: "review", Signal: live}, base, "", false)
	recurrence := base
	recurrence.To = live.To
	check(&OperationNotice{Kind: "review", Signal: live}, recurrence, "relapse", false)
	for _, corrupt := range []func(*OperationSignal){
		func(s *OperationSignal) { s.Unit = "visitors" }, func(s *OperationSignal) { s.Status = "empty" }, func(s *OperationSignal) { s.Status = "failed" }, func(s *OperationSignal) { s.Partial = true }, func(s *OperationSignal) { s.HasPrevious = false },
	} {
		invalid := live
		corrupt(&invalid)
		check(prev, invalid, "", false)
	}
	item.Recovered = true
	check(prev, base, "relapse", false)
	if !operationWorse(OperationSignal{Value: math.MinInt64}, OperationSignal{Value: math.MaxInt64, Goal: "decrease"}) {
		t.Fatal("极值比较溢出")
	}
}

func TestProactiveRanking(t *testing.T) {
	now := time.Now().UTC()
	signal := OperationSignal{Source: "orders", Metric: "orders", Priority: "medium"}
	item := aimodel.Operation{Comparison: "worse"}
	history := []aimodel.OperationOutcome{{Source: "orders", Metric: "orders", Comparison: "worse", Count: 3}, {Source: "orders", Metric: "netSalesCents", Comparison: "worse", Count: 8}}
	plain := noticeFor(&item, signal, signal, "risk", "", nil, now)
	withLesson := noticeFor(&item, signal, signal, "risk", "已核对", nil, now)
	withHistory := noticeFor(&item, signal, signal, "risk", "", history, now)
	review := noticeFor(&item, signal, signal, "review", "", history, now)
	if plain.Expert != "analyst" || plain.Reviewer != "" || review.Reviewer != "quality" || review.Priority != "high" || withHistory.Worse != 3 {
		t.Fatal("历史结果、主责或复核分配错误")
	}
	notices := []OperationNotice{plain, withLesson, withHistory, review}
	orderNotices(notices)
	if notices[0] != review || notices[1] != withHistory || notices[2] != withLesson || notices[3] != plain {
		t.Fatalf("优先级不符 %+v", notices)
	}
	notices[0].Unread = false
	orderNotices(notices)
	if notices[3].Unread {
		t.Fatal("已读通知挤占未读")
	}
}

func TestProactiveEvidenceSeparatesReviewFromPeriod(t *testing.T) {
	base := OperationSignal{Source: "orders", Metric: "orders", Value: 2, Unit: "orders", From: "2026-11-03", To: "2026-11-09", HasValue: true}
	live := base
	live.Value = 7
	live.From, live.To = "2026-11-17", "2026-11-23"
	live.HasPrevious, live.HasDifference, live.HasPercent = true, true, true
	live.PreviousFrom, live.PreviousTo = "2026-11-10", "2026-11-16"
	live.Previous, live.Difference, live.Percent = 12, -5, -41.67
	n := OperationNotice{Metric: live.Metric, Kind: "review", Baseline: base, Signal: live, Comparison: "improved"}
	evidence, err := proactiveEvidence(n, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"value":2`, `"value":7`, `"comparison":"improved"`, "立项 2 单，复查 7 单，订单数改善", "不可推断因果"} {
		if !strings.Contains(evidence, want) {
			t.Errorf("缺少 %q", want)
		}
	}
	for _, forbidden := range []string{"previous", "difference", "percent", "currency", "sample", "41.67", "2026-11-10"} {
		if strings.Contains(evidence, forbidden) {
			t.Errorf("复查混入环比或虚构字段 %q", forbidden)
		}
	}
	n.Kind, n.Comparison = "risk", ""
	risk, err := proactiveEvidence(n, "")
	if err != nil || strings.Contains(risk, "baseline") || !strings.Contains(risk, `"previous":12`) || !strings.Contains(risk, `"percent":-41.67`) || !strings.Contains(risk, `"difference":-5`) {
		t.Fatalf("风险缺少已知的上期口径 %s %v", risk, err)
	}
	n.Signal.HasPrevious = false
	n.Signal.HasSample = true
	n.Signal.Sample = 25
	reading, err := proactiveEvidence(n, "")
	if err != nil || !strings.Contains(reading, `"sample":25`) || strings.Contains(reading, "difference") || strings.Contains(reading, "percent") || strings.Contains(reading, `"previous":`) {
		t.Fatalf("不存在的对照仍被采纳 %s %v", reading, err)
	}
}

func TestProactiveNonOrderPrompt(t *testing.T) {
	s := OperationSignal{Metric: "outOfStock", Unit: "stockRows", Value: 1}
	base := s
	base.Value = 4
	text, err := proactiveEvidence(OperationNotice{Metric: s.Metric, Kind: "review", Comparison: "improved", Signal: s, Baseline: base}, "")
	if err != nil || strings.Contains(text, "订单") || !strings.Contains(text, "立项 4 条，复查 1 条，实物库存不足记录数改善") {
		t.Fatalf("错误指标表述 %s %v", text, err)
	}
}
