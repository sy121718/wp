package productservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/commerceport"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/seo"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
)

// 商品集合数据源：筛选解析、分页取数与商品集合项 JSON 序列化。

const collectionItemLimit = 100

var _ core.CollectionPager = (*Service)(nil)

func (s *Service) resolveCollection(ctx context.Context, source string, q core.CollectionQuery) (items []map[string]any, total int, err error) {
	if source != productcontract.CollectionSourceProduct {
		return nil, 0, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionSourceInvalid), source)
	}
	filter, offset, limit := q.Filter, q.Offset, q.Limit
	f, err := parseCollectionFilter(filter)
	if err != nil {
		return nil, 0, err
	}

	f.Order = strings.TrimSpace(q.OrderBy)
	if !publicCatalogSort(f.Order) {
		return nil, 0, fmt.Errorf("%w: orderBy", productenums.Err(productenums.ErrCollectionFilterInvalid))
	}
	f.ProjectID = core.BuildProjectID(ctx)
	siteID, published := commerceport.CatalogSite(ctx)
	if f.ProjectID == "" || (published && siteID == "") || (f.IDs != nil && len(f.IDs) == 0) {
		return []map[string]any{}, 0, nil
	}
	if relatedID := strings.TrimSpace(filter[productcontract.CollectionFilterRelatedTo]); relatedID != "" {
		if !isUUID(relatedID) {
			return nil, 0, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), productcontract.CollectionFilterRelatedTo)
		}
		target, gerr := s.m.Get(ctx, relatedID, f.ProjectID)
		if gerr != nil {
			if errors.Is(gerr, gorm.ErrRecordNotFound) {
				return []map[string]any{}, 0, nil
			}
			return nil, 0, gerr
		}
		relIDs := decodeStrings(target.RelatedIDs)
		if len(relIDs) == 0 {
			return []map[string]any{}, 0, nil
		}
		if f.IDs == nil {
			f.IDs = relIDs
		} else {
			// 指定商品与关联商品同时出现时取交集，不能用关联列表覆盖作者的选择。
			related := make(map[string]bool, len(relIDs))
			for _, id := range relIDs {
				related[id] = true
			}
			f.IDs = slices.DeleteFunc(f.IDs, func(id string) bool { return !related[id] })
			if len(f.IDs) == 0 {
				return []map[string]any{}, 0, nil
			}
		}
	}
	lang := core.BuildLang(ctx)
	var rows []*productmodel.ProductEntity
	var publishedPaths map[string]string
	var count int64
	if published {
		f.SiteID, f.Status = siteID, productenums.StatusPublished
		lang = s.publicCatalogLang(ctx, f.ProjectID, lang)
		rows, publishedPaths, count, err = s.m.ListPublicCatalogPage(ctx, f, lang, limit, offset, true)
		if err == nil && len(rows) == 0 && offset > 0 {
			count, err = s.m.CountPublicCatalog(ctx, f, lang)
		}
	} else {
		rows, err = s.m.ListForCollection(ctx, f, limit, offset)
		if err == nil {
			if len(rows) > 0 && len(rows) < limit {
				count = int64(offset + len(rows))
			} else if len(rows) > 0 || offset > 0 {
				count, err = s.m.CountForCollection(ctx, f)
			}
		}
	}
	if err != nil {
		return nil, 0, err
	}
	items = make([]map[string]any, 0, len(rows))
	if len(rows) == 0 {
		return items, int(count), nil
	}
	ids := make([]string, 0, len(rows))
	attrIDs := make([]string, 0, len(rows))
	seenAttr := map[string]bool{}
	for _, r := range rows {
		ids = append(ids, r.ID)
		for _, id := range decodeStrings(r.AttributeIDs) {
			if !seenAttr[id] {
				seenAttr[id] = true
				attrIDs = append(attrIDs, id)
			}
		}
	}

	variants, err := s.m.ListVariantDisplayFacts(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	for _, v := range variants {
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
	}
	attrs, err := s.m.ListAttributesByIDs(ctx, attrIDs, f.ProjectID)
	if err != nil {
		return nil, 0, err
	}

	categoryIndex, brandIndex, tagIndex, ierr := s.taxonomyIndex(ctx, f.ProjectID, rows)
	if ierr != nil {
		return nil, 0, ierr
	}

	pre := s.precomputeRelatedTexts(ctx, lang, categoryIndex, brandIndex, tagIndex, attrs)
	valueBatches := make([]map[string]string, 0, len(rows))
	for _, r := range rows {

		loc := s.localizeRelatedWithPrecomputed(ctx, lang, r, pre, categoryIndex, brandIndex, tagIndex, attrs)
		valueBatches = append(valueBatches, productFieldValues(r, byProduct[r.ID], attrs, loc))
	}
	s.translateFieldsBatch(ctx, lang, productcontract.EntityTypeProduct, valueBatches)
	if locator, ok := s.presentations.(presentationcontract.PublishedEntityLocator); !published && ok && locator != nil {
		publishedPaths, err = locator.PublishedEntityPaths(ctx, f.ProjectID, productcontract.EntityTypeProduct, lang, ids)
		if err != nil {
			return nil, 0, err
		}
	}
	// 新品标：按工程设置的天数，用上架时间（缺省创建时间）判命中，写进集合事实。
	// 一次读设置，逐行比较；关闭时不写键，前端据此不渲染徽标。
	newBadgeDays := 0
	if commerce, cerr := s.CommerceSettings(ctx, f.ProjectID); cerr == nil {
		newBadgeDays = commerce.NewBadgeDays
	}
	newSince := time.Now().UTC()
	if newBadgeDays > 0 {
		newSince = newSince.AddDate(0, 0, -newBadgeDays)
	}
	var patterns map[string]string
	patternsLoaded := false
	for i, r := range rows {
		item := collectionItem(r, valueBatches[i])
		if newBadgeDays > 0 {
			listed := r.CreatedAt
			if r.PublishedAt != nil {
				listed = *r.PublishedAt
			}
			if !listed.Before(newSince) {
				item["isNew"] = "1"
			}
		}
		if p := publishedPaths[r.ID]; p != "" {
			item["url"] = seo.AbsoluteSiteURL(p)
		} else {
			// 未发布的商品按工程站点 URL 规则回退，预览与列表页也不会缺链接。
			if !patternsLoaded {
				patterns = projectcontract.URLPatternsOf(ctx, s.project, f.ProjectID)
				patternsLoaded = true
			}
			if p := projectcontract.DetailPath(projectcontract.KindProduct, r.Slug, r.ID, patterns); p != "" {
				item["url"] = seo.AbsoluteSiteURL(p)
			}
		}
		items = append(items, item)
	}

	return items, int(count), nil
}

func (s *Service) ResolveCollection(ctx context.Context, source string, filter map[string]string) (items []map[string]any, err error) {
	items, _, err = s.resolveCollection(ctx, source, core.CollectionQuery{Filter: filter, Limit: collectionItemLimit})
	return items, err
}

func (s *Service) ResolveCollectionPage(ctx context.Context, source string, q core.CollectionQuery) (core.CollectionPage, error) {
	if q.Limit <= 0 {
		q.Limit = collectionItemLimit
	}
	items, total, err := s.resolveCollection(ctx, source, q)
	if err != nil {
		return core.CollectionPage{}, err
	}
	return core.CollectionPage{Items: items, Total: total}, nil
}

func (s *Service) tagIndex(ctx context.Context, projectID string, rows []*productmodel.ProductEntity) (map[string]*productmodel.ProductTagEntity, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, row := range rows {
		for _, id := range decodeStrings(row.TagIDs) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	tags := map[string]*productmodel.ProductTagEntity{}
	if len(ids) == 0 {
		return tags, nil
	}
	loaded, err := s.m.ListTagsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	for _, row := range loaded {
		tags[row.ID] = row
	}
	return tags, nil
}

func (s *Service) taxonomyIndex(ctx context.Context, projectID string, rows []*productmodel.ProductEntity) (categories map[string]*productmodel.ProductCategoryEntity, brands map[string]*productmodel.ProductBrandEntity, tags map[string]*productmodel.ProductTagEntity, err error) {
	categoryIDs, brandIDs := []string{}, []string{}
	seenCategory, seenBrand := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		for _, id := range decodeStrings(r.CategoryIDs) {
			if !seenCategory[id] {
				seenCategory[id] = true
				categoryIDs = append(categoryIDs, id)
			}
		}
		if r.BrandID != nil && !seenBrand[*r.BrandID] {
			seenBrand[*r.BrandID] = true
			brandIDs = append(brandIDs, *r.BrandID)
		}
	}
	categories, brands, tags = map[string]*productmodel.ProductCategoryEntity{}, map[string]*productmodel.ProductBrandEntity{}, map[string]*productmodel.ProductTagEntity{}
	if len(categoryIDs) > 0 {
		categoryRows, cerr := s.m.ListCategoriesByIDs(ctx, categoryIDs, projectID)
		if cerr != nil {
			return nil, nil, nil, cerr
		}
		for _, row := range categoryRows {
			categories[row.ID] = row
		}
	}
	if len(brandIDs) > 0 {
		brandRows, berr := s.m.ListBrandsByIDs(ctx, brandIDs, projectID)
		if berr != nil {
			return nil, nil, nil, berr
		}
		for _, row := range brandRows {
			brands[row.ID] = row
		}
	}
	tags, err = s.tagIndex(ctx, projectID, rows)
	return categories, brands, tags, err
}

func (s *Service) CollectionSchemas(_ context.Context) ([]core.CollectionSchema, error) {
	return []core.CollectionSchema{{
		Source:   productcontract.CollectionSourceProduct,
		Label:    productcontract.CollectionLabel,
		LabelKey: productcontract.CollectionLabelKey,
		Fields:   productcontract.FieldWhitelist(productcontract.EntityTypeProduct),
		Filters:  productcontract.CollectionFilters(),
		OrderBy:  productcontract.CollectionOrderBy(),
	}}, nil
}

func parseCollectionFilter(filter map[string]string) (f productmodel.CollectionFilter, err error) {
	keys := make([]string, 0, len(filter))
	for k := range filter {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !productcontract.IsCollectionFilterKey(k) {
			return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
		}
		v := strings.TrimSpace(filter[k])
		if v == "" && k != productcontract.CollectionFilterIDs {
			continue
		}

		if attrKey, ok := strings.CutPrefix(k, productcontract.CollectionFilterOptionPrefix); ok {

			values := splitCSV(v)
			for _, value := range values {
				if !optionKeyRe.MatchString(value) {
					return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
				}
			}
			if !optionKeyRe.MatchString(attrKey) || len(values) == 0 {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			if f.Options == nil {
				f.Options = map[string][]string{}
			}
			f.Options[attrKey] = values
			continue
		}
		switch k {
		case productcontract.CollectionFilterStatus:
			f.Status = v
		case productcontract.CollectionFilterIDs:
			ids, err := parseIDList(k, v)
			if err != nil {
				return f, err
			}
			if len(ids) > productcontract.MaxPickedProducts {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			f.IDs = ids
		case productcontract.CollectionFilterCategoryID:
			if !isUUID(v) {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			f.CategoryID = v
		case productcontract.CollectionFilterBrandID:
			if !isUUID(v) {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			f.BrandID = v
		case productcontract.CollectionFilterTagID:
			if !isUUID(v) {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			f.TagID = v
		case productcontract.CollectionFilterCategoryIDs:
			ids, err := parseIDList(k, v)
			if err != nil {
				return f, err
			}
			f.CategoryIDs = ids
		case productcontract.CollectionFilterBrandIDs:
			ids, err := parseIDList(k, v)
			if err != nil {
				return f, err
			}
			f.BrandIDs = ids
		case productcontract.CollectionFilterTagIDs:
			ids, err := parseIDList(k, v)
			if err != nil {
				return f, err
			}
			f.TagIDs = ids
		case productcontract.CollectionFilterCategoryMode:
			all, merr := parseMultiMode(k, v)
			if merr != nil {
				return f, merr
			}
			f.CategoryAll = all
		case productcontract.CollectionFilterBrandMode:
			all, merr := parseMultiMode(k, v)
			if merr != nil {
				return f, merr
			}
			f.BrandAll = all
		case productcontract.CollectionFilterTagMode:
			all, merr := parseMultiMode(k, v)
			if merr != nil {
				return f, merr
			}
			f.TagAll = all
		case productcontract.CollectionFilterMinRating:

			rating, rerr := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if rerr != nil || math.IsNaN(rating) || rating < 0 || rating > 5 {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			f.MinRating = &rating
		case productcontract.CollectionFilterMinPrice, productcontract.CollectionFilterMaxPrice:

			amount, ok := money.ParseYuanToCents(v)
			if !ok {
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
			if k == productcontract.CollectionFilterMinPrice {
				f.MinPriceCents = &amount
			} else {
				f.MaxPriceCents = &amount
			}
		case productcontract.CollectionFilterOnSale:
			switch v {
			case "true", "1":
				f.OnSale = true
			case "false", "0":
				f.OnSale = false
			default:
				return f, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), k)
			}
		}
	}

	if f.IDs != nil {
		f.Status = productenums.StatusPublished
	}
	if len(f.CategoryIDs) > 0 {
		f.CategoryID = ""
	}
	if len(f.BrandIDs) > 0 {
		f.BrandID = ""
	}
	if len(f.TagIDs) > 0 {
		f.TagID = ""
	}

	return f, validatePriceRange(f)
}

func parseIDList(key, raw string) ([]string, error) {
	ids := splitCSV(raw)
	for _, id := range ids {
		if !isUUID(id) {
			return nil, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), key)
		}
	}
	return ids, nil
}

func parseMultiMode(key, raw string) (all bool, err error) {
	switch strings.TrimSpace(raw) {
	case productcontract.CollectionTagModeAll:
		return true, nil
	case productcontract.CollectionTagModeAny:
		return false, nil
	default:
		return false, fmt.Errorf("%w: %q", productenums.Err(productenums.ErrCollectionFilterInvalid), key)
	}
}

func validatePriceRange(f productmodel.CollectionFilter) error {
	if f.MinPriceCents != nil && f.MaxPriceCents != nil && *f.MinPriceCents > *f.MaxPriceCents {
		return fmt.Errorf("%w: minPrice 大于 maxPrice", productenums.Err(productenums.ErrCollectionFilterInvalid))
	}
	return nil
}

func splitCSV(raw string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		v := strings.TrimSpace(part)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

var optionKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func isUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

func collectionItem(p *productmodel.ProductEntity, values map[string]string) map[string]any {
	item := make(map[string]any, len(values)+2)
	for k, v := range values {
		item[k] = v
	}
	item["id"] = p.ID
	item["slug"] = p.Slug
	item["images"] = utils.AnySlice(imageURLs(p))

	item["createdAt"] = p.CreatedAt.UnixMilli()

	if p.MinPrice != nil {
		item["minPrice"] = *p.MinPrice
	}

	if avg, _, ok := p.RatingSummaryOf(); ok {
		item["ratingValue"] = avg
	}
	return item
}

var (
	_ core.CollectionResolver       = (*Service)(nil)
	_ core.CollectionSchemaProvider = (*Service)(nil)
	_ core.CollectionSourceProvider = (*Service)(nil)
)

var _ core.CollectionFilterOptionsProvider = (*Service)(nil)

func (s *Service) CollectionFilterOptions(ctx context.Context, source, projectID string) (out core.CollectionFilterOptions, err error) {
	if strings.TrimSpace(source) != productcontract.CollectionSourceProduct {
		return out, nil
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return out, fmt.Errorf("缺少工程 ID，无法给出筛选选项")
	}
	ctx = core.WithBuildProjectID(ctx, projectID)
	lang := core.BuildLang(ctx)
	siteID, published := commerceport.CatalogSite(ctx)
	var facets map[string]map[string]int
	var catCounts map[string]int
	if published {
		if siteID == "" {
			return out, nil
		}
		lang = s.publicCatalogLang(ctx, projectID, lang)
		facets, err = s.m.CatalogFacetCounts(ctx, productmodel.CollectionFilter{ProjectID: projectID, SiteID: siteID, Status: productenums.StatusPublished}, lang)
		catCounts = facets["category"]
	} else {
		catCounts, err = s.m.CountPublishedByCategory(ctx, projectID)
	}
	if err != nil {
		return out, err
	}
	if published && len(facets) == 0 {
		return out, nil
	}
	categories, cerr := s.m.ListCategories(ctx, projectID, "")
	if cerr != nil {
		return out, cerr
	}
	// 保留可选分类的整条父链，否则树形列表会丢失只出现在子分类的商品。
	keep := map[string]bool{}
	if published {
		parents := map[string]string{}
		for _, row := range categories {
			if row.ParentID != nil {
				parents[row.ID] = *row.ParentID
			}
		}
		for id := range catCounts {
			for current := id; current != "" && !keep[current]; current = parents[current] {
				keep[current] = true
			}
		}
	}
	for _, row := range categories {
		if published && !keep[row.ID] {
			continue
		}
		parent := ""
		if row.ParentID != nil {
			parent = *row.ParentID
		}
		out.Categories = append(out.Categories, core.CollectionFilterChoice{
			ID:          row.ID,
			Name:        row.Name,
			ParentID:    parent,
			Slug:        strings.TrimSpace(row.Slug),
			Image:       strings.TrimSpace(row.Image),
			Description: strings.TrimSpace(row.Description),
			Count:       catCounts[row.ID],
		})
	}

	brands, berr := s.m.ListBrands(ctx, projectID, "", 0, 0)
	if berr != nil {
		return out, berr
	}
	for _, row := range brands {
		if published && facets["brand"][row.ID] == 0 {
			continue
		}
		out.Brands = append(out.Brands, core.CollectionFilterChoice{
			ID:          row.ID,
			Name:        row.Name,
			Slug:        strings.TrimSpace(row.Slug),
			Image:       strings.TrimSpace(row.Logo),
			Description: strings.TrimSpace(row.Description),
		})
	}

	tags, terr := s.m.ListTags(ctx, projectID, "", "", 0, 0)
	if terr != nil {
		return out, terr
	}
	for _, row := range tags {
		if published && facets["tag"][row.ID] == 0 {
			continue
		}
		out.Tags = append(out.Tags, core.CollectionFilterChoice{
			ID: row.ID, Name: row.Name,
		})
	}

	attrs, aerr := s.m.ListAttributesByProject(ctx, projectID)
	if aerr != nil {
		return out, aerr
	}
	for _, row := range attrs {

		if !row.IsVariation {
			continue
		}
		attr := core.CollectionFilterAttributeGroup{
			Key: row.Key, Name: row.Name,
		}
		for _, value := range decodeAttributeValueOptions(row.Values) {
			if published && facets[productcontract.CollectionFilterOptionPrefix+row.Key][value.Key] == 0 {
				continue
			}
			attr.Values = append(attr.Values, core.CollectionFilterChoice{
				Key: value.Key, Name: value.Label,
			})
		}
		if len(attr.Values) > 0 {
			out.Attributes = append(out.Attributes, attr)
		}
	}
	// 按字段批量取译文，选项变多时不逐条查询。
	var names, labels []*string
	for i := range out.Categories {
		names = append(names, &out.Categories[i].Name)
	}
	for i := range out.Brands {
		names = append(names, &out.Brands[i].Name)
	}
	for i := range out.Tags {
		names = append(names, &out.Tags[i].Name)
	}
	for i := range out.Attributes {
		attr := &out.Attributes[i]
		names = append(names, &attr.Name)
		for j := range attr.Values {
			labels = append(labels, &attr.Values[j].Name)
		}
	}
	s.translateFilterLabels(ctx, lang, "name", names)
	s.translateFilterLabels(ctx, lang, "values", labels)
	return out, nil
}

type attributeValueOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func decodeAttributeValueOptions(raw json.RawMessage) []attributeValueOption {
	if len(raw) == 0 {
		return nil
	}
	var rows []attributeValueOption
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil
	}
	out := make([]attributeValueOption, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Key) == "" {
			continue
		}
		out = append(out, row)
	}
	return out
}

func (s *Service) translateFilterLabels(ctx context.Context, lang, field string, labels []*string) {
	sources := make([]string, len(labels))
	for i, label := range labels {
		sources[i] = *label
	}
	translated := s.translateTexts(ctx, lang, field, sources)
	for _, label := range labels {
		if value := strings.TrimSpace(translated[*label]); value != "" {
			*label = value
		}
	}
}

func productFieldValues(p *productmodel.ProductEntity, variants []*productmodel.VariantEntity, attrs []*productmodel.ProductAttributeEntity, loc *relatedTexts) map[string]string {
	out := map[string]string{
		"id":          p.ID,
		"name":        p.Name,
		"subtitle":    p.Subtitle,
		"description": descriptionHTML(p.Description),

		"seoTitle":       utils.FirstNonEmpty(p.SEOTitle, p.Name),
		"seoDescription": utils.FirstNonEmpty(p.SEODescription, p.Subtitle),
		"imageAlts":      imageAltsJSON(p, loc),
		"slug":           p.Slug,
		"unit":           p.Unit,
		"images":         imagesJSON(p),
		"defaultImage":   mediaURL(p.DefaultImage),
		"options":        optionsJSON(p, variants, attrs, loc),
		"variants":       variantsJSON(variants),
		"specs":          specsJSON(p, attrs, loc),
		"attributes":     attributesKVJSON(p, attrs, loc),
		"related":        relatedJSON(p, loc),
		"relatedIds":     strings.TrimSpace(string(p.RelatedIDs)),
		"categoryIds":    strings.TrimSpace(string(p.CategoryIDs)),
		"tagIds":         strings.TrimSpace(string(p.TagIDs)),
		"tags":           tagsJSON(p, loc),
	}
	if p.BrandID != nil {
		out["brandId"] = strings.TrimSpace(*p.BrandID)
	}
	if p.ExtraBlockID != nil {
		out["extraBlockId"] = strings.TrimSpace(*p.ExtraBlockID)
	}
	if mode, id := descriptionBinding(p.Description); mode == "visual" && id != "" {
		out["descriptionBlockId"] = id
	}
	if sku := strings.TrimSpace(p.SKUCode); sku != "" {
		out["sku"] = sku
	}
	if p != nil && loc != nil {
		if p.BrandID != nil {
			if row, ok := loc.brands[*p.BrandID]; ok {
				out["brandName"] = loc.name(productcontract.EntityTypeBrand, row.ID, "name", row.Name)
				out["brandLogo"] = mediaURL(row.Logo)
			}
		}
		for _, cid := range decodeStrings(p.CategoryIDs) {
			if row, ok := loc.categories[cid]; ok {
				out["categoryName"] = loc.name(productcontract.EntityTypeCategory, cid, "name", row.Name)
				break
			}
		}
	}
	if len(variants) > 0 {
		out["sku"] = variants[0].SKUCode

		summary := summarizeVariantPrices(variants, true)
		if summary.HasAny {
			out["price"] = formatPrice(summary.MinPrice)
			out["minPrice"] = formatPrice(summary.MinPrice)
			out["maxPrice"] = formatPrice(summary.MaxPrice)
			if summary.MinPrice == summary.MaxPrice {
				out["priceRange"] = formatPrice(summary.MinPrice)
			} else {
				out["priceRange"] = formatPrice(summary.MinPrice) + " ~ " + formatPrice(summary.MaxPrice)
			}
		}

		if compare := summary.ComparePrice(); compare != nil {
			out["comparePrice"] = formatPrice(*compare)
		}
	}

	if avg, count, ok := p.RatingSummaryOf(); ok {
		out["rating"] = strconv.FormatFloat(avg, 'f', 2, 64)
		out["ratingCount"] = strconv.Itoa(count)
	}

	if alts := decodeStrings(json.RawMessage(out["imageAlts"])); len(alts) > 0 {
		out["imageAlt"] = alts[0]
	}
	return out
}

func tagsJSON(p *productmodel.ProductEntity, loc *relatedTexts) string {
	names := make([]string, 0, 4)
	if p == nil {
		return "[]"
	}
	for _, id := range decodeStrings(p.TagIDs) {
		row, ok := loc.tags[id]
		if !ok {
			continue
		}
		name := loc.name(productcontract.EntityTypeTag, id, "name", row.Name)
		if strings.TrimSpace(name) == "" {
			continue
		}
		names = append(names, name)
	}
	b, err := json.Marshal(names)
	if err != nil {
		return "[]"
	}
	return string(b)
}

type relatedTexts struct {
	categories map[string]*productmodel.ProductCategoryEntity
	brands     map[string]*productmodel.ProductBrandEntity
	tags       map[string]*productmodel.ProductTagEntity
	attributes map[string]*productmodel.ProductAttributeEntity
	fields     map[string]map[string]string

	attrLabels map[string]map[string]string

	imageAlts map[string]string
}

func relatedFieldKey(entityType, id string) string {
	return entityType + "\x00" + id
}

func emptyRelated() *relatedTexts {
	return &relatedTexts{
		categories: map[string]*productmodel.ProductCategoryEntity{},
		brands:     map[string]*productmodel.ProductBrandEntity{},
		tags:       map[string]*productmodel.ProductTagEntity{},
		attributes: map[string]*productmodel.ProductAttributeEntity{},
		fields:     map[string]map[string]string{},
		attrLabels: map[string]map[string]string{},
		imageAlts:  map[string]string{},
	}
}

func (r *relatedTexts) name(entityType, id, field, fallback string) string {
	if r == nil {
		return fallback
	}
	if v, ok := r.fields[relatedFieldKey(entityType, id)][field]; ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func (r *relatedTexts) label(attrID, valueKey, fallback string) string {
	if r == nil {
		return fallback
	}
	if v, ok := r.attrLabels[attrID][valueKey]; ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func relatedJSON(p *productmodel.ProductEntity, loc *relatedTexts) string {
	type named struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	type brandInfo struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Logo        string `json:"logo,omitempty"`
		Description string `json:"description,omitempty"`
	}
	out := struct {
		Categories []named    `json:"categories"`
		Brand      *brandInfo `json:"brand,omitempty"`
		Tags       []named    `json:"tags"`
	}{Categories: []named{}, Tags: []named{}}
	if p == nil {
		return "{}"
	}
	for _, id := range decodeStrings(p.CategoryIDs) {
		row, ok := loc.categories[id]
		if !ok {
			continue
		}
		out.Categories = append(out.Categories, named{
			Slug: row.Slug,
			Name: loc.name(productcontract.EntityTypeCategory, id, "name", row.Name),
		})
	}
	if p.BrandID != nil {
		if row, ok := loc.brands[*p.BrandID]; ok {
			out.Brand = &brandInfo{
				Slug:        row.Slug,
				Name:        loc.name(productcontract.EntityTypeBrand, row.ID, "name", row.Name),
				Logo:        mediaURL(row.Logo),
				Description: loc.name(productcontract.EntityTypeBrand, row.ID, "description", row.Description),
			}
		}
	}
	for _, id := range decodeStrings(p.TagIDs) {
		row, ok := loc.tags[id]
		if !ok {
			continue
		}
		out.Tags = append(out.Tags, named{
			Slug: row.Slug,
			Name: loc.name(productcontract.EntityTypeTag, id, "name", row.Name),
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func imageAltsJSON(p *productmodel.ProductEntity, loc *relatedTexts) string {
	alts := decodeStrings(p.ImageAlts)
	out := make([]string, len(alts))
	for i, alt := range alts {
		out[i] = alt
		if loc == nil {
			continue
		}
		if target, ok := loc.imageAlts[alt]; ok && strings.TrimSpace(target) != "" {
			out[i] = target
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func variantOptionKeys(variants []*productmodel.VariantEntity) map[string]bool {
	out := map[string]bool{}
	for _, v := range variants {
		if v == nil || len(v.OptionValues) == 0 {
			continue
		}
		var values map[string]string
		if err := json.Unmarshal(v.OptionValues, &values); err != nil {
			continue
		}
		for key := range values {
			if key != "" {
				out[key] = true
			}
		}
	}
	return out
}

func optionsJSON(p *productmodel.ProductEntity, variants []*productmodel.VariantEntity, attrs []*productmodel.ProductAttributeEntity, loc *relatedTexts) string {
	byID := make(map[string]*productmodel.ProductAttributeEntity, len(attrs))
	for _, a := range attrs {
		byID[a.ID] = a
	}
	used := variantOptionKeys(variants)
	groups := []optionGroupJSON{}
	for _, id := range decodeStrings(p.AttributeIDs) {
		a, ok := byID[id]
		if !ok || !a.IsVariation {
			continue
		}

		if !used[a.Key] {
			continue
		}
		values := []optionValueJSON{}
		for _, v := range normalizeValuesFromRaw(a.Values) {
			if !v.Enabled {
				continue
			}
			values = append(values, optionValueJSON{Key: v.Key, Label: loc.label(id, v.Key, v.Label)})
		}
		if len(values) == 0 {
			continue
		}
		groups = append(groups, optionGroupJSON{
			Key:    a.Key,
			Name:   loc.name(productcontract.EntityTypeAttribute, id, "name", a.Name),
			Values: values,
		})
	}
	b, err := json.Marshal(groups)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func specsJSON(p *productmodel.ProductEntity, attrs []*productmodel.ProductAttributeEntity, loc *relatedTexts) string {
	type specRow struct {
		Key    string   `json:"key"`
		Name   string   `json:"name"`
		Values []string `json:"values"`
	}
	if p == nil || len(attrs) == 0 {
		return "[]"
	}
	byID := make(map[string]*productmodel.ProductAttributeEntity, len(attrs))
	for _, a := range attrs {
		byID[a.ID] = a
	}
	rows := []specRow{}
	for _, id := range decodeStrings(p.AttributeIDs) {
		a, ok := byID[id]
		if !ok || a.IsVariation {
			continue
		}
		vals := make([]string, 0, 4)
		for _, v := range normalizeValuesFromRaw(a.Values) {
			if !v.Enabled {
				continue
			}
			label := strings.TrimSpace(loc.label(id, v.Key, v.Label))
			if label != "" {
				vals = append(vals, label)
			}
		}
		if len(vals) == 0 {
			continue
		}
		rows = append(rows, specRow{
			Key:    a.Key,
			Name:   loc.name(productcontract.EntityTypeAttribute, id, "name", a.Name),
			Values: vals,
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func attributesKVJSON(p *productmodel.ProductEntity, attrs []*productmodel.ProductAttributeEntity, loc *relatedTexts) string {
	type kvRow struct {
		Label string `json:"label"`
		Value string `json:"value"`
	}
	if p == nil || len(attrs) == 0 {
		return "[]"
	}
	byID := make(map[string]*productmodel.ProductAttributeEntity, len(attrs))
	for _, a := range attrs {
		byID[a.ID] = a
	}
	rows := []kvRow{}
	for _, id := range decodeStrings(p.AttributeIDs) {
		a, ok := byID[id]
		if !ok || a.IsVariation {
			continue
		}
		vals := make([]string, 0, 4)
		for _, v := range normalizeValuesFromRaw(a.Values) {
			if !v.Enabled {
				continue
			}
			label := strings.TrimSpace(loc.label(id, v.Key, v.Label))
			if label != "" {
				vals = append(vals, label)
			}
		}
		if len(vals) == 0 {
			continue
		}
		rows = append(rows, kvRow{
			Label: loc.name(productcontract.EntityTypeAttribute, id, "name", a.Name),
			Value: strings.Join(vals, " / "),
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func variantsJSON(variants []*productmodel.VariantEntity) string {
	rows := []variantJSON{}
	for _, v := range variants {
		row := variantJSON{
			ID:  v.ID,
			SKU: v.SKUCode, Price: formatPrice(v.Price), Image: mediaURL(v.Image),
			Enabled: v.Enabled, Options: map[string]string{},
		}
		if v.ComparePrice != nil {
			row.ComparePrice = formatPrice(*v.ComparePrice)
		}
		if len(v.OptionValues) > 0 {
			_ = json.Unmarshal(v.OptionValues, &row.Options)
		}
		if row.Options == nil {
			row.Options = map[string]string{}
		}
		rows = append(rows, row)
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func valueLabelsJSON(values []productdto.AttributeValueResp) string {
	labels := make([]string, 0, len(values))
	for _, v := range values {
		labels = append(labels, v.Label)
	}
	return stringListJSON(labels)
}

func stringListJSON(items []string) string {
	if items == nil {
		items = []string{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func formatPrice(v float64) string {
	return money.FormatYuan(v)
}

func imagesJSON(p *productmodel.ProductEntity) string {
	urls := imageURLs(p)
	b, err := json.Marshal(urls)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func imageURLs(p *productmodel.ProductEntity) []string {
	urls := []string{}
	if len(p.Images) > 0 {
		_ = json.Unmarshal(p.Images, &urls)
	}
	if len(urls) == 0 && p.DefaultImage != "" {
		urls = []string{p.DefaultImage}
	}
	return mediaURLs(urls)
}

func descriptionHTML(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.HTML != "" {
		return obj.HTML
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return ""
}

var (
	_ core.EntityFieldSource = (*entityFieldSource)(nil)
	_ core.ContentResolver   = (*entityResolver)(nil)
)

// 商品集合项序列化结构。
type optionGroupJSON struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Values []optionValueJSON `json:"values"`
}

type optionValueJSON struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type variantJSON struct {
	ID           string            `json:"id"`
	SKU          string            `json:"sku"`
	Price        string            `json:"price"`
	ComparePrice string            `json:"comparePrice,omitempty"`
	Image        string            `json:"image,omitempty"`
	Enabled      bool              `json:"enabled"`
	Options      map[string]string `json:"options"`
}
