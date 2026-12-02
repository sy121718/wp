package mailcontract

import "context"

// ProductCardPort 是邮件商品卡片块所需的只读商品事实（由 product 模块实现、组合根接线）。
// mail 模块不 import product 的 model/service，只经此端口读取标题/价格/图片/链接。
type ProductCardPort interface {
	// ProductCardFacts 按商品 ID 返回展示事实；找不到返回 found=false。
	ProductCardFacts(ctx context.Context, projectID, productID string) (ProductCardFacts, bool, error)
}

// ProductCardFacts 是商品卡片块的渲染事实（价格以元表示，展示格式化归模板）。
type ProductCardFacts struct {
	Title    string
	Price    float64
	Currency string
	ImageURL string
	URL      string
}
