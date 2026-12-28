package orderservice

import (
	"context"
	"sort"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/utils/money"
)

const (
	variantLookupDefaultLimit = 20
	variantLookupMaxLimit     = 50
	variantLookupScanCap      = 200
)

type variantOptionLister interface {
	ListVariantOptions(ctx context.Context, req *productcontract.ListVariantOptionReq) ([]*productcontract.VariantOptionResp, error)
}

type rankedVariantSnap struct {
	snap  *productcontract.VariantSnapshot
	lines []orderdto.OrderVariantSKULineResp
	rank  int
}

// LookupOrderVariants 按工程与关键词异步检索启用商品变体，返回套餐组件构成与可售库存。
func (s *Service) LookupOrderVariants(ctx context.Context, query *orderdto.OrderVariantLookupQuery) ([]orderdto.OrderVariantLookupItem, error) {
	pid := strings.TrimSpace(query.Project)
	limit, keyword := query.Limit, query.Keyword
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if limit <= 0 {
		limit = variantLookupDefaultLimit
	}
	if limit > variantLookupMaxLimit {
		limit = variantLookupMaxLimit
	}
	if s.product == nil {
		return []orderdto.OrderVariantLookupItem{}, nil
	}
	lister, ok := s.product.(variantOptionLister)
	if !ok || lister == nil {
		return []orderdto.OrderVariantLookupItem{}, nil
	}
	// 不向商品表下推 keyword：商品表筛选不覆盖多变体独立 SKU 与规格文案，统一拉取本工程启用变体后在服务层匹配排序。
	opts, err := lister.ListVariantOptions(ctx, &productcontract.ListVariantOptionReq{ProjectID: pid, SiteID: query.SiteID})
	if err != nil {
		return nil, err
	}
	if len(opts) == 0 {
		return []orderdto.OrderVariantLookupItem{}, nil
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	candidateIDs := selectVariantLookupCandidates(opts, kw, limit)
	if len(candidateIDs) == 0 {
		return []orderdto.OrderVariantLookupItem{}, nil
	}
	snaps, err := s.product.VariantSnapshots(ctx, candidateIDs, pid)
	if err != nil {
		return nil, err
	}
	ranked := make([]rankedVariantSnap, 0, len(snaps))
	for _, sn := range snaps {
		if sn == nil || !sn.Enabled {
			continue
		}
		lines := lookupSKULinesOf(sn)
		rank := scoreVariantSnapshot(sn, lines, kw)
		if kw != "" && rank == 0 {
			continue
		}
		ranked = append(ranked, rankedVariantSnap{snap: sn, lines: lines, rank: rank})
	}
	if len(ranked) == 0 {
		return []orderdto.OrderVariantLookupItem{}, nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].rank != ranked[j].rank {
			return ranked[i].rank > ranked[j].rank
		}
		if ranked[i].snap.ProductName != ranked[j].snap.ProductName {
			return ranked[i].snap.ProductName < ranked[j].snap.ProductName
		}
		if ranked[i].snap.SKU != ranked[j].snap.SKU {
			return ranked[i].snap.SKU < ranked[j].snap.SKU
		}
		return ranked[i].snap.VariantID < ranked[j].snap.VariantID
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	matchedIDs := make([]string, 0, len(ranked))
	for _, r := range ranked {
		matchedIDs = append(matchedIDs, r.snap.VariantID)
	}
	availByVariant := s.lookupVariantAvailabilities(ctx, pid, matchedIDs, ranked)

	out := make([]orderdto.OrderVariantLookupItem, 0, len(ranked))
	for _, r := range ranked {
		sn := r.snap
		avail, hasAvail := availByVariant[sn.VariantID]
		out = append(out, orderdto.OrderVariantLookupItem{
			ProductID:    sn.ProductID,
			VariantID:    sn.VariantID,
			ProductName:  sn.ProductName,
			VariantLabel: sn.VariantLabel,
			SKU:          sn.SKU,
			Price:        sn.Price,
			PriceText:    money.FormatCentsFixed(sn.Price),
			IsBundle:     sn.IsBundle || len(r.lines) > 1,
			Available:    avail,
			HasAvailable: hasAvail,
			SKULines:     r.lines,
		})
	}
	return out, nil
}

func selectVariantLookupCandidates(opts []*productcontract.VariantOptionResp, kw string, limit int) []string {
	enabled := make([]*productcontract.VariantOptionResp, 0, len(opts))
	seen := make(map[string]struct{}, len(opts))
	for _, o := range opts {
		if o == nil || !o.Enabled || strings.TrimSpace(o.VariantID) == "" {
			continue
		}
		if _, dup := seen[o.VariantID]; dup {
			continue
		}
		seen[o.VariantID] = struct{}{}
		enabled = append(enabled, o)
	}
	if kw == "" {
		capN := min(len(enabled), limit)
		ids := make([]string, 0, capN)
		for _, o := range enabled[:capN] {
			ids = append(ids, o.VariantID)
		}
		return ids
	}
	if len(enabled) <= variantLookupScanCap {
		ids := make([]string, 0, len(enabled))
		for _, o := range enabled {
			ids = append(ids, o.VariantID)
		}
		return ids
	}
	// 大目录先按 SKU / 商品名收敛候选，保证单次快照查询受控。
	matched := make([]string, 0, variantLookupScanCap)
	rest := make([]string, 0, variantLookupScanCap)
	for _, o := range enabled {
		if strings.Contains(strings.ToLower(o.SKUCode), kw) || strings.Contains(strings.ToLower(o.ProductName), kw) {
			matched = append(matched, o.VariantID)
			if len(matched) >= variantLookupScanCap {
				break
			}
		} else if len(rest) < variantLookupScanCap {
			rest = append(rest, o.VariantID)
		}
	}
	if len(matched) < limit {
		for _, id := range rest {
			matched = append(matched, id)
			if len(matched) >= variantLookupScanCap {
				break
			}
		}
	}
	return matched
}

func lookupSKULinesOf(sn *productcontract.VariantSnapshot) []orderdto.OrderVariantSKULineResp {
	if sn == nil {
		return nil
	}
	out := make([]orderdto.OrderVariantSKULineResp, 0, max(1, len(sn.SKULines)))
	for _, l := range sn.SKULines {
		code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
		if code == "" || l.Qty <= 0 {
			continue
		}
		out = append(out, orderdto.OrderVariantSKULineResp{SKUCode: code, Qty: l.Qty})
	}
	if len(out) == 0 && strings.TrimSpace(sn.SKU) != "" {
		out = append(out, orderdto.OrderVariantSKULineResp{
			SKUCode: strings.ToUpper(strings.TrimSpace(sn.SKU)),
			Qty:     1,
		})
	}
	return out
}

func scoreVariantSnapshot(sn *productcontract.VariantSnapshot, lines []orderdto.OrderVariantSKULineResp, kw string) int {
	if kw == "" {
		return 1
	}
	sku := strings.ToLower(strings.TrimSpace(sn.SKU))
	name := strings.ToLower(strings.TrimSpace(sn.ProductName))
	label := strings.ToLower(strings.TrimSpace(sn.VariantLabel))
	switch {
	case sku == kw:
		return 100
	case strings.HasPrefix(sku, kw):
		return 80
	case strings.Contains(sku, kw):
		return 60
	case strings.Contains(name, kw) || strings.Contains(label, kw):
		return 40
	}
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l.SKUCode), kw) {
			return 30
		}
	}
	return 0
}

func (s *Service) lookupVariantAvailabilities(ctx context.Context, projectID string, variantIDs []string,
	ranked []rankedVariantSnap) map[string]int {
	if port, ok := s.product.(productcontract.VariantAvailabilityLookupPort); ok && port != nil {
		if avail, err := port.VariantAvailabilities(ctx, projectID, variantIDs); err == nil && len(avail) > 0 {
			return avail
		}
	}
	// 兜底：若商品端口未提供可售查询，按 SKU 构成向仓库只读契约汇总可售套数。
	skuPort, ok := s.inventory.(inventorycontract.SKUStockContract)
	if !ok || skuPort == nil {
		return map[string]int{}
	}
	seenSKU := make(map[string]struct{})
	codes := make([]string, 0)
	for _, r := range ranked {
		for _, l := range r.lines {
			if _, exists := seenSKU[l.SKUCode]; !exists {
				seenSKU[l.SKUCode] = struct{}{}
				codes = append(codes, l.SKUCode)
			}
		}
	}
	if len(codes) == 0 {
		return map[string]int{}
	}
	rows, err := skuPort.AvailableBySKU(ctx, projectID, codes)
	if err != nil {
		return map[string]int{}
	}
	availBySKU := make(map[string]int, len(rows))
	for _, row := range rows {
		if row != nil && row.Known {
			availBySKU[strings.ToUpper(strings.TrimSpace(row.SKUCode))] = max(0, row.Available)
		}
	}
	out := make(map[string]int, len(ranked))
	for _, r := range ranked {
		if len(r.lines) == 0 {
			continue
		}
		minSets := -1
		for _, l := range r.lines {
			available, known := availBySKU[l.SKUCode]
			if !known {
				minSets = -1
				break
			}
			sets := available / l.Qty
			if minSets < 0 || sets < minSets {
				minSets = sets
			}
		}
		if minSets >= 0 {
			out[r.snap.VariantID] = minSets
		}
	}
	return out
}
