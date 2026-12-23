package productservice

import (
	"context"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
)

func TestCategoryAndBrandSEOFieldsPreferCustomValues(t *testing.T) {
	s := &Service{}
	ctx := context.Background()

	category := &productmodel.ProductCategoryEntity{
		Name: "夏季", Description: "<p>透气亲肤</p>",
		SEOTitle: "自定义 SEO 标题", SEODescription: "自定义 SEO 描述",
	}
	values := s.categoryValues(ctx, "", category)
	if values["seoTitle"] != "自定义 SEO 标题" {
		t.Errorf("分类 seoTitle 应优先取自定义值，实际 %q", values["seoTitle"])
	}
	if values["seoDescription"] != "自定义 SEO 描述" {
		t.Errorf("分类 seoDescription 应优先取自定义值，实际 %q", values["seoDescription"])
	}

	emptyCategory := &productmodel.ProductCategoryEntity{Name: "冬季", Description: "<p>保暖</p>"}
	emptyValues := s.categoryValues(ctx, "", emptyCategory)
	if emptyValues["seoTitle"] != "冬季" || emptyValues["seoDescription"] != "<p>保暖</p>" {
		t.Errorf("分类未填 SEO 字段时应回落名称/描述，实际 %q / %q", emptyValues["seoTitle"], emptyValues["seoDescription"])
	}

	brand := &productmodel.ProductBrandEntity{
		Name: "山野", Description: "户外品牌",
		SEOTitle: "自定义品牌 SEO 标题", SEODescription: "自定义品牌 SEO 描述",
	}
	brandValues := s.brandValues(ctx, "", brand)
	if brandValues["seoTitle"] != "自定义品牌 SEO 标题" {
		t.Errorf("品牌 seoTitle 应优先取自定义值，实际 %q", brandValues["seoTitle"])
	}
	if brandValues["seoDescription"] != "自定义品牌 SEO 描述" {
		t.Errorf("品牌 seoDescription 应优先取自定义值，实际 %q", brandValues["seoDescription"])
	}
}

func TestApplySEOAliasesPreservesCustomValues(t *testing.T) {
	batches := []map[string]string{{
		"name": "Summer Shirt", "description": "Breathable",
		"seoTitle": "自定义标题", "seoDescription": "自定义描述",
	}}
	applySEOAliases(productcontract.EntityTypeCategory, batches)
	if batches[0]["seoTitle"] != "自定义标题" {
		t.Errorf("分类已有自定义 seoTitle 时不应被覆盖，实际 %q", batches[0]["seoTitle"])
	}
	if batches[0]["seoDescription"] != "自定义描述" {
		t.Errorf("分类已有自定义 seoDescription 时不应被覆盖，实际 %q", batches[0]["seoDescription"])
	}
}

func TestApplySEOAliasesFillsEmptyCategoryFields(t *testing.T) {
	batches := []map[string]string{{
		"name": "Summer Shirt", "description": "Breathable",
		"seoTitle": "", "seoDescription": "   ",
	}}
	applySEOAliases(productcontract.EntityTypeCategory, batches)
	if batches[0]["seoTitle"] != "Summer Shirt" {
		t.Errorf("分类 seoTitle 为空时应回落 name，实际 %q", batches[0]["seoTitle"])
	}
	if batches[0]["seoDescription"] != "Breathable" {
		t.Errorf("分类 seoDescription 为空时应回落 description，实际 %q", batches[0]["seoDescription"])
	}
}

func TestApplySEOAliasesProductUsesSubtitle(t *testing.T) {
	batches := []map[string]string{{
		"name": "衬衫", "subtitle": "轻薄透气", "description": "<p>正文</p>",
	}}
	applySEOAliases(productcontract.EntityTypeProduct, batches)
	if batches[0]["seoTitle"] != "衬衫" {
		t.Errorf("商品 seoTitle 应同步为 name，实际 %q", batches[0]["seoTitle"])
	}
	if batches[0]["seoDescription"] != "轻薄透气" {
		t.Errorf("商品 seoDescription 应同步为 subtitle，实际 %q", batches[0]["seoDescription"])
	}
}

func TestApplySEOAliasesKeepsValueWithoutSource(t *testing.T) {
	batches := []map[string]string{{"seoTitle": "旧值"}}
	applySEOAliases(productcontract.EntityTypeCategory, batches)
	if batches[0]["seoTitle"] != "旧值" {
		t.Errorf("没有 name 时不该改写 seoTitle，实际 %q", batches[0]["seoTitle"])
	}
}

func TestApplySEOAliasesIgnoresOtherTypes(t *testing.T) {
	batches := []map[string]string{{"name": "标签", "seoTitle": "旧值"}}
	applySEOAliases(productcontract.EntityTypeTag, batches)
	if batches[0]["seoTitle"] != "旧值" {
		t.Errorf("标签类型不该被同步，实际 %q", batches[0]["seoTitle"])
	}
}
