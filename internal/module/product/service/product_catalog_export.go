package productservice

import (
	"cmp"
	"context"
	"slices"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/richtext"
	"go_wp/pkg/utils/money"
)

// ExportCatalog 仅导出经目录包导入且仍为草稿、仍投放在当前站点的示例商品。
func (s *Service) ExportCatalog(ctx context.Context, sites projectcontract.SiteReader, req *productdto.ExportCatalogReq) (*productdto.ExportCatalogResp, error) {
	invalid := productenums.Err(productenums.ErrInvalidParam)
	if req == nil || req.ProjectID == "" || req.SiteID == "" || s.targets == nil || s.fx == nil {
		return nil, invalid
	}
	project, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if err = checkTaxonomySite(ctx, sites, project, req.SiteID); err != nil {
		return nil, err
	}
	currency, err := s.fx.BaseCurrency(ctx, project)
	if err != nil {
		return nil, err
	}
	ids, err := s.targets.ListEnabledBySite(ctx, project, req.SiteID, productcontract.EntityTypeProduct)
	if err != nil {
		return nil, err
	}
	products, variants, err := s.m.ListCatalogDrafts(ctx, project, ids, 101)
	if err != nil {
		return nil, err
	}
	if len(products) > 100 {
		return nil, invalid
	}
	result := &productdto.ExportCatalogResp{
		Currency: currency, Products: []productdto.CatalogProductReq{}, Attributes: []productdto.CatalogAttributeReq{},
	}
	var attrIDs []string
	for _, p := range products {
		attrIDs = append(attrIDs, decodeStrings(p.AttributeIDs)...)
	}
	attrs, err := s.m.ListAttributesByIDs(ctx, attrIDs, project)
	if err != nil {
		return nil, err
	}
	if len(attrs) > 200 {
		return nil, invalid
	}
	slices.SortFunc(attrs, func(a, b *productmodel.ProductAttributeEntity) int { return cmp.Compare(a.Key, b.Key) })
	keys := make(map[string]string, len(attrs))
	for _, a := range attrs {
		keys[a.ID] = a.Key
		axis := productdto.CatalogAttributeReq{Key: a.Key, Name: a.Name, IsVariation: a.IsVariation}
		for _, value := range enabledAttributeValues(a) {
			axis.Values = append(axis.Values, productdto.CatalogValueReq{
				Key: value.Key, Label: value.Label, Sort: value.Sort, Enabled: value.Enabled,
			})
		}
		result.Attributes = append(result.Attributes, axis)
	}
	grouped := map[string][]*productmodel.VariantEntity{}
	for _, v := range variants {
		grouped[v.ProductID] = append(grouped[v.ProductID], v)
	}
	for _, p := range products {
		if p.DefaultPrice == nil || len(grouped[p.ID]) == 0 || len(grouped[p.ID]) > 200 {
			return nil, invalid
		}
		row := productdto.CatalogProductReq{
			Name: p.Name, Subtitle: p.Subtitle, SKU: p.SKUCode, Slug: p.Slug, Unit: p.Unit, ProductType: p.ProductType,
			SEOTitle: p.SEOTitle, SEODescription: p.SEODescription, Images: decodeStrings(p.Images), ImageAlts: decodeStrings(p.ImageAlts),
			DefaultImage: p.DefaultImage, DefaultPrice: json.RawMessage(money.FormatYuan(*p.DefaultPrice)),
		}
		row.Description.HTML = richtext.SanitizeRichHTML(descriptionHTML(p.Description))
		for _, id := range decodeStrings(p.AttributeIDs) {
			if keys[id] == "" {
				return nil, invalid
			}
			row.AttributeKeys = append(row.AttributeKeys, keys[id])
		}
		for _, v := range grouped[p.ID] {
			item := productdto.CatalogVariantReq{
				SKUCode: v.SKUCode, Price: json.RawMessage(money.FormatYuan(v.Price)), Enabled: v.Enabled, StockLimit: v.StockLimit,
			}
			if err := json.Unmarshal(v.OptionValues, &item.OptionValues); err != nil {
				return nil, err
			}
			row.Variants = append(row.Variants, item)
		}
		result.Products = append(result.Products, row)
	}
	return result, nil
}
