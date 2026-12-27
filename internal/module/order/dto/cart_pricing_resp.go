package orderdto

type CartPricingResp struct {
	CouponName         string
	CouponDiscount     int64
	AutomaticCoupon    bool
	MembershipDiscount int64
	RulesDiscount      int64
	FreeShipping       bool
	Total              int64
}
