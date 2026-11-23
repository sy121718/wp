package orderdto

type CouponCountAuditReq struct {
	ProjectID string `form:"projectId"`

	Limit int `form:"limit"`
}

// CouponAssignQueryReq 是优惠码分配抽屉的查询参数。
type CouponAssignQueryReq struct {
	ProjectID string `form:"projectId"`
	RecordID  string `form:"recordId"`
}
