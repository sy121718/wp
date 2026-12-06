package productservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
)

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
	rows, lerr := s.m.List(ctx, pid, "", "", nil, 0, 0)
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
