package productservice

import (
	"slices"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
)

func TestMatchCatalogKeepsDirectoryOrderAndFilters(t *testing.T) {
	p := &productdto.ProductResp{CategoryIDs: []string{"b", "a", "missing"}, PrimaryCategoryID: "b", BrandID: "brand", TagIDs: []string{"second", "missing", "first"}}
	list := &productdto.ProductListResp{Items: []*productdto.ProductResp{p}}
	cats := []*productdto.CategoryResp{{ID: "a", Name: "分类甲"}, {ID: "b", Name: "分类乙"}}
	brands := []*productdto.BrandResp{{ID: "brand", Name: "品牌"}}
	tags := []*productdto.TagResp{{ID: "first", Name: "手动"}, {ID: "second", Name: "自动"}}
	req := CatalogQuery("project", &productdto.ProductListPageReq{AttrKey: "颜色", AttrValue: "蓝"}, []string{})
	p.StockWarehouses = []*productdto.ProductWarehouseStockResp{{WarehouseID: "w2", State: "tracked", Quantity: 5}}
	result := MatchCatalog(list, req, cats, brands, tags, []productdto.WarehouseOptionResp{{ID: "w1"}, {ID: "w2"}})
	if !result.HasFilter || !result.HasAttrFilter || req.IDs == nil || len(result.Items) != 1 {
		t.Fatalf("查询事实错误：%+v", result)
	}
	item := result.Items[0]
	if len(item.Warehouses) != 2 || item.Warehouses[0].State != "none" || item.Warehouses[1].Quantity != 5 {
		t.Fatalf("仓库匹配错误：%+v", item.Warehouses)
	}
	if item.CategoryName != "分类乙" || item.AdditionalCategories != 1 || item.BrandName != "品牌" || !slices.Equal(item.TagNames, []string{"手动", "自动"}) {
		t.Fatalf("目录关联错误：%+v", item)
	}
	p.PrimaryCategoryID = "missing"
	req.AttrValue = ""
	result = MatchCatalog(list, req, cats, nil, nil, nil)
	if result.HasFilter || result.Items[0].CategoryName != "分类甲" || result.Items[0].BrandName != "" || len(result.Items[0].TagNames) != 0 {
		t.Fatalf("缺失关联或单边筛选错误：%+v", result)
	}
}

func TestMatchProductDetailGroups(t *testing.T) {
	p := &productdto.ProductResp{Tags: []*productdto.TagResp{{Kind: "rule"}, {Kind: "manual"}, nil}}
	facts := MatchProductDetail(p, "b", "a", []productcontract.DetailTemplateCandidateView{{ID: "a", Name: "默认"}, {ID: "b", Name: "绑定"}})
	if facts.BoundName != "绑定" || facts.DefaultName != "默认" || len(facts.ManualTags) != 1 || facts.ManualTags[0] != p.Tags[1] || len(facts.RuleTags) != 1 || facts.RuleTags[0] != p.Tags[0] {
		t.Fatalf("详情关联错误：%+v", facts)
	}
}
