package orderdto

import projectcontract "go_wp/internal/module/project/contract"

// TaxSnapshot 冻结一笔成交采用的标准税规则，金额均整数分，RatePPM为百万分率。
type TaxSnapshot struct {
	RuleID           string `json:"ruleId"`
	Name             string `json:"name"`
	Country          string `json:"country"`
	Province         string `json:"province"`
	RatePPM          int64  `json:"ratePpm"`
	PricesIncludeTax bool   `json:"pricesIncludeTax"`
	TaxShipping      bool   `json:"taxShipping"`
	ShippingTax      int64  `json:"shippingTax"`
	NetSubtotal      int64  `json:"netSubtotal"`
	TaxTotal         int64  `json:"taxTotal"`
}
type TaxRuleResp struct {
	ID, ProjectID, SiteID, SiteName, Name, Country, Province, Rate string
	PricesIncludeTax, TaxShipping, Enabled                         bool
}
type TaxRulesResp struct {
	ProjectID, SiteID string
	Sites             []projectcontract.SiteResp
	Rules             []TaxRuleResp
}

type TaxAdminResp struct {
	Taxes    *TaxRulesResp
	Projects []projectcontract.ProjectResp
}
