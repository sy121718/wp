package orderdto

// OrderSourceSiteNone 表示按无来源站点（后台手工建单等 source_site_id IS NULL）筛选。
const OrderSourceSiteNone = "none"

// OrderListPageQuery 是订单列表页的筛选与分页：键名与页面链接一致。
type OrderListPageQuery struct {
	Project       string `form:"project"`
	Status        string `form:"status"`
	Keyword       string `form:"keyword"`
	PaymentMethod string `form:"paymentMethod"`
	CreatedVia    string `form:"createdVia"`
	SourceSiteID  string `form:"sourceSiteId"`
	// ProductID 按商品筛选订单（来自商品概览页的带参跳转）。
	ProductID string `form:"productId"`
	// From / To 是下单日区间（ISO 日期，含首尾）；与销售概览的筛选同口径。
	From string `form:"from"`
	To   string `form:"to"`
	// OrderID 只用于把旧链接引导到独立详情页，列表本身不再加载详情。
	OrderID string `form:"orderId"`
	Page    string `form:"page"`
	Limit   string `form:"limit"`
	Offset  string `form:"offset"`
}

// OrderExportQuery 缺省 IDs 才按筛选导出，显式空值也要校验。
type OrderExportQuery struct {
	OrderListPageQuery
	IDs    []string `form:"ids"`
	Format string   `form:"format"`
	Fields []string `form:"fields"`
}

// OrderDetailPageQuery 是订单详情页的查询：列表上下文原样带回，便于返回列表。
type OrderDetailPageQuery struct {
	Origin        string `form:"from"`
	Project       string `form:"project"`
	OrderID       string `form:"orderId"`
	Status        string `form:"status"`
	Keyword       string `form:"keyword"`
	PaymentMethod string `form:"paymentMethod"`
	CreatedVia    string `form:"createdVia"`
	ProductID     string `form:"productId"`
	From          string `form:"dateFrom"`
	To            string `form:"to"`
}

// OrderActionPageQuery 是订单动作表单页的查询：订单身份 + 列表上下文。
type OrderActionPageQuery struct {
	Project       string `form:"project"`
	Action        string `form:"action"`
	OrderID       string `form:"orderId"`
	Status        string `form:"status"`
	Keyword       string `form:"keyword"`
	PaymentMethod string `form:"paymentMethod"`
	CreatedVia    string `form:"createdVia"`
	ProductID     string `form:"productId"`
	From          string `form:"from"`
	To            string `form:"to"`
}

// OrderCreatePageQuery 是代客建单页的查询。
type OrderCreatePageQuery struct {
	Project string `form:"project"`
	Keyword string `form:"keyword"`
	Rows    string `form:"rows"`
}

// CouponPageQuery 是优惠码列表页的筛选与分页。
type CouponPageQuery struct {
	Project  string `form:"project"`
	Status   string `form:"status"`
	Keyword  string `form:"keyword"`
	CouponID string `form:"couponId"`
	Page     string `form:"page"`
	Limit    string `form:"limit"`
	Offset   string `form:"offset"`
}

// CouponEditFormQuery 是优惠码编辑表单的查询。
type CouponEditFormQuery struct {
	ID      string `form:"id"`
	Project string `form:"project"`
	Status  string `form:"status"`
	Keyword string `form:"keyword"`
}

// CouponFormPageQuery 是优惠码新建 / 编辑独立页的查询。
type CouponFormPageQuery struct {
	ID      string `form:"id"`
	Project string `form:"project"`
	Status  string `form:"status"`
	Keyword string `form:"keyword"`
}

// CouponDetailPageQuery 是优惠码详情（核销记录）独立页的查询。
type CouponDetailPageQuery struct {
	ID      string `form:"id"`
	Project string `form:"project"`
	Status  string `form:"status"`
	Keyword string `form:"keyword"`
}

// CarrierFormPageQuery 是承运商新建 / 编辑独立页的查询。
type CarrierFormPageQuery struct {
	Project string `form:"project"`
	ID      string `form:"id"`
}

// CouponGetQuery 是单条优惠码的查询。
type CouponGetQuery struct {
	CouponID string `form:"couponId"`
}

// ReturnPageQuery 是退货列表页的筛选与分页。
type ReturnPageQuery struct {
	Project string `form:"project"`
	Status  string `form:"status"`
	Keyword string `form:"keyword"`
	// ProductID 按商品筛选退货单（来自商品概览页的带参跳转）。
	ProductID string `form:"productId"`
	OrderID   string `form:"orderId"`
	// ReturnID 只用于把旧链接引导到独立详情页，列表本身不再加载详情。
	ReturnID string `form:"returnId"`
	Page     string `form:"page"`
	Limit    string `form:"limit"`
	Offset   string `form:"offset"`
}

// ReturnDetailPageQuery 是退货详情页的查询：列表上下文原样带回。
type ReturnDetailPageQuery struct {
	Project   string `form:"project"`
	ReturnID  string `form:"returnId"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
	OrderID   string `form:"orderId"`
	ProductID string `form:"productId"`
}

// ReturnActionPageQuery 是退货处置动作页的查询：退货单身份 + 列表上下文。
type ReturnActionPageQuery struct {
	Project   string `form:"project"`
	Action    string `form:"action"`
	ReturnID  string `form:"returnId"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
	OrderID   string `form:"orderId"`
	ProductID string `form:"productId"`
}

// ReturnGetQuery 是单条退货的查询。
type ReturnGetQuery struct {
	ReturnID string `form:"returnId"`
}

// OrderPageFilter 是订单列表页的筛选事实（查询串投影），供页面取数与链接重建使用。
type OrderPageFilter struct {
	Status string

	Keyword string

	PaymentMethod string

	CreatedVia   string
	SourceSiteID string
	ProductID    string

	// From / To 是生效后的下单日区间（含首尾，ISO 日期）。
	From string
	To   string
}

// CouponPageFilter 是优惠码列表页的筛选事实。
type CouponPageFilter struct {
	Status string

	Keyword string
}

// ReturnPageFilter 是退货列表页的筛选事实。
type ReturnPageFilter struct {
	Status string

	Keyword string

	OrderID uint64

	ProductID string
}
