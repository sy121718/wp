package productmodel

import (
	json "go_wp/pkg/jsonx"
)

// SKULine 是变量的 SKU 构成一项：商品域只认「SKU 编码 × 数量」，不含仓库与成本。
type SKULine struct {
	SKUCode string `json:"sku_code"`
	Qty     int    `json:"qty"`
}

// DecodeSKULines 解析变量 SKU 构成，丢弃无效项（空编码或数量 < 1）。
func DecodeSKULines(raw json.RawMessage) (lines []SKULine) {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil
	}
	out := lines[:0]
	for _, l := range lines {
		if l.SKUCode == "" || l.Qty < 1 {
			continue
		}
		out = append(out, l)
	}
	return out
}

// EncodeSKULines 序列化 SKU 构成；空给 "[]"。
func EncodeSKULines(lines []SKULine) json.RawMessage {
	if len(lines) == 0 {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(lines)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}
