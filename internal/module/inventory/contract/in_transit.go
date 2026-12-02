package inventorycontract

import "context"

// InTransitLine 是某 SKU 的在途量（阶段 C 起由 purchase 提供）。
type InTransitLine struct {
	SKUCode  string
	Quantity int
}

// InTransitReader 是只读端口：仓库预警引擎需要「采购在途」时经它读取，
// 仓库域不 import purchase。阶段 B 默认返回空；阶段 C 由组合根登记真实实现。
type InTransitReader interface {
	InTransitBySKU(ctx context.Context, projectID string, skuCodes []string) ([]*InTransitLine, error)
}

// noopInTransit 是阶段 B 的默认实现。
type noopInTransit struct{}

func (noopInTransit) InTransitBySKU(context.Context, string, []string) ([]*InTransitLine, error) {
	return nil, nil
}

// NoopInTransit 返回默认的空在途读数。
func NoopInTransit() InTransitReader { return noopInTransit{} }
