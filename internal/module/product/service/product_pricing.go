package productservice

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPricingAdjustments = 20
	maxPricingAdjustments     = 200

	maxPricingAdjustmentItems = 500

	maxPricingProducts = 500
)

type pricingTarget struct {
	product *productmodel.ProductEntity
	variant *productmodel.VariantEntity
}

type pricingRequest struct {
	rule       *pricingRule
	ruleParams json.RawMessage
	rounding   string
	scope      string
	targetID   string
	projectID  string
	filter     productmodel.PricingFilter
	filterJSON json.RawMessage
}

func (s *Service) PreviewPricing(ctx context.Context, req *productdto.PricingPreviewReq) (res *productdto.PricingPreviewResp, err error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	pr, err := normalizePricingRequest(&req.PricingRuleReq)
	if err != nil {
		return nil, err
	}
	pr.projectID, err = s.resolveProjectID(ctx, pr.projectID)
	if err != nil {
		return nil, err
	}
	targets, err := resolvePricingTargets(ctx, s.m, pr)
	if err != nil {
		return nil, err
	}
	lines, counts, err := s.computePricingLines(ctx, pr, targets)
	if err != nil {
		return nil, err
	}
	return &productdto.PricingPreviewResp{
		RuleType:       pr.rule.Type,
		RuleParams:     pr.ruleParams,
		RuleValues:     pricingRuleValues(pr.rule.Type, pr.ruleParams),
		Rounding:       pr.rounding,
		Scope:          pr.scope,
		ProjectID:      pr.projectID,
		TargetCount:    len(lines),
		ChangedCount:   counts.changed,
		UnchangedCount: counts.unchanged,
		SkippedCount:   counts.skipped,
		Lines:          lines,
	}, nil
}

func (s *Service) ApplyPricing(ctx context.Context, req *productdto.PricingApplyReq) (res *productdto.PricingApplyResp, err error) {
	var plan *pricingPlan
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		plan, err = s.computePricingPlan(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := s.writePricingPlansTx(ctx, tx, []*pricingPlan{plan}); err != nil {
			return err
		}
		plan.res.RecalculatedTags, err = s.recalcAutoTagsTx(ctx, tx, plan.projectID)
		return err
	}); err != nil {
		return nil, err
	}
	return plan.res, nil
}

type pricingPlan struct {
	projectID    string
	updated      []*productmodel.VariantEntity
	changeInputs []*masterdatacontract.ChangeInput
	adj          *productmodel.PriceAdjustmentEntity
	items        []*productmodel.PriceAdjustmentItemEntity
	res          *productdto.PricingApplyResp
}

func isPricingNothingChanged(err error) bool {
	fact, ok := facing.FactOf(err)
	return ok && fact.Business && fact.Key == productenums.ErrPricingNothingChanged
}

func (s *Service) computePricingPlan(ctx context.Context, tx *gorm.DB, req *productdto.PricingApplyReq) (*pricingPlan, error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	pr, err := normalizePricingRequest(&req.PricingRuleReq)
	if err != nil {
		return nil, err
	}
	targets, err := s.resolvePricingTargetsTx(ctx, tx, pr)
	if err != nil {
		return nil, err
	}
	lines, counts, err := s.computePricingLines(ctx, pr, targets)
	if err != nil {
		return nil, err
	}
	blocked := make([]facing.BlockedItem, 0)
	for _, line := range lines {
		if line.Status != productenums.PricingLineSkipped {
			continue
		}
		reason := productenums.ErrPricingCostMissing
		if line.Reason == productenums.PricingSkipOutOfRange {
			reason = productenums.ErrPricingOutOfRange
		}
		blocked = append(blocked, bulkBlocked(line.VariantID, line.ProductName+" / "+line.SKUCode, reason))
	}
	if len(blocked) > 0 {
		return nil, bulkRejected(blocked)
	}
	if counts.changed == 0 {
		return nil, productenums.Err(productenums.ErrPricingNothingChanged)
	}

	now := time.Now().UTC()
	byVariant := make(map[string]*pricingTarget, len(targets))
	for _, t := range targets {
		byVariant[t.variant.ID] = t
	}
	updated := make([]*productmodel.VariantEntity, 0, counts.changed)
	changeInputs := make([]*masterdatacontract.ChangeInput, 0, counts.changed)
	items := make([]*productmodel.PriceAdjustmentItemEntity, 0, counts.changed)
	changedLines := make([]*productdto.PricingLineResp, 0, counts.changed)
	for _, line := range lines {
		if line.Status != productenums.PricingLineChanged {
			continue
		}
		t := byVariant[line.VariantID]
		if t == nil {
			continue
		}
		t.variant.Price = line.NewPrice
		t.variant.UpdatedAt = now
		updated = append(updated, t.variant)
		changedLines = append(changedLines, line)

		beforeVariant := *t.variant
		beforeVariant.Price = line.OldPrice
		changeInputs = append(changeInputs, variantChangeInput(pr.projectID, t.variant,
			masterdataenums.ActionUpdate, masterdataenums.OriginPricing, req.OperatorID,
			variantChangeSnapshot(&beforeVariant, nil), variantChangeSnapshot(t.variant, nil)))
		items = append(items, &productmodel.PriceAdjustmentItemEntity{
			ID: uuid.NewString(), ProductID: line.ProductID, VariantID: line.VariantID,
			SKUCode: line.SKUCode, OldPrice: line.OldPrice, NewPrice: line.NewPrice,
			CreatedAt: now,
		})
	}
	adj := &productmodel.PriceAdjustmentEntity{
		ID: uuid.NewString(), ProjectID: pr.projectID,
		RuleType: pr.rule.Type, RuleParams: pr.ruleParams,
		Rounding: pr.rounding, Scope: pr.scope, Filter: pr.filterJSON,
		VariantCount: len(lines), ChangedCount: counts.changed,
		Note: strings.TrimSpace(req.Note), OperatorID: strings.TrimSpace(req.OperatorID),
		CreatedAt: now,
	}
	if pr.targetID != "" {
		targetID := pr.targetID
		adj.TargetID = &targetID
	}
	for _, it := range items {
		it.AdjustmentID = adj.ID
	}
	return &pricingPlan{
		projectID:    pr.projectID,
		updated:      updated,
		changeInputs: changeInputs,
		adj:          adj,
		items:        items,
		res: &productdto.PricingApplyResp{
			AdjustmentID: adj.ID,
			RuleType:     pr.rule.Type,
			RuleParams:   pr.ruleParams,
			RuleValues:   pricingRuleValues(pr.rule.Type, pr.ruleParams),
			Rounding:     pr.rounding,
			Scope:        pr.scope,
			ProjectID:    pr.projectID,
			TargetCount:  len(lines),
			ChangedCount: counts.changed,
			Lines:        changedLines,
		},
	}, nil
}

func (s *Service) writePricingPlansTx(ctx context.Context, tx *gorm.DB, plans []*pricingPlan) error {
	if len(plans) == 0 {
		return nil
	}
	projectID := plans[0].projectID

	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	targets := make([]invalidationTarget, 0, len(plans))
	changes := make([]*masterdatacontract.ChangeInput, 0, len(plans))
	for _, plan := range plans {
		if uerr := s.m.SaveVariantsTx(tx, plan.updated, nil); uerr != nil {
			return uerr
		}
		if cerr := s.m.CreateAdjustmentWithItemsTx(tx, plan.adj, plan.items); cerr != nil {
			return cerr
		}

		for _, uv := range plan.updated {
			targets = append(targets, productInvalidationTarget(uv.ProductID))
		}
		changes = append(changes, plan.changeInputs...)
	}
	if xerr := s.enqueueInvalidationTx(ctx, tx, projectID, targets...); xerr != nil {
		return xerr
	}

	return s.recordChangesTx(ctx, tx, changes...)
}

func (s *Service) ListPricingRuleTypes(ctx context.Context) (list []*productdto.PricingRuleTypeResp) {
	return pricingRuleTypeOptions()
}

func (s *Service) ListPricingRoundingOptions(ctx context.Context) (list []*productdto.PricingRoundingOptionResp) {
	return pricingRoundingOptions()
}

func (s *Service) ListPriceAdjustments(ctx context.Context, req *productdto.ListPriceAdjustmentReq) (list []*productdto.PriceAdjustmentResp, err error) {
	var projectID string
	limit := defaultPricingAdjustments
	if req != nil {
		projectID = strings.TrimSpace(req.ProjectID)
		if req.Limit > 0 {
			limit = req.Limit
		}
	}
	if limit > maxPricingAdjustments {
		limit = maxPricingAdjustments
	}

	if projectID, err = s.resolveProjectID(ctx, projectID); err != nil {
		return nil, err
	}
	rows, err := s.m.ListAdjustments(ctx, projectID, limit)
	if err != nil {
		return nil, err
	}
	list = make([]*productdto.PriceAdjustmentResp, 0, len(rows))
	for _, row := range rows {
		list = append(list, toAdjustmentResp(row, nil))
	}
	if req != nil && req.IncludeItems {
		ids := make([]string, 0, len(list))
		for _, a := range list {
			ids = append(ids, a.ID)
		}
		grouped, err := s.pricingHistoryItems(ctx, projectID, ids)
		if err != nil {
			return nil, err
		}
		for _, a := range list {
			a.Items = grouped[a.ID]
		}
	}
	return list, nil
}

func (s *Service) GetPriceAdjustment(ctx context.Context, req *productdto.GetPriceAdjustmentReq) (res *productdto.PriceAdjustmentResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	row, err := s.m.GetAdjustment(ctx, req.ID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, productenums.Err(productenums.ErrPricingAdjustmentNotFound)
		}
		return nil, err
	}
	details, err := s.m.ListAdjustmentItems(ctx, row.ID, projectID, maxPricingAdjustmentItems)
	if err != nil {
		return nil, err
	}
	names, err := s.adjustmentProductNames(ctx, projectID, details)
	if err != nil {
		return nil, err
	}
	return toAdjustmentResp(row, adjustmentItemResps(details, names)), nil
}

func (s *Service) adjustmentProductNames(ctx context.Context, projectID string, details []*productmodel.PriceAdjustmentItemEntity) (names map[string]string, err error) {
	names = map[string]string{}
	ids := make([]string, 0, len(details))
	seen := map[string]bool{}
	for _, d := range details {
		if d == nil || seen[d.ProductID] {
			continue
		}
		seen[d.ProductID] = true
		ids = append(ids, d.ProductID)
	}
	if len(ids) == 0 {
		return names, nil
	}
	rows, lerr := s.m.ListNameFactsByIDs(ctx, ids, projectID)
	if lerr != nil {
		return nil, lerr
	}
	for _, p := range rows {
		if p != nil {
			names[p.ID] = p.Name
		}
	}
	return names, nil
}

func toAdjustmentResp(e *productmodel.PriceAdjustmentEntity, items []*productdto.PriceAdjustmentItemResp) *productdto.PriceAdjustmentResp {
	resp := &productdto.PriceAdjustmentResp{
		ID: e.ID, ProjectID: e.ProjectID,
		RuleType: e.RuleType, RuleParams: json.Or(e.RuleParams, "{}"),
		RuleValues:   pricingRuleValues(e.RuleType, e.RuleParams),
		Rounding:     e.Rounding,
		Scope:        e.Scope,
		Filter:       json.Or(e.Filter, "{}"),
		FilterParts:  pricingFilterParts(e.Filter),
		VariantCount: e.VariantCount,
		ChangedCount: e.ChangedCount,
		Note:         e.Note,
		OperatorID:   e.OperatorID,
		CreatedAt:    utils.NewJSONTime(e.CreatedAt),
	}
	if e.TargetID != nil {
		resp.TargetID = *e.TargetID
	}
	if items != nil {
		resp.Items = items
	}
	return resp
}

func adjustmentItemResps(rows []*productmodel.PriceAdjustmentItemEntity, names map[string]string) []*productdto.PriceAdjustmentItemResp {
	out := make([]*productdto.PriceAdjustmentItemResp, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out = append(out, &productdto.PriceAdjustmentItemResp{
			ID: r.ID, ProductID: r.ProductID, ProductName: names[r.ProductID],
			VariantID: r.VariantID, SKUCode: r.SKUCode,
			// 差额按「分」相减再折回元：88.9 - 100 直接相减会得到 -11.099999999999994。
			OldPrice: r.OldPrice, NewPrice: r.NewPrice,
			Diff:      float64(pricingCentsOf(r.NewPrice)-pricingCentsOf(r.OldPrice)) / 100,
			CreatedAt: utils.NewJSONTime(r.CreatedAt),
		})
	}
	return out
}

// 网页和批量操作按规则提交一个数值。转换后与结构化参数走同一套校验。
func pricingParamsOf(req *productdto.PricingRuleReq) json.RawMessage {
	var key, input string
	switch strings.TrimSpace(req.RuleType) {
	case productenums.PricingRuleCostMultiple:
		key, input = "multiplier", req.Multiplier
	case productenums.PricingRuleCostMarkup, productenums.PricingRuleFixedPrice:
		key, input = "amount", req.Amount
	case productenums.PricingRuleTargetMargin:
		key, input = "margin", req.Margin
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(input), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return json.RawMessage("{}")
	}
	return json.RawMessage(fmt.Sprintf("{%q:%s}", key, strconv.FormatFloat(value, 'g', -1, 64)))
}

func normalizePricingRequest(req *productdto.PricingRuleReq) (pr *pricingRequest, err error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	rule := lookupPricingRule(req.RuleType)
	if rule == nil {
		return nil, pricingRuleTypeErr(req.RuleType)
	}
	raw := req.RuleParams
	if raw == nil && (req.Multiplier != "" || req.Amount != "" || req.Margin != "") {
		raw = pricingParamsOf(req)
	}
	params, err := rule.Normalize(raw)
	if err != nil {
		return nil, err
	}
	rounding, err := normalizePricingRounding(req.Rounding)
	if err != nil {
		return nil, err
	}
	scope, err := normalizePricingScope(req.Scope)
	if err != nil {
		return nil, err
	}
	pr = &pricingRequest{
		rule: rule, ruleParams: params, rounding: rounding, scope: scope,
		targetID:  strings.TrimSpace(req.TargetID),
		projectID: strings.TrimSpace(req.ProjectID),
		filter: productmodel.PricingFilter{
			Status:     strings.TrimSpace(req.Status),
			Keyword:    strings.TrimSpace(req.Keyword),
			CategoryID: strings.TrimSpace(req.CategoryID),
			BrandID:    strings.TrimSpace(req.BrandID),
			TagID:      strings.TrimSpace(req.TagID),
		},
	}
	switch scope {
	case productenums.PricingScopeSKU, productenums.PricingScopeProduct:
		if pr.targetID == "" {
			return nil, productenums.Err(productenums.ErrPricingTargetRequired)
		}
	case productenums.PricingScopeFilter:

		if pr.projectID == "" {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrInvalidParam),
				i18n.ErrorDetail(productenums.DetailPricingFilterProjectRequired))
		}
		pr.filter.ProjectID = pr.projectID

		if pr.filter.Status == "" && pr.filter.Keyword == "" && pr.filter.CategoryID == "" &&
			pr.filter.BrandID == "" && pr.filter.TagID == "" {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrPricingFilterEmpty),
				i18n.ErrorDetail(productenums.DetailPricingFilterConditionRequired))
		}
	}
	pr.filterJSON = pricingFilterJSON(pr.filter)
	return pr, nil
}

func pricingFilterJSON(f productmodel.PricingFilter) json.RawMessage {
	m := map[string]string{}
	if f.Status != "" {
		m["status"] = f.Status
	}
	if f.Keyword != "" {
		m["keyword"] = f.Keyword
	}
	if f.CategoryID != "" {
		m["categoryId"] = f.CategoryID
	}
	if f.BrandID != "" {
		m["brandId"] = f.BrandID
	}
	if f.TagID != "" {
		m["tagId"] = f.TagID
	}
	b, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

func resolvePricingTargets(ctx context.Context, m *productmodel.Model, pr *pricingRequest) (targets []*pricingTarget, err error) {
	switch pr.scope {
	case productenums.PricingScopeSKU:
		v, gerr := m.GetVariantScoped(ctx, pr.targetID, pr.projectID)
		if gerr != nil {
			if errors.Is(gerr, gorm.ErrRecordNotFound) {
				return nil, productenums.Err(productenums.ErrPricingTargetNotFound)
			}
			return nil, gerr
		}

		p, perr := m.GetSummaryFacts(ctx, v.ProductID, pr.projectID)
		if perr != nil {
			if errors.Is(perr, gorm.ErrRecordNotFound) {
				return nil, productenums.Err(productenums.ErrPricingTargetNotFound)
			}
			return nil, perr
		}
		return []*pricingTarget{{product: p, variant: v}}, nil

	case productenums.PricingScopeProduct:
		p, perr := m.GetSummaryFacts(ctx, pr.targetID, pr.projectID)
		if perr != nil {
			if errors.Is(perr, gorm.ErrRecordNotFound) {
				return nil, productenums.Err(productenums.ErrPricingTargetNotFound)
			}
			return nil, perr
		}
		variants, verr := m.ListVariants(ctx, p.ID)
		if verr != nil {
			return nil, verr
		}
		if len(variants) == 0 {
			return nil, productenums.Err(productenums.ErrPricingTargetNotFound)
		}
		targets = make([]*pricingTarget, 0, len(variants))
		for _, v := range variants {
			targets = append(targets, &pricingTarget{product: p, variant: v})
		}
		return targets, nil

	default:
		products, lerr := m.ListProductsForPricing(ctx, pr.filter)
		if lerr != nil {
			return nil, lerr
		}
		if len(products) == 0 {
			return nil, productenums.Err(productenums.ErrPricingFilterEmpty)
		}
		if len(products) > maxPricingProducts {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrPricingTargetTooMany),
				i18n.ErrorDetail(productenums.DetailPricingTargetTooMany,
					"n", strconv.Itoa(len(products)), "max", strconv.Itoa(maxPricingProducts)))
		}
		ids := make([]string, 0, len(products))
		for _, p := range products {
			ids = append(ids, p.ID)
		}
		variants, verr := m.ListVariantsByProducts(ctx, ids)
		if verr != nil {
			return nil, verr
		}
		byProduct := make(map[string][]*productmodel.VariantEntity, len(products))
		for _, v := range variants {
			byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
		}
		targets = make([]*pricingTarget, 0, len(variants))
		for _, p := range products {
			for _, v := range byProduct[p.ID] {
				targets = append(targets, &pricingTarget{product: p, variant: v})
			}
		}
		if len(targets) == 0 {
			return nil, productenums.Err(productenums.ErrPricingFilterEmpty)
		}
		return targets, nil
	}
}

type pricingCounts struct {
	changed   int
	unchanged int
	skipped   int
}

func (s *Service) computePricingLines(ctx context.Context, pr *pricingRequest, targets []*pricingTarget) (lines []*productdto.PricingLineResp, counts pricingCounts, err error) {
	// 阶段 D：变体不再存成本；一次按 SKU 批量取当前主币种成本，供加价/折扣规则使用。
	costs := s.currentCostsBySKU(ctx, pr.projectID, targets)
	lines = make([]*productdto.PricingLineResp, 0, len(targets))
	for _, t := range targets {
		if t == nil || t.variant == nil || t.product == nil {
			continue
		}
		cost, hasCost := costs[t.variant.ID]
		var costPtr *float64
		if hasCost {
			costPtr = &cost
		}
		line := &productdto.PricingLineResp{
			ProductID: t.product.ID, ProductName: t.product.Name, ProductSlug: t.product.Slug,
			VariantID: t.variant.ID, SKUCode: t.variant.SKUCode,
			CostPrice: costPtr,
			OldPrice:  t.variant.Price,
			NewPrice:  t.variant.Price,
		}
		if pr.rule.RequiresCost && !hasCost {
			setPricingLineStatus(line, productenums.PricingLineSkipped, productenums.PricingSkipCostMissing)
			counts.skipped++
			lines = append(lines, line)
			continue
		}
		raw, cerr := pr.rule.Compute(cost, pr.ruleParams)
		if cerr != nil {
			return nil, counts, cerr
		}
		rounded, rerr := applyPricingRounding(raw, pr.rounding)
		if rerr != nil {
			return nil, counts, rerr
		}
		if rounded < 0 || rounded > pricingAmountMax {
			setPricingLineStatus(line, productenums.PricingLineSkipped, productenums.PricingSkipOutOfRange)
			counts.skipped++
			lines = append(lines, line)
			continue
		}
		line.NewPrice = rounded
		line.Diff = float64(pricingCentsOf(rounded)-pricingCentsOf(t.variant.Price)) / 100

		if pricingCentsOf(t.variant.Price) == pricingCentsOf(rounded) {
			setPricingLineStatus(line, productenums.PricingLineUnchanged, "")
			counts.unchanged++
		} else {
			setPricingLineStatus(line, productenums.PricingLineChanged, "")
			counts.changed++
		}
		lines = append(lines, line)
	}
	return lines, counts, nil
}

func setPricingLineStatus(line *productdto.PricingLineResp, status, reason string) {
	line.Status = status
	line.Reason = reason
}

// ProductPriceAdjustments 给出某个商品的调价历史（详情页 Tab 用）。
func (s *Service) ProductPriceAdjustments(ctx context.Context, projectID, productID string, limit int) ([]*productdto.ProductPriceAdjustmentRowResp, error) {
	rows, err := s.m.ListProductAdjustmentItems(ctx, projectID, productID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*productdto.ProductPriceAdjustmentRowResp, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out = append(out, &productdto.ProductPriceAdjustmentRowResp{
			AdjustmentID: r.AdjustmentID,
			RuleType:     r.RuleType,
			Note:         r.Note,
			OperatorID:   r.OperatorID,
			CreatedAt:    utils.NewJSONTime(r.CreatedAt),
			SKUCode:      r.SKUCode,
			OldPrice:     r.OldPrice,
			NewPrice:     r.NewPrice,
			Diff:         float64(pricingCentsOf(r.NewPrice)-pricingCentsOf(r.OldPrice)) / 100,
		})
	}
	return out, nil
}

func pricingCentsOf(amount float64) int64 { return pricingCentsRound(amount) }

func pricingCentsRound(amount float64) int64 {
	if amount >= 0 {
		return int64(amount*100 + 0.5)
	}
	return int64(amount*100 - 0.5)
}

const (
	pricingMultiplierMin = 0.01
	pricingMultiplierMax = 100

	pricingMarkupMax = 1e9

	pricingMarginMin = 0.0001
	pricingMarginMax = 0.95

	pricingAmountMax = productdto.PriceMax
)

type pricingRule struct {
	Type string

	RequiresCost bool

	Normalize func(params json.RawMessage) (json.RawMessage, error)

	Compute func(cost float64, params json.RawMessage) (float64, error)
}

var pricingRules = []*pricingRule{
	{
		Type:         productenums.PricingRuleCostMultiple,
		RequiresCost: true,
		Normalize: func(params json.RawMessage) (json.RawMessage, error) {
			return normalizeSinglePricingParam(params, "multiplier", pricingMultiplierMin, pricingMultiplierMax)
		},
		Compute: func(cost float64, params json.RawMessage) (float64, error) {
			v, ok := pricingParamFloat(params, "multiplier")
			if !ok {
				return 0, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamMissingOrNaN, "field", "multiplier"))
			}
			return cost * v, nil
		},
	},
	{
		Type:         productenums.PricingRuleCostMarkup,
		RequiresCost: true,
		Normalize: func(params json.RawMessage) (json.RawMessage, error) {
			return normalizeSinglePricingParam(params, "amount", 0, pricingMarkupMax)
		},
		Compute: func(cost float64, params json.RawMessage) (float64, error) {
			v, ok := pricingParamFloat(params, "amount")
			if !ok {
				return 0, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamMissingOrNaN, "field", "amount"))
			}
			return cost + v, nil
		},
	},
	{
		Type:         productenums.PricingRuleTargetMargin,
		RequiresCost: true,
		Normalize: func(params json.RawMessage) (json.RawMessage, error) {
			return normalizeSinglePricingParam(params, "margin", pricingMarginMin, pricingMarginMax)
		},
		Compute: func(cost float64, params json.RawMessage) (float64, error) {
			v, ok := pricingParamFloat(params, "margin")
			if !ok {
				return 0, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamMissingOrNaN, "field", "margin"))
			}
			if v <= 0 || v > pricingMarginMax {
				return 0, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamRangePlain,
					"field", "margin", "min", formatPricingNumber(pricingMarginMin), "max", formatPricingNumber(pricingMarginMax)))
			}
			return cost / (1 - v), nil
		},
	},
	{
		Type:         productenums.PricingRuleFixedPrice,
		RequiresCost: false,
		Normalize: func(params json.RawMessage) (json.RawMessage, error) {
			return normalizeSinglePricingParam(params, "amount", 0, pricingAmountMax)
		},
		Compute: func(_ float64, params json.RawMessage) (float64, error) {
			v, ok := pricingParamFloat(params, "amount")
			if !ok {
				return 0, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamMissingOrNaN, "field", "amount"))
			}
			return v, nil
		},
	},
}

func lookupPricingRule(ruleType string) *pricingRule {
	ruleType = strings.TrimSpace(ruleType)
	for _, r := range pricingRules {
		if r.Type == ruleType {
			return r
		}
	}
	return nil
}

func pricingRuleValues(ruleType string, params json.RawMessage) productdto.RuleValuesResp {
	var out productdto.RuleValuesResp
	r := lookupPricingRule(ruleType)
	if r == nil {
		return out
	}
	key := map[string]string{
		productenums.PricingRuleCostMultiple: "multiplier",
		productenums.PricingRuleCostMarkup:   "amount",
		productenums.PricingRuleTargetMargin: "margin",
		productenums.PricingRuleFixedPrice:   "amount",
	}[r.Type]
	if key == "" {
		return out
	}
	if v, ok := pricingParamFloat(params, key); ok {
		out.Value, out.HasValue = v, true
	}
	return out
}

func pricingFilterParts(raw json.RawMessage) []productdto.PricingFilterPartResp {
	m, err := decodeRuleParams(raw)
	if err != nil || len(m) == 0 {
		return nil
	}
	keys := []string{"status", "keyword", "categoryId", "brandId", "tagId"}
	out := make([]productdto.PricingFilterPartResp, 0, len(keys))
	for _, k := range keys {
		rawValue, ok := m[k]
		if !ok {
			continue
		}
		var value string
		if jerr := json.Unmarshal(rawValue, &value); jerr != nil {
			value = strings.TrimSpace(string(rawValue))
		}
		if value == "" {
			continue
		}
		out = append(out, productdto.PricingFilterPartResp{Key: k, Value: value})
	}
	return out
}

func normalizeSinglePricingParam(params json.RawMessage, key string, min, max float64) (out json.RawMessage, err error) {
	m, derr := decodeRuleParams(params)
	if derr != nil {
		return nil, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamsNotObject))
	}
	if err = rejectUnknownPricingKeys(m, key); err != nil {
		return nil, err
	}
	raw, ok := m[key]
	if !ok {
		return nil, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamRequired, "field", key))
	}
	v, ferr := ruleFloat(raw, key)
	if ferr != nil {
		return nil, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamNotNumber, "field", key))
	}
	if v < min || v > max {
		return nil, pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingParamRange,
			"field", key, "min", formatPricingNumber(min),
			"max", formatPricingNumber(max), "value", formatPricingNumber(v)))
	}
	return json.RawMessage(fmt.Sprintf("{%q:%s}", key, formatPricingNumber(v))), nil
}

func rejectUnknownPricingKeys(m map[string]json.RawMessage, allowed ...string) (err error) {
	allow := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		allow[k] = true
	}
	unknown := make([]string, 0, len(m))
	for k := range m {
		if !allow[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return pricingParamsErr(i18n.ErrorDetail(productenums.DetailPricingUnknownKeys,
		"keys", strings.Join(unknown, ", ")))
}

func pricingParamFloat(params json.RawMessage, key string) (v float64, ok bool) {
	m, err := decodeRuleParams(params)
	if err != nil {
		return 0, false
	}
	raw, exists := m[key]
	if !exists {
		return 0, false
	}
	v, ferr := ruleFloat(raw, key)
	if ferr != nil {
		return 0, false
	}
	return v, true
}

type pricingRounding struct {
	Value string
	Name  string

	Apply func(amount float64) int64
}

var pricingRoundings = []*pricingRounding{
	{
		Value: productenums.PricingRoundingNone,
		Apply: func(amount float64) int64 { return int64(math.Round(amount * 100)) },
	},
	{
		Value: productenums.PricingRoundingInteger,

		Apply: func(amount float64) int64 { return ceilToStep(pricingCeilCents(amount), 100) },
	},
	{
		Value: productenums.PricingRoundingEnd9,

		Apply: func(amount float64) int64 { return ceilToCentsRemainder(pricingCeilCents(amount), 90) },
	},
	{
		Value: productenums.PricingRoundingEnd99,

		Apply: func(amount float64) int64 { return ceilToCentsRemainder(pricingCeilCents(amount), 99) },
	},
}

func lookupPricingRounding(rounding string) *pricingRounding {
	rounding = strings.TrimSpace(rounding)
	if rounding == "" {
		rounding = productenums.PricingRoundingNone
	}
	for _, r := range pricingRoundings {
		if r.Value == rounding {
			return r
		}
	}
	return nil
}

func normalizePricingRounding(rounding string) (out string, err error) {
	r := lookupPricingRounding(rounding)
	if r == nil {
		return "", pricingRoundingErr(rounding)
	}
	return r.Value, nil
}

func applyPricingRounding(amount float64, rounding string) (out float64, err error) {
	r := lookupPricingRounding(rounding)
	if r == nil {
		return 0, pricingRoundingErr(rounding)
	}
	return float64(r.Apply(amount)) / 100, nil
}

func pricingCeilCents(amount float64) int64 {
	return int64(math.Ceil(amount*100 - 1e-9))
}

func ceilToStep(cents, step int64) int64 {
	if step <= 1 {
		return cents
	}
	rem := cents % step
	if rem < 0 {
		rem += step
	}
	if rem == 0 {
		return cents
	}
	return cents + (step - rem)
}

func ceilToCentsRemainder(cents, remainder int64) int64 {
	rem := cents % 100
	if rem < 0 {
		rem += 100
	}
	if rem <= remainder {
		return cents + (remainder - rem)
	}
	return cents + (100 - rem) + remainder
}

func normalizePricingScope(scope string) (out string, err error) {
	switch strings.TrimSpace(scope) {
	case productenums.PricingScopeSKU:
		return productenums.PricingScopeSKU, nil
	case productenums.PricingScopeProduct:
		return productenums.PricingScopeProduct, nil
	case productenums.PricingScopeFilter:
		return productenums.PricingScopeFilter, nil
	}
	return "", productenums.Err(productenums.ErrPricingScopeInvalid)
}

func pricingRuleTypeOptions() (out []*productdto.PricingRuleTypeResp) {
	out = make([]*productdto.PricingRuleTypeResp, 0, len(pricingRules))
	for _, r := range pricingRules {
		out = append(out, &productdto.PricingRuleTypeResp{Type: r.Type, RequiresCost: r.RequiresCost})
	}
	return out
}

func pricingRoundingOptions() (out []*productdto.PricingRoundingOptionResp) {
	out = make([]*productdto.PricingRoundingOptionResp, 0, len(pricingRoundings))
	for _, r := range pricingRoundings {
		out = append(out, &productdto.PricingRoundingOptionResp{Value: r.Value})
	}
	return out
}

func formatPricingNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func pricingParamsErr(detail string) error {
	return fmt.Errorf("%w: %s", productenums.Err(productenums.ErrPricingRuleParamsInvalid), detail)
}

func pricingRuleTypeErr(ruleType string) error {
	if strings.TrimSpace(ruleType) == "" {
		return productenums.Err(productenums.ErrPricingRuleTypeInvalid)
	}
	return fmt.Errorf("%w: %s", productenums.Err(productenums.ErrPricingRuleTypeInvalid),
		i18n.ErrorDetail(productenums.DetailPricingUnknownRuleType, "type", ruleType))
}

func pricingRoundingErr(rounding string) error {
	if strings.TrimSpace(rounding) == "" {
		return productenums.Err(productenums.ErrPricingRoundingInvalid)
	}
	return fmt.Errorf("%w: %s", productenums.Err(productenums.ErrPricingRoundingInvalid),
		i18n.ErrorDetail(productenums.DetailPricingUnknownRounding, "value", rounding))
}

// variantCost 售出一件变体要扣减所有构成项。任一项无有效成本时，整件均视为缺成本。
func variantCost(lines []productdto.VariantSKULineResp, unit map[string]float64) (float64, bool) {
	var total float64
	for _, line := range lines {
		cost, ok := unit[strings.ToUpper(strings.TrimSpace(line.SKUCode))]
		if !ok || line.Qty < 1 || cost < 0 || math.IsNaN(cost) {
			return 0, false
		}
		total += cost * float64(line.Qty)
	}
	if len(lines) == 0 || math.IsInf(total, 0) {
		return 0, false
	}
	return total, true
}

func (s *Service) currentCostsBySKU(ctx context.Context, projectID string, targets []*pricingTarget) map[string]float64 {
	out := map[string]float64{}
	if s.invSvc == nil || len(targets) == 0 {
		return out
	}
	codes := make([]string, 0)
	seen := map[string]bool{}
	linesByVariant := make(map[string][]productdto.VariantSKULineResp, len(targets))
	for _, t := range targets {
		if t == nil || t.variant == nil {
			continue
		}
		lines := variantSKULines(t.variant)
		linesByVariant[t.variant.ID] = lines
		for _, l := range lines {
			if !seen[strings.ToUpper(l.SKUCode)] {
				seen[strings.ToUpper(l.SKUCode)] = true
				codes = append(codes, l.SKUCode)
			}
		}
	}
	if len(codes) == 0 {
		return out
	}
	unit, err := s.invSvc.CostBySKU(ctx, projectID, codes)
	if err != nil {
		return out
	}
	for vid, lines := range linesByVariant {
		if total, ok := variantCost(lines, unit); ok {
			out[vid] = total
		}
	}
	return out
}

func (s *Service) pricingHistoryItems(ctx context.Context, projectID string, adjustmentIDs []string) (map[string][]*productdto.PriceAdjustmentItemResp, error) {
	grouped := map[string][]*productdto.PriceAdjustmentItemResp{}
	if len(adjustmentIDs) == 0 {
		return grouped, nil
	}
	details, err := s.m.ListAdjustmentItemsByAdjustmentIDs(ctx, adjustmentIDs, projectID)
	if err != nil {
		return nil, err
	}

	perAdjustment := make(map[string][]*productmodel.PriceAdjustmentItemEntity, len(adjustmentIDs))
	kept := make([]*productmodel.PriceAdjustmentItemEntity, 0, len(details))
	for _, d := range details {
		if d == nil {
			continue
		}
		group := perAdjustment[d.AdjustmentID]
		if len(group) >= maxPricingAdjustmentItems {
			continue
		}
		perAdjustment[d.AdjustmentID] = append(group, d)
		kept = append(kept, d)
	}
	names, nerr := s.adjustmentProductNames(ctx, projectID, kept)
	if nerr != nil {
		return nil, nerr
	}
	for adjID, group := range perAdjustment {
		grouped[adjID] = adjustmentItemResps(group, names)
	}
	return grouped, nil
}

func (s *Service) resolvePricingTargetsTx(ctx context.Context, tx *gorm.DB, pr *pricingRequest) ([]*pricingTarget, error) {
	projectID, err := s.resolveProjectID(ctx, pr.projectID)
	if err != nil {
		return nil, err
	}
	pr.projectID = projectID
	if err := s.productWriteScopeTx(ctx, tx, projectID); err != nil {
		return nil, err
	}
	if err := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); err != nil {
		return nil, err
	}
	m := productmodel.NewModel(tx)
	targets, err := resolvePricingTargets(ctx, m, pr)
	if err != nil {
		return nil, err
	}
	productIDs := make([]string, 0, len(targets))
	names := make(map[string]string, len(targets))
	for _, target := range targets {
		if _, ok := names[target.product.ID]; !ok {
			productIDs = append(productIDs, target.product.ID)
		}
		names[target.product.ID] = target.product.Name
	}
	locked, err := m.LockProductsTx(ctx, tx, productIDs, projectID)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(locked))
	for _, id := range locked {
		present[id] = true
	}
	blocked := make([]facing.BlockedItem, 0)
	for _, id := range productIDs {
		if !present[id] {
			blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrPricingTargetNotFound))
		}
	}
	if len(blocked) > 0 {
		return nil, bulkRejected(blocked)
	}

	original := targets
	targets, err = resolvePricingTargets(ctx, m, pr)
	if err != nil {
		fact, ok := facing.FactOf(err)
		if ok && (fact.Key == productenums.ErrPricingTargetNotFound || fact.Key == productenums.ErrPricingFilterEmpty) {
			return nil, bulkRejected(pricingTargetChanges(original, nil))
		}
		return nil, err
	}
	if changed := pricingTargetChanges(original, targets); len(changed) > 0 {
		return nil, bulkRejected(changed)
	}
	variantIDs := make([]string, 0, len(targets))
	for _, target := range targets {
		variantIDs = append(variantIDs, target.variant.ID)
	}
	variants, err := m.LockPricingVariantsTx(ctx, tx, variantIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*productmodel.VariantEntity, len(variants))
	for _, variant := range variants {
		byID[variant.ID] = variant
	}
	for _, target := range targets {
		current := byID[target.variant.ID]
		if current == nil {
			blocked = append(blocked, bulkBlocked(target.variant.ID, target.product.Name+" / "+target.variant.SKUCode, productenums.ErrPricingTargetNotFound))
		} else {
			target.variant = current
		}
	}
	if len(blocked) > 0 {
		return nil, bulkRejected(blocked)
	}
	return targets, nil
}

func pricingTargetChanges(before, after []*pricingTarget) []facing.BlockedItem {
	oldIDs := make(map[string]bool, len(before))
	newIDs := make(map[string]bool, len(after))
	for _, target := range before {
		oldIDs[target.variant.ID] = true
	}
	for _, target := range after {
		newIDs[target.variant.ID] = true
	}
	var changed []facing.BlockedItem
	for _, target := range before {
		if !newIDs[target.variant.ID] {
			changed = append(changed, bulkBlocked(target.variant.ID, target.product.Name+" / "+target.variant.SKUCode, productenums.ErrPricingTargetChanged))
		}
	}
	for _, target := range after {
		if !oldIDs[target.variant.ID] {
			changed = append(changed, bulkBlocked(target.variant.ID, target.product.Name+" / "+target.variant.SKUCode, productenums.ErrPricingTargetChanged))
		}
	}
	return changed
}

// ApplySelectedPricing 的目标来自选中商品，逐项范围与工程由 BulkApplyPricing 统一确定。
func (s *Service) ApplySelectedPricing(ctx context.Context, selection *productdto.BulkPricingJSONReq, operatorID string) error {
	if selection == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	_, err := s.BulkApplyPricing(ctx, &productdto.BulkPricingReq{
		IDs: selection.IDs, ProjectID: selection.ProjectID, Note: selection.Note, OperatorID: operatorID,
		Rule: productdto.PricingRuleReq{
			RuleType: selection.RuleType, Rounding: selection.Rounding,
			Multiplier: selection.Multiplier, Amount: selection.Amount, Margin: selection.Margin,
		},
	})
	return err
}

func (s *Service) BulkApplyPricing(ctx context.Context, req *productdto.BulkPricingReq) (res *productdto.BulkPricingResultResp, err error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	ids, nerr := normalizeBulkIDs(req.IDs)
	if nerr != nil {
		return nil, bulkIDsErr(nerr)
	}
	res = &productdto.BulkPricingResultResp{}

	if len(ids) == 0 {
		return nil, productenums.Err(productenums.BulkPricingNoneSelected)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}

	existing, err := s.m.ListNameFactsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(existing))
	names := make(map[string]string, len(existing))
	for _, p := range existing {
		present[p.ID] = true
		names[p.ID] = p.Name
	}
	blocked := make([]facing.BlockedItem, 0)
	for _, id := range ids {
		if !present[id] {
			blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrPricingTargetNotFound))
		}
	}
	if len(blocked) > 0 {
		return nil, bulkRejected(blocked)
	}

	plans := make([]*pricingPlan, 0, len(ids))
	unchanged := 0
	sort.Strings(ids)
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.productWriteScopeTx(ctx, tx, projectID); err != nil {
			return err
		}
		if err := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); err != nil {
			return err
		}
		locked, err := s.m.LockProductsTx(ctx, tx, ids, projectID)
		if err != nil {
			return err
		}
		present := make(map[string]bool, len(locked))
		for _, id := range locked {
			present[id] = true
		}
		for _, id := range ids {
			if !present[id] {
				blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrPricingTargetNotFound))
			}
		}
		if len(blocked) > 0 {
			return bulkRejected(blocked)
		}
		for _, id := range ids {
			rule := req.Rule
			rule.ProjectID = projectID
			rule.Scope = productenums.PricingScopeProduct
			rule.TargetID = id
			plan, perr := s.computePricingPlan(ctx, tx, &productdto.PricingApplyReq{
				PricingRuleReq: rule, Note: req.Note, OperatorID: req.OperatorID,
			})
			switch {
			case perr == nil:
				plans = append(plans, plan)
				res.ChangedVariants += plan.res.ChangedCount
			case isPricingNothingChanged(perr):

				unchanged++
			case pricingUnpriceable(perr):

				blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrPricingTargetNotFound))
			default:
				return perr
			}
		}
		if len(blocked) > 0 {
			return bulkRejected(blocked)
		}
		if err := s.writePricingPlansTx(ctx, tx, plans); err != nil {
			return err
		}
		if len(plans) > 0 {
			_, err := s.recalcAutoTagsTx(ctx, tx, projectID)
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	res.Done = len(ids)
	res.UnchangedProducts = unchanged
	return res, nil
}

func pricingUnpriceable(err error) bool {
	fact, ok := facing.FactOf(err)
	return ok && fact.Business && fact.Key == productenums.ErrPricingTargetNotFound
}
