package orderservice

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

var (
	discountConditions = discountOptionMap(discountCondOptions())
	discountActions    = discountOptionMap(discountActOptions())
)

// ListDiscountRules 取工程折扣规则（按 priority 升序）。
func (s *Service) ListDiscountRules(ctx context.Context, projectID string) ([]*orderdto.DiscountRuleResp, error) {
	if strings.TrimSpace(projectID) == "" {
		return []*orderdto.DiscountRuleResp{}, nil
	}
	rows, err := s.orders.ListDiscountRules(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]*orderdto.DiscountRuleResp, 0, len(rows))
	for _, r := range rows {
		item := &orderdto.DiscountRuleResp{
			ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, Status: r.Status, Enabled: r.Status == 1,
			Priority: r.Priority, Stackable: r.Stackable, StopFurther: r.StopFurther,
		}
		if r.StartsAt != nil {
			item.StartsAt = r.StartsAt.Format("2006-01-02T15:04")
		}
		if r.EndsAt != nil {
			item.EndsAt = r.EndsAt.Format("2006-01-02T15:04")
		}
		for _, c := range r.Conditions {
			var vals []string
			if err := json.Unmarshal(c.Values, &vals); err != nil {
				vals = nil
			}
			item.Conditions = append(item.Conditions, orderdto.DiscountRuleConditionReq{
				Kind: c.Kind, Option: discountConditions[c.Kind], Values: vals, Amount: discountConditionAmount(c.Kind, vals),
			})
		}
		for _, a := range r.Actions {
			act := orderdto.DiscountRuleActionReq{
				Kind: a.Kind, Option: discountActions[a.Kind], Value: a.Value,
			}
			if act.Kind == "bogo" {
				var valid bool
				act.BuyQty, act.GetQty, act.GetPct, valid = discountGiftParams(a.Params)
				act.Invalid = !valid
				if valid {
					act.EffectiveGetPct = discountGiftPercent(act.GetPct)
				} else {
					act.EffectiveGetPct = act.GetPct
				}
			} else {
				act.Invalid = !validDiscountAction(act.Option, act)
			}
			item.Actions = append(item.Actions, act)
		}
		out = append(out, item)
	}
	return out, nil
}

func parseDiscountTime(raw string) (*time.Time, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, time.UTC); err == nil {
			return &t, nil
		}
	}
	return nil, orderenums.Err(orderenums.ErrInvalidParam)
}

// SaveDiscountRule 新建或更新一条折扣规则（含条件/动作整体替换）。
func (s *Service) SaveDiscountRule(ctx context.Context, in *orderdto.DiscountRuleResp) error {
	if in == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(in.ProjectID)
	name := strings.TrimSpace(in.Name)
	if projectID == "" || name == "" || len(name) > 120 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.Status != 0 && in.Status != 1 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.Priority < 1 || in.Priority > 100000 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if len(in.Conditions) > 50 || len(in.Actions) > 20 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	e := &ordermodel.DiscountRuleEntity{
		ID: id, ProjectID: projectID, Name: name, Status: in.Status, Priority: in.Priority,
		Stackable: in.Stackable, StopFurther: in.StopFurther, CreateTime: now, UpdateTime: now,
	}
	var err error
	if e.StartsAt, err = parseDiscountTime(in.StartsAt); err != nil {
		return err
	}
	if e.EndsAt, err = parseDiscountTime(in.EndsAt); err != nil {
		return err
	}
	if e.StartsAt != nil && e.EndsAt != nil && !e.EndsAt.After(*e.StartsAt) {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	for _, c := range in.Conditions {
		kind := strings.TrimSpace(c.Kind)
		if discountConditions[kind].Value == "" {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if amount := discountConditionAmount(kind, c.Values); amount != nil && !amount.Valid {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		raw, jerr := json.Marshal(c.Values)
		if jerr != nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		e.Conditions = append(e.Conditions, &ordermodel.DiscountConditionEntity{
			Kind: kind, Values: raw,
		})
	}
	for _, a := range in.Actions {
		kind := strings.TrimSpace(a.Kind)
		if kind == "bogo" && !s.enabledFeatures(projectID, "").Has(projectcontract.FeatureBogo) {
			return orderenums.Err(orderenums.ErrActionDenied)
		}
		if !validDiscountAction(discountActions[kind], a) {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		params := map[string]any{}
		if kind == "bogo" {
			params["buy_qty"] = a.BuyQty
			params["get_qty"] = a.GetQty
			params["get_percent"] = a.GetPct
		}
		raw, jerr := json.Marshal(params)
		if jerr != nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		e.Actions = append(e.Actions, &ordermodel.DiscountActionEntity{
			Kind: kind, Value: a.Value, Params: raw,
		})
	}
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if strings.TrimSpace(in.ID) == "" {
			return s.orders.CreateDiscountRuleTx(ctx, tx, e)
		}
		return s.orders.UpdateDiscountRuleTx(ctx, tx, e)
	}); err != nil {
		return err
	}
	in.ID = e.ID
	s.invalidateDiscountRules(projectID)
	return nil
}

// DeleteDiscountRule 删除一条折扣规则。
func (s *Service) DeleteDiscountRule(ctx context.Context, projectID, id string) error {
	projectID, id = strings.TrimSpace(projectID), strings.TrimSpace(id)
	if projectID == "" || id == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		return s.orders.DeleteDiscountRuleTx(ctx, tx, projectID, id)
	}); err != nil {
		return err
	}
	s.invalidateDiscountRules(projectID)
	return nil
}

// OrderDiscountDetails 读订单的折扣规则命中明细（只读展示）。
func (s *Service) OrderDiscountDetails(ctx context.Context, projectID string, orderID uint64) ([]*orderdto.OrderDiscountDetailResp, error) {
	rows, err := s.orders.ListDiscountDetails(ctx, projectID, orderID)
	if err != nil {
		return nil, err
	}
	out := make([]*orderdto.OrderDiscountDetailResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, &orderdto.OrderDiscountDetailResp{RuleName: r.RuleName, Kind: r.Kind, Amount: r.Amount})
	}
	return out, nil
}

// QuoteDiscountRules 试算当前购物车可享的折扣规则（不写库，供购物车展示）。
func (s *Service) QuoteDiscountRules(ctx context.Context, req *orderdto.DiscountQuoteReq) (*orderdto.DiscountQuoteResp, error) {
	out := &orderdto.DiscountQuoteResp{}
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || len(req.Items) == 0 {
		return out, nil
	}
	now := time.Now()
	cr := &orderdto.CreateOrderReq{
		ProjectID: req.ProjectID, CustomerEmail: req.CustomerEmail,
		PaymentMethod: req.PaymentMethod, Shipping: req.Shipping, Items: req.Items,
	}
	var items []*ordermodel.OrderItemEntity
	var subtotal int64
	var err error
	if req.PurchaseQuote != nil {
		items, subtotal, err = orderItemsFromQuote(req.PurchaseQuote, now)
	} else {
		items, subtotal, err = s.buildOrderItems(ctx, cr, req.ProjectID, now)
	}
	if err != nil {
		return nil, err
	}
	rules, err := s.listDiscountRulesCached(ctx, req.ProjectID, cr.SourceSiteID)
	if err != nil {
		return nil, err
	}
	applied, err := s.evaluateDiscountRules(ctx, req.ProjectID, cr, rules, items, subtotal, req.UserID, now)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, a := range applied {
		total += a.Amount
		if a.FreeShipping {
			out.FreeShipping = true
		}
	}
	if total > subtotal {
		total = subtotal
	}
	out.Amount = total
	return out, nil
}

// BuildDiscountRulesPage 组装折扣规则列表与计价基准币种。
func (s *Service) BuildDiscountRulesPage(ctx context.Context, projects []projectcontract.ProjectResp, q *orderdto.DiscountPageQuery) (*orderdto.DiscountRulesPageResp, error) {
	projectArg := ""
	if q != nil {
		projectArg = q.Project
	}
	selected := projectcontract.PickSelected(projectArg, projects)

	view := &orderdto.DiscountRulesPageResp{
		Projects:        projects,
		SelectedProject: selected,
		BaseCurrency:    orderCurrency(),
	}
	if selected == "" {
		return view, nil
	}
	rules, err := s.ListDiscountRules(ctx, selected)
	if err != nil {
		return nil, err
	}
	view.Rules = rules
	return view, nil
}

// BuildDiscountRuleDrawer 组装新建/编辑折扣规则抽屉的数据（金额由分换算为基准币种主单位）。
func (s *Service) BuildDiscountRuleDrawer(ctx context.Context, projectID, editID string) (*orderdto.DiscountRuleDrawerResp, error) {
	projectID = strings.TrimSpace(projectID)
	editID = strings.TrimSpace(editID)
	if projectID == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	bogoEnabled := s.enabledFeatures(projectID, "").Has(projectcontract.FeatureBogo)
	view := &orderdto.DiscountRuleDrawerResp{
		ProjectID:    projectID,
		BaseCurrency: orderCurrency(),
		CondOptions:  discountCondOptions(),
		ActOptions:   discountActOptions(),
	}
	if !bogoEnabled {
		view.ActOptions = slices.DeleteFunc(view.ActOptions, func(o orderdto.DiscountOptionResp) bool { return o.Value == "bogo" })
	}
	if editID != "" {
		rules, err := s.ListDiscountRules(ctx, projectID)
		if err != nil {
			return nil, err
		}
		for _, r := range rules {
			if r.ID == editID {
				view.Editing = r
				break
			}
		}
		if view.Editing == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		for _, cn := range view.Editing.Conditions {
			vals := cn.Values
			if cn.Amount != nil && cn.Amount.Valid {
				vals = []string{money.CentsToYuanText(cn.Amount.Cents)}
			}
			view.CondRows = append(view.CondRows, orderdto.DiscountCondRowResp{Kind: cn.Kind, Unknown: cn.Option.Value == "", Values: strings.Join(vals, ",")})
		}
		for _, a := range view.Editing.Actions {
			valText := strconv.FormatInt(a.Value, 10)
			if a.Option.ValueKind == "amount" {
				valText = money.CentsToYuanText(a.Value)
			}
			row := orderdto.DiscountActRowResp{Kind: a.Kind, Unknown: a.Option.Value == "", Value: valText}
			if a.Kind == "bogo" {
				if !bogoEnabled {
					return nil, orderenums.Err(orderenums.ErrInvalidParam)
				}
				row.BuyQty = strconv.FormatInt(a.BuyQty, 10)
				row.GetQty = strconv.FormatInt(a.GetQty, 10)
				row.GetPct = strconv.FormatInt(a.GetPct, 10)
				if a.GetPct == 0 && !a.Invalid {
					row.GetPct = strconv.FormatInt(a.EffectiveGetPct, 10)
				}
			}
			view.ActRows = append(view.ActRows, row)
		}
	}
	if len(view.CondRows) == 0 {
		view.CondRows = append(view.CondRows, orderdto.DiscountCondRowResp{})
	}
	if len(view.ActRows) == 0 {
		view.ActRows = append(view.ActRows, orderdto.DiscountActRowResp{})
	}
	return view, nil
}

// SaveDiscountRuleFromForm 解析管理页抽屉表单（基准币种主单位转分）并保存折扣规则。
func (s *Service) SaveDiscountRuleFromForm(ctx context.Context, form *orderdto.DiscountRuleFormReq) error {
	if form == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	conds, err := parseDiscountFormConditions(form.CondKind, form.CondValues)
	if err != nil {
		return err
	}
	acts, err := parseDiscountFormActions(form.ActKind, form.ActValue, form.ActBuy, form.ActGet, form.ActGetPct)
	if err != nil {
		return err
	}
	status := 0
	if strings.TrimSpace(form.Status) == "1" {
		status = 1
	}
	priority, err := strconv.Atoi(strings.TrimSpace(form.Priority))
	if err != nil || priority <= 0 {
		priority = 100
	}
	return s.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{
		ID:          strings.TrimSpace(form.ID),
		ProjectID:   strings.TrimSpace(form.ProjectID),
		Name:        strings.TrimSpace(form.Name),
		Status:      status,
		Priority:    priority,
		Stackable:   form.Stackable == "1",
		StopFurther: form.StopFurther == "1",
		StartsAt:    strings.TrimSpace(form.StartsAt),
		EndsAt:      strings.TrimSpace(form.EndsAt),
		Conditions:  conds,
		Actions:     acts,
	})
}

func isMoneyConditionKind(kind string) bool {
	return discountConditions[kind].ValueKind == "amount"
}

func discountConditionAmount(kind string, values []string) *orderdto.DiscountConditionAmount {
	if !isMoneyConditionKind(kind) {
		return nil
	}
	if len(values) == 1 {
		cents, err := strconv.ParseInt(strings.TrimSpace(values[0]), 10, 64)
		if err == nil && cents >= 0 {
			return &orderdto.DiscountConditionAmount{Cents: cents, Valid: true}
		}
	}
	return &orderdto.DiscountConditionAmount{}
}

func validDiscountAction(option orderdto.DiscountOptionResp, a orderdto.DiscountRuleActionReq) bool {
	switch option.ValueKind {
	case "percent":
		return a.Value >= 1 && a.Value <= 100
	case "amount":
		return a.Value >= 0
	case "bogo":
		return a.BuyQty > 0 && a.GetQty > 0 && a.GetPct >= 0 && a.GetPct <= 100
	default:
		return option.Value == "free_shipping"
	}
}

func parseDiscountFormConditions(kinds, values []string) ([]orderdto.DiscountRuleConditionReq, error) {
	out := make([]orderdto.DiscountRuleConditionReq, 0, len(kinds))
	for i, kind := range kinds {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		var vals []string
		if i < len(values) {
			for _, v := range strings.Split(values[i], ",") {
				if t := strings.TrimSpace(v); t != "" {
					vals = append(vals, t)
				}
			}
		}
		if isMoneyConditionKind(kind) {
			if len(vals) != 1 {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			cents, ok := money.ParseYuanToCents(vals[0])
			if !ok {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			vals = []string{strconv.FormatInt(cents, 10)}
		}
		out = append(out, orderdto.DiscountRuleConditionReq{Kind: kind, Values: vals})
	}
	return out, nil
}

func parseDiscountFormActions(kinds, vals, buys, gets, pcts []string) ([]orderdto.DiscountRuleActionReq, error) {
	out := make([]orderdto.DiscountRuleActionReq, 0, len(kinds))
	// 动态表单保留隐藏字段占位。按原行号只读当前动作需要的字段，避免切换类型后沿用旧值。
	field := func(values []string, i int) string {
		if i >= len(values) {
			return ""
		}
		return strings.TrimSpace(values[i])
	}
	for i, kind := range kinds {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		act := orderdto.DiscountRuleActionReq{Kind: kind}
		option := discountActions[kind]
		var err error
		switch option.ValueKind {
		case "amount":
			var ok bool
			act.Value, ok = money.ParseYuanToCents(field(vals, i))
			if !ok {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
		case "percent":
			act.Value, err = strconv.ParseInt(field(vals, i), 10, 64)
		case "bogo":
			act.BuyQty, err = strconv.ParseInt(field(buys, i), 10, 64)
			if err == nil {
				act.GetQty, err = strconv.ParseInt(field(gets, i), 10, 64)
			}
			if pct := field(pcts, i); err == nil && pct != "" {
				act.GetPct, err = strconv.ParseInt(pct, 10, 64)
				if act.GetPct == 0 {
					return nil, orderenums.Err(orderenums.ErrInvalidParam)
				}
			}
		}
		if err != nil || !validDiscountAction(option, act) {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		out = append(out, act)
	}
	return out, nil
}

func discountOptionMap(opts []orderdto.DiscountOptionResp) map[string]orderdto.DiscountOptionResp {
	m := make(map[string]orderdto.DiscountOptionResp, len(opts))
	for _, o := range opts {
		m[o.Value] = o
	}
	return m
}

func discountCondOptions() []orderdto.DiscountOptionResp {
	return []orderdto.DiscountOptionResp{
		{Value: "min_subtotal", ValueKind: "amount", LabelKey: "drCondSub", LabelFallback: "订单金额满", PlaceholderKey: "drPhYuan", PlaceholderText: "如 199 或 99.5"},
		{Value: "min_items", LabelKey: "drCondItems", LabelFallback: "商品总件数满", PlaceholderKey: "drPhInt", PlaceholderText: "整数，如 3"},
		{Value: "products", LabelKey: "drCondProd", LabelFallback: "指定商品", PlaceholderKey: "drPhIDs", PlaceholderText: "商品 ID，多个逗号分隔"},
		{Value: "categories", LabelKey: "drCondCat", LabelFallback: "指定分类", PlaceholderKey: "drPhIDs", PlaceholderText: "分类 ID，多个逗号分隔"},
		{Value: "skus", LabelKey: "drCondSKU", LabelFallback: "指定 SKU", PlaceholderKey: "drPhSKUs", PlaceholderText: "SKU 编码，多个逗号分隔"},
		{Value: "user_roles", LabelKey: "drCondRole", LabelFallback: "会员角色", PlaceholderKey: "drPhRoles", PlaceholderText: "角色编码，多个逗号分隔"},
		{Value: "logged_in", LabelKey: "drCondLogin", LabelFallback: "是否登录", PlaceholderKey: "drPhBool", PlaceholderText: "填 1（已登录）或 0（游客）"},
		{Value: "first_order", LabelKey: "drCondFirst", LabelFallback: "首单专享", PlaceholderKey: "drPhBool", PlaceholderText: "填 1（仅首单）或 0"},
		{Value: "min_orders", LabelKey: "drCondOrders", LabelFallback: "历史最少订单数", PlaceholderKey: "drPhInt", PlaceholderText: "整数，如 2"},
		{Value: "min_spent", ValueKind: "amount", LabelKey: "drCondSpent", LabelFallback: "历史消费满", PlaceholderKey: "drPhYuan", PlaceholderText: "如 500 或 199.5"},
		{Value: "payment_method", LabelKey: "drCondPay", LabelFallback: "支付方式", PlaceholderKey: "drPhPay", PlaceholderText: "如 stripe / wechat / mock"},
		{Value: "shipping_country", LabelKey: "drCondCntry", LabelFallback: "收货国家/地区", PlaceholderKey: "drPhCntry", PlaceholderText: "2 位国家码，如 CN / US"},
		{Value: "shipping_province", LabelKey: "drCondProv", LabelFallback: "收货省/州", PlaceholderKey: "drPhProv", PlaceholderText: "省份名或代码，多个逗号分隔"},
		{Value: "weekday", LabelKey: "drCondWeek", LabelFallback: "星期几生效", PlaceholderKey: "drPhWeek", PlaceholderText: "1–7，多个逗号分隔（如 6,7）"},
		{Value: "date_range", LabelKey: "drCondDate", LabelFallback: "日期区间", PlaceholderKey: "drPhDate", PlaceholderText: "如 2026-12-01,2026-12-31"},
		{Value: "time_range", LabelKey: "drCondTime", LabelFallback: "每日时段", PlaceholderKey: "drPhTime", PlaceholderText: "如 09:00,18:00"},
	}
}

func discountActOptions() []orderdto.DiscountOptionResp {
	return []orderdto.DiscountOptionResp{
		{Value: "percent", ValueKind: "percent", LabelKey: "drActPct", LabelFallback: "百分比减免（%）", PlaceholderKey: "drPhPct", PlaceholderText: "1–100（填 10 即减 10%）"},
		{Value: "fixed", ValueKind: "amount", LabelKey: "drActFixed", LabelFallback: "固定立减", PlaceholderKey: "drPhYuan", PlaceholderText: "减免金额，如 20 或 9.9"},
		{Value: "free_shipping", LabelKey: "drActFreeShip", LabelFallback: "免运费", PlaceholderKey: "drPhNone", PlaceholderText: "无需填写数值"},
		{Value: "bogo", ValueKind: "bogo", LabelKey: "drActBogo", LabelFallback: "买赠 / 第N件折", PlaceholderKey: "drPhBogo", PlaceholderText: "填写右侧买量、赠量及折扣%"},
		{Value: "cheapest", ValueKind: "percent", LabelKey: "drActCheap", LabelFallback: "最低价商品折扣（%）", PlaceholderKey: "drPhPct", PlaceholderText: "1–100（对最低价行打折）"},
		{Value: "set_price", ValueKind: "amount", LabelKey: "drActPrice", LabelFallback: "一口价", PlaceholderKey: "drPhYuan", PlaceholderText: "封顶单价，如 99"},
	}
}
