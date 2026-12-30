package productservice

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/richtext"
	"go_wp/pkg/utils/money"
)

// ImportCatalog 固定创建草稿，不继承工程新建商品时的自动上架设置。
func (s *Service) ImportCatalog(ctx context.Context, sites projectcontract.SiteReader, req *productdto.ImportCatalogReq) (*productdto.ImportCatalogResp, error) {
	invalid := productenums.Err(productenums.ErrInvalidParam)
	if req == nil || req.ProjectID == "" || req.SiteID == "" || len(req.Products) < 1 || len(req.Products) > 100 ||
		len(req.Attributes) < 1 || len(req.Attributes) > 200 || s.targets == nil || s.fx == nil {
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
	if req.Currency == "" || currency != req.Currency {
		return nil, invalid
	}
	now := time.Now().UTC()
	attrs := make(map[string]*productmodel.ProductAttributeEntity, len(req.Attributes))
	var batch draftBatch
	for _, input := range req.Attributes {
		if attrs[input.Key] != nil {
			return nil, productenums.Err(productenums.ErrAttrKeyTaken)
		}
		attr, err := catalogAttribute(project, input, now)
		if err != nil {
			return nil, err
		}
		attrs[attr.Key] = attr
		batch.attributes = append(batch.attributes, attr)
	}
	result := &productdto.ImportCatalogResp{}
	used := map[string]bool{}
	for _, row := range req.Products {
		p, variants, err := s.catalogProduct(ctx, project, row, attrs, now)
		if err != nil {
			return nil, err
		}
		for _, key := range row.AttributeKeys {
			used[key] = true
		}
		batch.products = append(batch.products, p)
		batch.variants = append(batch.variants, variants...)
		result.Products = append(result.Products, productdto.CatalogProductRefResp{ID: p.ID, SKU: p.SKUCode, Slug: p.Slug})
	}
	if len(used) != len(attrs) {
		return nil, invalid
	}
	if err := s.saveDraftBatch(ctx, project, req.SiteID, req.OperatorID, batch, false); err != nil {
		return nil, err
	}
	result.Created = len(result.Products)
	return result, nil
}

func catalogAttribute(project string, input productdto.CatalogAttributeReq, now time.Time) (*productmodel.ProductAttributeEntity, error) {
	invalid := productenums.Err(productenums.ErrVariationAttributeInvalid)
	if !input.IsVariation || input.Key == "" || normalizeAttrToken(input.Key) != input.Key || strings.TrimSpace(input.Name) == "" || len(input.Values) == 0 {
		return nil, invalid
	}
	seen := map[string]bool{}
	values := make([]productdto.AttributeValueReq, 0, len(input.Values))
	for _, v := range input.Values {
		if v.Key == "" || normalizeAttrToken(v.Key) != v.Key || seen[v.Key] || strings.TrimSpace(v.Label) == "" || !v.Enabled {
			return nil, productenums.Err(productenums.ErrVariationValueInvalid)
		}
		seen[v.Key] = true
		values = append(values, productdto.AttributeValueReq{Key: v.Key, Label: v.Label, Sort: v.Sort, Enabled: &v.Enabled})
	}
	return &productmodel.ProductAttributeEntity{
		ID: uuid.NewString(), ProjectID: project, Key: input.Key, Name: strings.TrimSpace(input.Name), IsVariation: true,
		Values: encodeAttributeValues(sanitizeAttributeValues(values)), Metadata: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
	}, nil
}

func catalogPrice(raw json.RawMessage) (float64, error) {
	// 先精确到分，再适配现有商品模型的 numeric(12,2) 字段。
	cents, ok := money.ParseYuanToCents(string(raw))
	if !ok || cents > int64(productdto.PriceMax*100) {
		return 0, productenums.Err(productenums.ErrInvalidParam)
	}
	return float64(cents) / 100, nil
}

func (s *Service) catalogProduct(ctx context.Context, project string, row productdto.CatalogProductReq,
	attrs map[string]*productmodel.ProductAttributeEntity, now time.Time) (*productmodel.ProductEntity, []*productmodel.VariantEntity, error) {
	invalid := productenums.Err(productenums.ErrInvalidParam)
	if row.ProductType != productenums.ProductTypeVariable || strings.TrimSpace(row.Name) == "" || row.SKU == "" ||
		normalizeVariantSKU(row.SKU) != row.SKU || row.Slug == "" || normalizeSlug(row.Slug) != row.Slug ||
		len(row.Images) == 0 || len(row.ImageAlts) != len(row.Images) || !slices.Contains(row.Images, row.DefaultImage) ||
		len(row.AttributeKeys) == 0 || len(row.Variants) == 0 || len(row.Variants) > 200 {
		return nil, nil, invalid
	}
	images := mediaURLs(row.Images)
	if len(images) != len(row.Images) {
		return nil, nil, invalid
	}
	price, err := catalogPrice(row.DefaultPrice)
	if err != nil {
		return nil, nil, err
	}
	var selected []*productmodel.ProductAttributeEntity
	var ids []string
	for _, key := range row.AttributeKeys {
		a := attrs[key]
		if a == nil || slices.Contains(ids, a.ID) {
			return nil, nil, productenums.Err(productenums.ErrVariationAttributeInvalid)
		}
		ids = append(ids, a.ID)
		selected = append(selected, a)
	}
	row.Description.HTML = richtext.SanitizeRichHTML(row.Description.HTML)
	description, err := json.Marshal(row.Description)
	if err != nil {
		return nil, nil, err
	}
	empty := json.RawMessage("[]")
	p := &productmodel.ProductEntity{
		ID: uuid.NewString(), ProjectID: project, Name: strings.TrimSpace(row.Name), Subtitle: row.Subtitle,
		Description: description, SKUCode: row.SKU, Slug: row.Slug, ProductType: row.ProductType, Status: productenums.StatusDraft,
		SEOTitle: row.SEOTitle, SEODescription: row.SEODescription, DefaultPrice: &price, Unit: row.Unit,
		DefaultImage: mediaURL(row.DefaultImage), Images: orJSONList(images), ImageAlts: orJSONList(row.ImageAlts),
		AttributeIDs: orJSONList(ids), CategoryIDs: empty, TagIDs: empty, RelatedIDs: empty,
		Metadata: json.RawMessage(`{"catalogSample":true}`), CreatedAt: now, UpdatedAt: now,
	}
	order, allowed := attributeGroupOrder(p, selected), variationValueIndex(selected)
	seen := map[string]bool{}
	var variants []*productmodel.VariantEntity
	for i, variant := range row.Variants {
		if variant.StockLimit != nil && (*variant.StockLimit < 0 || *variant.StockLimit > math.MaxInt32) {
			return nil, nil, invalid
		}
		if len(variant.OptionValues) != len(selected) || variant.SKUCode == "" || normalizeVariantSKU(variant.SKUCode) != variant.SKUCode {
			return nil, nil, invalid
		}
		raw, err := json.Marshal(variant.OptionValues)
		if err != nil {
			return nil, nil, err
		}
		pairs, err := normalizeListOptionPairs(raw, allowed, order)
		if err != nil {
			return nil, nil, err
		}
		key := optionKey(pairs)
		if len(pairs) != len(selected) || seen[key] {
			return nil, nil, productenums.Err(productenums.ErrVariantOptionsInvalid)
		}
		seen[key] = true
		value, err := catalogPrice(variant.Price)
		if err != nil {
			return nil, nil, err
		}
		v, err := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{
			SKUCode: variant.SKUCode, Price: &value, Enabled: &variant.Enabled, OptionValues: encodeOptionPairs(pairs), Sort: i,
		})
		if err != nil {
			return nil, nil, err
		}
		v.StockLimit = variant.StockLimit
		variants = append(variants, v)
	}
	return p, variants, nil
}
