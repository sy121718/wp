package orderdto

// OrderListPageQuery 是订单列表页的筛选与分页：键名与页面链接一致。
type OrderListPageQuery struct {
	Project       string `form:"project"`
	Status        string `form:"status"`
	Keyword       string `form:"keyword"`
	PaymentMethod string `form:"paymentMethod"`
	CreatedVia    string `form:"createdVia"`
	Fulfillment   string `form:"fulfillment"`
	OrderID       string `form:"orderId"`
	Page          string `form:"page"`
	Limit         string `form:"limit"`
	Offset        string `form:"offset"`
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

// CouponGetQuery 是单条优惠码的查询。
type CouponGetQuery struct {
	CouponID string `form:"couponId"`
}

// ReturnPageQuery 是退货列表页的筛选与分页。
type ReturnPageQuery struct {
	Project  string `form:"project"`
	Status   string `form:"status"`
	Keyword  string `form:"keyword"`
	OrderID  string `form:"orderId"`
	ReturnID string `form:"returnId"`
	Page     string `form:"page"`
	Limit    string `form:"limit"`
	Offset   string `form:"offset"`
}

// ReturnGetQuery 是单条退货的查询。
type ReturnGetQuery struct {
	ReturnID string `form:"returnId"`
}

// SalesOverviewPageQuery 是销售概览页的筛选。
type SalesOverviewPageQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
	Status  string `form:"status"`
	Monthly string `form:"monthly"`
}

// OrderPageFilter 是订单列表页的筛选事实（查询串投影），供页面取数与链接重建使用。
type OrderPageFilter struct {
	Status string

	Keyword string

	PaymentMethod string

	CreatedVia string

	Fulfillment string

	OrderID uint64
}

// CouponPageFilter 是优惠码列表页的筛选事实。
type CouponPageFilter struct {
	Status string

	Keyword string

	CouponID uint64
}

// ReturnPageFilter 是退货列表页的筛选事实。
type ReturnPageFilter struct {
	Status string

	Keyword string

	OrderID uint64

	ReturnID uint64
}
