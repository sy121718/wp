package productservice

import (
	"context"
	"github.com/google/uuid"
	commentcontract "go_wp/internal/module/comment/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"math"
	"strings"
	"time"
)

const maxRatingScore = 5

func (s *Service) AddRating(ctx context.Context, req *productdto.AddRatingReq) (res *productdto.RatingResp, err error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}

	if req.Score == nil || math.IsNaN(*req.Score) || math.IsInf(*req.Score, 0) || *req.Score < 0 || *req.Score > maxRatingScore {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}

	product, err := s.m.GetRefFacts(ctx, strings.TrimSpace(req.ProductID), projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	row := &productmodel.ProductRatingEntity{
		ID:        uuid.NewString(),
		ProjectID: product.ProjectID,
		ProductID: product.ID,
		Score:     *req.Score,
		Source:    source,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, product.ProjectID); serr != nil {
			return serr
		}
		if _, lerr := s.m.GetForUpdateTx(ctx, tx, product.ID, product.ProjectID); lerr != nil {
			return mapNotFound(lerr)
		}
		if cerr := s.m.CreateRatingTx(ctx, tx, row); cerr != nil {
			return cerr
		}
		if ierr := s.enqueueProductInvalidationTx(ctx, tx, product.ProjectID, product.ID); ierr != nil {
			return ierr
		}
		rows, rerr := s.m.ListRatingsTx(ctx, tx, product.ID, product.ProjectID)
		if rerr != nil {
			return rerr
		}
		res = ratingRespFromRows(product.ProjectID, product.ID, rows)
		return nil
	}); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) ListRatings(ctx context.Context, req *productdto.ListRatingsReq) (res *productdto.RatingResp, err error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}

	if _, err = s.m.GetRefFacts(ctx, strings.TrimSpace(req.ProductID), projectID); err != nil {
		return nil, mapNotFound(err)
	}
	return s.ratingRespOf(ctx, projectID, strings.TrimSpace(req.ProductID))
}

// DeleteRating 按商品串行修改评分，删除、失效事件和返回事实共用同一事务。
func (s *Service) DeleteRating(ctx context.Context, req *productdto.DeleteRatingReq) (res *productdto.RatingResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	rating, err := s.m.GetRating(ctx, strings.TrimSpace(req.ID), projectID)
	if err != nil {
		return nil, mapNotFound(err)
	}

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		if _, lerr := s.m.GetForUpdateTx(ctx, tx, rating.ProductID, projectID); lerr != nil {
			return mapNotFound(lerr)
		}
		deleted, derr := s.m.DeleteRatingTx(ctx, tx, rating.ID, projectID)
		if derr != nil {
			return mapNotFound(derr)
		}
		if ierr := s.enqueueProductInvalidationTx(ctx, tx, projectID, deleted.ProductID); ierr != nil {
			return ierr
		}
		rows, rerr := s.m.ListRatingsTx(ctx, tx, deleted.ProductID, projectID)
		if rerr != nil {
			return rerr
		}
		res = ratingRespFromRows(projectID, deleted.ProductID, rows)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) ratingRespOf(ctx context.Context, projectID, productID string) (res *productdto.RatingResp, err error) {
	rows, err := s.m.ListRatings(ctx, productID, projectID)
	if err != nil {
		return nil, err
	}
	return ratingRespFromRows(projectID, productID, rows), nil
}

func ratingRespFromRows(projectID, productID string, rows []*productmodel.ProductRatingEntity) *productdto.RatingResp {
	items := make([]productmodel.ProductRatingEntity, 0, len(rows))
	out := make([]productdto.RatingItemResp, 0, len(rows))
	for _, row := range rows {
		items = append(items, *row)
		out = append(out, productdto.RatingItemResp{
			ID: row.ID, ProductID: row.ProductID, Score: row.Score, Source: row.Source,
			CreatedAt: utils.NewJSONTime(row.CreatedAt),
		})
	}
	res := &productdto.RatingResp{ProjectID: projectID, ProductID: productID, Items: out}
	if avg, count, ok := productmodel.RatingSummary(items); ok {
		res.Rating, res.RatingCount, res.HasRating = avg, count, true
	}
	return res
}

var _ productcontract.SearchPort = (*Service)(nil)
var _ productcontract.VariantCostPort = (*Service)(nil)
var _ productcontract.VariantOptionsReader = (*Service)(nil)

func (s *Service) SearchPublishedProducts(ctx context.Context, projectID, keyword string, limit int) (hits []*productcontract.ProductSearchHit, err error) {
	projectID = strings.TrimSpace(projectID)
	keyword = strings.TrimSpace(keyword)
	if projectID == "" || keyword == "" {
		return nil, nil
	}
	rows, err := s.m.SearchPublished(ctx, projectID, keyword, limit)
	if err != nil {
		return nil, err
	}
	hits = make([]*productcontract.ProductSearchHit, 0, len(rows))
	for _, row := range rows {
		if row == nil || strings.TrimSpace(row.ID) == "" {
			continue
		}
		hits = append(hits, &productcontract.ProductSearchHit{
			ID: row.ID, Name: row.Name, Subtitle: row.Subtitle,
			Slug: row.Slug, DefaultImage: row.DefaultImage,
		})
	}
	return hits, nil
}

var _ commentcontract.EntityPolicy = (*Service)(nil)

func (s *Service) AllowComment(ctx context.Context, req *commentcontract.PolicyReq) (denial *commentcontract.PolicyDenial, err error) {
	if req == nil || strings.TrimSpace(req.EntityType) != productcontract.EntityTypeProduct {
		return nil, nil
	}
	if s.purchases == nil {

		return nil, nil
	}
	purchased, cerr := s.purchases.HasPurchasedProduct(ctx, req.ProjectID, req.UserID, req.EntityID)
	if cerr != nil {

		logger.Scene("product").Error(cerr, "商品评论的购买事实判定失败（本次放行，待审核队列把关）")
		return nil, nil
	}
	if purchased {
		return nil, nil
	}
	return &commentcontract.PolicyDenial{
		Message:  productenums.ErrCommentPurchaseRequired,
		Fallback: "购买过该商品才能发表评论",
	}, nil
}

func (s *Service) UpdateVariantCost(ctx context.Context, projectID, variantID string, cost float64, operatorID string) (err error) {
	if strings.TrimSpace(variantID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}

	var (
		v        *productmodel.VariantEntity
		resolved string
	)
	if v, err = s.m.GetVariant(ctx, variantID); err != nil {
		return mapNotFound(err)
	}

	if resolved, err = s.variantProjectID(ctx, v, projectID); err != nil {
		return err
	}
	now := time.Now().UTC()

	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, resolved); serr != nil {
			return serr
		}

		if _, lerr := s.m.GetForUpdateTx(ctx, tx, v.ProductID, resolved); lerr != nil {
			return mapNotFound(lerr)
		}
		locked, lerr := s.m.GetVariantForUpdateTx(ctx, tx, variantID, v.ProductID)
		if lerr != nil {
			return mapNotFound(lerr)
		}
		v = locked
		before := variantChangeSnapshot(v, nil)
		after := variantChangeSnapshot(v, nil)
		after["cost_price"] = masterdatacontract.FormatPrice(cost)
		if uerr := s.m.UpdateVariantCostTx(ctx, tx, variantID, cost, now); uerr != nil {
			return uerr
		}
		return s.recordChangesTx(ctx, tx, variantChangeInput(resolved, v, masterdataenums.ActionUpdate,
			masterdataenums.OriginReceipt, operatorID, before, after))
	})
}

func (s *Service) ProductTranslationCandidates(ctx context.Context, projectID, productID string) (list []productcontract.TranslationCandidate, err error) {
	e, gerr := s.m.Get(ctx, productID, projectID)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	return s.translationCandidatesForProduct(ctx, e)
}

func (s *Service) ProjectTranslationCandidates(ctx context.Context, projectID string) (list []productcontract.TranslationCandidate, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, nil
	}

	rows, lerr := s.m.ListAllColumnsForTranslation(ctx, projectID)
	if lerr != nil {
		return nil, lerr
	}
	seen := map[string]bool{}
	for _, row := range rows {
		cands, cerr := s.translationCandidatesForProduct(ctx, row)
		if cerr != nil {
			return nil, cerr
		}
		list = appendUniqueCandidates(list, seen, cands)
	}

	extra, eerr := s.orphanTranslationCandidates(ctx, projectID, seen)
	if eerr != nil {
		return nil, eerr
	}
	return append(list, extra...), nil
}

func (s *Service) translationCandidatesForProduct(ctx context.Context, e *productmodel.ProductEntity) (list []productcontract.TranslationCandidate, err error) {
	if e == nil {
		return nil, nil
	}
	list = append(list, productTextCandidates(e)...)

	categoryRows, cerr := s.m.ListCategoriesByIDs(ctx, decodeStrings(e.CategoryIDs), e.ProjectID)
	if cerr != nil {
		return nil, cerr
	}
	for _, row := range categoryRows {
		list = append(list, entityTextCandidates(productcontract.EntityTypeCategory, row.ID, row.Name,
			map[string]string{"name": row.Name, "description": row.Description, "seoTitle": row.SEOTitle})...)
	}
	if e.BrandID != nil && strings.TrimSpace(*e.BrandID) != "" {
		if row, berr := s.m.GetBrand(ctx, *e.BrandID, e.ProjectID); berr == nil {
			list = append(list, entityTextCandidates(productcontract.EntityTypeBrand, row.ID, row.Name,
				map[string]string{"name": row.Name, "description": row.Description, "seoTitle": row.SEOTitle})...)
		}
	}
	tagRows, terr := s.m.ListTagsByIDs(ctx, decodeStrings(e.TagIDs), e.ProjectID)
	if terr != nil {
		return nil, terr
	}
	for _, row := range tagRows {
		list = append(list, entityTextCandidates(productcontract.EntityTypeTag, row.ID, row.Name,
			map[string]string{"name": row.Name})...)
	}
	attrRows, aerr := s.m.ListAttributesByIDs(ctx, decodeStrings(e.AttributeIDs), e.ProjectID)
	if aerr != nil {
		return nil, aerr
	}
	for _, row := range attrRows {
		list = append(list, attributeTextCandidates(row)...)
	}
	return list, nil
}

func (s *Service) orphanTranslationCandidates(ctx context.Context, projectID string, seen map[string]bool) (list []productcontract.TranslationCandidate, err error) {
	categories, cerr := s.m.ListCategories(ctx, projectID, "")
	if cerr != nil {
		return nil, cerr
	}
	for _, row := range categories {
		list = appendUniqueCandidates(list, seen, entityTextCandidates(productcontract.EntityTypeCategory, row.ID, row.Name,
			map[string]string{"name": row.Name, "description": row.Description, "seoTitle": row.SEOTitle}))
	}

	brands, berr := s.m.ListBrands(ctx, projectID, "", 0, 0)
	if berr != nil {
		return nil, berr
	}
	for _, row := range brands {
		list = appendUniqueCandidates(list, seen, entityTextCandidates(productcontract.EntityTypeBrand, row.ID, row.Name,
			map[string]string{"name": row.Name, "description": row.Description, "seoTitle": row.SEOTitle}))
	}
	tags, terr := s.m.ListTags(ctx, projectID, "", "", 0, 0)
	if terr != nil {
		return nil, terr
	}
	for _, row := range tags {
		list = appendUniqueCandidates(list, seen, entityTextCandidates(productcontract.EntityTypeTag, row.ID, row.Name,
			map[string]string{"name": row.Name}))
	}
	attrs, aerr := s.m.ListAttributesByProject(ctx, projectID)
	if aerr != nil {
		return nil, aerr
	}
	for _, row := range attrs {
		list = appendUniqueCandidates(list, seen, attributeTextCandidates(row))
	}
	return list, nil
}

func appendUniqueCandidates(dst []productcontract.TranslationCandidate, seen map[string]bool, add []productcontract.TranslationCandidate) []productcontract.TranslationCandidate {
	for _, c := range add {
		key := i18n.ContentIndexKey(c.SourceHash, c.Context)
		if seen[key] {
			continue
		}
		seen[key] = true
		dst = append(dst, c)
	}
	return dst
}

func productTextCandidates(e *productmodel.ProductEntity) []productcontract.TranslationCandidate {
	values := map[string]string{
		"name":        e.Name,
		"subtitle":    e.Subtitle,
		"description": descriptionHTML(e.Description),
	}
	list := make([]productcontract.TranslationCandidate, 0, 8)
	for _, field := range productcontract.TranslatableFields(productcontract.EntityTypeProduct) {
		if field == "imageAlts" {
			for _, alt := range decodeStrings(e.ImageAlts) {
				if c, ok := makeCandidate(productcontract.EntityTypeProduct, e.ID, e.Name, field, alt); ok {
					list = append(list, c)
				}
			}
			continue
		}
		if c, ok := makeCandidate(productcontract.EntityTypeProduct, e.ID, e.Name, field, values[field]); ok {
			list = append(list, c)
		}
	}
	return list
}

func entityTextCandidates(entityType, id, name string, values map[string]string) []productcontract.TranslationCandidate {
	list := make([]productcontract.TranslationCandidate, 0, len(values))
	for _, field := range productcontract.TranslatableFields(entityType) {
		if c, ok := makeCandidate(entityType, id, name, field, values[field]); ok {
			list = append(list, c)
		}
	}
	return list
}

func attributeTextCandidates(e *productmodel.ProductAttributeEntity) []productcontract.TranslationCandidate {
	if e == nil {
		return nil
	}
	list := make([]productcontract.TranslationCandidate, 0, 4)
	if c, ok := makeCandidate(productcontract.EntityTypeAttribute, e.ID, e.Name, "name", e.Name); ok {
		list = append(list, c)
	}
	for _, v := range normalizeValuesFromRaw(e.Values) {
		if c, ok := makeCandidate(productcontract.EntityTypeAttribute, e.ID, e.Name, "values", v.Label); ok {
			list = append(list, c)
		}
	}
	return list
}

func makeCandidate(entityType, id, name, field, source string) (productcontract.TranslationCandidate, bool) {
	if !productcontract.IsTranslatableField(entityType, field) {
		return productcontract.TranslationCandidate{}, false
	}
	if !i18n.ShouldTranslateContent(source) {
		return productcontract.TranslationCandidate{}, false
	}
	return productcontract.TranslationCandidate{
		EntityType: entityType, EntityID: id, EntityName: name,
		Field:      field,
		Context:    productcontract.FieldContext(entityType, field),
		SourceText: source, SourceHash: i18n.ContentHash(source),
	}, true
}
