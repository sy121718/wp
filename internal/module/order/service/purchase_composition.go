package orderservice

import (
	"context"
	"github.com/google/uuid"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	json "go_wp/pkg/jsonx"
	"sort"
	"strconv"
	"strings"
)

func orderSelections(direct []productcontract.PurchaseSelectionReq, items, variants, quantities []string) ([]productcontract.PurchaseSelectionReq, error) {
	out := append([]productcontract.PurchaseSelectionReq(nil), direct...)
	if len(items)+len(variants)+len(quantities) > 0 {
		if len(out) > 0 || len(items) != len(variants) || len(items) != len(quantities) {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		for i, item := range items {
			n, err := strconv.Atoi(strings.TrimSpace(quantities[i]))
			if err != nil || n < 0 {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			if n == 0 {
				continue
			}
			out = append(out, productcontract.PurchaseSelectionReq{ItemID: item, VariantID: variants[i], Quantity: n})
		}
	}
	if len(out) > 50 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ItemID != out[j].ItemID {
			return out[i].ItemID < out[j].ItemID
		}
		return out[i].VariantID < out[j].VariantID
	})
	for i, line := range out {
		if uuid.Validate(line.ItemID) != nil || uuid.Validate(line.VariantID) != nil || line.Quantity < 1 || line.Quantity > 100000 || i > 0 && line.ItemID == out[i-1].ItemID && line.VariantID == out[i-1].VariantID {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	return out, nil
}
func (s *Service) validateManualComposition(ctx context.Context, projectID, reason string, actorID uint64, lines []ordermodel.SKULine) error {
	if strings.TrimSpace(reason) == "" || actorID == 0 || len(lines) == 0 || s.inventory == nil {
		return orderenums.Err(orderenums.ErrActionDenied)
	}
	codes := make([]string, 0, len(lines))
	for _, line := range lines {
		codes = append(codes, line.SKUCode)
	}
	active, err := s.inventory.ActiveSKUCodes(ctx, projectID, codes)
	if err != nil {
		return err
	}
	for _, code := range codes {
		if !active[code] && !active[strings.ToUpper(code)] {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	return nil
}
func compositionSnapshot(raw json.RawMessage, original, actual []ordermodel.SKULine, price int64, reason string, actorID uint64) (json.RawMessage, error) {
	var fact productcontract.PurchaseSnapshot
	if len(raw) > 0 && string(raw) != "{}" {
		if err := json.Unmarshal(raw, &fact); err != nil {
			return nil, err
		}
	}
	fact.Version = 1
	fact.OverrideUnitPrice = &price
	fact.CompositionSource = "manual_composition"
	fact.CompositionReason = strings.TrimSpace(reason)
	fact.CompositionOperatorID = actorID
	fact.OriginalSKULines = nil
	fact.ManualSKULines = nil
	for _, line := range original {
		fact.OriginalSKULines = append(fact.OriginalSKULines, productcontract.SKUVariantLine{SKUCode: line.SKUCode, Qty: line.Qty})
	}
	for _, line := range actual {
		fact.ManualSKULines = append(fact.ManualSKULines, productcontract.SKUVariantLine{SKUCode: line.SKUCode, Qty: line.Qty})
	}
	return json.Marshal(fact)
}
func overriddenPurchaseSnapshot(raw json.RawMessage, price int64) (json.RawMessage, error) {
	var fact productcontract.PurchaseSnapshot
	if len(raw) > 0 && string(raw) != "{}" {
		if err := json.Unmarshal(raw, &fact); err != nil {
			return nil, err
		}
	}
	fact.OverrideUnitPrice = &price
	return json.Marshal(fact)
}
