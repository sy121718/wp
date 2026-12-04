package publish

import "testing"

func TestRedirectPlanDropsSelfLoopAndDuplicates(t *testing.T) {
	plan := NewRedirectPlan([]RedirectMove{
		{From: "/b", To: "/b2"},
		{From: "/a", To: "/a2"},
		{From: "/a", To: "/a3"},
		{From: "/self", To: "/self"},
		{From: "", To: "/x"},
	})
	if plan.Len() != 2 {
		t.Fatalf("无效移动应被丢弃，实际 %d 条: %+v", plan.Len(), plan.Moves)
	}
	if plan.Moves[0].From != "/a" || plan.Moves[0].To != "/a2" {
		t.Fatalf("应保留首个移动并按 from 排序: %+v", plan.Moves)
	}
	if _, ok := plan.MoveOf("/self"); ok {
		t.Fatalf("自环不得进入计划")
	}
	if NewRedirectPlan(nil) != nil {
		t.Fatalf("无有效移动时应为 nil")
	}
}

func TestPublicationPlanCarriesRedirects(t *testing.T) {
	plan := PublicationPlan{
		SiteLangs:   []string{"zh-CN", "en-US"},
		DefaultLang: "zh-CN",
		Redirects:   NewRedirectPlan([]RedirectMove{{From: "/old", To: "/new"}}),
	}
	normalized := plan.Normalize()
	if normalized.Redirects == nil || normalized.Redirects.Len() != 1 {
		t.Fatalf("Normalize 必须保留重定向计划: %+v", normalized.Redirects)
	}
	if normalized.Hash() == "" {
		t.Fatalf("计划摘要不得为空")
	}
	if got := normalized.Redirects.Moves[0]; got.From != "/old" || got.To != "/new" {
		t.Fatalf("重定向移动被判改: %+v", got)
	}

	loop := NewRedirectPlan([]RedirectMove{{From: "/a", To: "/b"}, {From: "/b", To: "/a"}})
	if cycles := FindRedirectLoop(loop.Edges()); len(cycles) == 0 {
		t.Fatalf("重定向环应被检出")
	}
}
