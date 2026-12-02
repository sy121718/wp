package productdto

// ProductSettings 是商品设置的业务对象（设置页读写共用一个形状）。
type ProductSettingsResp struct {
	WarnBelowCost       bool
	DefaultBundleLayout string
}

// ProductSettingsQuery 是商品设置页的查询参数。
type ProductSettingsQueryReq struct {
	Project string `form:"project"`
}
