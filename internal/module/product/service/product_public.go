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
		allowed, aerr := s.m.FilterSitePublicProductIDs(ctx, req.ProjectID, siteID, pubIDs)
		if aerr != nil {
			return nil, aerr
		}
		for _, id := range pubIDs {
			if !allowed[id] {
				published[id] = false
			}
		}
	}
	byID := map[string]productdto.PublicVariantResp{}
	publicIDs := make([]string, 0, len(variants))
	for _, v := range variants {
		if !published[v.ProductID] {
			continue
		}
		price, _ := money.YuanFloatToCentsChecked(v.Price)
		byID[v.ID] = productdto.PublicVariantResp{ID: v.ID, Known: true, Enabled: v.Enabled, Price: &price}
		publicIDs = append(publicIDs, v.ID)
	}
	available, err := s.VariantAvailabilities(ctx, req.ProjectID, publicIDs)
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
		allowed, aerr := s.m.FilterSitePublicProductIDs(ctx, req.ProjectID, siteID, []string{row.ID})
		if aerr != nil {
			return nil, aerr
		}
		if !allowed[row.ID] {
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
	values := s.translateFields(ctx, lang, "product", map[string]string{"name": row.Name})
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
	filter := map[string]string{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
	}
	if filter == nil {
		filter = map[string]string{}
	}
	filter[productcontract.CollectionFilterStatus] = productenums.StatusPublished
	f, err := parseCollectionFilter(filter)
	if err != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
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

	if s.runtime == nil {
		return s.loadPublicCatalogPage(ctx, req, f, lang, page, size)
	}
	// 合并并发相同的公开目录读请求（无缓存过期延迟，防热点读风暴击穿连接池）。
	sfKey := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%d|%d", req.ProjectID, siteID, lang, order, f.Keyword, req.Filter, page, size)
	v, err, _ := s.runtime.catalogSF.Do(sfKey, func() (any, error) {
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
	ids := make([]string, 0, len(rows))
	values := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		values = append(values, map[string]string{"name": row.Name, "subtitle": row.Subtitle})
	}
	// 真实业务译文仍按传入的 req.Lang 取，解析出的语言只用于候选发布资格。
	// 访客读取同样要带工程作用域：sys_localization 按工程 FORCE RLS。
	s.translateFieldsBatch(core.WithBuildProjectID(ctx, req.ProjectID), req.Lang, productcontract.EntityTypeProduct, values)

	variants, err := s.m.ListVariantPriceFacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	tags, err := s.tagIndex(ctx, req.ProjectID, rows)
	if err != nil {
		return nil, err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	for _, v := range variants {
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
	}
	// 新品标：与集合源同一口径（工程设置天数 + 上架时间）。
	newBadgeDays := 0
	if commerce, cerr := s.CommerceSettings(ctx, req.ProjectID); cerr == nil {
		newBadgeDays = commerce.NewBadgeDays
	}
	newSince := time.Now().UTC().AddDate(0, 0, -newBadgeDays)
	for i, row := range rows {
		// 候选资格与路径都由 SQL 保证（工程、状态、发布产物、非空路径），这里直接构造，不做二次过滤。
		item := productdto.PublicCatalogItemResp{ID: row.ID, Name: values[i]["name"], Subtitle: values[i]["subtitle"], URL: seo.AbsoluteSiteURL(paths[row.ID]), Images: imageURLs(row), Slug: row.Slug, Unit: row.Unit, Tags: []string{}}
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
	switch strings.TrimSpace(value) {
	case "", "default", "newest", "oldest", "priceAsc", "priceDesc", "ratingDesc":
		return true
	}
	return false
}
