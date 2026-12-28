package orderdto

// DiscountLineSnapshot 冻结初始优惠及件数，减量始终从原始分值计算，避免连续调整丢分或转移优惠。
type DiscountLineSnapshot struct {
	Quantity           int                `json:"quantity"`
	UnitPrice          int64              `json:"unitPrice"`
	CouponDiscount     int64              `json:"couponDiscount"`
	MembershipDiscount int64              `json:"membershipDiscount"`
	Rules              []RuleLineDiscount `json:"rules"`
}
type RuleLineDiscount struct {
	// 买赠件数为零表示只打折；未记录时不能从优惠金额反推赠品。
	FreeQuantity *int   `json:"freeQuantity,omitempty"`
	RuleID       string `json:"ruleId"`
	RuleName     string `json:"ruleName"`
	Kind         string `json:"kind"`
	Amount       int64  `json:"amount"`
}
