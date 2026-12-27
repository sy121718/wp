package productservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/utils"
)

// 商品实体字段源：实体类型注册、解析器与多语言字段翻译。
type entityFieldSource struct {
	svc        *Service
	entityType string
}

func (e *entityFieldSource) EntityType() string { return e.entityType }

func (e *entityFieldSource) FieldWhitelist() []string {
	return productcontract.FieldWhitelist(e.entityType)
}

func (e *entityFieldSource) ResolverFor(ctx context.Context, entityID string) (core.ContentResolver, error) {
	return e.svc.ResolverFor(ctx, e.entityType, entityID)
}

func (s *Service) RegisterEntityTypes(reg core.EntitySourceRegistry) error {
	if reg == nil {
		return errors.New("实体类型注册表为空")
	}
	for _, t := range productcontract.EntityTypes() {
		if err := reg.Register(&entityFieldSource{svc: s, entityType: t}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ResolverFor(ctx context.Context, entityType, entityID string) (r core.ContentResolver, err error) {
	if !productcontract.IsValidType(entityType) {
		return nil, productenums.Err(productenums.ErrInvalidType)
	}
	lang := core.BuildLang(ctx)

	projectID := strings.TrimSpace(core.BuildProjectID(ctx))
	if projectID == "" {
		return nil, fmt.Errorf("%w: 构建上下文缺少工程 id（core.WithBuildProjectID），无法按工程隔离读取实体字段源",
			productenums.Err(productenums.ErrMissingProjectContext))
	}
	switch entityType {
	case productcontract.EntityTypeCategory:
		var row *productmodel.ProductCategoryEntity
		if row, err = s.m.GetCategory(ctx, entityID, projectID); err != nil {
			return nil, mapNotFound(err)
		}
		return &entityResolver{entityType: entityType, values: s.categoryValues(ctx, lang, row)}, nil
	case productcontract.EntityTypeBrand:
		var row *productmodel.ProductBrandEntity
		if row, err = s.m.GetBrand(ctx, entityID, projectID); err != nil {
			return nil, mapNotFound(err)
		}
		return &entityResolver{entityType: entityType, values: s.brandValues(ctx, lang, row)}, nil
	case productcontract.EntityTypeTag:
		var row *productmodel.ProductTagEntity
		if row, err = s.m.GetTag(ctx, entityID, projectID); err != nil {
			return nil, mapNotFound(err)
		}
		return &entityResolver{entityType: entityType, values: s.tagValues(ctx, lang, row)}, nil
	case productcontract.EntityTypeAttribute:
		var row *productmodel.ProductAttributeEntity
		if row, err = s.m.GetAttribute(ctx, entityID, projectID); err != nil {
			return nil, mapNotFound(err)
		}
		return &entityResolver{entityType: entityType, values: s.attributeValues(ctx, lang, row)}, nil
	}

	e, gerr := s.m.Get(ctx, entityID, projectID)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	variants, verr := s.m.ListVariantDisplayFacts(ctx, []string{e.ID})
	if verr != nil {
		return nil, verr
	}

	attrs, aerr := s.m.ListAttributesByIDs(ctx, decodeStrings(e.AttributeIDs), e.ProjectID)
	if aerr != nil {
		return nil, aerr
	}
	loc, lerr := s.localizeRelated(ctx, lang, e)
	if lerr != nil {
		return nil, lerr
	}
	values := productFieldValues(e, variants, attrs, loc)
	// 实体源（详情页）同样交新品事实，卡片/绑定字段可直接读。
	if commerce, cerr := s.CommerceSettings(ctx, e.ProjectID); cerr == nil && commerce.NewBadgeDays > 0 {
		listed := e.CreatedAt
		if e.PublishedAt != nil {
			listed = *e.PublishedAt
		}
		if !listed.Before(time.Now().UTC().AddDate(0, 0, -commerce.NewBadgeDays)) {
			values["isNew"] = "1"
		}
	}
	if prev, next, nerr := s.m.FindNeighbors(ctx, e.ProjectID, e.ID, e.CreatedAt); nerr == nil {
		if prev != nil {
			values["prevProduct"] = buildProductNeighborJSON(prev)
		}
		if next != nil {
			values["nextProduct"] = buildProductNeighborJSON(next)
		}
	}
	return &entityResolver{entityType: entityType, values: s.translateFields(ctx, lang, productcontract.EntityTypeProduct, values)}, nil
}

func buildProductNeighborJSON(p *productmodel.ProductEntity) string {
	if p == nil || strings.TrimSpace(p.Slug) == "" {
		return ""
	}
	title := strings.TrimSpace(p.Name)
	if title == "" {
		title = strings.TrimSpace(p.Slug)
	}
	payload := map[string]string{
		"title": title,
		"url":   "/products/" + strings.TrimSpace(p.Slug),
		"thumb": mediaURL(p.DefaultImage),
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(b)
}

func mapNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return productenums.Err(productenums.ErrNotFound)
	}
	return err
}

func (r *entityResolver) ResolveString(field string) (string, error) {
	entityType, name, ok := splitEntityField(field)
	if !ok {
		return "", fmt.Errorf("%w: %q（期望 entityType.field）", productenums.Err(productenums.ErrInvalidField), field)
	}
	if entityType != r.entityType {
		return "", fmt.Errorf("绑定字段 %q 类型 %q 与当前实体 %q 不符", field, entityType, r.entityType)
	}
	if !productcontract.IsValidField(entityType, name) {
		return "", fmt.Errorf("%w: %q", productenums.Err(productenums.ErrInvalidField), name)
	}
	return r.values[name], nil
}

func splitEntityField(field string) (entityType, name string, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(field), ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	if strings.Contains(parts[1], ".") {
		return "", "", false
	}
	return parts[0], parts[1], true
}

var seoAliasFields = map[string]map[string]string{
	productcontract.EntityTypeProduct:  {"seoTitle": "name", "seoDescription": "subtitle"},
	productcontract.EntityTypeCategory: {"seoTitle": "name", "seoDescription": "description"},
	productcontract.EntityTypeBrand:    {"seoTitle": "name", "seoDescription": "description"},
}

func (s *Service) categoryValues(ctx context.Context, lang string, e *productmodel.ProductCategoryEntity) map[string]string {
	values := map[string]string{
		"name":           e.Name,
		"slug":           e.Slug,
		"description":    e.Description,
		"image":          e.Image,
		"seoTitle":       utils.FirstNonEmpty(e.SEOTitle, e.Name),
		"seoDescription": utils.FirstNonEmpty(e.SEODescription, e.Description),
	}
	return s.translateFields(ctx, lang, productcontract.EntityTypeCategory, values)
}

func (s *Service) brandValues(ctx context.Context, lang string, e *productmodel.ProductBrandEntity) map[string]string {
	values := map[string]string{
		"name":           e.Name,
		"slug":           e.Slug,
		"logo":           e.Logo,
		"description":    e.Description,
		"seoTitle":       utils.FirstNonEmpty(e.SEOTitle, e.Name),
		"seoDescription": utils.FirstNonEmpty(e.SEODescription, e.Description),
	}
	return s.translateFields(ctx, lang, productcontract.EntityTypeBrand, values)
}

func (s *Service) tagValues(ctx context.Context, lang string, e *productmodel.ProductTagEntity) map[string]string {
	values := map[string]string{"name": e.Name, "slug": e.Slug}
	return s.translateFields(ctx, lang, productcontract.EntityTypeTag, values)
}

func (s *Service) attributeValues(ctx context.Context, lang string, e *productmodel.ProductAttributeEntity) map[string]string {
	values := map[string]string{
		"name":   e.Name,
		"key":    e.Key,
		"values": valueLabelsJSON(normalizeValuesFromRaw(e.Values)),
	}
	values = s.translateFields(ctx, lang, productcontract.EntityTypeAttribute, values)
	values["values"] = s.translatedValueLabelsJSON(ctx, lang, e)
	return values
}

func (s *Service) translatedValueLabelsJSON(ctx context.Context, lang string, e *productmodel.ProductAttributeEntity) string {
	if e == nil {
		return "[]"
	}
	items := normalizeValuesFromRaw(e.Values)
	translated := s.attributeValueTranslations(ctx, lang, e)
	labels := make([]string, 0, len(items))
	for _, v := range items {
		if target, ok := translated[v.Key]; ok {
			labels = append(labels, target)
			continue
		}
		labels = append(labels, v.Label)
	}
	return stringListJSON(labels)
}

func (s *Service) translateFields(ctx context.Context, lang string, entityType string, values map[string]string) map[string]string {
	if len(values) == 0 {
		return values
	}
	s.translateFieldsBatch(ctx, lang, entityType, []map[string]string{values})
	return values
}

// 商品文案只使用本商品已审槽位。按字段末段和原文匹配可能误用另一件商品
// 或同一商品的 seo/description；缺译时保留源文，不向通用译文库回退。
func (s *Service) translateProductCopy(ctx context.Context, lang string, batches []map[string]string) {
	reader, ok := s.translator.(l10ncontract.SnapshotReader)
	projectID := core.BuildProjectID(ctx)
	if !ok || projectID == "" {
		return
	}
	refs := make([]l10n.EntityRef, 0, len(batches))
	for _, values := range batches {
		if id := values["id"]; id != "" {
			refs = append(refs, l10n.EntityRef{Type: l10n.EntityProduct, ID: id})
		}
	}
	if len(refs) == 0 {
		return
	}
	snapshot, err := reader.SnapshotFor(ctx, projectID, refs, []string{lang})
	if err != nil || snapshot == nil {
		return
	}
	for _, values := range batches {
		for field, kind := range productCopyFields {
			row, found := snapshot.Row(l10n.EntityProduct, values["id"], field, lang)
			if !found || row.FieldKind != string(kind) || strings.TrimSpace(row.Text) == "" {
				continue
			}
			hash, err := l10n.SourceHash(values[field], kind)
			if err == nil && hash == row.SourceHash {
				values[field] = row.Text
			}
		}
	}
}

var productCopyFields = map[string]l10n.FieldKind{
	"name": l10n.KindPlain, "subtitle": l10n.KindText, "description": l10n.KindHTML,
}

func (s *Service) translateFieldsBatch(ctx context.Context, lang, entityType string, batches []map[string]string) {
	if lang == "" || s.translator == nil || len(batches) == 0 {
		return
	}
	if entityType == productcontract.EntityTypeProduct {
		s.translateProductCopy(ctx, lang, batches)
	}
	type workItem struct {
		batchIdx int
		field    string
		source   string
	}
	work := make([]workItem, 0, len(batches)*4)
	items := make([]l10n.SourceTranslation, 0, len(batches)*4)
	for i, values := range batches {
		if len(values) == 0 {
			continue
		}
		for _, f := range productcontract.TranslatableFields(entityType) {
			if f == "values" || (entityType == productcontract.EntityTypeProduct && productCopyFields[f] != "") {
				continue
			}
			v, ok := values[f]
			if !ok || !l10n.ShouldTranslate(v) {
				continue
			}
			work = append(work, workItem{batchIdx: i, field: f, source: v})
			items = append(items, l10n.SourceTranslation{Field: f, Source: v})
		}
	}
	if len(items) == 0 {
		applySEOAliases(entityType, batches)
		return
	}

	hits, err := s.translator.TranslateSources(ctx, core.BuildProjectID(ctx), lang, items)
	if err != nil {
		// 译文读失败降级为原文：构建不因本地化存储抖动而失败。
		applySEOAliases(entityType, batches)
		return
	}
	for _, item := range work {
		target, ok := hits[l10n.SourceTranslation{Field: item.field, Source: item.source}]
		if !ok || target == "" {
			continue
		}
		batches[item.batchIdx][item.field] = target
	}
	applySEOAliases(entityType, batches)
}

func applySEOAliases(entityType string, batches []map[string]string) {
	aliases := seoAliasFields[entityType]
	if len(aliases) == 0 {
		return
	}
	for _, values := range batches {
		for alias, source := range aliases {
			if strings.TrimSpace(values[alias]) != "" {
				continue
			}
			if v, ok := values[source]; ok {
				values[alias] = v
			}
		}
	}
}

func (s *Service) translateTexts(ctx context.Context, lang, contextName string, sources []string) map[string]string {
	out := map[string]string{}
	if lang == "" || s.translator == nil || contextName == "" || len(sources) == 0 {
		return out
	}
	field := l10n.ContextField(contextName)
	items := make([]l10n.SourceTranslation, 0, len(sources))
	seen := map[string]bool{}
	for _, src := range sources {
		if !l10n.ShouldTranslate(src) || seen[src] {
			continue
		}
		seen[src] = true
		items = append(items, l10n.SourceTranslation{Field: field, Source: src})
	}
	if len(items) == 0 {
		return out
	}
	hits, err := s.translator.TranslateSources(ctx, core.BuildProjectID(ctx), lang, items)
	if err != nil {
		return out
	}
	for _, item := range items {
		if target := hits[item]; target != "" && target != item.Source {
			out[item.Source] = target
		}
	}
	return out
}

func (s *Service) attributeValueTranslations(ctx context.Context, lang string, e *productmodel.ProductAttributeEntity) map[string]string {
	out := map[string]string{}
	if e == nil {
		return out
	}
	values := normalizeValuesFromRaw(e.Values)
	sources := make([]string, 0, len(values))
	for _, v := range values {
		sources = append(sources, v.Label)
	}
	translated := s.translateTexts(ctx, lang, productcontract.FieldContext(productcontract.EntityTypeAttribute, "values"), sources)
	if len(translated) == 0 {
		return out
	}
	for _, v := range values {
		if target, ok := translated[v.Label]; ok {
			out[v.Key] = target
		}
	}
	return out
}

func (s *Service) imageAltTranslations(ctx context.Context, lang string, p *productmodel.ProductEntity) map[string]string {
	if p == nil {
		return map[string]string{}
	}
	alts := decodeStrings(p.ImageAlts)
	if len(alts) == 0 {
		return map[string]string{}
	}
	return s.translateTexts(ctx, lang, productcontract.FieldContext(productcontract.EntityTypeProduct, "imageAlts"), alts)
}

type entityResolver struct {
	entityType string
	values     map[string]string
}

func (s *Service) localizeRelated(ctx context.Context, lang string, e *productmodel.ProductEntity) (loc *relatedTexts, err error) {
	loc = emptyRelated()
	if e == nil {
		return loc, nil
	}
	if lang == "" || s.translator == nil {
		return loc, nil
	}

	if ids := decodeStrings(e.CategoryIDs); len(ids) > 0 {
		rows, cerr := s.m.ListCategoriesByIDs(ctx, ids, e.ProjectID)
		if cerr != nil {
			return nil, cerr
		}
		for _, row := range rows {
			loc.categories[row.ID] = row
		}
	}
	if e.BrandID != nil && strings.TrimSpace(*e.BrandID) != "" {
		row, berr := s.m.GetBrand(ctx, *e.BrandID, e.ProjectID)

		switch {
		case berr == nil:
			loc.brands[row.ID] = row
		case errors.Is(berr, gorm.ErrRecordNotFound):

		default:
			return nil, berr
		}
	}
	if ids := decodeStrings(e.TagIDs); len(ids) > 0 {
		rows, terr := s.m.ListTagsByIDs(ctx, ids, e.ProjectID)
		if terr != nil {
			return nil, terr
		}
		for _, row := range rows {
			loc.tags[row.ID] = row
		}
	}
	attrs, aerr := s.m.ListAttributesByIDs(ctx, decodeStrings(e.AttributeIDs), e.ProjectID)
	if aerr != nil {
		return nil, aerr
	}
	return s.fillRelatedTexts(ctx, lang, e, loc, attrs), nil
}

func (s *Service) precomputeRelatedTexts(ctx context.Context, lang string,
	categories map[string]*productmodel.ProductCategoryEntity,
	brands map[string]*productmodel.ProductBrandEntity,
	tags map[string]*productmodel.ProductTagEntity,
	attrs []*productmodel.ProductAttributeEntity) *relatedTexts {
	loc := emptyRelated()
	for id, row := range categories {
		loc.categories[id] = row
		loc.fields[relatedFieldKey(productcontract.EntityTypeCategory, id)] = s.categoryValues(ctx, lang, row)
	}
	for id, row := range brands {
		loc.brands[id] = row
		loc.fields[relatedFieldKey(productcontract.EntityTypeBrand, id)] = s.brandValues(ctx, lang, row)
	}
	for id, row := range tags {
		loc.tags[id] = row
		loc.fields[relatedFieldKey(productcontract.EntityTypeTag, id)] = s.tagValues(ctx, lang, row)
	}
	for _, row := range attrs {
		loc.attributes[row.ID] = row
		loc.fields[relatedFieldKey(productcontract.EntityTypeAttribute, row.ID)] = s.attributeValues(ctx, lang, row)
		loc.attrLabels[row.ID] = s.attributeValueTranslations(ctx, lang, row)
	}

	return loc
}

func (s *Service) localizeRelatedWithPrecomputed(ctx context.Context, lang string,
	e *productmodel.ProductEntity, pre *relatedTexts,
	categories map[string]*productmodel.ProductCategoryEntity,
	brands map[string]*productmodel.ProductBrandEntity,
	tags map[string]*productmodel.ProductTagEntity,
	attrs []*productmodel.ProductAttributeEntity) *relatedTexts {
	loc := emptyRelated()
	if e == nil {
		return loc
	}
	for id, row := range categories {
		loc.categories[id] = row
	}
	for id, row := range brands {
		loc.brands[id] = row
	}
	for id, row := range tags {
		loc.tags[id] = row
	}
	for _, row := range attrs {
		loc.attributes[row.ID] = row
	}
	if pre != nil {
		for k, v := range pre.fields {
			loc.fields[k] = v
		}
		for k, v := range pre.attrLabels {
			loc.attrLabels[k] = v
		}
	}
	if lang != "" && s.translator != nil {
		loc.imageAlts = s.imageAltTranslations(ctx, lang, e)
	}
	return loc
}

func (s *Service) fillRelatedTexts(ctx context.Context, lang string, e *productmodel.ProductEntity, loc *relatedTexts, attrs []*productmodel.ProductAttributeEntity) *relatedTexts {
	if lang == "" || s.translator == nil {
		return loc
	}
	for id, row := range loc.categories {
		loc.fields[relatedFieldKey(productcontract.EntityTypeCategory, id)] = s.categoryValues(ctx, lang, row)
	}
	for id, row := range loc.brands {
		loc.fields[relatedFieldKey(productcontract.EntityTypeBrand, id)] = s.brandValues(ctx, lang, row)
	}
	for id, row := range loc.tags {
		loc.fields[relatedFieldKey(productcontract.EntityTypeTag, id)] = s.tagValues(ctx, lang, row)
	}
	for _, row := range attrs {
		loc.attributes[row.ID] = row
		loc.fields[relatedFieldKey(productcontract.EntityTypeAttribute, row.ID)] = s.attributeValues(ctx, lang, row)
		loc.attrLabels[row.ID] = s.attributeValueTranslations(ctx, lang, row)
	}
	if e != nil {
		loc.imageAlts = s.imageAltTranslations(ctx, lang, e)
	}
	return loc
}
