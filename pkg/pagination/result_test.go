package pagination

import (
	"go_wp/pkg/jsonx"
	"testing"
)

func TestResultPagingCarriesOnlyPageFacts(t *testing.T) {
	res := NewResult([]string{"a", "b"}, 42, 3, 20)
	got := res.Paging()
	if got.Total != 42 || got.Page != 3 || got.Limit != 20 {
		t.Fatalf("分页事实投影错误：%+v", got)
	}
	if got.Start != 41 || got.End != 42 || got.Pages != 3 || got.HasNext || !got.HasPrev || got.PrevPage != 2 {
		t.Fatalf("缺少计算结果：%+v", got)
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

func TestNewPageBoundsAndTargets(t *testing.T) {
	for _, total := range []int64{-5, 0, 1, 19, 20, 21, 40, 100, 120, 999} {
		for _, rawPage := range []int{-3, 0, 1, 2, 3, 5, 6, 7, 50, 999} {
			for _, size := range []int{-1, 0, 1, 5, 20, 50, 100} {
				p := NewPage(total, rawPage, size)
				limit := size
				if limit <= 0 {
					limit = 20
				}
				pages := (int(max(0, total)) + limit - 1) / limit
				page := max(1, min(rawPage, pages))
				start, end := 0, 0
				if total > 0 {
					start = (page-1)*limit + 1
					end = min(page*limit, int(total))
				}
				if p.Page != page || p.Pages != pages || p.Limit != limit || p.Start != start || p.End != end || p.HasPagination != (pages > 1) || p.HasPrev != (page > 1) || p.HasNext != (page < pages) {
					t.Fatalf("total=%d page=%d size=%d: %+v", total, rawPage, size, p)
				}
				if p.PrevPage != page-1 || p.HasNext && p.NextPage != page+1 || !p.HasNext && p.NextPage != 0 {
					t.Fatalf("前后页错误: %+v", p)
				}
				current := 0
				for _, slot := range p.Items {
					if slot.Current {
						current++
						if slot.Page != p.Page || slot.Gap {
							t.Fatalf("当前项错误: %+v", slot)
						}
					}
				}
				if p.HasPagination && current != 1 || !p.HasPagination && len(p.Items) != 0 {
					t.Fatalf("窗口错误: %+v", p)
				}
			}
		}
	}
}
func TestNewPageMaxInt(t *testing.T) {
	top := int(^uint(0) >> 1)
	for _, size := range []int{1, 2, 20, top} {
		p := NewPage(int64(top), top, size)
		if p.Start <= 0 || p.End != top || p.Page != p.Pages || p.HasNext {
			t.Fatalf("溢出: %+v", p)
		}
	}
}
func TestResultJSONCarriesRowsAndWindow(t *testing.T) {
	payload, err := jsonx.Marshal(NewResult([]string{"row"}, 41, 99, 20))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Items                                              []string
		Page, Limit, Pages, Start, End, PrevPage, NextPage int
		Total                                              int64
		Window                                             []Item `json:"window"`
	}
	if err := jsonx.Unmarshal(payload, &got); err != nil || len(got.Items) != 1 || got.Items[0] != "row" || got.Total != 41 || got.Page != 3 || got.Limit != 20 || got.Pages != 3 || got.Start != 41 || got.End != 41 || got.PrevPage != 2 || got.NextPage != 0 || len(got.Window) != 3 || !got.Window[2].Current {
		t.Fatalf("业务行和窗口应独立序列化: %s err=%v", payload, err)
	}
}
