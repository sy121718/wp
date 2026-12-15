package orderdto

// DiscountPageQuery 是折扣规则管理页的查询串。
type DiscountPageQuery struct {
	Project string `form:"project"`
}

// DiscountDrawerQuery 是新建/编辑折扣规则抽屉的查询串。
type DiscountDrawerQuery struct {
	Project string `form:"project"`
	ID      string `form:"id"`
}

// DiscountRuleFormReq 是规则保存/删除表单：条件/动作用按行平行数组提交（金额字段按元输入）。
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
