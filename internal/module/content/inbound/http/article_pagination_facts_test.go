package contenthttp

import (
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/pagination"
	view "go_wp/pkg/view"
	"reflect"
)

func TestArticleTranslationsMapperCarriesPaginationFacts(t *testing.T) {
	pg := pagination.NewPage(45, 2, 20)
	d := &contentdto.ArticleTranslationsData{
		Title: "译文工作台", Lang: "zh-CN",
		Page: 2, Limit: 20, Total: 45, HasData: true,
		Pagination: pg,
	}

	m := view.ViewMap(d)

	got, ok := m["Pagination"].(pagination.Page)
	if !ok {
		t.Fatalf("模板键 Pagination 不是 pagination.Page 事实：%T", m["Pagination"])
	}
	if !reflect.DeepEqual(got, pg) {
		t.Errorf("交出的事实与 handler 构造的不一致：%+v", got)
	}
	if !got.HasPagination {
		t.Errorf("45 条 / 每页 20 ⇒ 三页，事实应判定为多页：%+v", got)
	}

	if got.PrevPage != 1 || got.NextPage != 3 {
		t.Fatal("翻页目标丢失")
	}
	for _, legacy := range []string{"PaginationInfo", "PaginationLinks"} {
		if v, exists := m[legacy]; exists {
			t.Errorf("旧成品键 %s 仍在：%v", legacy, v)
		}
	}

}

func TestArticleTranslationsMapperNoDataRendersNoPagination(t *testing.T) {
	d := &contentdto.ArticleTranslationsData{Title: "译文工作台", Lang: "zh-CN", HasData: false}
	m := view.ViewMap(d)

	pg, ok := m["Pagination"].(pagination.Page)
	if !ok {
		t.Fatalf("模板键 Pagination 不是 pagination.Page 事实：%T", m["Pagination"])
	}
	if pg.HasPagination {
		t.Errorf("零值事实不该判定为多页：%+v", pg)
	}
}
