package orderdto

// CouponEligibility 是受益商品与客户资格，排除规则优先；件数与金额只统计合资格的订单父行。
type CouponEligibility struct {
	Countries            []string `json:"countries" form:"countries"`
	Provinces            []string `json:"provinces" form:"provinces"`
	ExcludedCountries    []string `json:"excludedCountries" form:"excludedCountries"`
	ExcludedProvinces    []string `json:"excludedProvinces" form:"excludedProvinces"`
	SiteIDs              []string `json:"siteIds" form:"siteIds"`
	AuthenticatedUserIDs []uint64 `json:"authenticatedUserIds" form:"authenticatedUserIds"`
	ProductIDs           []string `json:"productIds" form:"productIds"`
	ExcludedProductIDs   []string `json:"excludedProductIds" form:"excludedProductIds"`
	VariantIDs           []string `json:"variantIds" form:"variantIds"`
	ExcludedVariantIDs   []string `json:"excludedVariantIds" form:"excludedVariantIds"`
	MinimumQuantity      int      `json:"minimumQuantity" form:"minimumQuantity"`
	AllowedEmails        []string `json:"allowedEmails" form:"allowedEmails"`
	ExcludedEmails       []string `json:"excludedEmails" form:"excludedEmails"`
	RegisteredOnly       bool     `json:"registeredOnly" form:"registeredOnly,checkbox=1"`
}
