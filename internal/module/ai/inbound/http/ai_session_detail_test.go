package aihttp

import (
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/uispec"
)

func TestRenderViewsOfRejectsGarbage(t *testing.T) {
	cases := []struct {
		name string
		meta map[string]any
	}{
		{"没有 meta", nil},
		{"空 meta", map[string]any{}},
		{"render 不是字符串", map[string]any{"render": 42}},
		{"render 是空串", map[string]any{"render": ""}},
		{"render 不是 JSON", map[string]any{"render": "{"}},
		{"render 是 JSON 但不是数组", map[string]any{"render": `{"type":"table"}`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if views := renderViewsOf(tc.meta); views != nil {
				t.Fatalf("坏结构应返回 nil，实得 %+v", views)
			}
		})
	}
}

func TestRenderViewsOfParsesViews(t *testing.T) {
	views := []uispec.View{{Type: uispec.TypeTable, Table: &uispec.TableView{
		Columns: []uispec.Column{{Label: "商品"}},
		Rows:    []uispec.TableRow{{Cells: []uispec.TableCell{{Text: "甲"}}}},
	}}}
	raw, err := json.Marshal(views)
	if err != nil {
		t.Fatal(err)
	}
	got := renderViewsOf(map[string]any{"render": string(raw)})
	if len(got) != 1 || got[0].Type != uispec.TypeTable {
		t.Fatalf("应解出一张表格：%+v", got)
	}
	if got[0].Table == nil || len(got[0].Table.Rows) != 1 {
		t.Fatalf("表格内容不对：%+v", got[0].Table)
	}
}

func TestSessionEventRowsCarriesToolAndPhase(t *testing.T) {
	rows := sessionEventRows([]aidto.SessionEventItem{
		{Seq: 3, Kind: "tool", Content: "已接受", Meta: map[string]any{"tool": "ui_render", "phase": "call"}},
		{Seq: 2, Kind: "user", Content: "今天有多少单"},
		{Seq: 1, Kind: "tool", Content: "失败", Meta: map[string]any{"tool": 7}},
	})

	if len(rows) != 3 {
		t.Fatalf("应有三行，实得 %d", len(rows))
	}
	if rows[0].Tool != "ui_render" || rows[0].Phase != "call" {
		t.Errorf("工具名与阶段应从 meta 提出来：%+v", rows[0])
	}
	if rows[1].Tool != "" || rows[1].Phase != "" {
		t.Errorf("没有 meta 时留空：%+v", rows[1])
	}
	if rows[2].Tool != "" {
		t.Errorf("类型不对时留空而不是崩溃：%+v", rows[2])
	}

	if rows[1].HasViews != false {
		t.Errorf("无 meta 的事件不该有视图：%+v", rows[1])
	}
}

func TestSessionDetailRejectsMissingID(t *testing.T) {
	c := webtest.Context(nil, nil)
	c.SetRequest(httptest.NewRequest("GET", "/admin/ai/sessions/detail", nil))
	if _, err := (&Handle{}).loadSessionDetailPage(c, 101, true); err == nil {
		t.Fatal("缺少会话编号不得装配详情")
	}
}
