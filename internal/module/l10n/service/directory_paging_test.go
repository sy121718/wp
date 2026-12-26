package l10nservice

import (
	"context"
	"errors"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/pagination"
	"testing"
)

func TestDirectoryPagingQueriesOnce(t *testing.T) {
	for _, tc := range []struct {
		page, size, wantPage, wantSize, offset int
		total                                  int64
	}{
		{0, 0, 1, 20, 0, 2}, {3, 250, 3, 100, 200, 250}, {9, 10, 3, 10, 20, 25}, {9, 10, 1, 10, 0, 0},
	} {
		dir := NewDirectory()
		calls := 0
		err := dir.Register("demo", func(_ context.Context, projectID, keyword string, resolve pagination.Range) ([]l10ncontract.EntitySummary, int64, error) {
			calls++
			offset, size := resolve(tc.total)
			if projectID != "p1" || keyword != "about" || offset != tc.offset || size != tc.wantSize {
				t.Fatalf("查询条件不符 %s %q %d/%d", projectID, keyword, offset, size)
			}
			if tc.total == 0 {
				return nil, 0, nil
			}
			return []l10ncontract.EntitySummary{{ID: "e1", Title: "关于", Path: "/about"}}, tc.total, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := dir.List(context.Background(), "p1", "demo", l10ncontract.EntityQuery{Page: tc.page, Limit: tc.size, Keyword: " about "})
		if err != nil {
			t.Fatal(err)
		}
		if calls != 1 || res.Page != tc.wantPage || res.Limit != tc.wantSize || res.Total != tc.total || res.Items == nil {
			t.Fatalf("查询次数 %d，分页结果 %+v", calls, res)
		}
		if tc.total > 0 && (len(res.Items) != 1 || res.Items[0].Path != "/about") {
			t.Fatalf("实体投影丢失 %+v", res.Items)
		}
	}
}
func TestDirectoryPagingPropagatesError(t *testing.T) {
	dir := NewDirectory()
	boom := errors.New("查询失败")
	if err := dir.Register("demo", func(context.Context, string, string, pagination.Range) ([]l10ncontract.EntitySummary, int64, error) {
		return nil, 0, boom
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.List(context.Background(), "p1", "demo", l10ncontract.EntityQuery{}); !errors.Is(err, boom) {
		t.Fatalf("未转交错误 %v", err)
	}
}
