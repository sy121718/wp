package skillservice

import (
	"context"
	"testing"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
)

type designSearch func(knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error)

func (search designSearch) Search(_ context.Context, req knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error) {
	return search(req)
}

func TestRecallDesignPrefersRelevantSharedSnippet(t *testing.T) {
	for _, shared := range []bool{true, false} {
		calls := 0
		search := designSearch(func(req knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error) {
			calls++
			if req.ProjectID != "project" || req.SiteID != "" {
				t.Fatalf("错误检索范围 %+v", req)
			}
			hits := []knowledgecontract.Hit{
				{DocKey: "design-dining", SiteID: "other", Snippet: "站点资料"},
				{DocKey: "design-commerce", Snippet: "其他主题"},
			}
			if calls == 1 && req.Query == "冲煮" {
				if shared {
					hits = append(hits, knowledgecontract.Hit{DocKey: "design-dining", Snippet: "冲煮比例"})
				}
			} else if !shared && calls == 2 && req.Query == "design-dining" {
				hits = append(hits, knowledgecontract.Hit{DocKey: "design-dining", Snippet: "餐饮指南"})
			} else {
				t.Fatalf("第 %d 次查询异常 %+v", calls, req)
			}
			return hits, nil
		})
		want := "餐饮指南"
		if shared {
			want = "冲煮比例"
		}
		got, err := New(nil, search, nil).RecallDesign(t.Context(), "project", "dining", "冲煮")
		if err != nil || got != want {
			t.Fatalf("期望 %q，实际 %q %v", want, got, err)
		}
	}
}
