package orderdto

type CartPricingResp struct {
	ShippingThreshold  int64
	ShippingTotal      int64
	ShippingBase       int64
	Currency           string
	CouponName         string
	CouponDiscount     int64
	AutomaticCoupon    bool
	MembershipDiscount int64
	RulesDiscount      int64
	FreeShipping       bool
	Total              int64
}
