package orderdto

import productcontract "go_wp/internal/module/product/contract"

import projectcontract "go_wp/internal/module/project/contract"

// DiscountRuleConditionReq 是规则的一条条件（kind + values）。
type DiscountRuleConditionReq struct {
	Kind   string   `json:"kind"`
	Values []string `json:"values"`
	// 仅由读取服务填充，写入时只校验原始 Values。非金额条件为 nil。
	Option DiscountOptionResp       `json:"-" form:"-"`
	Amount *DiscountConditionAmount `json:"-" form:"-"`
}

// DiscountConditionAmount 区分有效零门槛和无法解析的存量条件。
type DiscountConditionAmount struct {
	Cents int64
	Valid bool
}

// DiscountRuleActionReq 是规则的一个动作（kind + value + 可选 bogo 参数）。
type DiscountRuleActionReq struct {
	Kind   string `json:"kind"`
	Value  int64  `json:"value"`
	BuyQty int64  `json:"buyQty,omitempty"`
	GetQty int64  `json:"getQty,omitempty"`
	GetPct int64  `json:"getPercent,omitempty"`
	// 以下字段仅供读取，原始参数保留用于接口往返。
	Option          DiscountOptionResp `json:"-" form:"-"`
	Invalid         bool               `json:"-" form:"-"`
	EffectiveGetPct int64              `json:"-" form:"-"`
}

// DiscountRuleResp 是一条折扣规则的响应视图（也用于编辑回显）。
type DiscountRuleResp struct {
	ID          string
	ProjectID   string
	Name        string
	Status      int
	Enabled     bool `json:"enabled"`
	Priority    int
	Stackable   bool
	StopFurther bool
	StartsAt    string
	EndsAt      string
	Conditions  []DiscountRuleConditionReq
	Actions     []DiscountRuleActionReq
}

// DiscountOptionResp 描述折扣条件或动作的界面选项元数据（值与词条 key 事实）。
type DiscountOptionResp struct {
	Value           string
	ValueKind       string
	LabelKey        string
	LabelFallback   string
	PlaceholderKey  string
	PlaceholderText string
}

// DiscountCondRowResp 是折扣规则编辑表单中的一行条件回显。
type DiscountCondRowResp struct {
	Kind    string
	Unknown bool
	Values  string
}

// DiscountActRowResp 是折扣规则编辑表单中的一行动作回显。
type DiscountActRowResp struct {
	Kind    string
	Unknown bool
	Value   string
	BuyQty  string
	GetQty  string
	GetPct  string
}

// DiscountRulesPageResp 是折扣规则管理页的完整渲染数据。
type DiscountRulesPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Rules           []*DiscountRuleResp
	BaseCurrency    string
}

// DiscountRuleDrawerResp 是新建/编辑折扣规则抽屉片段的渲染数据。
type DiscountRuleDrawerResp struct {
	BaseCurrency string
	ProjectID    string
	Editing      *DiscountRuleResp
	CondRows     []DiscountCondRowResp
	ActRows      []DiscountActRowResp
	CondOptions  []DiscountOptionResp
	ActOptions   []DiscountOptionResp
}

// DiscountQuoteReq 是购物车/试算时评估折扣规则的最小上下文。
type DiscountQuoteReq struct {
	PurchaseQuote *productcontract.PurchaseQuote `json:"-"`
	ProjectID     string
	UserID        *uint64
	CustomerEmail string
	PaymentMethod string
	Shipping      OrderAddress
	Items         []OrderItemReq
}

// DiscountQuoteResp 是折扣规则试算结果：可享折扣金额与是否免运费。
type DiscountQuoteResp struct {
	Amount       int64
	FreeShipping bool
}
