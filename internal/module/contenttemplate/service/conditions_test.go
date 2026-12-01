package contenttemplateservice

import (
	"testing"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
)

func TestSelectTemplateForAttributesPrecedence(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	rows := []*contenttemplatemodel.TemplateEntity{
		{
			ID: "tpl-default", EntityType: "product", TemplateRole: "detail",
			IsDefault: true, Priority: 0, Conditions: []byte(`{}`), UpdatedAt: t0,
		},
		{
			ID: "tpl-cat-low", EntityType: "product", TemplateRole: "detail",
			IsDefault: false, Priority: 10, Conditions: []byte(`{"categoryIds":["cat-shoes"]}`), UpdatedAt: t0,
		},
		{
			ID: "tpl-vip-high", EntityType: "product", TemplateRole: "detail",
			IsDefault: false, Priority: 50, Conditions: []byte(`{"categoryIds":["cat-shoes"],"brandIds":["brand-nike"],"tags":["vip"]}`), UpdatedAt: t0,
		},
	}

	// 1. 全命中多维条件（AND 关系）时优先于低优先级条件与默认模板
	got := SelectTemplateForAttributes(rows, contenttemplatecontract.MatchAttributes{
		CategoryIDs: []string{"cat-shoes"},
		BrandID:     "brand-nike",
		Tags:        []string{"vip"},
	})
	if got == nil || got.ID != "tpl-vip-high" {
		t.Fatalf("应命中高优先级全条件模板，实际 %+v", got)
	}

	// 2. 缺其中一个维度（brand 不命中），降落到只配了 categoryIds 的低优先级条件模板
	got = SelectTemplateForAttributes(rows, contenttemplatecontract.MatchAttributes{
		CategoryIDs: []string{"cat-shoes"},
		BrandID:     "brand-other",
		Tags:        []string{"vip"},
	})
	if got == nil || got.ID != "tpl-cat-low" {
		t.Fatalf("多维条件缺项时应降落到分类条件模板，实际 %+v", got)
	}

	// 3. 均未命中条件时，回落到默认模板
	got = SelectTemplateForAttributes(rows, contenttemplatecontract.MatchAttributes{
		CategoryIDs: []string{"cat-hats"},
	})
	if got == nil || got.ID != "tpl-default" {
		t.Fatalf("条件未命中时应回落到默认模板，实际 %+v", got)
	}
}

func TestMatchConditionsDimensions(t *testing.T) {
	cond := contenttemplatecontract.ParseTemplateConditions([]byte(`{"categoryIds":["c1","c2"],"tags":["hot","new"]}`))
	if contenttemplatecontract.MatchConditions(cond, contenttemplatecontract.MatchAttributes{CategoryIDs: []string{"C2"}, Tags: []string{"other"}}) {
		t.Fatal("标签未命中时 AND 条件应返回 false")
	}
	if !contenttemplatecontract.MatchConditions(cond, contenttemplatecontract.MatchAttributes{CategoryIDs: []string{"C2"}, Tags: []string{"NEW"}}) {
		t.Fatal("同维度 OR + 大小写无关 + 跨维度 AND 应返回 true")
	}
	if contenttemplatecontract.MatchConditions(contenttemplatecontract.TemplateConditions{}, contenttemplatecontract.MatchAttributes{CategoryIDs: []string{"c1"}}) {
		t.Fatal("空条件规则不该算作条件命中")
	}
}
