package productservice

import (
	"context"
	"github.com/google/uuid"
	commentcontract "go_wp/internal/module/comment/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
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
