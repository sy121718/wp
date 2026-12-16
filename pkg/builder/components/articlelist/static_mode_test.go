package articlelist

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestArticleListStaticModeNoResolver(t *testing.T) {
	entries := make([]map[string]any, 0, 8)
	for i := 0; i < 8; i++ {
		entries = append(entries, map[string]any{"title": "静态文章", "slug": "/post", "excerpt": "摘要"})
	}
	raw, err := json.Marshal(map[string]any{"staticItems": entries})
	if err != nil {
		t.Fatal(err)
	}
	var p Props
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	// 编译上下文为空：静态模式不能要求集合解析器或内容解析器。
	v, err := BuildView(&core.Node{ID: "al1", Type: Type, Props: raw}, &p, nil)
	if err != nil {
		t.Fatalf("静态模式不该依赖解析器: %v", err)
	}
	if len(v.Cards) != 8 || v.Empty {
		t.Fatalf("应渲染 8 张静态卡，实得 %+v", v)
	}
	html := alRenderTemplate(t, v)
	if got := strings.Count(html, `class="sky-article-list-card`); got != 8 {
		t.Fatalf("模板应输出 8 张卡，实际 %d:\n%s", got, html)
	}
}

func TestArticleListStaticModePagedAndCarousel(t *testing.T) {
	entries := make([]map[string]any, 0, 8)
	for i := 0; i < 8; i++ {
		entries = append(entries, map[string]any{"title": "静态文章"})
	}
	for _, tc := range []struct {
		display         string
		carousel, paged bool
	}{
		{DisplayGrid, false, false},
		{DisplayPaged, false, true},
		{DisplayCarousel, true, false},
	} {
		raw, err := json.Marshal(map[string]any{"display": tc.display, "staticItems": entries, "pageSize": 3})
		if err != nil {
			t.Fatal(err)
		}
		var p Props
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		v, err := BuildView(alNodeOf(t, &p), &p, &core.RenderContext{})
		if err != nil {
			t.Fatal(err)
		}
		if v.IsCarousel != tc.carousel || v.Paged != tc.paged {
			t.Errorf("布局 %s: 轮播=%v 分页=%v，期望 %v/%v", tc.display, v.IsCarousel, v.Paged, tc.carousel, tc.paged)
		}
		if tc.paged && (v.PageSize != 3 || len(v.Pages) != 3) {
			t.Errorf("分页网格应按 props 每页 3 条分 3 页，实际 size=%d pages=%d", v.PageSize, len(v.Pages))
		}
	}
}

func TestArticleListStaticItemsLimit(t *testing.T) {
	entries := make([]map[string]any, 0, MaxStaticArticles+1)
	for i := 0; i <= MaxStaticArticles; i++ {
		entries = append(entries, map[string]any{"title": "文章"})
	}
	raw, _ := json.Marshal(map[string]any{"staticItems": entries})
	if err := (&Component{}).Validate(&core.Node{ID: "al1", Type: Type, Props: raw}, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "静态录入文章最多") {
		t.Fatalf("超出静态上限应报错，实际 %v", err)
	}
	spec := (&Component{}).AlignedRepeater()
	if spec.AlignKey != "staticItems" || spec.Field != "title" || !spec.Plain {
		t.Fatalf("静态条目面板契约不符: %+v", spec)
	}
	if err := core.ValidateAlignedRepeater(&Props{}, spec); err != nil {
		t.Fatalf("静态条目 DTO 字段类型不合法: %v", err)
	}
}
