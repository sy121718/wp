package productservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	inventorycontract "go_wp/internal/module/inventory/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/money"
	"gorm.io/gorm"
)

type purchaseTier struct {
	MinimumQuantity int   `json:"minimumQuantity"`
	Price           int64 `json:"price"`
	PercentOff      int   `json:"percentOff"`
}

type purchaseBundleConfig struct {
	Pricing         string `json:"pricing"`
	DiscountPercent int    `json:"discount_pct"`
	Minimum         int    `json:"min_total_qty"`
	Maximum         int    `json:"max_total_qty"`
}

func (s *Service) purchaseReads(project, site string) productmodel.PurchaseReads {
	if s.features == nil {
		return productmodel.PurchaseReads{}
	}
	f := s.features.Features(project, site)
	return productmodel.PurchaseReads{Pricing: f.Has(projectcontract.FeaturePricing), Bundles: f.Has(projectcontract.FeatureBundle)}
}
func (s *Service) SavePurchaseRule(ctx context.Context, req *productdto.PurchaseRuleSaveReq) error {
	if req == nil || uuid.Validate(req.ProductID) != nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	if !s.purchaseReads(pid, "").Pricing {
		return productenums.Err(productenums.ErrNotFound)
	}
	if req.VariantID != "" && uuid.Validate(req.VariantID) != nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	var raw json.RawMessage
	if !req.Delete {
		if req.MinimumQuantity < 1 || req.MinimumQuantity > 100000 || (req.Kind != "fixed" && req.Kind != "percent") {
			return productenums.Err(productenums.ErrInvalidParam)
		}
		input := req.Tiers
		if len(req.TierQuantities) > 0 {
			if len(input) > 0 || len(req.TierQuantities) != len(req.TierPrices) || len(req.TierQuantities) != len(req.TierPercents) {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			for i, q := range req.TierQuantities {
				if strings.TrimSpace(q) == "" && strings.TrimSpace(req.TierPrices[i]) == "" && strings.TrimSpace(req.TierPercents[i]) == "" {
					continue
				}
				n, e := strconv.Atoi(strings.TrimSpace(q))
				if e != nil {
					return productenums.Err(productenums.ErrInvalidParam)
				}
				pct := 0
				if strings.TrimSpace(req.TierPercents[i]) != "" {
					pct, e = strconv.Atoi(strings.TrimSpace(req.TierPercents[i]))
					if e != nil {
						return productenums.Err(productenums.ErrInvalidParam)
					}
				}
				input = append(input, productdto.PurchaseTierReq{MinimumQuantity: n, Price: req.TierPrices[i], PercentOff: pct})
			}
		}
		if len(input) > 50 {
			return productenums.Err(productenums.ErrInvalidParam)
		}
		tiers := make([]purchaseTier, 0, len(input))
		seen := map[int]bool{}
		for _, t := range input {
			if t.MinimumQuantity < req.MinimumQuantity || t.MinimumQuantity > 100000 || seen[t.MinimumQuantity] {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			seen[t.MinimumQuantity] = true
			price := int64(0)
			if req.Kind == "fixed" {
				var ok bool
				price, ok = money.ParseYuanToCents(t.Price)
				if !ok {
					return productenums.Err(productenums.ErrInvalidParam)
				}
			} else if t.PercentOff < 0 || t.PercentOff > 100 {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			tiers = append(tiers, purchaseTier{MinimumQuantity: t.MinimumQuantity, Price: price, PercentOff: t.PercentOff})
		}
		sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinimumQuantity < tiers[j].MinimumQuantity })
		raw, err = json.Marshal(tiers)
		if err != nil {
			return err
		}
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if e := s.productWriteScopeTx(ctx, tx, pid); e != nil {
			return e
		}
		p, e := s.m.GetForUpdateTx(ctx, tx, req.ProductID, pid)
		if e != nil {
			return mapNotFound(e)
		}
		if req.VariantID != "" {
			vs, e := s.m.ListVariantsForUpdateTx(ctx, tx, p.ID)
			if e != nil {
				return e
			}
			found := false
			for _, v := range vs {
				found = found || v.ID == req.VariantID
			}
			if !found {
				return productenums.Err(productenums.ErrNotFound)
			}
		}
		rows, e := s.m.PurchaseRulesTx(ctx, tx, pid, p.ID)
		if e != nil {
			return e
		}
		now := time.Now().UTC()
		row := &productmodel.PurchaseRuleEntity{ID: uuid.NewString(), ProjectID: pid, ProductID: p.ID, CreateTime: now}
		for _, r := range rows {
			if ptrStr(r.VariantID) == req.VariantID {
				row = r
				break
			}
		}
		if req.Delete {
			if e = s.m.DeletePurchaseRuleTx(ctx, tx, pid, row.ID); e != nil {
				return e
			}
		} else {
			if req.VariantID != "" {
				v := req.VariantID
				row.VariantID = &v
			}
			row.MinimumQuantity = req.MinimumQuantity
			row.Kind = req.Kind
			row.Tiers = raw
			row.UpdateTime = now
			if e = s.m.SavePurchaseRuleTx(ctx, tx, row); e != nil {
				return e
			}
		}
		return s.enqueueProductInvalidationTx(ctx, tx, pid, p.ID)
	})
}

func (s *Service) QuotePurchaseLines(ctx context.Context, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (out *productcontract.PurchaseQuote, err error) {
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if e := rls.ScopeTx(tx, scope.ProjectID); e != nil {
			return e
		}
		out, err = s.QuotePurchaseLinesTx(database.WithTxCtx(ctx, tx, scope.ProjectID), tx, scope, lines)
		return err
	})
	return
}

func (s *Service) QuotePurchaseLinesTx(ctx context.Context, tx *gorm.DB, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	if scope.CompareIndividually && (!scope.PublishedOnly || !scope.AllowUnavailable || scope.SiteID == "") {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if tx == nil || uuid.Validate(scope.ProjectID) != nil || len(lines) > 10000 {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if err := rls.ScopeTx(tx, scope.ProjectID); err != nil {
		return nil, err
	}
	reads := s.purchaseReads(scope.ProjectID, scope.SiteID)
	ids := []string{}
	for _, l := range lines {
		if len(l.Selections) > 0 && !reads.Bundles {
			return nil, productenums.Err(productenums.ErrBundleItemBad)
		}
		if uuid.Validate(l.VariantID) != nil || l.Quantity < 1 || l.Quantity > 100000 || len(l.Selections) > 50 {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		ids = append(ids, l.VariantID)
		for _, c := range l.Selections {
			if uuid.Validate(c.ItemID) != nil || uuid.Validate(c.VariantID) != nil || c.Quantity < 1 || c.Quantity > 100000 {
				return nil, productenums.Err(productenums.ErrBundleQtyBad)
			}
			ids = append(ids, c.VariantID)
		}
	}
	vars, products, items, rules, err := s.m.PurchaseDataTx(ctx, tx, scope.ProjectID, ids, reads)
	if err != nil {
		return nil, err
	}
	attributes, err := s.attributeRespByProduct(database.WithTxCtx(ctx, tx, scope.ProjectID), scope.ProjectID, products)
	if err != nil {
		return nil, err
	}
	byVariant := map[string]*productmodel.PurchaseVariantRow{}
	byProduct := map[string]*productmodel.ProductEntity{}
	byItems := map[string][]*productmodel.BundleItemEntity{}
	byRule := map[string]*productmodel.PurchaseRuleEntity{}
	for _, v := range vars {
		byVariant[v.ID] = v
	}
	for _, p := range products {
		byProduct[p.ID] = p
	}
	for _, i := range items {
		byItems[i.BundleProductID] = append(byItems[i.BundleProductID], i)
	}
	for _, r := range rules {
		byRule[r.ProductID+":"+ptrStr(r.VariantID)] = r
	}
	brandIDs := []string{}
	categoryIDs := []string{}
	for _, p := range products {
		categoryIDs = append(categoryIDs, decodeStrings(p.CategoryIDs)...)
		if p.BrandID != nil {
			brandIDs = append(brandIDs, *p.BrandID)
		}
	}
	brands, err := s.m.BrandNamesByIDs(database.WithTxCtx(ctx, tx, scope.ProjectID), scope.ProjectID, brandIDs)
	if err != nil {
		return nil, err
	}
	categories, err := s.m.CategoryNamesByIDs(database.WithTxCtx(ctx, tx, scope.ProjectID), scope.ProjectID, categoryIDs)
	if err != nil {
		return nil, err
	}
	var siteAllowed map[string]string
	if scope.SiteID != "" {
		parentIDs := []string{}
		for _, l := range lines {
			if v := byVariant[l.VariantID]; v != nil {
				parentIDs = append(parentIDs, v.ProductID)
			}
		}
		allowed, e := s.m.SitePublicProductPaths(ctx, scope.ProjectID, scope.SiteID, parentIDs)
		if e != nil {
			return nil, e
		}
		siteAllowed = allowed
	}
	out := &productcontract.PurchaseQuote{Lines: make([]*productcontract.PurchaseLineQuote, 0, len(lines))}
	allCodes := []string{}
	for _, l := range lines {
		quote, qerr := func() (*productcontract.PurchaseLineQuote, error) {
			v := byVariant[l.VariantID]
			if v == nil || !v.Enabled {
				return nil, productenums.Err(productenums.ErrNotFound)
			}
			p := byProduct[v.ProductID]
			if p == nil || (p.ProductType == "bundle" && !reads.Bundles) || (scope.PublishedOnly && p.Status != productenums.StatusPublished) || (siteAllowed != nil && siteAllowed[p.ID] == "") {
				return nil, productenums.Err(productenums.ErrNotFound)
			}
			base, ok := money.ParseYuanToCents(v.PriceText)
			if !ok {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			sn := &productcontract.VariantSnapshot{VariantID: v.ID, ProductID: p.ID, ProjectID: p.ProjectID, ProductName: p.Name, VariantLabel: variantOptionLabel(v.OptionValues, attributes[v.ProductID]), SKU: v.SKUCode, Price: base, Enabled: v.Enabled, Published: p.Status == productenums.StatusPublished, ProductType: p.ProductType, IsBundle: p.ProductType == "bundle", ImageURL: p.DefaultImage, CategorySnapshot: nil, BrandSnapshot: brands[ptrStr(p.BrandID)], SKULines: purchaseSKULines(v), OptionValues: optionValueMap(v.OptionValues)}
			names := []string{}
			catIDs := decodeStrings(p.CategoryIDs)
			for _, id := range catIDs {
				if name := categories[id]; name != "" {
					names = append(names, name)
				}
			}
			sn.CategorySnapshot, err = json.Marshal(names)
			if err != nil {
				return nil, err
			}
			fact := productdto.PurchaseSnapshotResp{Version: 1, BaseUnitPrice: base, MinimumQuantity: 1, CategoryIDs: catIDs}
			cfg := purchaseBundleConfig{Pricing: "fixed"}
			if reads.Bundles && len(p.BundleConfig) > 0 && json.Unmarshal(p.BundleConfig, &cfg) != nil {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			if cfg.Pricing == "" {
				cfg.Pricing = "fixed"
			}
			if len(byItems[p.ID]) > 0 {
				if p.ProductType != "bundle" {
					return nil, productenums.Err(productenums.ErrBundleItemBad)
				}
				if scope.CompareIndividually {
					// 清单只记录规格，不猜测搭配或以父商品价格冒充组合总价。
					sn.SKULines = nil
					return &productcontract.PurchaseLineQuote{State: "choose_options", Variant: sn, Snapshot: fact, Quantity: 1}, nil
				}
				selected, e := quoteBundleSelections(l, byItems[p.ID], byVariant, byProduct, byRule, attributes, cfg)
				if e != nil {
					return nil, e
				}
				fact.Selections = selected.facts
				fact.ExtraPrice = selected.extra
				fact.PricingMode = cfg.Pricing
				fact.DiscountPercent = cfg.DiscountPercent
				sn.SKULines = selected.skus
				if cfg.Pricing == "discount" {
					base = selected.base
				}
			} else if len(l.Selections) > 0 {
				return nil, productenums.Err(productenums.ErrBundleItemBad)
			}
			rule := purchaseRuleFor(byRule, p.ID, v.ID)
			if scope.CompareIndividually && rule != nil {
				l.Quantity = rule.MinimumQuantity
			}
			price, min, tier, e := purchaseTierPrice(base, l.Quantity, rule)
			if e != nil {
				return nil, e
			}
			fact.BaseUnitPrice = base
			fact.MinimumQuantity = min
			fact.TierMinimumQuantity = tier
			if rule != nil {
				fact.RuleID = rule.ID
			}
			if fact.ExtraPrice > math.MaxInt64-price {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			price += fact.ExtraPrice
			fact.UnitPrice = price
			if price > math.MaxInt64/int64(l.Quantity) {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			total := price * int64(l.Quantity)
			if !scope.CompareIndividually && total > math.MaxInt64-out.Subtotal {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			sn.Price = price
			quote := &productcontract.PurchaseLineQuote{State: "purchasable", PriceValid: true, CanChangeQuantity: true, LineID: l.LineID, Quantity: l.Quantity, UnitPrice: price, LineTotal: total, Variant: sn, Snapshot: fact}
			return quote, nil
		}()
		if qerr != nil {
			if !scope.AllowUnavailable || !purchaseInspectionError(qerr) {
				return nil, qerr
			}
			quote = unavailablePurchaseLine(l)
			v := byVariant[l.VariantID]
			if v != nil {
				p := byProduct[v.ProductID]
				if p != nil && v.Enabled && p.Status == productenums.StatusPublished && (siteAllowed == nil || siteAllowed[p.ID] != "") {
					r := purchaseRuleFor(byRule, p.ID, v.ID)
					if r != nil && l.Quantity < r.MinimumQuantity && facing.KeyOf(qerr) == productenums.ErrBundleQtyBad {
						quote.State, quote.CanChangeQuantity = "needs_adjustment", true
						quote.Snapshot.MinimumQuantity = r.MinimumQuantity
						quote.Variant = &productcontract.VariantSnapshot{VariantID: v.ID, ProductID: p.ID, ProductName: p.Name, VariantLabel: variantOptionLabel(v.OptionValues, attributes[v.ProductID]), SKU: v.SKUCode}
					}
				}
			}
		}
		if scope.CompareIndividually && quote.Variant != nil {
			quote.ActivePath = siteAllowed[quote.Variant.ProductID]
		}
		out.Lines = append(out.Lines, quote)
		if !scope.CompareIndividually {
			out.Subtotal += quote.LineTotal
		}
		for _, sku := range quote.Variant.SKULines {
			allCodes = append(allCodes, sku.SKUCode)
		}
	}
	var byCode map[string]*inventorycontract.SKUAvailability
	if s.invSvc != nil && len(allCodes) > 0 {
		active, e := s.invSvc.ActiveSKUCodes(ctx, scope.ProjectID, allCodes)
		if e != nil {
			return nil, e
		}
		for i, q := range out.Lines {
			for _, sku := range q.Variant.SKULines {
				if active[sku.SKUCode] || active[strings.ToUpper(sku.SKUCode)] {
					continue
				}
				if !scope.AllowUnavailable {
					return nil, productenums.Err(productenums.ErrPublishSKUOff)
				}
				if !scope.CompareIndividually {
					out.Subtotal -= q.LineTotal
				}
				out.Lines[i] = unavailablePurchaseLine(lines[i])
				break
			}
		}
		available, e := s.invSvc.AvailableBySKU(ctx, scope.ProjectID, allCodes)
		if e != nil {
			return nil, e
		}
		byCode = map[string]*inventorycontract.SKUAvailability{}
		for _, fact := range available {
			if fact != nil {
				byCode[strings.ToUpper(fact.SKUCode)] = fact
			}
		}
	}
	if err := applyPurchaseAvailability(scope, out.Lines, byVariant, byCode); err != nil {
		return nil, err
	}
	return out, nil
}

// 规格限售与仓库库存是独立约束。无仓库读口时仍需扣除同一规格的其它购买行。
func applyPurchaseAvailability(scope productcontract.PurchaseScope, lines []*productcontract.PurchaseLineQuote, byVariant map[string]*productmodel.PurchaseVariantRow, byCode map[string]*inventorycontract.SKUAvailability) error {
	demands := map[string]int64{}
	variantDemand := map[string]int{}
	for _, q := range lines {
		if q.PriceValid && !scope.CompareIndividually {
			variantDemand[q.Variant.VariantID] += q.Quantity
		}
		for _, sku := range q.Variant.SKULines {
			code := strings.ToUpper(sku.SKUCode)
			n := int64(sku.Qty) * int64(q.Quantity)
			if sku.Qty < 1 || n < 0 || n > math.MaxInt64-demands[code] {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			demands[code] += n
		}
	}
	for _, q := range lines {
		if !q.PriceValid {
			continue
		}
		needed := demands
		if scope.CompareIndividually {
			needed = map[string]int64{}
			for _, sku := range q.Variant.SKULines {
				needed[strings.ToUpper(sku.SKUCode)] += int64(sku.Qty) * int64(q.Quantity)
			}
		}
		q.Available, q.AvailabilityKnown = purchaseAvailable(q, needed, byCode)
		if v := byVariant[q.Variant.VariantID]; v != nil && v.StockLimit != nil {
			n := *v.StockLimit
			if !scope.CompareIndividually {
				n -= variantDemand[q.Variant.VariantID] - q.Quantity
			}
			n = max(0, n)
			if n == 0 {
				q.AvailabilityKnown = true
			}
			if q.Available == nil || *q.Available > n {
				q.Available = &n
			}
		}
		if scope.AllowUnavailable && q.Available != nil && q.Quantity > *q.Available {
			q.State = "needs_adjustment"
		}
	}
	return nil
}

func purchaseSKULines(v *productmodel.PurchaseVariantRow) []productcontract.SKUVariantLine {
	out := []productcontract.SKUVariantLine{}
	for _, l := range productmodel.DecodeSKULines(v.SKULines) {
		out = append(out, productcontract.SKUVariantLine{SKUCode: l.SKUCode, Qty: l.Qty})
	}
	return out
}
func purchaseRuleFor(rules map[string]*productmodel.PurchaseRuleEntity, productID, variantID string) *productmodel.PurchaseRuleEntity {
	if r := rules[productID+":"+variantID]; r != nil {
		return r
	}
	return rules[productID+":"]
}
func purchaseTierPrice(base int64, qty int, r *productmodel.PurchaseRuleEntity) (price int64, minimum, tier int, err error) {
	price, minimum = base, 1
	if base < 0 {
		err = productenums.Err(productenums.ErrInvalidParam)
		return
	}
	if r == nil {
		return
	}
	minimum = r.MinimumQuantity
	if minimum < 1 || minimum > 100000 || (r.Kind != "fixed" && r.Kind != "percent") || qty < minimum {
		err = productenums.Err(productenums.ErrBundleQtyBad)
		return
	}
	var tiers []purchaseTier
	if json.Unmarshal(r.Tiers, &tiers) != nil {
		err = productenums.Err(productenums.ErrInvalidParam)
		return
	}
	last := 0
	for _, t := range tiers {
		if t.MinimumQuantity < minimum || t.MinimumQuantity <= last || t.MinimumQuantity > 100000 || t.Price < 0 || t.PercentOff < 0 || t.PercentOff > 100 {
			err = productenums.Err(productenums.ErrInvalidParam)
			return
		}
		last = t.MinimumQuantity
		if qty < t.MinimumQuantity {
			continue
		}
		tier = t.MinimumQuantity
		switch r.Kind {
		case "fixed":
			price = t.Price
		case "percent":
			price = new(big.Int).Div(new(big.Int).Mul(big.NewInt(base), big.NewInt(int64(100-t.PercentOff))), big.NewInt(100)).Int64()
		default:
			err = productenums.Err(productenums.ErrInvalidParam)
			return
		}
	}
	return
}

type bundleQuote struct {
	facts       []productdto.PurchaseSelectionResp
	skus        []productcontract.SKUVariantLine
	base, extra int64
}

func quoteBundleSelections(line productcontract.PurchaseLineReq, items []*productmodel.BundleItemEntity, variants map[string]*productmodel.PurchaseVariantRow, products map[string]*productmodel.ProductEntity, rules map[string]*productmodel.PurchaseRuleEntity, attributes map[string][]*productdto.AttributeResp, cfg purchaseBundleConfig) (out bundleQuote, err error) {
	bad := func() error { return productenums.Err(productenums.ErrBundleQtyBad) }
	if cfg.Minimum < 0 || cfg.Maximum < 0 || (cfg.Maximum > 0 && cfg.Maximum < cfg.Minimum) || cfg.DiscountPercent < 0 || cfg.DiscountPercent > 100 || (cfg.Pricing != "fixed" && cfg.Pricing != "discount") {
		return out, bad()
	}
	selected := map[string][]productcontract.PurchaseSelectionReq{}
	seen := map[string]bool{}
	for _, c := range line.Selections {
		key := c.ItemID + ":" + c.VariantID
		if seen[key] {
			return out, bad()
		}
		seen[key] = true
		selected[c.ItemID] = append(selected[c.ItemID], c)
	}
	codes := map[string]int{}
	totalQty := 0
	var childTotal int64
	for _, item := range items {
		choices := selected[item.ID]
		delete(selected, item.ID)
		itemQty := 0
		for _, c := range choices {
			if c.Quantity < 1 || c.Quantity > 100000-itemQty {
				return out, bad()
			}
			itemQty += c.Quantity
		}
		if len(choices) == 0 && item.Optional {
			continue
		}
		if itemQty < item.MinQty || (item.MaxQty != nil && itemQty > *item.MaxQty) {
			return out, bad()
		}
		for _, c := range choices {
			v := variants[c.VariantID]
			p := products[item.ItemProductID]
			if v == nil || p == nil || v.ProductID != item.ItemProductID || !v.Enabled || p.Status != productenums.StatusPublished || p.ProductType == "bundle" {
				return out, productenums.Err(productenums.ErrBundleItemBad)
			}
			allow := decodeStringArray(item.AllowedVariantIDs)
			if len(allow) > 0 {
				allowed := false
				for _, id := range allow {
					allowed = allowed || id == v.ID
				}
				if !allowed {
					return out, productenums.Err(productenums.ErrBundleItemBad)
				}
			}
			base, ok := money.ParseYuanToCents(v.PriceText)
			if !ok {
				return out, productenums.Err(productenums.ErrInvalidParam)
			}
			if c.Quantity > 100000/line.Quantity {
				return out, bad()
			}
			price, _, _, e := purchaseTierPrice(base, c.Quantity*line.Quantity, purchaseRuleFor(rules, p.ID, v.ID))
			if e != nil {
				return out, e
			}
			if price > math.MaxInt64/int64(c.Quantity) {
				return out, bad()
			}
			amount := price * int64(c.Quantity)
			if amount > math.MaxInt64-childTotal {
				return out, bad()
			}
			childTotal += amount
			if item.ExtraPriceCents < 0 || item.ExtraPriceCents > math.MaxInt64/int64(c.Quantity) {
				return out, bad()
			}
			extra := item.ExtraPriceCents * int64(c.Quantity)
			if extra > math.MaxInt64-out.extra {
				return out, bad()
			}
			out.extra += extra
			out.facts = append(out.facts, productdto.PurchaseSelectionResp{ItemID: item.ID, ProductID: p.ID, VariantID: v.ID, ProductName: p.Name, VariantLabel: variantOptionLabel(v.OptionValues, attributes[v.ProductID]), SKU: v.SKUCode, Quantity: c.Quantity, UnitPrice: price, ExtraPrice: extra})
			skuLines := purchaseSKULines(v)
			if len(skuLines) == 0 {
				return out, productenums.Err(productenums.ErrPublishSKUMissing)
			}
			for _, sku := range skuLines {
				code := strings.ToUpper(strings.TrimSpace(sku.SKUCode))
				if code == "" || sku.Qty < 1 || sku.Qty > 100000/c.Quantity || codes[code] > 100000-sku.Qty*c.Quantity {
					return out, bad()
				}
				codes[code] += sku.Qty * c.Quantity
			}
		}
		if itemQty > 100000-totalQty {
			return out, bad()
		}
		totalQty += itemQty
	}
	if len(selected) > 0 || len(out.facts) == 0 || totalQty < cfg.Minimum || (cfg.Maximum > 0 && totalQty > cfg.Maximum) {
		return out, bad()
	}
	sort.Slice(out.facts, func(i, j int) bool {
		if out.facts[i].ItemID != out.facts[j].ItemID {
			return out.facts[i].ItemID < out.facts[j].ItemID
		}
		return out.facts[i].VariantID < out.facts[j].VariantID
	})
	keys := make([]string, 0, len(codes))
	for code := range codes {
		keys = append(keys, code)
	}
	sort.Strings(keys)
	for _, code := range keys {
		out.skus = append(out.skus, productcontract.SKUVariantLine{SKUCode: code, Qty: codes[code]})
	}
	out.base = new(big.Int).Div(new(big.Int).Mul(big.NewInt(childTotal), big.NewInt(int64(100-cfg.DiscountPercent))), big.NewInt(100)).Int64()
	return
}

func purchaseInspectionError(err error) bool {
	switch facing.KeyOf(err) {
	case productenums.ErrInvalidParam, productenums.ErrBundleQtyBad, productenums.ErrBundleItemBad, productenums.ErrNotFound, productenums.ErrPublishSKUOff, productenums.ErrPublishSKUMissing:
		return true
	}
	return false
}
func unavailablePurchaseLine(line productcontract.PurchaseLineReq) *productcontract.PurchaseLineQuote {
	return &productcontract.PurchaseLineQuote{LineID: line.LineID, Quantity: line.Quantity, State: "unavailable", Variant: &productcontract.VariantSnapshot{}, Snapshot: productcontract.PurchaseSnapshot{MinimumQuantity: 1}}
}

// purchaseAvailable 按整批需求扣除其它行；未知不能抹去已知有限上限，Known 另表明数量是否完整。
func purchaseAvailable(q *productcontract.PurchaseLineQuote, total map[string]int64, facts map[string]*inventorycontract.SKUAvailability) (*int, bool) {
	perUnit := map[string]int64{}
	for _, sku := range q.Variant.SKULines {
		perUnit[strings.ToUpper(sku.SKUCode)] += int64(sku.Qty)
	}
	known := len(perUnit) > 0
	maximum := int64(math.MaxInt)
	for code, unit := range perUnit {
		fact := facts[code]
		if fact == nil || !fact.Known {
			known = false
			continue
		}
		remaining := int64(fact.Available) - (total[code] - unit*int64(q.Quantity))
		n := int64(0)
		if remaining > 0 && unit > 0 {
			n = remaining / unit
		}
		if n == 0 {
			zero := 0
			return &zero, true
		}
		if n < maximum {
			maximum = n
		}
	}
	if maximum == int64(math.MaxInt) {
		return nil, false
	}
	n := int(maximum)
	return &n, known
}
