package orderdto

type TaxScopeReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	SiteID    string `form:"siteId" json:"siteId"`
}
type TaxRuleSaveReq struct {
	TaxScopeReq
	ID               string `form:"id" json:"id"`
	Name             string `form:"name" json:"name" validate:"required,max=80"`
	Country          string `form:"country" json:"country"`
	Province         string `form:"province" json:"province"`
	Rate             string `form:"rate" json:"rate" validate:"required,max=12"`
	PricesIncludeTax bool   `form:"pricesIncludeTax,checkbox=1" json:"pricesIncludeTax"`
	TaxShipping      bool   `form:"taxShipping,checkbox=1" json:"taxShipping"`
	Enabled          bool   `form:"enabled,checkbox=1" json:"enabled"`
	Compound         bool   `form:"compound,checkbox=1" json:"compound"`
	TaxClass         string `form:"taxClass" json:"taxClass"`
	Postcode         string `form:"postcode" json:"postcode"`
	OperatorID       uint64 `form:"-" json:"-"`
}
type TaxRuleDeleteReq struct {
	TaxScopeReq
	ID string `form:"id" json:"id"`
}

type TaxRuleQueryReq struct {
	TaxScopeReq
	ID string `form:"id" validate:"required,uuid"`
}
