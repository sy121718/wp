package l10ncontract

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"
)

type stubRow struct {
	id    string
	title string
	path  string
	at    time.Time
}

func (r stubRow) EntityID() string           { return r.id }
func (r stubRow) EntityTitle() string        { return r.title }
func (r stubRow) EntityPath() string         { return r.path }
func (r stubRow) EntityUpdatedAt() time.Time { return r.at }

// TestEntityDirectoryNormalizesPageAndConvertsRows 表驱动覆盖分页归一、关键字去空白与 EntitySummary 转换。
func TestEntityDirectoryNormalizesPageAndConvertsRows(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	rows := []stubRow{
		{id: "e1", title: "首页", path: "/home", at: now},
		{id: "e2", title: "关于", path: "/about", at: now.Add(time.Hour)},
	}
	cases := []struct {
		name      string
		query     EntityQuery
		wantPage  int
		wantLimit int

		wantCalls []string
		wantItems []EntitySummary
		total     int64
	}{
		{
			name:      "默认分页归一到 page=1 limit=20",
			query:     EntityQuery{Keyword: "  about "},
			wantPage:  1,
			wantLimit: 20,

			wantCalls: []string{"p1|about|20|0"},
			wantItems: []EntitySummary{{ID: "e1", Title: "首页", Path: "/home", UpdatedAt: now}, {ID: "e2", Title: "关于", Path: "/about", UpdatedAt: now.Add(time.Hour)}},
			total:     2,
		},
		{
			name:      "limit 超上限夹到 100，page 计算偏移",
			query:     EntityQuery{Page: 3, Limit: 250, Keyword: "  "},
			wantPage:  3,
			wantLimit: 100,

			wantCalls: []string{"p1||100|200"},
			wantItems: []EntitySummary{{ID: "e1", Title: "首页", Path: "/home", UpdatedAt: now}, {ID: "e2", Title: "关于", Path: "/about", UpdatedAt: now.Add(time.Hour)}},
			total:     250,
		},
		{
			name:      "page 越界时 ClampPage 回到末页",
			query:     EntityQuery{Page: 9, Limit: 10},
			wantPage:  3,
			wantLimit: 10,

			wantCalls: []string{"p1||10|80", "p1||10|20"},
			wantItems: []EntitySummary{{ID: "e1", Title: "首页", Path: "/home", UpdatedAt: now}, {ID: "e2", Title: "关于", Path: "/about", UpdatedAt: now.Add(time.Hour)}},
			total:     25,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotCalls []string
			lister := NewEntityDirectory(func(_ context.Context, projectID, keyword string, limit, offset int) ([]stubRow, int64, error) {
				gotCalls = append(gotCalls, projectID+"|"+keyword+"|"+strconv.Itoa(limit)+"|"+strconv.Itoa(offset))
				if int64(offset) >= tc.total {
					return nil, tc.total, nil
				}
				return rows, tc.total, nil
			})
			res, err := lister.ListL10nEntities(context.Background(), "p1", tc.query)
			if err != nil {
				t.Fatalf("ListL10nEntities error: %v", err)
			}
			if !reflect.DeepEqual(gotCalls, tc.wantCalls) {
				t.Fatalf("查询参数 = %q, want %q", gotCalls, tc.wantCalls)
			}
			if res.Page != tc.wantPage || res.Limit != tc.wantLimit || res.Total != tc.total {
				t.Fatalf("分页结果 = page %d limit %d total %d, want %d/%d/%d",
					res.Page, res.Limit, res.Total, tc.wantPage, tc.wantLimit, tc.total)
			}
			if !reflect.DeepEqual(res.Items, tc.wantItems) {
				t.Fatalf("转换结果 = %+v, want %+v", res.Items, tc.wantItems)
			}
		})
	}
}

// TestEntityDirectoryPropagatesError 验证查询错误原样返回。
func TestEntityDirectoryPropagatesError(t *testing.T) {
	boom := errors.New("boom")
	lister := NewEntityDirectory(func(context.Context, string, string, int, int) ([]stubRow, int64, error) {
		return nil, 0, boom
	})
	if _, err := lister.ListL10nEntities(context.Background(), "p1", EntityQuery{}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}
