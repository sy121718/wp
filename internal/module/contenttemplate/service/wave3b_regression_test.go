package contenttemplateservice

import (
	"context"
	"net/http"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

func TestWave3BFilterTemplatesByCategoryUsesRealEntityTypes(t *testing.T) {
	items := []*contenttemplatedto.TemplateResp{
		{ID: "1", EntityType: "product"},
		{ID: "2", EntityType: "product_category"},
		{ID: "3", EntityType: "product_brand"},
		{ID: "4", EntityType: "product_tag"},
		{ID: "5", EntityType: "article"},
		{ID: "6", EntityType: "article_category"},
	}
	gotProd := filterTemplatesByCategory(items, "product")
	if len(gotProd) != 4 {
		t.Fatalf("product 分类应包含 product / product_category / product_brand / product_tag，实际 %d", len(gotProd))
	}
	gotArt := filterTemplatesByCategory(items, "article")
	if len(gotArt) != 2 {
		t.Fatalf("article 分类应包含 article / article_category，实际 %d", len(gotArt))
	}
}

func TestWave3BCartPresetUsesRegisteredComponent(t *testing.T) {
	raw := json.RawMessage(defaultTemplateDocument("commerce", "cart"))
	page, err := builder.ParsePage(raw)
	if err != nil {
		t.Fatalf("购物车预设不是合法文档：%v", err)
	}
	if _, err := builder.ValidatePageTolerant(page); err != nil {
		t.Fatalf("购物车预设校验失败：%v", err)
	}
}

func TestWave3BBindSiteDefaultReturnsBusinessError(t *testing.T) {
	svc := NewSiteTemplateBindingService(nil)
	err := svc.BindSiteDefault(context.Background(), "", "s1", "article", "detail", "t1")
	if err == nil {
		t.Fatal("缺少 projectID 应返回错误")
	}
	fact, ok := facing.FactOf(err)
	if !ok || !fact.Business {
		t.Fatalf("应返回业务错误事实（避免被 ErrorAuto 覆盖为 500），实际 %v", err)
	}
	status, ok := facing.StatusOf(err)
	if !ok || status != http.StatusBadRequest {
		t.Fatalf("参数缺失状态码应为 400，实际 %d (ok=%v)", status, ok)
	}
}
