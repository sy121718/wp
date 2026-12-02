package productmodel

import (
	json "go_wp/pkg/jsonx"
)

type WarehouseSKURef struct {
	StockID string `json:"stockId"`

	WarehouseID string `json:"warehouseId"`

	WarehouseCode string `json:"warehouseCode"`
	SKUCode       string `json:"skuCode"`
}

func DecodeWarehouseSKUs(raw json.RawMessage) (refs []WarehouseSKURef) {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		return nil
	}
	out := refs[:0]
	for _, r := range refs {
		if r.StockID == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

func EncodeWarehouseSKUs(refs []WarehouseSKURef) json.RawMessage {
	if len(refs) == 0 {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(refs)
	if err != nil {

		return json.RawMessage("[]")
	}
	return b
}

func UpsertWarehouseSKURef(refs []WarehouseSKURef, ref WarehouseSKURef) []WarehouseSKURef {
	if ref.StockID == "" {
		return refs
	}
	for i := range refs {
		if refs[i].StockID == ref.StockID {
			refs[i] = ref
			return refs
		}
	}
	return append(refs, ref)
}
