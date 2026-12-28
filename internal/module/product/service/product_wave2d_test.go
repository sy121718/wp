package productservice

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	presentationcontract "go_wp/internal/module/presentation/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/seo/scoring"
	"gorm.io/gorm"
)

func TestWave2DRuleFloatEnforcesStrictJSONNumbers(t *testing.T) {
	norm, err := normalizeTagRuleParams(productenums.TagRuleNewArrival, json.RawMessage(`{"days":7}`))
	if err != nil {
		t.Fatalf("new_arrival 应接受合法数字 days: %v", err)
	}
	if string(norm) != `{"days":7}` {
		t.Fatalf("归一化结果应为数字 JSON，实际 %s", norm)
	}

	norm, err = normalizeTagRuleParams(productenums.TagRulePriceRange, json.RawMessage(`{"minPrice":10,"maxPrice":99.5}`))
	if err != nil {
		t.Fatalf("price_range 应接受合法数字: %v", err)
	}
	if string(norm) != `{"minPrice":10,"maxPrice":99.5}` {
		t.Fatalf("归一化结果应为数字 JSON，实际 %s", norm)
	}

	for _, bad := range []string{`{"days":"7"}`, `{"days":""}`, `{"days":"abc"}`, `{"days":"NaN"}`, `{"days":"Inf"}`, `{"days":1.5}`} {
		if _, err := normalizeTagRuleParams(productenums.TagRuleNewArrival, json.RawMessage(bad)); err == nil {
			t.Errorf("应拒绝非法 days=%s", bad)
		}
	}
	if _, err := normalizeTagRuleParams(productenums.TagRulePriceRange, json.RawMessage(`{"minPrice":"10","maxPrice":"99.5"}`)); err == nil {
		t.Errorf("price_range 应拒绝字符串数字")
	}
}

func TestWave2DToListRespIncludesProductType(t *testing.T) {
	s := &Service{}
	resp := s.toListResp(&productmodel.ProductEntity{
		ID: "p1", ProjectID: "proj-1", Name: "套装A", ProductType: productenums.ProductTypeBundle,
	})
	if resp.ProductType != productenums.ProductTypeBundle {
		t.Fatalf("toListResp 应保留 product_type，实际 %q", resp.ProductType)
	}
}

func TestWave2DProductFieldValuesPrefersCustomSEO(t *testing.T) {
	p := &productmodel.ProductEntity{
		ID: "p1", Name: "商品名", Subtitle: "副标题",
		SEOTitle: "自定义商品 SEO 标题", SEODescription: "自定义商品 SEO 描述",
	}
	values := productFieldValues(p, nil, nil, emptyRelated())
	if values["seoTitle"] != "自定义商品 SEO 标题" || values["seoDescription"] != "自定义商品 SEO 描述" {
		t.Fatalf("商品实体源应优先取自定义 SEO 字段，实际 %q / %q", values["seoTitle"], values["seoDescription"])
	}

	empty := &productmodel.ProductEntity{ID: "p2", Name: "商品名", Subtitle: "副标题"}
	fallback := productFieldValues(empty, nil, nil, emptyRelated())
	if fallback["seoTitle"] != "商品名" || fallback["seoDescription"] != "副标题" {
		t.Fatalf("商品未填 SEO 字段时应回落名称/副标题，实际 %q / %q", fallback["seoTitle"], fallback["seoDescription"])
	}
}

type pagedAttemptsStub struct {
	presentationcontract.PresentationService
	all []presentationcontract.PublishAttemptRow
}

func (s *pagedAttemptsStub) PublishAttempts(_ context.Context, _, _, _ string, limit int) (presentationcontract.PublishAttemptPage, error) {
	if limit >= len(s.all) {
		return presentationcontract.PublishAttemptPage{Rows: s.all, Total: int64(len(s.all)), HasMore: false}, nil
	}
	return presentationcontract.PublishAttemptPage{Rows: s.all[:limit], Total: int64(len(s.all)), HasMore: true}, nil
}

func TestWave2DPublishAttemptsSlicesCurrentPage(t *testing.T) {
	all := make([]presentationcontract.PublishAttemptRow, 0, 25)
	for i := 1; i <= 25; i++ {
		all = append(all, presentationcontract.PublishAttemptRow{
			ID: int64(i), CreatedAt: time.Now().UTC(), Trigger: "manual", Outcome: "success",
		})
	}
	s := NewService(nil, productPageProjectStub{rows: []projectdto.ProjectResp{{ID: "p1"}}}, stubMasterDataChanges{}, nil)
	s.Link(ProductLinkDeps{Presentations: &pagedAttemptsStub{all: all}})

	p2, err := s.ProductPublishAttempts(context.Background(), &productdto.PublishAttemptListReq{
		ProjectID: "p1", ProductID: "prod-1", Page: 2, Size: 10,
	})
	if err != nil {
		t.Fatalf("第二页查询失败: %v", err)
	}
	if p2.NextPage != 3 {
		t.Fatalf("第二页的下一页应为 3，实际 %d", p2.NextPage)
	}
	if len(p2.Rows) != 10 || p2.Rows[0].ID != 11 || p2.Rows[9].ID != 20 || !p2.HasMore {
		t.Fatalf("第二页应返回 11..20 且 HasMore=true，实际 len=%d first=%d hasMore=%v", len(p2.Rows), p2.Rows[0].ID, p2.HasMore)
	}

	p3, err := s.ProductPublishAttempts(context.Background(), &productdto.PublishAttemptListReq{
		ProjectID: "p1", ProductID: "prod-1", Page: 3, Size: 10,
	})
	if err != nil {
		t.Fatalf("第三页查询失败: %v", err)
	}
	if p3.NextPage != 0 {
		t.Fatalf("末页不应提供下一页，实际 %d", p3.NextPage)
	}
	if len(p3.Rows) != 5 || p3.Rows[0].ID != 21 || p3.Rows[4].ID != 25 || p3.HasMore {
		t.Fatalf("第三页应返回 21..25 且 HasMore=false，实际 len=%d hasMore=%v", len(p3.Rows), p3.HasMore)
	}

	p4, err := s.ProductPublishAttempts(context.Background(), &productdto.PublishAttemptListReq{
		ProjectID: "p1", ProductID: "prod-1", Page: 4, Size: 10,
	})
	if err != nil {
		t.Fatalf("超页查询失败: %v", err)
	}
	huge, err := s.ProductPublishAttempts(context.Background(), &productdto.PublishAttemptListReq{
		ProjectID: "p1", ProductID: "prod-1", Page: math.MaxInt, Size: 10,
	})
	if err != nil || len(huge.Rows) != 0 || huge.NextPage != 0 || huge.HasMore {
		t.Fatalf("超大页码应返回空页，实际 %+v，错误 %v", huge, err)
	}
	if len(p4.Rows) != 0 || p4.HasMore {
		t.Fatalf("超页应返回空集且 HasMore=false，实际 len=%d hasMore=%v", len(p4.Rows), p4.HasMore)
	}
}

func TestWave2DMapContainerSKUConflictChecksExactConstraint(t *testing.T) {
	skuErr := mapContainerSKUConflict(errors.New(`ERROR: duplicate key value violates unique constraint "uq_products_project_sku_code" (SQLSTATE 23505)`))
	if fact, ok := facing.FactOf(skuErr); !ok || fact.Key != productenums.ErrContainerSKUTaken {
		t.Fatalf("SKU 冲突应映射为 ErrContainerSKUTaken，实际 %v", skuErr)
	}

	slugErr := mapContainerSKUConflict(errors.New(`ERROR: duplicate key value violates unique constraint "uq_products_project_slug" (SQLSTATE 23505)`))
	if fact, ok := facing.FactOf(slugErr); !ok || fact.Key != productenums.ErrSlugTaken {
		t.Fatalf("slug 冲突应映射为 ErrSlugTaken，实际 %v", slugErr)
	}

	otherErr := mapContainerSKUConflict(gorm.ErrDuplicatedKey)
	if !errors.Is(otherErr, gorm.ErrDuplicatedKey) {
		t.Fatalf("未知唯一约束冲突不应误报为 SKU 冲突，实际 %v", otherErr)
	}
}

func TestWave2DPreserveUntouchedFieldsKeepsCustomAttrsAndBundleConfig(t *testing.T) {
	locked := &productmodel.ProductEntity{
		CustomAttributes: json.RawMessage(`[{"name":"尺寸","value":"M"}]`),
		BundleConfig:     json.RawMessage(`{"pricing":"discount","discount_pct":15}`),
	}
	e := &productmodel.ProductEntity{
		CustomAttributes: json.RawMessage(`[]`),
		BundleConfig:     json.RawMessage(`{}`),
	}
	preserveUntouchedFields(e, locked, &productdto.UpdateReq{})
	if string(e.CustomAttributes) != string(locked.CustomAttributes) {
		t.Fatalf("未提交 customAttributes 时应保留原值，实际 %s", e.CustomAttributes)
	}
	if string(e.BundleConfig) != string(locked.BundleConfig) {
		t.Fatalf("未提交 bundleConfig 时应保留原值，实际 %s", e.BundleConfig)
	}
}

func TestWave2DDispatchOutboxBatchRecoversPanic(t *testing.T) {
	s := &Service{}
	// s.m == nil 会触发 panic，dispatchOutboxBatch 必须捕获并安全返回。
	s.dispatchOutboxBatch(context.Background())
}

func TestWave2DSeoScoreInputPrefersCustomSEO(t *testing.T) {
	detail := seoTestProduct()
	detail.SEOTitle = "自定义商品标题"
	detail.SEODescription = "自定义商品描述"
	cat := seoTestCategory()
	cat.SEOTitle = "自定义分类标题"
	cat.SEODescription = "<p>自定义分类描述</p>"
	brand := seoTestBrand()
	brand.SEOTitle = "自定义品牌标题"
	brand.SEODescription = "<p>自定义品牌描述</p>"
	r := &seoReadStub{
		t:      t,
		get:    func(context.Context, *productdto.GetReq) (*productdto.ProductResp, error) { return detail, nil },
		getCat: func(context.Context, *productdto.GetCategoryReq) (*productdto.CategoryResp, error) { return cat, nil },
		listCats: func(context.Context, *productdto.ListCategoryReq) ([]*productdto.CategoryResp, error) {
			return nil, nil
		},
		getBrand: func(context.Context, *productdto.GetBrandReq) (*productdto.BrandResp, error) { return brand, nil },
	}
	insts := &seoInstanceStub{}

	pRes := SeoScoreInputOf(context.Background(), r, insts, scoring.KindProduct, detail.ID, seoTestProjectID, "", "zh-CN")
	if pRes.Err != nil || pRes.Input.SEOTitle != "自定义商品标题" || pRes.Input.SEODescription != "自定义商品描述" {
		t.Fatalf("商品 SEO 评分应优先取自定义 SEO 字段: err=%v input=%+v", pRes.Err, pRes.Input)
	}
	cRes := SeoScoreInputOf(context.Background(), r, insts, scoring.KindCategory, cat.ID, seoTestProjectID, "", "zh-CN")
	if cRes.Err != nil || cRes.Input.SEOTitle != "自定义分类标题" || cRes.Input.SEODescription != "自定义分类描述" {
		t.Fatalf("分类 SEO 评分应优先取自定义 SEO 字段: err=%v input=%+v", cRes.Err, cRes.Input)
	}
	bRes := SeoScoreInputOf(context.Background(), r, insts, scoring.KindBrand, brand.ID, seoTestProjectID, "", "zh-CN")
	if bRes.Err != nil || bRes.Input.SEOTitle != "自定义品牌标题" || bRes.Input.SEODescription != "自定义品牌描述" {
		t.Fatalf("品牌 SEO 评分应优先取自定义 SEO 字段: err=%v input=%+v", bRes.Err, bRes.Input)
	}
}
