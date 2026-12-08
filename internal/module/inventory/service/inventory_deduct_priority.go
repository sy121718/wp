package inventoryservice

import (
	"context"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
)

type deductCandidate struct {
	variantID     string
	warehouseID   string
	skuCode       string
	available     int
	reserved      int
	trackQuantity bool
	take          int
}

func allocatePieces(candidates []deductCandidate, skip, quantity int) (pieces []deductCandidate, err error) {
	total := 0
	for _, c := range candidates {
		total += c.available
	}
	if total-skip < quantity {
		return nil, inventoryenums.Err(inventoryenums.ErrStockInsufficient)
	}
	need := quantity
	remainSkip := skip
	for _, c := range candidates {
		if need <= 0 {
			break
		}
		if remainSkip >= c.available {
			remainSkip -= c.available
			continue
		}
		usable := c.available - remainSkip
		remainSkip = 0
		take := need
		if take > usable {
			take = usable
		}
		if take <= 0 {
			continue
		}
		pieces = append(pieces, deductCandidate{
			variantID: c.variantID, warehouseID: c.warehouseID, skuCode: c.skuCode, take: take,
		})
		need -= take
	}
	if len(pieces) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockInsufficient)
	}
	return pieces, nil
}

func (s *Service) assignDeductWarehouses(ctx context.Context, projectID, direction, defaultWarehouseID string,
	lines []inventorydto.StockChangeLineReq) ([]inventorydto.StockChangeLineReq, error) {
	if direction != inventoryenums.DirectionOut || strings.TrimSpace(defaultWarehouseID) != "" {
		return lines, nil
	}
	pending := make([]int, 0, len(lines))
	variantIDs := make([]string, 0, len(lines))
	skuCodes := make([]string, 0, len(lines))
	seenVar := make(map[string]bool, len(lines))
	seenSKU := make(map[string]bool, len(lines))
	for i := range lines {
		if strings.TrimSpace(lines[i].WarehouseID) != "" {
			continue
		}
		pending = append(pending, i)
		v := strings.TrimSpace(lines[i].VariantID)
		if v != "" && !seenVar[v] {
			seenVar[v] = true
			variantIDs = append(variantIDs, v)
		}
		sku := strings.ToUpper(strings.TrimSpace(lines[i].SKUCode))
		if sku != "" && !seenSKU[sku] {
			seenSKU[sku] = true
			skuCodes = append(skuCodes, sku)
		}
	}
	if len(pending) == 0 {
		return lines, nil
	}
	candidates, err := s.deductCandidatesOf(ctx, projectID, variantIDs, skuCodes)
	if err != nil {
		return nil, err
	}

	byVar, bySKU := indexDeductCandidates(candidates, 1)
	out := make([]inventorydto.StockChangeLineReq, len(lines))
	copy(out, lines)

	cursor := make(map[string]int, len(pending))
	for _, idx := range pending {
		line := out[idx]
		cands, ckey := pickDeductCandidates(line.VariantID, line.SKUCode, byVar, bySKU)
		pieces, aerr := allocatePieces(cands, cursor[ckey], line.Quantity)
		if aerr != nil {
			return nil, aerr
		}
		cursor[ckey] += line.Quantity

		out[idx].WarehouseID = pieces[0].warehouseID
		if pieces[0].skuCode != "" {
			out[idx].SKUCode = pieces[0].skuCode
		}
		out[idx].Quantity = pieces[0].take
		for _, p := range pieces[1:] {
			extra := line
			extra.WarehouseID = p.warehouseID
			if p.skuCode != "" {
				extra.SKUCode = p.skuCode
			}
			extra.Quantity = p.take
			out = append(out, extra)
		}
	}
	return out, nil
}

func indexDeductCandidates(candidates []*deductCandidate, sign int) (byVar, bySKU map[string][]deductCandidate) {
	byVar = make(map[string][]deductCandidate, len(candidates))
	bySKU = make(map[string][]deductCandidate, len(candidates))
	for _, c := range candidates {
		if c == nil || !c.trackQuantity || (c.variantID == "" && c.skuCode == "") {
			continue
		}
		entry := *c
		if sign < 0 {
			entry.available = c.reserved
		}
		if entry.variantID != "" {
			byVar[entry.variantID] = append(byVar[entry.variantID], entry)
		}
		if entry.skuCode != "" {
			bySKU[entry.skuCode] = append(bySKU[entry.skuCode], entry)
		}
	}
	return byVar, bySKU
}

func pickDeductCandidates(variantID, skuCode string, byVar, bySKU map[string][]deductCandidate) ([]deductCandidate, string) {
	sku := strings.ToUpper(strings.TrimSpace(skuCode))
	if sku != "" && len(bySKU[sku]) > 0 {
		return bySKU[sku], "sku:" + sku
	}
	v := strings.TrimSpace(variantID)
	if v != "" && len(byVar[v]) > 0 {
		return byVar[v], "var:" + v
	}
	if sku != "" {
		return nil, "sku:" + sku
	}
	return nil, "var:" + v
}

func (s *Service) deductCandidatesOf(ctx context.Context, projectID string, variantIDs, skuCodes []string) (out []*deductCandidate, err error) {
	rows, rerr := s.m.ListDeductCandidates(ctx, projectID, variantIDs, skuCodes)
	if rerr != nil {
		return nil, rerr
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		vid := ""
		if r.VariantID != nil {
			vid = strings.TrimSpace(*r.VariantID)
		}
		sku := strings.ToUpper(strings.TrimSpace(r.SKUCode))
		if vid == "" && sku == "" {
			continue
		}
		out = append(out, &deductCandidate{
			variantID: vid, warehouseID: r.WarehouseID, skuCode: sku,
			available: availableOf(r.Quantity, r.ReservedQuantity), reserved: r.ReservedQuantity,
			trackQuantity: r.TrackQuantity,
		})
	}
	return out, nil
}
