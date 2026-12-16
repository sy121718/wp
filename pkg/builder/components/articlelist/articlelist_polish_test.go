package articlelist

import (
	"strings"
	"testing"
)

func TestArticleListExcerptVisibilityAcrossDisplays(t *testing.T) {
	for _, display := range []string{DisplayGrid, DisplayList, DisplayPaged, DisplayCarousel} {
		for _, visibility := range []string{"", "on", "off"} {
			t.Run(display+"/"+visibility, func(t *testing.T) {
				p := &Props{CollectionSource: SourceArticle, Display: display, ShowExcerpt: visibility}
				html := alRenderTemplate(t, alBuild(t, p, &fakePager{items: alMany(2)}))
				if got, want := strings.Contains(html, "sky-article-list-excerpt"), visibility != "off"; got != want {
					t.Fatalf("摘要开关=%q，实际显示=%v，应为%v", visibility, got, want)
				}
			})
		}
	}
}

func TestArticleListMobileListStacksMedia(t *testing.T) {
	css := alCSSFor(&Props{Display: DisplayList})
	if !strings.Contains(css, "flex: none") {
		t.Fatal("手机列表封面应解除220px横排占位，改为纵向卡片")
	}
	for _, display := range []string{DisplayGrid, DisplayPaged, DisplayCarousel} {
		if strings.Contains(alCSSFor(&Props{Display: display}), "flex: none") {
			t.Errorf("%s不应含列表手机规则", display)
		}
	}
}

func TestArticleListCategoryMatchesArticleContract(t *testing.T) {
	for _, length := range []int{60, 61, 100, 101} {
		p := &Props{CollectionSource: SourceArticle, Category: strings.Repeat("分", length)}
		err := (&Component{}).Validate(alNodeOf(t, p), map[string]bool{})
		if got, want := err == nil, length <= 100; got != want {
			t.Errorf("分类%d字：有效=%v，应为%v，错误=%v", length, got, want, err)
		}
	}
}
