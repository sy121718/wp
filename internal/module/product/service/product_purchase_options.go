package productservice

import (
	"context"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/money"
	"gorm.io/gorm"
)

func (s *Service) PurchaseOptions(ctx context.Context, req *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error) {
	return s.purchaseOptions(ctx, req, true, true)
}
func (s *Service) PurchaseRuleEditor(ctx context.Context, req *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error) {
	return s.purchaseOptions(ctx, req, false, false)
}
func (s *Service) AdminPurchaseOptions(ctx context.Context, req *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error) {
	return s.purchaseOptions(ctx, req, false, true)
}
func (s *Service) purchaseOptions(ctx context.Context, req *productdto.PurchaseOptionsReq, public, eligible bool) (out *productdto.PurchaseOptionsResp, err error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || uuid.Validate(req.ProductID) != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if public && uuid.Validate(req.SiteID) != nil {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	reads := s.purchaseReads(req.ProjectID, req.SiteID)
	// 普通商品始终提供数量输入。只有规则编辑器依赖扩展，套餐仍在读到商品后单独校验。
	if !eligible && !reads.Pricing && !reads.Bundles {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if e := rls.ScopeTx(tx, req.ProjectID); e != nil {
			return e
		}
		vars, products, items, rules, e := s.m.PurchaseConfigurationTx(ctx, tx, req.ProjectID, req.ProductID, reads)
		if e != nil {
			return mapNotFound(e)
		}
		byProduct := map[string]*productmodel.ProductEntity{}
		for _, p := range products {
			byProduct[p.ID] = p
		}
		parent := byProduct[req.ProductID]
		if parent == nil || (parent.ProductType == "bundle" && !reads.Bundles) || (public && parent.Status != productenums.StatusPublished) {
			return productenums.Err(productenums.ErrNotFound)
		}
		if public {
			allowed, e := s.m.SitePublicProductPaths(database.WithTxCtx(ctx, tx, req.ProjectID), req.ProjectID, req.SiteID, []string{parent.ID})
			if e != nil {
				return e
			}
			if allowed[parent.ID] == "" {
				return productenums.Err(productenums.ErrNotFound)
			}
		}
		out = &productdto.PurchaseOptionsResp{Currency: i18n.GetDefaultCurrency(), ProjectID: req.ProjectID, ProductID: parent.ID, VariantID: req.VariantID, MinimumQuantity: 1, Rules: []productdto.PurchaseRuleResp{}, Items: []productdto.PurchaseItemResp{}}
		cfg := purchaseBundleConfig{Pricing: "fixed"}
		if reads.Bundles && len(parent.BundleConfig) > 0 && json.Unmarshal(parent.BundleConfig, &cfg) != nil {
			return productenums.Err(productenums.ErrInvalidParam)
		}
		out.MinimumTotalQuantity, out.MaximumTotalQuantity, out.PricingMode, out.DiscountPercent = cfg.Minimum, cfg.Maximum, cfg.Pricing, cfg.DiscountPercent
		byVariant := map[string]*productmodel.PurchaseVariantRow{}
		byRules := map[string]*productmodel.PurchaseRuleEntity{}
		for _, v := range vars {
			byVariant[v.ID] = v
		}
		for _, r := range rules {
			byRules[r.ProductID+":"+ptrStr(r.VariantID)] = r
		}
		parents := []*productmodel.PurchaseVariantRow{}
		for _, v := range vars {
			if v.ProductID == parent.ID && (!public || v.Enabled) {
				parents = append(parents, v)
			}
		}
		sort.Slice(parents, func(i, j int) bool { return parents[i].ID < parents[j].ID })
		if req.VariantID != "" {
			v := byVariant[req.VariantID]
			if v == nil || v.ProductID != parent.ID || public && !v.Enabled {
				return productenums.Err(productenums.ErrNotFound)
			}
		} else if len(parents) == 1 {
			out.VariantID = parents[0].ID
		}
		if reads.Pricing && !public && !eligible {
			defaultRule := byRules[parent.ID+":"]
			fact, e := purchaseRuleFact(defaultRule, nil)
			if e != nil {
				return e
			}
			out.Rules = append(out.Rules, fact)
		}
		for _, v := range parents {
			if !reads.Pricing {
				break
			}
			if public && out.VariantID != "" && out.VariantID != v.ID {
				continue
			}
			r := purchaseRuleFor(byRules, parent.ID, v.ID)
			if !public && !eligible {
				r = byRules[parent.ID+":"+v.ID]
			}
			fact, e := purchaseRuleFact(r, v)
			if e != nil {
				return e
			}
			out.Rules = append(out.Rules, fact)
			if v.ID == out.VariantID {
				out.MinimumQuantity = fact.MinimumQuantity
			}
		}
		var attributes map[string][]*productdto.AttributeResp
		if len(items) > 0 {
			attributes, e = s.attributeRespByProduct(database.WithTxCtx(ctx, tx, req.ProjectID), req.ProjectID, products)
			if e != nil {
				return e
			}
		}
		for _, item := range items {
			if item.BundleProductID != parent.ID {
				continue
			}
			child := byProduct[item.ItemProductID]
			if child == nil || eligible && child.Status != productenums.StatusPublished {
				return productenums.Err(productenums.ErrBundleItemBad)
			}
			fact := productdto.PurchaseItemResp{ID: item.ID, ProductID: child.ID, Name: child.Name, MinimumQuantity: item.MinQty, DefaultQuantity: item.DefaultQty, ExtraPrice: item.ExtraPriceCents}
			if item.MaxQty != nil {
				fact.MaximumQuantity = *item.MaxQty
			}
			allowed := decodeStringArray(item.AllowedVariantIDs)
			for _, v := range vars {
				if v.ProductID != child.ID || eligible && !v.Enabled {
					continue
				}
				if eligible && len(allowed) > 0 {
					found := false
					for _, id := range allowed {
						found = found || id == v.ID
					}
					if !found {
						continue
					}
				}
				price, ok := money.ParseYuanToCents(v.PriceText)
				if !ok {
					return productenums.Err(productenums.ErrInvalidParam)
				}
				label := variantOptionLabel(v.OptionValues, attributes[v.ProductID])
				if strings.TrimSpace(label) == "" {
					label = v.SKUCode
				}
				if strings.TrimSpace(label) == "" {
					label = v.ID
				}
				fact.Choices = append(fact.Choices, productdto.PurchaseChoiceResp{VariantID: v.ID, Label: label, Price: price, Allowed: containsString(allowed, v.ID), Default: ptrStr(item.DefaultVariantID) == v.ID})
			}
			if len(fact.Choices) > 0 && item.DefaultVariantID == nil {
				fact.Choices[0].Default = true
			}
			out.Items = append(out.Items, fact)
		}
		return nil
	})
	return
}
func purchaseRuleFact(r *productmodel.PurchaseRuleEntity, v *productmodel.PurchaseVariantRow) (productdto.PurchaseRuleResp, error) {
	out := productdto.PurchaseRuleResp{MinimumQuantity: 1, Kind: "fixed", Tiers: []productdto.PurchaseTierResp{}}
	base := int64(0)
	if v != nil {
		var ok bool
		base, ok = money.ParseYuanToCents(v.PriceText)
		if !ok {
			return out, productenums.Err(productenums.ErrInvalidParam)
		}
		out.VariantID = v.ID
		out.VariantName = v.SKUCode
	}
	if r == nil {
		return out, nil
	}
	out.ID, out.MinimumQuantity, out.Kind = r.ID, r.MinimumQuantity, r.Kind
	var tiers []purchaseTier
	if json.Unmarshal(r.Tiers, &tiers) != nil {
		return out, productenums.Err(productenums.ErrInvalidParam)
	}
	for _, t := range tiers {
		price, _, _, e := purchaseTierPrice(base, t.MinimumQuantity, r)
		if e != nil {
			return out, e
		}
		out.Tiers = append(out.Tiers, productdto.PurchaseTierResp{MinimumQuantity: t.MinimumQuantity, UnitPrice: price, PercentOff: t.PercentOff})
		out.PercentTiers = append(out.PercentTiers, t.PercentOff)
	}
	return out, nil
}

func (s *Service) SaveBundleItemRule(ctx context.Context, req *productdto.BundleItemRuleReq) error {
	if req == nil || req.MinimumQuantity < 0 || req.MinimumQuantity > 100000 || req.DefaultQuantity < req.MinimumQuantity || req.DefaultQuantity > 100000 {
		return productenums.Err(productenums.ErrBundleQtyBad)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	if !s.purchaseReads(pid, "").Bundles {
		return productenums.Err(productenums.ErrNotFound)
	}
	extra, ok := money.ParseYuanToCents(req.ExtraPrice)
	if !ok {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	var maximum *int
	if strings.TrimSpace(req.MaximumQuantity) != "" {
		n, e := strconv.Atoi(strings.TrimSpace(req.MaximumQuantity))
		if e != nil || n < req.MinimumQuantity || n > 100000 || req.DefaultQuantity > n {
			return productenums.Err(productenums.ErrBundleQtyBad)
		}
		maximum = &n
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if e := s.productWriteScopeTx(ctx, tx, pid); e != nil {
			return e
		}
		parent, e := s.m.GetForUpdateTx(ctx, tx, req.ProductID, pid)
		if e != nil {
			return mapNotFound(e)
		}
		if parent.ProductType != "bundle" {
			return productenums.Err(productenums.ErrBundleItemBad)
		}
		items, e := s.m.ListBundleItems(database.WithTxCtx(ctx, tx, pid), pid, parent.ID)
		if e != nil {
			return e
		}
		var item *productmodel.BundleItemEntity
		for _, row := range items {
			if row.ID == req.ItemID {
				item = row
				break
			}
		}
		if item == nil {
			return productenums.Err(productenums.ErrNotFound)
		}
		ids := append([]string{}, req.AllowedVariantIDs...)
		if req.DefaultVariantID != "" {
			ids = append(ids, req.DefaultVariantID)
		}
		if len(ids) > 1000 {
			return productenums.Err(productenums.ErrInvalidParam)
		}
		for _, id := range ids {
			if uuid.Validate(id) != nil {
				return productenums.Err(productenums.ErrInvalidParam)
			}
		}
		if len(ids) > 0 {
			variants, _, _, _, e := s.m.PurchaseDataTx(ctx, tx, pid, ids, productmodel.PurchaseReads{})
			if e != nil {
				return e
			}
			found := map[string]bool{}
			for _, v := range variants {
				if v.ProductID == item.ItemProductID {
					found[v.ID] = true
				}
			}
			for _, id := range ids {
				if !found[id] {
					return productenums.Err(productenums.ErrBundleItemBad)
				}
			}
		}
		if req.DefaultVariantID != "" && len(req.AllowedVariantIDs) > 0 {
			allowed := false
			for _, id := range req.AllowedVariantIDs {
				allowed = allowed || id == req.DefaultVariantID
			}
			if !allowed {
				return productenums.Err(productenums.ErrBundleItemBad)
			}
		}
		item.MinQty, item.MaxQty, item.DefaultQty, item.Optional = req.MinimumQuantity, maximum, req.DefaultQuantity, req.MinimumQuantity == 0
		item.ExtraPriceCents = extra
		item.AllowedVariantIDs = encodeStringArray(req.AllowedVariantIDs)
		item.DefaultVariantID = nil
		if req.DefaultVariantID != "" {
			v := req.DefaultVariantID
			item.DefaultVariantID = &v
		}
		item.UpdatedAt = time.Now().UTC()
		if e = s.m.UpdateBundleItemRuleTx(ctx, tx, item); e != nil {
			return e
		}
		return s.enqueueProductInvalidationTx(ctx, tx, pid, parent.ID)
	})
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
