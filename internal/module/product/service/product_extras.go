package productservice

import (
	"context"
	"errors"
	"github.com/google/uuid"
	commerceport "go_wp/internal/builder/commerceport"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"math"
	"strconv"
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
var _ contentcontract.EntitySearchSource = (*Service)(nil)
var _ productcontract.VariantOptionsReader = (*Service)(nil)

func (s *Service) EntityKind() string {
	return productcontract.EntityTypeProduct
}

func (s *Service) SearchPublishedEntities(ctx context.Context, projectID, keyword string, limit int) ([]*contentcontract.EntitySearchHit, error) {
	// 公开站内搜索仅匹配名称与副标题，避免暴露内部 SKU 组成。
	hits, err := s.m.SearchPublished(ctx, projectID, keyword, limit, false)
	if err != nil {
		return nil, err
	}
	out := make([]*contentcontract.EntitySearchHit, 0, len(hits))
	for _, h := range hits {
		if h == nil {
			continue
		}
		out = append(out, &contentcontract.EntitySearchHit{
			ID:       h.ID,
			Title:    h.Name,
			Subtitle: h.Subtitle,
		})
	}
	return out, nil
}

func (s *Service) SearchPublishedProducts(ctx context.Context, projectID, keyword string, limit int) (hits []*productcontract.ProductSearchHit, err error) {
	projectID = strings.TrimSpace(projectID)
	keyword = strings.TrimSpace(keyword)
	if projectID == "" || keyword == "" {
		return nil, nil
	}
	rows, err := s.m.SearchPublished(ctx, projectID, keyword, limit, true)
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
			Slug: row.Slug, DefaultImage: mediaURL(row.DefaultImage), SKU: strings.TrimSpace(row.SKUCode),
		})
	}
	return hits, nil
}

var (
	_ commentcontract.EntityPolicy       = (*Service)(nil)
	_ commentcontract.EntitySwitchPolicy = (*Service)(nil)
	_ commentcontract.PurchaseVerifier   = (*Service)(nil)
	_ commentcontract.ReviewHook         = (*Service)(nil)
)

// CommentsEnabled 返回商品评论总开关；非商品类型或未配置时放行。
func (s *Service) CommentsEnabled(ctx context.Context, projectID, entityType string) bool {
	if strings.TrimSpace(entityType) != productcontract.EntityTypeProduct {
		return true
	}
	if s == nil || s.m == nil {
		return true
	}
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return true
	}
	return settings.AllowComments
}

// VerifyPurchase 查询用户是否买过指定商品，用于固化评论已购认证快照。
func (s *Service) VerifyPurchase(ctx context.Context, projectID, entityType, entityID string, userID uint64) bool {
	if strings.TrimSpace(entityType) != productcontract.EntityTypeProduct || userID == 0 || s == nil || s.purchases == nil {
		return false
	}
	purchased, err := s.purchases.HasPurchasedProduct(ctx, projectID, userID, entityID)
	return err == nil && purchased
}

func (s *Service) AllowComment(ctx context.Context, req *commentcontract.PolicyReq) (denial *commentcontract.PolicyDenial, err error) {
	if req == nil || strings.TrimSpace(req.EntityType) != productcontract.EntityTypeProduct {
		return nil, nil
	}
	if !s.CommentsEnabled(ctx, req.ProjectID, req.EntityType) {
		return &commentcontract.PolicyDenial{
			Message:  "ErrCmtClosed",
			Fallback: "当前未开启商品评论",
		}, nil
	}
	// 设置关闭购买门槛时，登录即可评论（仍进审核队列）。
	if !s.CommentPurchaseRequired(ctx, req.ProjectID) {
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

// OnCommentReviewed 在商品评论审核落定后幂等同步或撤回 product_ratings 明细，并触发页面产物失效。
func (s *Service) OnCommentReviewed(ctx context.Context, events []commentcontract.ReviewedEvent) error {
	if s == nil || s.m == nil || len(events) == 0 {
		return nil
	}
	now := time.Now().UTC()
	for _, ev := range events {
		if strings.TrimSpace(ev.EntityType) != productcontract.EntityTypeProduct || ev.CommentID <= 0 {
			continue
		}
		projectID := strings.TrimSpace(ev.ProjectID)
		productID := strings.TrimSpace(ev.EntityID)
		if projectID == "" || productID == "" {
			continue
		}
		if ev.Status == "approved" {
			if ev.Rating == nil || *ev.Rating < 1 || *ev.Rating > 5 {
				continue
			}
			cid := ev.CommentID
			row := &productmodel.ProductRatingEntity{
				ID:        uuid.NewString(),
				ProjectID: projectID,
				ProductID: productID,
				Score:     float64(*ev.Rating),
				Source:    "comment",
				CommentID: &cid,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
				if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
					return serr
				}
				if uerr := s.m.UpsertCommentRatingTx(ctx, tx, row); uerr != nil {
					return uerr
				}
				return s.enqueueProductInvalidationTx(ctx, tx, projectID, productID)
			}); err != nil {
				logger.Scene("product").With("comment_id", ev.CommentID).Error(err, "过审评论同步商品评分失败")
			}
			continue
		}
		if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
				return serr
			}
			deleted, derr := s.m.DeleteCommentRatingTx(ctx, tx, projectID, ev.CommentID)
			if derr != nil || !deleted {
				return derr
			}
			return s.enqueueProductInvalidationTx(ctx, tx, projectID, productID)
		}); err != nil {
			logger.Scene("product").With("comment_id", ev.CommentID).Error(err, "驳回评论撤回商品评分失败")
		}
	}
	return nil
}

// BundleItems 读取套装明细（带条目商品名与类型）。
func (s *Service) BundleItems(ctx context.Context, projectID, bundleProductID string) ([]*productdto.BundleItemResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !s.purchaseReads(pid, "").Bundles {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	rows, lerr := s.m.ListBundleItems(ctx, pid, bundleProductID)
	if lerr != nil {
		return nil, lerr
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ItemProductID)
	}
	info := map[string]*productmodel.ProductEntity{}
	if len(ids) > 0 {
		products, perr := s.m.ListByIDs(ctx, ids, pid)
		if perr != nil {
			return nil, perr
		}
		for _, p := range products {
			info[p.ID] = p
		}
	}
	out := make([]*productdto.BundleItemResp, 0, len(rows))
	for _, r := range rows {
		p := info[r.ItemProductID]
		name, typ := "", productenums.ProductTypeSimple
		if p != nil {
			name, typ = p.Name, p.ProductType
		}
		out = append(out, &productdto.BundleItemResp{
			ID: r.ID, ItemProductID: r.ItemProductID, ItemProductName: name, ItemProductType: typ,
			Sort: r.Sort, MinQty: r.MinQty, MaxQty: maxQtyOf(r.MaxQty), HasMaxQty: r.MaxQty != nil, DefaultQty: r.DefaultQty,
			Optional: r.Optional, AllowedVariantIDs: decodeStringArray(r.AllowedVariantIDs),
			DefaultVariantID: ptrStr(r.DefaultVariantID),
		})
	}
	return out, nil
}

// SaveBundleSelection 根据已选商品与候选行计算要保存的套装明细。
func (s *Service) SaveBundleSelection(ctx context.Context, f *productdto.SaveBundleFormReq) error {
	// itemProductId 只含勾选行（稀疏）；数量数组与 itemProductIdAll 对齐，
	// 按原始行顺序选出商品，统一设置最小数量和默认数量。
	selected := map[string]bool{}
	for _, pid := range f.ItemProductID {
		if pid = strings.TrimSpace(pid); pid != "" {
			selected[pid] = true
		}
	}
	items := make([]productdto.BundleItemReq, 0, len(selected))
	for i, pid := range f.ItemProductIDAll {
		pid = strings.TrimSpace(pid)
		if pid == "" || !selected[pid] {
			continue
		}
		item := productdto.BundleItemReq{ItemProductID: pid, Sort: i, MinQty: 1, DefaultQty: 1}
		parse := func(values []string, fallback int) (int, error) {
			if i >= len(values) || strings.TrimSpace(values[i]) == "" {
				return fallback, nil
			}
			n, err := strconv.Atoi(strings.TrimSpace(values[i]))
			if err != nil || n < 0 || n > 100000 {
				return 0, productenums.Err(productenums.ErrBundleQtyBad)
			}
			return n, nil
		}
		var err error
		item.MinQty, err = parse(f.ItemMinQty, 1)
		if err != nil {
			return err
		}
		item.DefaultQty, err = parse(f.ItemDefaultQty, 1)
		if err != nil {
			return err
		}
		if i < len(f.ItemMaxQty) && strings.TrimSpace(f.ItemMaxQty[i]) != "" {
			n, err := parse(f.ItemMaxQty, 0)
			if err != nil {
				return err
			}
			item.MaxQty = &n
		}

		item.Optional = item.MinQty == 0
		items = append(items, item)
	}
	return s.SaveBundleItems(ctx, &productdto.SaveBundleReq{ProjectID: f.ProjectID, ProductID: f.ProductID, Items: items, PreserveVariantRules: true})
}

// SaveBundleConfig 将整体定价和展示配置写入商品。
func (s *Service) SaveBundleConfig(ctx context.Context, f *productdto.BundleConfigFormReq) error {
	if f == nil || !s.purchaseReads(f.ProjectID, "").Bundles {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	values := make([]int, 3)
	for i, raw := range []string{f.DiscountPct, f.MinTotalQty, f.MaxTotalQty} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n < 0 || n > 100000 {
			return productenums.Err(productenums.ErrBundleQtyBad)
		}
		values[i] = n
	}
	if values[0] > 100 || (values[2] > 0 && values[2] < values[1]) {
		return productenums.Err(productenums.ErrBundleQtyBad)
	}
	pricing := strings.TrimSpace(f.PricingMode)
	if pricing == "" {
		pricing = "fixed"
	}
	if pricing != "fixed" && pricing != "discount" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	layout := strings.TrimSpace(f.Layout)
	switch layout {
	case "list", "table", "grid":
	default:
		layout = "list"
	}
	cfg := map[string]any{
		"pricing":       pricing,
		"discount_pct":  values[0],
		"min_total_qty": values[1],
		"max_total_qty": values[2],
		"layout":        layout,
		"show_thumb":    f.ShowThumb,
		"show_qty":      f.ShowQty,
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.Update(ctx, &productdto.UpdateReq{ID: f.ProductID, ProjectID: f.ProjectID, BundleConfig: raw})
	return err
}

// SaveBundleItems 整体替换套装明细并校验：引用商品存在、非套装、不自引、数量合法。
func (s *Service) SaveBundleItems(ctx context.Context, req *productdto.SaveBundleReq) error {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	if !s.purchaseReads(pid, "").Bundles {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	bundle, gerr := s.m.Get(ctx, req.ProductID, pid)
	if gerr != nil {
		return mapNotFound(gerr)
	}
	if bundle.ProductType != productenums.ProductTypeBundle {
		return productenums.Err(productenums.ErrBundleItemBad)
	}
	now := time.Now().UTC()
	items := make([]*productmodel.BundleItemEntity, 0, len(req.Items))
	seenProducts := map[string]bool{}
	for i, it := range req.Items {
		itemID := strings.TrimSpace(it.ItemProductID)
		if itemID == "" {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		if seenProducts[itemID] {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		seenProducts[itemID] = true
		if itemID == bundle.ID {
			return productenums.Err(productenums.ErrBundleSelf)
		}
		if it.ExtraPriceCents < 0 || it.MinQty > 100000 || it.DefaultQty > 100000 || it.MinQty < 0 || it.DefaultQty < it.MinQty || (it.MaxQty != nil && (*it.MaxQty < it.MinQty || it.DefaultQty > *it.MaxQty)) {
			return productenums.Err(productenums.ErrBundleQtyBad)
		}
		allowed := make([]string, 0, len(it.AllowedVariantIDs))
		for _, v := range it.AllowedVariantIDs {
			if v = strings.TrimSpace(v); v != "" {
				allowed = append(allowed, v)
			}
		}
		var defVar *string
		if d := strings.TrimSpace(it.DefaultVariantID); d != "" {
			defVar = &d
		}
		items = append(items, &productmodel.BundleItemEntity{
			ID: uuid.NewString(), ProjectID: pid, BundleProductID: bundle.ID, ItemProductID: itemID,
			Sort: it.Sort, MinQty: it.MinQty, MaxQty: it.MaxQty, DefaultQty: it.DefaultQty,
			Optional: it.Optional || it.MinQty == 0, ExtraPriceCents: it.ExtraPriceCents,
			AllowedVariantIDs: productmodel.EncodeSKULines(nil), DefaultVariantID: defVar,
			CreatedAt: now, UpdatedAt: now,
		})
		// allowed variants 用 JSON 数组编码
		items[len(items)-1].AllowedVariantIDs = encodeStringArray(allowed)
		_ = i
	}
	// 引用商品批量校验：存在、非套装（禁嵌套）。
	itemIDs := make([]string, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemProductID)
	}
	found, ferr := s.m.ListByIDs(ctx, itemIDs, pid)
	if ferr != nil {
		return ferr
	}
	byID := make(map[string]*productmodel.ProductEntity, len(found))
	for _, p := range found {
		if p != nil {
			byID[p.ID] = p
		}
	}
	for _, it := range items {
		item := byID[it.ItemProductID]
		if item == nil {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		if item.ProductType == productenums.ProductTypeBundle {
			return productenums.Err(productenums.ErrBundleNested)
		}
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, pid); serr != nil {
			return serr
		}
		if _, err := s.m.GetForUpdateTx(ctx, tx, bundle.ID, pid); err != nil {
			return mapNotFound(err)
		}
		old, err := s.m.ListBundleItems(database.WithTxCtx(ctx, tx, pid), pid, bundle.ID)
		if err != nil {
			return err
		}
		byProduct := map[string]*productmodel.BundleItemEntity{}
		for _, it := range old {
			byProduct[it.ItemProductID] = it
		}
		for _, it := range items {
			if previous := byProduct[it.ItemProductID]; previous != nil {
				it.ID = previous.ID
				it.CreatedAt = previous.CreatedAt
				if req.PreserveVariantRules {
					it.ExtraPriceCents = previous.ExtraPriceCents
					it.AllowedVariantIDs = previous.AllowedVariantIDs
					it.DefaultVariantID = previous.DefaultVariantID
				}
			}
		}
		if rerr := s.m.ReplaceBundleItemsTx(ctx, tx, pid, bundle.ID, items); rerr != nil {
			return rerr
		}
		return s.enqueueProductInvalidationTx(ctx, tx, pid, bundle.ID)
	})
}

func encodeStringArray(values []string) json.RawMessage {
	if len(values) == 0 {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(values)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

func decodeStringArray(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func ptrStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

const maxBundleCandidates = 1000

// BundleCandidates 列出可作为套装明细的商品（排除套装自身与任何套装）。
func (s *Service) BundleCandidates(ctx context.Context, projectID, excludeProductID string) ([]*productdto.BundleCandidateResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !s.purchaseReads(pid, "").Bundles {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	rows, lerr := s.m.List(ctx, productmodel.ProductListFilter{ProjectID: pid}, maxBundleCandidates, 0)
	if lerr != nil {
		return nil, lerr
	}
	out := make([]*productdto.BundleCandidateResp, 0, len(rows))
	for _, p := range rows {
		if p == nil || p.ProductType == productenums.ProductTypeBundle || p.ID == excludeProductID {
			continue
		}
		out = append(out, &productdto.BundleCandidateResp{ID: p.ID, Name: p.Name, Type: p.ProductType})
	}
	return out, nil
}

func maxQtyOf(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// defaultProductSettings 返回每个工程的设置默认值（无行时与归一兜底共用）。
func defaultProductSettings() *productdto.ProductSettingsResp {
	return &productdto.ProductSettingsResp{
		WarnBelowCost:           true,
		DefaultBundleLayout:     "list",
		CatalogPageSize:         12,
		DefaultProductStatus:    productenums.StatusDraft,
		AllowComments:           true,
		CommentPurchaseRequired: true,
		CatalogMode:             false,
		NewBadgeDays:            0,
	}
}

// normalizeCatalogPageSize 收敛前台目录每页条数到 1–60；非法值回默认。
func normalizeCatalogPageSize(v int) int {
	if v < 1 || v > 60 {
		return 12
	}
	return v
}

// normalizeDefaultProductStatus 收敛新建商品默认状态；未知值回草稿。
func normalizeDefaultProductStatus(v string) string {
	switch strings.TrimSpace(v) {
	case productenums.StatusPublished:
		return productenums.StatusPublished
	default:
		return productenums.StatusDraft
	}
}

// normalizeNewBadgeDays 收敛新品标天数到 0–365；越界归零（关闭）。
func normalizeNewBadgeDays(v int) int {
	if v < 0 || v > 365 {
		return 0
	}
	return v
}

// GetProductSettings 读商品设置；无行时给默认值。
func (s *Service) GetProductSettings(ctx context.Context, projectID string) (*productdto.ProductSettingsResp, error) {
	if explicit := strings.TrimSpace(projectID); explicit != "" && s.runtime != nil {
		if v, ok := s.runtime.settings().Get(explicit); ok {
			return &v, nil
		}
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetProductSettings(ctx, pid)
	var out *productdto.ProductSettingsResp
	if gerr != nil {
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
		out = defaultProductSettings()
	} else {
		out = &productdto.ProductSettingsResp{
			WarnBelowCost:           row.WarnBelowCost,
			DefaultBundleLayout:     row.DefaultBundleLayout,
			CatalogPageSize:         normalizeCatalogPageSize(row.CatalogPageSize),
			DefaultProductStatus:    normalizeDefaultProductStatus(row.DefaultProductStatus),
			AllowComments:           row.AllowComments,
			CommentPurchaseRequired: row.CommentPurchaseRequired,
			CatalogMode:             row.CatalogMode,
			NewBadgeDays:            normalizeNewBadgeDays(row.NewBadgeDays),
		}
	}
	if s.runtime != nil {
		s.runtime.settings().Set(pid, *out)
	}
	return out, nil
}

// SaveProductSettings 保存商品设置并写设置审计。
func (s *Service) SaveProductSettings(ctx context.Context, projectID string, in *productdto.ProductSettingsResp,
	operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if in == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	layout := strings.TrimSpace(in.DefaultBundleLayout)
	switch layout {
	case "list", "table", "grid":
	default:
		layout = "list"
	}
	now := time.Now().UTC()
	row := &productmodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: pid,
		WarnBelowCost:           in.WarnBelowCost,
		DefaultBundleLayout:     layout,
		CatalogPageSize:         normalizeCatalogPageSize(in.CatalogPageSize),
		DefaultProductStatus:    normalizeDefaultProductStatus(in.DefaultProductStatus),
		AllowComments:           in.AllowComments,
		CommentPurchaseRequired: in.CommentPurchaseRequired,
		CatalogMode:             in.CatalogMode,
		NewBadgeDays:            normalizeNewBadgeDays(in.NewBadgeDays),
		CreatedAt:               now, UpdatedAt: now,
	}
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpsertProductSettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		pidCopy := pid
		return s.m.InsertProductSettingAuditTx(ctx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pidCopy, Module: "product", SettingKey: "product",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		})
	}); err != nil {
		return err
	}
	if s.runtime != nil {
		s.runtime.settings().Delete(pid)
	}
	return nil
}

// CatalogPageSize 返回前台商品目录默认每页条数；读设置失败时回退 12，不阻断访客请求。
func (s *Service) CatalogPageSize(ctx context.Context, projectID string) int {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return 12
	}
	return normalizeCatalogPageSize(settings.CatalogPageSize)
}

// DefaultProductStatus 返回新建商品的默认状态；读设置失败时回退草稿。
func (s *Service) DefaultProductStatus(ctx context.Context, projectID string) string {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return productenums.StatusDraft
	}
	return normalizeDefaultProductStatus(settings.DefaultProductStatus)
}

// CommentPurchaseRequired 返回商品评论是否要求已购买；读设置失败时按要求已购处理（更严格）。
func (s *Service) CommentPurchaseRequired(ctx context.Context, projectID string) bool {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return true
	}
	return settings.CommentPurchaseRequired
}

// CommerceSettings 实现 pkg/builder/core 的可选编译期口径端口：
// 让前台渲染拿到目录模式与新品标天数。读设置失败时交零值（旧行为），不阻断编译。
func (s *Service) CommerceSettings(ctx context.Context, projectID string) (commerceport.CommerceSettings, error) {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return commerceport.CommerceSettings{}, nil
	}
	return commerceport.CommerceSettings{
		CatalogMode:  settings.CatalogMode,
		NewBadgeDays: normalizeNewBadgeDays(settings.NewBadgeDays),
	}, nil
}

// SampleProductID 返回可用于模板预览的样例商品：优先已发布，其次任意商品；
// 工程内没有商品时返回空串（调用方据此渲染"无样例"空态）。
func (s *Service) SampleProductID(ctx context.Context, projectID string) (string, error) {
	if s == nil || s.m == nil {
		return "", nil
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return "", err
	}
	rows, err := s.m.List(ctx, productmodel.ProductListFilter{ProjectID: pid, Status: productenums.StatusPublished}, 1, 0)
	if err != nil {
		return "", err
	}
	if len(rows) > 0 && rows[0] != nil {
		return rows[0].ID, nil
	}
	rows, err = s.m.List(ctx, productmodel.ProductListFilter{ProjectID: pid}, 1, 0)
	if err != nil {
		return "", err
	}
	if len(rows) > 0 && rows[0] != nil {
		return rows[0].ID, nil
	}
	return "", nil
}

// BelowCostWarning 在开启提醒时，返回售价低于其 SKU 构成当前成本合计的变体 SKU 列表（仅提示不拦截）。
func (s *Service) BelowCostWarning(ctx context.Context, projectID string, variants []*productdto.VariantResp) []string {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil || !settings.WarnBelowCost || s.invSvc == nil {
		return nil
	}
	codes := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		for _, l := range v.SKULines {
			codes = append(codes, l.SKUCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	costs, cerr := s.invSvc.CostBySKU(ctx, projectID, codes)
	if cerr != nil {
		return nil
	}
	out := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		if cost, ok := variantCost(v.SKULines, costs); ok && v.Price < cost {
			out = append(out, v.SKUCode)
		}
	}
	return out
}

// buildFrontTemplateBindingResp 按角色拆分商品类模板并标出各自默认项。
func buildFrontTemplateBindingResp(list []*contenttemplatedto.TemplateResp) *productdto.FrontTemplateBindingResp {
	out := &productdto.FrontTemplateBindingResp{DetailOptions: []*contenttemplatedto.TemplateResp{}, ArchiveOptions: []*contenttemplatedto.TemplateResp{}}
	for _, tpl := range list {
		if tpl == nil {
			continue
		}
		switch tpl.TemplateRole {
		case contenttemplatecontract.TemplateRoleDetail:
			out.DetailOptions = append(out.DetailOptions, tpl)
			if tpl.IsDefault {
				out.DetailDefault = tpl
			}
		case contenttemplatecontract.TemplateRoleArchive:
			out.ArchiveOptions = append(out.ArchiveOptions, tpl)
			if tpl.IsDefault {
				out.ArchiveDefault = tpl
			}
		}
	}
	return out
}

// SettingsPageFacts 聚合商品设置页的业务事实：工程选择、设置与前端模板绑定。
func (s *Service) SettingsPageFacts(ctx context.Context, rawProject string) (*productdto.ProductSettingsPageResp, error) {
	list, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(rawProject, list)
	if selected == "" {
		return &productdto.ProductSettingsPageResp{
			Projects: list,
			Settings: &productdto.ProductSettingsResp{},
			Binding:  &productdto.FrontTemplateBindingResp{},
		}, nil
	}
	settings, err := s.GetProductSettings(ctx, selected)
	if err != nil {
		return nil, err
	}
	binding := &productdto.FrontTemplateBindingResp{}
	if s.settingsTemplates != nil {
		templates, lerr := s.settingsTemplates.List(ctx, &contenttemplatedto.ListReq{
			ProjectID: selected, EntityType: productcontract.EntityTypeProduct,
		})
		if lerr != nil {
			return nil, lerr
		}
		binding = buildFrontTemplateBindingResp(templates)
	}
	return &productdto.ProductSettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings, Binding: binding,
	}, nil
}

// BindFrontTemplate 设默认商品详情/列表模板并写设置审计。
func (s *Service) BindFrontTemplate(ctx context.Context, req *productdto.ProductTemplateBindFormReq, operatorID uint64, operatorName string) error {
	if req == nil || s.settingsTemplates == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if strings.TrimSpace(req.ProjectID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.ProjectTransaction(ctx, pid, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if _, err := s.settingsTemplates.Activate(txCtx, &contenttemplatedto.ActivateReq{
			ID: req.TemplateID, Scope: &contenttemplatedto.ActivationScope{
				ProjectID: pid, EntityType: productcontract.EntityTypeProduct, TemplateRole: req.Role,
			},
		}); err != nil {
			return err
		}
		return s.m.InsertProductSettingAuditTx(txCtx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pid, Module: "product", SettingKey: "template:" + req.Role,
			NewValue: "saved", OperatorID: strconv.FormatUint(operatorID, 10), OperatorName: operatorName, CreateTime: time.Now().UTC(),
		})
	})
}
