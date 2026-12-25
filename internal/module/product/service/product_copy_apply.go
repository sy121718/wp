package productservice

import (
	"fmt"
	"strings"
)

var allowedProductCopyFields = map[string]bool{
	"title":           true,
	"subtitle":        true,
	"highlights":      true,
	"specDescription": true,
	"imageAlt":        true,
	"seoTitle":        true,
	"seoDescription":  true,
}

// ApplyCopyFields 逐字段应用商品文案建议（S08）：
// 仅更新selected中显式勾选的白名单文案/ALT/SEO字段；硬拒绝 SKU/价格/库存/变体/销售状态变更。
func ApplyCopyFields(current map[string]any, proposed map[string]any, selected []string) (map[string]any, error) {
	out := make(map[string]any, len(current))
	for k, v := range current {
		out[k] = v
	}
	for _, f := range selected {
		field := strings.TrimSpace(f)
		if field == "" {
			continue
		}
		if !allowedProductCopyFields[field] {
			return nil, fmt.Errorf("PRODUCT_PROTECTED_FIELD: %s cannot be modified by copy task", field)
		}
		if val, ok := proposed[field]; ok {
			out[field] = val
		}
	}
	return out, nil
}
