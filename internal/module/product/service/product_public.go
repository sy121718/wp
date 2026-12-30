package productservice

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/seo"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
	"slices"
	"strings"
	"time"
)

func (s *Service) PublicVariants(ctx context.Context, req *productdto.PublicVariantsReq) ([]productdto.PublicVariantResp, error) {
	ids, err := req.IDs()
	if err != nil {
		return nil, err
	}

	variants, err := s.m.ListVariantPublicFacts(ctx, ids, req.ProjectID)
	if err != nil {
		return nil, err
	}
	productIDs := make([]string, 0, len(variants))
	for _, v := range variants {
		productIDs = append(productIDs, v.ProductID)
	}

	products, err := s.m.ListStatusFactsByIDs(ctx, utils.MergeTrimmed("", productIDs), req.ProjectID)
	if err != nil {
		return nil, err
	}
	published := map[string]bool{}
	pubIDs := make([]string, 0, len(products))
	for _, p := range products {
		ok := strings.EqualFold(p.ProjectID, req.ProjectID) && p.Status == productenums.StatusPublished
		published[p.ID] = ok
		if ok {
			pubIDs = append(pubIDs, p.ID)
		}
	}
	if siteID := strings.TrimSpace(req.SiteID); siteID != "" && len(pubIDs) > 0 {
		allowed, aerr := s.m.SitePublicProductPaths(ctx, req.ProjectID, siteID, pubIDs)
		if aerr != nil {
			return nil, aerr
		}
		for _, id := range pubIDs {
			if allowed[id] == "" {
				published[id] = false
			}
		}
	}
	byID := map[string]productdto.PublicVariantResp{}
	visible := make([]*productmodel.VariantEntity, 0, len(variants))
	for _, v := range variants {
		if !published[v.ProductID] {
			continue
		}
		price, _ := money.YuanFloatToCentsChecked(v.Price)
		byID[v.ID] = productdto.PublicVariantResp{ID: v.ID, Known: true, Enabled: v.Enabled, Price: &price}
		visible = append(visible, v)
	}
	available, err := s.variantAvailabilityFacts(ctx, req.ProjectID, visible)
	if err != nil {
		return nil, err
	}
	result := make([]productdto.PublicVariantResp, 0, len(ids))
	for _, id := range ids {
		fact, ok := byID[id]
		if !ok {
			fact = productdto.PublicVariantResp{ID: id}
		}
		if n, known := available[id]; known && fact.Known {
			fact.Available = &n
		}
		result = append(result, fact)
	}
	return result, nil
}

func (s *Service) PublicProductOptions(ctx context.Context, req *productdto.PublicProductOptionsReq) (*productdto.PublicProductOptionsResp, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || uuid.Validate(req.ProductID) != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}

	// 访客读取同样要带工程作用域：sys_localization 按工程 FORCE RLS。
	ctx = core.WithBuildProjectID(ctx, req.ProjectID)
	row, err := s.m.GetPublicOptionFacts(ctx, req.ProductID, req.ProjectID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	if row.ProjectID != req.ProjectID || row.Status != productenums.StatusPublished {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	if siteID := strings.TrimSpace(req.SiteID); siteID != "" {
		allowed, aerr := s.m.SitePublicProductPaths(ctx, req.ProjectID, siteID, []string{row.ID})
		if aerr != nil {
			return nil, aerr
		}
		if allowed[row.ID] == "" {
			return nil, productenums.Err(productenums.ErrNotFound)
		}
	}

	all, err := s.m.ListVariantDisplayFacts(ctx, []string{row.ID})
	if err != nil {
		return nil, err
	}
	variants := make([]*productmodel.VariantEntity, 0, len(all))
	for _, variant := range all {
		if variant.Enabled {
			variants = append(variants, variant)
		}
	}
	attrs, err := s.m.ListAttributesByIDs(ctx, decodeStrings(row.AttributeIDs), req.ProjectID)
	if err != nil {
		return nil, err
	}
	lang := strings.TrimSpace(req.Lang)
	if lang == "" {
		lang = i18n.GetDefaultLang()
	}
	loc := s.precomputeRelatedTexts(ctx, lang, nil, nil, nil, attrs)

	var groups []optionGroupJSON
	if err = json.Unmarshal([]byte(optionsJSON(row, variants, attrs, loc)), &groups); err != nil {
		return nil, err
	}
	values := s.translateFields(ctx, lang, productcontract.EntityTypeProduct, map[string]string{"id": row.ID, "name": row.Name})
	result := &productdto.PublicProductOptionsResp{ID: row.ID, Name: values["name"], Options: []productdto.PublicProductOptionResp{}, Variants: []productdto.PublicProductVariantOptionResp{}}
	for _, group := range groups {
		option := productdto.PublicProductOptionResp{Key: group.Key, Name: group.Name, Values: []productdto.PublicProductOptionValueResp{}}
		for _, value := range group.Values {
			option.Values = append(option.Values, productdto.PublicProductOptionValueResp{Key: value.Key, Name: value.Label})
		}
		result.Options = append(result.Options, option)
	}
	for _, variant := range variants {
		price, _ := money.YuanFloatToCentsChecked(variant.Price)
		fact := productdto.PublicProductVariantOptionResp{ID: variant.ID, SKU: variant.SKUCode, Options: map[string]string{}, Price: price}
		if variant.ComparePrice != nil {
			value, _ := money.YuanFloatToCentsChecked(*variant.ComparePrice)
			fact.ComparePrice = &value
		}
		if len(variant.OptionValues) != 0 {
			if err = json.Unmarshal(variant.OptionValues, &fact.Options); err != nil {
				return nil, err
			}
		}
		result.Variants = append(result.Variants, fact)
	}
	return result, nil
}

const (
	publicCatalogMaxPage     = 100
	publicCatalogMaxPageSize = 60
)

func (s *Service) PublicCatalog(ctx context.Context, req *productdto.PublicCatalogReq) (*productdto.PublicCatalogResp, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || req.Page < 0 || req.Page > publicCatalogMaxPage || req.PageSize < 0 || req.PageSize > publicCatalogMaxPageSize {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	siteID := strings.TrimSpace(req.SiteID)
	if siteID != "" && uuid.Validate(siteID) != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	f, err := catalogFilter(req.Filter, false)
	if err != nil {
		return nil, err
	}
	order := strings.TrimSpace(req.Sort)
	if !publicCatalogSort(order) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	page, size := req.Page, req.PageSize
	if page == 0 {
		page = 1
	}
	if size == 0 {
		// 未显式给 pageSize 时用工程设置（1–60），读设置失败回退内置默认。
		size = s.CatalogPageSize(ctx, req.ProjectID)
	}
	f.ProjectID, f.SiteID, f.Order, f.Keyword = req.ProjectID, siteID, order, strings.TrimSpace(req.Query)
	lang := s.publicCatalogLang(ctx, req.ProjectID, req.Lang)

	if s.catalogSF == nil {
		return s.loadPublicCatalogPage(ctx, req, f, lang, page, size)
	}
	// 合并并发相同的公开目录读请求（无缓存过期延迟，防热点读风暴击穿连接池）。
	sfKey := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%d|%d", req.ProjectID, siteID, lang, order, f.Keyword, req.Filter, page, size)
	v, err, _ := s.catalogSF.Do(sfKey, func() (any, error) {
		return s.loadPublicCatalogPage(context.WithoutCancel(ctx), req, f, lang, page, size)
	})
	if err != nil {
		return nil, err
	}
	return v.(*productdto.PublicCatalogResp), nil
}

func (s *Service) loadPublicCatalogPage(ctx context.Context, req *productdto.PublicCatalogReq, f productmodel.CollectionFilter, lang string, page, size int) (*productdto.PublicCatalogResp, error) {
	out := &productdto.PublicCatalogResp{Items: []productdto.PublicCatalogItemResp{}, Page: page, PageSize: size}
	// 首页直接随首行取窗口计数。深页先计数，以有效页取行，避免越界时多查一次空页。
	var total int64
	var err error
	if page > 1 {
		total, err = s.m.CountPublicCatalog(ctx, f, lang)
		if err != nil {
			return nil, err
		}
		out.Pagination = pagination.NewPage(total, page, size)
		out.Total, out.Page = total, out.Pagination.Page
		if total == 0 {
			return out, nil
		}
	}
	rows, paths, count, err := s.m.ListPublicCatalogPage(ctx, f, lang, size, pagination.PageOffset(out.Page, size), page == 1)
	if err != nil {
		return nil, err
	}
	if page == 1 {
		out.Pagination = pagination.NewPage(count, page, size)
		out.Total = count
	}
	if len(rows) == 0 {
		return out, nil
	}
	return s.fillCatalogItems(ctx, out, rows, paths, req.ProjectID, req.Lang)
}

func catalogFilter(raw string, preview bool) (productmodel.CollectionFilter, error) {
	filter := map[string]string{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &filter); err != nil {
			return productmodel.CollectionFilter{}, productenums.Err(productenums.ErrInvalidParam)
		}
	}
	if filter == nil {
		filter = map[string]string{}
	}
	if !preview || filter[productcontract.CollectionFilterStatus] == "" {
		filter[productcontract.CollectionFilterStatus] = productenums.StatusPublished
	}
	f, err := parseCollectionFilter(filter)
	if err != nil || (f.Status != productenums.StatusPublished && f.Status != productenums.StatusDraft && f.Status != productenums.StatusArchived) {
		return productmodel.CollectionFilter{}, productenums.Err(productenums.ErrInvalidParam)
	}
	return f, nil
}

// PreviewCatalog 与工作台编译首屏共用工程商品集合。预览不要求已有站点发布产物，也不交付跳转地址。
func (s *Service) PreviewCatalog(ctx context.Context, req *productdto.PreviewCatalogReq) (*productdto.PublicCatalogResp, error) {
	if req == nil || uuid.Validate(req.ScopeID) != nil || req.Page < 0 || req.Page > publicCatalogMaxPage ||
		req.PageSize < 0 || req.PageSize > publicCatalogMaxPageSize || !publicCatalogSort(req.Sort) ||
		(core.BuildProjectID(ctx) != "" && core.BuildProjectID(ctx) != req.ScopeID) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	f, err := catalogFilter(req.Filter, true)
	if err != nil {
		return nil, err
	}
	scope, err := s.ResolveCatalogScope(ctx, req.ScopeID)
	if err != nil {
		return nil, err
	}
	f.ProjectID, f.Order, f.Keyword = scope.ProjectID, strings.TrimSpace(req.Sort), strings.TrimSpace(req.Query)
	size := req.PageSize
	if size == 0 {
		size = s.CatalogPageSize(ctx, scope.ProjectID)
	}
	total, err := s.m.CountForCollection(ctx, f)
	if err != nil {
		return nil, err
	}
	page := pagination.NewPage(total, req.Page, size)
	out := &productdto.PublicCatalogResp{Items: []productdto.PublicCatalogItemResp{}, Pagination: page, Total: total, Page: page.Page, PageSize: size}
	if total == 0 {
		return out, nil
	}
	rows, err := s.m.ListForCollection(ctx, f, size, pagination.PageOffset(page.Page, size))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	return s.fillCatalogItems(ctx, out, rows, nil, scope.ProjectID, req.Lang)
}

func (s *Service) fillCatalogItems(ctx context.Context, out *productdto.PublicCatalogResp, rows []*productmodel.ProductEntity, paths map[string]string, projectID, lang string) (*productdto.PublicCatalogResp, error) {
	ids := make([]string, 0, len(rows))
	values := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		values = append(values, map[string]string{"id": row.ID, "name": row.Name, "subtitle": row.Subtitle})
	}
	// 真实业务译文仍按传入的 lang 取，解析出的语言只用于候选发布资格。
	// 访客读取同样要带工程作用域：sys_localization 按工程 FORCE RLS。
	s.translateFieldsBatch(core.WithBuildProjectID(ctx, projectID), lang, productcontract.EntityTypeProduct, values)

	variants, err := s.m.ListVariantPriceFacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	tags, err := s.tagIndex(ctx, projectID, rows)
	if err != nil {
		return nil, err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	for _, v := range variants {
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
	}
	// 新品标：与集合源同一口径（工程设置天数 + 上架时间）。
	newBadgeDays := 0
	if commerce, cerr := s.CommerceSettings(ctx, projectID); cerr == nil {
		newBadgeDays = commerce.NewBadgeDays
	}
	newSince := time.Now().UTC().AddDate(0, 0, -newBadgeDays)
	for i, row := range rows {
		item := productdto.PublicCatalogItemResp{ID: row.ID, Name: values[i]["name"], Subtitle: values[i]["subtitle"], Images: imageURLs(row), Slug: row.Slug, Unit: row.Unit, Tags: []string{}}
		if path := paths[row.ID]; path != "" {
			item.URL = seo.AbsoluteSiteURL(path)
		}
		if newBadgeDays > 0 {
			listed := row.CreatedAt
			if row.PublishedAt != nil {
				listed = *row.PublishedAt
			}
			item.IsNew = !listed.Before(newSince)
		}
		var alts []string
		_ = json.Unmarshal(row.ImageAlts, &alts)
		if len(alts) > 0 {
			item.ImageAlt = alts[0]
		}
		for _, tagID := range decodeStrings(row.TagIDs) {
			if tag := tags[tagID]; tag != nil {
				item.Tags = append(item.Tags, tag.Name)
			}
		}

		summary := summarizeVariantPrices(byProduct[row.ID], true)
		if summary.MinVariant != nil {
			price, _ := money.YuanFloatToCentsChecked(summary.MinPrice)
			item.Price = &price
			if summary.MinVariant.ComparePrice != nil {
				compare, _ := money.YuanFloatToCentsChecked(*summary.MinVariant.ComparePrice)
				item.ComparePrice = &compare
			}
			maxPrice, _ := money.YuanFloatToCentsChecked(summary.MaxPrice)
			item.MaxPrice = &maxPrice
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// publicCatalogLang 复用 projectcontract.DefaultLocale 的既有语义：显式传入的语言原样使用，
// 未传时才按工程默认语言解析（product service 已持有 project 端口）。
func (s *Service) publicCatalogLang(ctx context.Context, projectID, lang string) string {
	if strings.TrimSpace(lang) == "" {
		lang = projectcontract.DefaultLocale(ctx, s.project, projectID)
	}
	return lang
}

func publicCatalogSort(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || slices.Contains(productcontract.CollectionOrderBy(), value)
}
