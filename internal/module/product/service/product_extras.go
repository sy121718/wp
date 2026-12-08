package productservice

import (
	"context"
	"errors"
	"github.com/google/uuid"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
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
	hits, err := s.SearchPublishedProducts(ctx, projectID, keyword, limit)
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

// BundleItems 读取套装明细（带条目商品名与类型）。
func (s *Service) BundleItems(ctx context.Context, projectID, bundleProductID string) ([]*productdto.BundleItemResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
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

// SaveBundleItems 整体替换套装明细并校验：引用商品存在、非套装、不自引、数量合法。
func (s *Service) SaveBundleItems(ctx context.Context, req *productdto.SaveBundleReq) error {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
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
	for i, it := range req.Items {
		itemID := strings.TrimSpace(it.ItemProductID)
		if itemID == "" {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		if itemID == bundle.ID {
			return productenums.Err(productenums.ErrBundleSelf)
		}
		if it.MinQty < 0 || it.DefaultQty < it.MinQty || (it.MaxQty != nil && *it.MaxQty < it.MinQty) {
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
			Optional:          it.Optional || it.MinQty == 0,
			AllowedVariantIDs: productmodel.EncodeSKULines(nil), DefaultVariantID: defVar,
			CreatedAt: now, UpdatedAt: now,
		})
		// allowed variants 用 JSON 数组编码
		items[len(items)-1].AllowedVariantIDs = encodeStringArray(allowed)
		_ = i
	}
	// 引用商品校验：存在、非套装（禁嵌套）。
	for _, it := range items {
		item, gerr := s.m.Get(ctx, it.ItemProductID, pid)
		if gerr != nil {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		if item.ProductType == productenums.ProductTypeBundle {
			return productenums.Err(productenums.ErrBundleNested)
		}
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.ReplaceBundleItemsTx(ctx, tx, pid, bundle.ID, items)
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

// BundleCandidates 列出可作为套装明细的商品（排除套装自身与任何套装）。
func (s *Service) BundleCandidates(ctx context.Context, projectID, excludeProductID string) ([]*productdto.BundleCandidateResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, lerr := s.m.List(ctx, productmodel.ProductListFilter{ProjectID: pid}, 0, 0)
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

// GetProductSettings 读商品设置；无行时给默认值。
func (s *Service) GetProductSettings(ctx context.Context, projectID string) (*productdto.ProductSettingsResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetProductSettings(ctx, pid)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return &productdto.ProductSettingsResp{WarnBelowCost: true, DefaultBundleLayout: "list"}, nil
		}
		return nil, gerr
	}
	return &productdto.ProductSettingsResp{WarnBelowCost: row.WarnBelowCost, DefaultBundleLayout: row.DefaultBundleLayout}, nil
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
		WarnBelowCost: in.WarnBelowCost, DefaultBundleLayout: layout,
		CreatedAt: now, UpdatedAt: now,
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpsertProductSettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		pidCopy := pid
		return s.m.InsertProductSettingAuditTx(ctx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pidCopy, Module: "product", SettingKey: "product",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		})
	})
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
		var sumCost float64
		var sumQty int
		for _, l := range v.SKULines {
			if c, ok := costs[strings.ToUpper(l.SKUCode)]; ok {
				sumCost += c * float64(l.Qty)
				sumQty += l.Qty
			}
		}
		if sumQty == 0 {
			continue
		}
		if v.Price < sumCost/float64(sumQty) {
			out = append(out, v.SKUCode)
		}
	}
	return out
}

// RecordSettingAudit 写一条商品设置变更审计（供前端模板绑定等设置动作复用）。
func (s *Service) RecordSettingAudit(ctx context.Context, projectID, settingKey, operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	pidCopy := pid
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.InsertProductSettingAuditTx(ctx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pidCopy, Module: "product", SettingKey: settingKey,
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		})
	})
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
	if _, err := s.settingsTemplates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: req.TemplateID}); err != nil {
		return err
	}
	return s.RecordSettingAudit(ctx, req.ProjectID, "template:"+req.Role,
		strconv.FormatInt(int64(operatorID), 10), operatorName)
}
