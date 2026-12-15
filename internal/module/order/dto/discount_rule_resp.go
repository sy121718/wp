package orderdto

// DiscountRuleConditionReq 是规则的一条条件（kind + values）。
type DiscountRuleConditionReq struct {
	Kind   string   `json:"kind"`
	Values []string `json:"values"`
}

// DiscountRuleActionReq 是规则的一个动作（kind + value + 可选 bogo 参数）。
type DiscountRuleActionReq struct {
	Kind   string `json:"kind"`
	Value  int64  `json:"value"`
	BuyQty int64  `json:"buyQty,omitempty"`
	GetQty int64  `json:"getQty,omitempty"`
	GetPct int64  `json:"getPercent,omitempty"`
}

// DiscountRuleResp 是一条折扣规则的响应视图（也用于编辑回显）。
type DiscountRuleResp struct {
	ID          string
	ProjectID   string
	Name        string
	Status      int
	Priority    int
	Stackable   bool
	StopFurther bool
	StartsAt    string
	EndsAt      string
	Conditions  []DiscountRuleConditionReq
	Actions     []DiscountRuleActionReq
}

// DiscountRuleFormReq 是规则保存表单：条件/动作用按行平行数组提交。
type DiscountRuleFormReq struct {
	ID          string `form:"id"`
	ProjectID   string `form:"projectId"`
	Name        string `form:"name"`
	Status      string `form:"status"`
	Priority    string `form:"priority"`
	Stackable   string `form:"stackable"`
	StopFurther string `form:"stopFurther"`
	StartsAt    string `form:"startsAt"`
	EndsAt      string `form:"endsAt"`

	CondKind   []string `form:"condKind"`
	CondValues []string `form:"condValues"`
	ActKind    []string `form:"actKind"`
	ActValue   []string `form:"actValue"`
	ActBuy     []string `form:"actBuy"`
	ActGet     []string `form:"actGet"`
	ActGetPct  []string `form:"actGetPct"`
}

// DiscountQuoteReq 是购物车/试算时评估折扣规则的最小上下文。
type DiscountQuoteReq struct {
	ProjectID     string
	UserID        *uint64
	CustomerEmail string
	PaymentMethod string
	Items         []OrderItemReq
}

// DiscountQuoteResp 是折扣规则试算结果：可享折扣金额与是否免运费。
type DiscountQuoteResp struct {
	Amount       int64
	FreeShipping bool
}
