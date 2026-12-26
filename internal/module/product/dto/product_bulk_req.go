package productdto

type BulkDeleteReq struct {
	IDs []string `json:"ids" form:"ids"`

	ProjectID string `json:"projectId" form:"projectId"`
}

type BulkPricingJSONReq struct {
	IDs        []string `json:"ids" form:"ids"`
	ProjectID  string   `json:"projectId" form:"projectId"`
	Note       string   `json:"note" form:"note"`
	RuleType   string   `json:"ruleType" form:"ruleType"`
	Multiplier string   `json:"multiplier" form:"multiplier"`
	Amount     string   `json:"amount" form:"amount"`
	Margin     string   `json:"margin" form:"margin"`
	Rounding   string   `json:"rounding" form:"rounding"`
}

type BulkPricingReq struct {
	IDs []string

	ProjectID string

	Note string

	OperatorID string

	Rule PricingRuleReq
}

// ProductStatusReq 是列表行内快捷上下架：只改单个商品的状态。
type ProductStatusReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	ID        string `json:"id" form:"id" binding:"required"`
	Status    string `json:"status" form:"status" binding:"required,oneof=draft published archived"`
	// OperatorID 由控制器注入可信操作人，不接受客户端绑定。
	OperatorID string `json:"-" form:"-"`
}

// BulkProductStatusReq 是批量上架 / 下架 / 归档。
type BulkProductStatusReq struct {
	ProjectID string   `json:"projectId" form:"projectId"`
	IDs       []string `json:"ids" form:"ids"`
	Status    string   `json:"status" form:"status" binding:"required,oneof=draft published archived"`
	// OperatorID 由控制器注入可信操作人，不接受客户端绑定。
	OperatorID string `json:"-" form:"-"`
}

// BulkProductCategoryReq 是批量改分类：传空 categoryIds 表示清空分类。
type BulkProductCategoryReq struct {
	ProjectID   string   `json:"projectId" form:"projectId"`
	IDs         []string `json:"ids" form:"ids"`
	CategoryIDs []string `json:"categoryIds" form:"categoryIds"`
	// OperatorID 由控制器注入可信操作人，不接受客户端绑定。
	OperatorID string `json:"-" form:"-"`
}
