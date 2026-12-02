package pagination

import "testing"

func TestResultPagingCarriesOnlyPageFacts(t *testing.T) {
	res := Result[string]{
		Items: []string{"a", "b"},
		Total: 42,
		Page:  3,
		Limit: 20,
	}
	got := res.Paging()
	if got.Total != 42 || got.Page != 3 || got.Limit != 20 {
		t.Fatalf("分页事实投影错误：%+v", got)
	}
	if got.PageParam != "" || got.LimitParam != "" || got.DropLimit || got.Base != "" {
		t.Fatalf("Paging 不应派生展示字段：%+v", got)
	}
	if len(res.Items) != 2 || res.Items[0] != "a" || res.Items[1] != "b" {
		t.Fatalf(" Items 被改动：%+v", res.Items)
	}
}

func TestResultZeroValueIsInert(t *testing.T) {
	var res Result[int]
	got := res.Paging()
	if got.Total != 0 || got.Page != 0 || got.Limit != 0 {
		t.Fatalf("零值应保持零值：%+v", got)
	}
}
