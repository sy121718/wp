package orderservice

import (
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/utils"

	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
)

// DiscountContext 是评估折扣规则所需的购物车与客户事实（由调用方一次性预取）。
type DiscountContext struct {
	ProjectID        string
	Now              time.Time
	UserID           uint64
	LoggedIn         bool
	UserRoles        []string
	OrderCount       int
	TotalSpent       int64
	Subtotal         int64
	ToOrderRate      *big.Rat // 主币 -> 订单币换算率；nil 表示同币（1:1）。
	PaymentMethod    string
	ShippingCountry  string
	ShippingProvince string
	ShippingCity     string
	ShippingZip      string
	Items            []DiscountItem
}

func (c *DiscountContext) fromBase(cents int64) int64 {
	if c == nil || c.ToOrderRate == nil || c.ToOrderRate.Sign() <= 0 || cents == 0 {
		return cents
	}
	return convertCents(cents, c.ToOrderRate)
}

// DiscountItem 是参与评估的一行商品。
type DiscountItem struct {
	ProductID   string
	VariantID   string
	SKU         string
	CategoryIDs []string
	Quantity    int
	UnitPrice   int64
	LineTotal   int64
}

// AppliedDiscount 是评估出的一条折扣结果。
type AppliedDiscount struct {
	RuleID         string
	RuleName       string
	Kind           string
	Amount         int64
	FreeShipping   bool
	ItemDiscounts  map[int]int64
	FreeQuantities map[int]int
}

func discountValues(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		var single string
		if json.Unmarshal(raw, &single) == nil && single != "" {
			return []string{single}
		}
		return nil
	}
	return out
}

func containsAny(have, want []string) bool {
	for _, w := range want {
		for _, h := range have {
			if strings.EqualFold(strings.TrimSpace(h), strings.TrimSpace(w)) {
				return true
			}
		}
	}
	return false
}

func valueInt(v []string) int64 {
	if len(v) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(v[0]), 10, 64)
	return n
}

func valueBool(v []string) bool {
	if len(v) == 0 {
		return false
	}
	s := strings.ToLower(strings.TrimSpace(v[0]))
	return s == "1" || s == "true" || s == "on" || s == "yes"
}

func (c *DiscountContext) totalQty() int {
	n := 0
	for _, it := range c.Items {
		n += it.Quantity
	}
	return n
}

// matchDiscountCondition 判断单条条件是否成立；未知 kind 一律不成立。
func matchDiscountCondition(c *DiscountContext, cond *ordermodel.DiscountConditionEntity) bool {
	vals := discountValues(cond.Values)
	switch cond.Kind {
	case "products":
		for _, it := range c.Items {
			if containsAny([]string{it.ProductID}, vals) {
				return true
			}
		}
		return false
	case "categories":
		for _, it := range c.Items {
			if containsAny(it.CategoryIDs, vals) {
				return true
			}
		}
		return false
	case "skus":
		for _, it := range c.Items {
			if containsAny([]string{it.SKU}, vals) {
				return true
			}
		}
		return false
	case "user_roles":
		return containsAny(c.UserRoles, vals)
	case "logged_in":
		return valueBool(vals) == c.LoggedIn
	case "first_order":
		return valueBool(vals) == (c.OrderCount == 0)
	case "min_orders":
		return int64(c.OrderCount) >= valueInt(vals)
	case "min_spent":
		return c.TotalSpent >= valueInt(vals)
	case "min_subtotal":
		return c.Subtotal >= c.fromBase(valueInt(vals))
	case "min_items":
		return int64(c.totalQty()) >= valueInt(vals)
	case "payment_method":
		return containsAny([]string{c.PaymentMethod}, vals)
	case "shipping_country":
		return containsAny([]string{c.ShippingCountry}, vals)
	case "shipping_province":
		return containsAny([]string{c.ShippingProvince}, vals)
	case "weekday":
		want := int64(c.Now.Weekday())
		if want == 0 {
			want = 7
		}
		for _, v := range vals {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n == want {
				return true
			}
		}
		return false
	case "date_range":
		if len(vals) < 2 {
			return false
		}
		from, to, err := utils.ParseDateRangeUTC(vals[0], vals[1])
		if err != nil {
			return false
		}
		to = to.Add(24*time.Hour - time.Nanosecond)
		return !c.Now.Before(from) && !c.Now.After(to)
	case "time_range":
		if len(vals) < 2 {
			return false
		}
		cur := c.Now.Format("15:04")
		return cur >= strings.TrimSpace(vals[0]) && cur <= strings.TrimSpace(vals[1])
	}
	return false
}

func matchDiscountConditions(c *DiscountContext, conds []*ordermodel.DiscountConditionEntity) bool {
	for _, cond := range conds {
		if cond == nil {
			return false
		}
		if !matchDiscountCondition(c, cond) {
			return false
		}
	}
	return true
}

// ruleItemFilter 从规则条件里找出「商品范围」条件（products/categories/skus），无则 nil（整单范围）。
func ruleItemFilter(conds []*ordermodel.DiscountConditionEntity) (products, categories, skus []string, scoped bool) {
	for _, cond := range conds {
		if cond == nil {
			continue
		}
		switch cond.Kind {
		case "products":
			products = append(products, discountValues(cond.Values)...)
			scoped = true
		case "categories":
			categories = append(categories, discountValues(cond.Values)...)
			scoped = true
		case "skus":
			skus = append(skus, discountValues(cond.Values)...)
			scoped = true
		}
	}
	return
}

func itemMatchesFilter(it DiscountItem, products, categories, skus []string) bool {
	if len(products) > 0 && containsAny([]string{it.ProductID}, products) {
		return true
	}
	if len(categories) > 0 && containsAny(it.CategoryIDs, categories) {
		return true
	}
	if len(skus) > 0 && containsAny([]string{it.SKU}, skus) {
		return true
	}
	return false
}

// 买赠件数可能超过浮点数能精确表示的范围，兼容存量字符串整数。
func discountGiftParams(raw json.RawMessage) (buy, get, pct int64, valid bool) {
	var params map[string]json.RawMessage
	if err := json.Unmarshal(raw, &params); err != nil {
		return 0, 0, 0, false
	}
	parse := func(value json.RawMessage) (int64, error) {
		text := string(value)
		if len(value) > 0 && value[0] == '"' {
			if err := json.Unmarshal(value, &text); err != nil {
				return 0, err
			}
		}
		return strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	}
	buy, buyErr := parse(params["buy_qty"])
	get, getErr := parse(params["get_qty"])
	var pctErr error
	if value, ok := params["get_percent"]; ok {
		pct, pctErr = parse(value)
	}
	return buy, get, pct, buyErr == nil && getErr == nil && pctErr == nil && buy > 0 && get > 0 && pct >= 0
}

func discountRuleActive(r *ordermodel.DiscountRuleEntity, now time.Time) bool {
	return r != nil && r.Status == 1 && (r.StartsAt == nil || !now.Before(*r.StartsAt)) &&
		(r.EndsAt == nil || !now.After(*r.EndsAt))
}

// EvaluateDiscountRules 评估规则集：按 priority 升序（rules 已排序），
// 命中条件后按动作算折扣；非 stackable 命中后停止继续评估。
func EvaluateDiscountRules(rules []*ordermodel.DiscountRuleEntity, c *DiscountContext) []AppliedDiscount {
	if c == nil {
		return nil
	}
	out := []AppliedDiscount{}
	// 维护各行剩余应付金额，使多条 stackable 规则按折上折计算而非基于原价线性叠加超过 100%。
	remaining := make([]int64, len(c.Items))
	for i, it := range c.Items {
		remaining[i] = it.LineTotal
	}
	for _, r := range rules {
		if !discountRuleActive(r, c.Now) {
			continue
		}
		if !matchDiscountConditions(c, r.Conditions) {
			continue
		}
		products, categories, skus, scoped := ruleItemFilter(r.Conditions)
		items := make([]int, 0, len(c.Items))
		for i, it := range c.Items {
			if !scoped || itemMatchesFilter(it, products, categories, skus) {
				items = append(items, i)
			}
		}
		if len(items) == 0 {
			continue
		}
		applied := false
		for _, a := range r.Actions {
			if a == nil {
				continue
			}
			ad := AppliedDiscount{RuleID: r.ID, RuleName: r.Name, Kind: a.Kind, ItemDiscounts: map[int]int64{}}
			switch a.Kind {
			case "percent":
				if a.Value < 1 || a.Value > 100 {
					continue
				}
				for _, i := range items {
					d := mulDivInt64(remaining[i], a.Value, 100)
					if d > 0 {
						ad.ItemDiscounts[i] += d
						ad.Amount += d
						remaining[i] -= d
					}
				}
			case "fixed":
				if a.Value <= 0 {
					continue
				}
				var total int64
				for _, i := range items {
					total += remaining[i]
				}
				amt := c.fromBase(a.Value)
				if amt > total {
					amt = total
				}
				if amt <= 0 || total <= 0 {
					continue
				}
				// 按行剩余金额比例摊分固定额，余数落到最后一个仍有剩余金额的行。
				var left int64
				lastIdx := -1
				for _, i := range items {
					if remaining[i] > 0 {
						lastIdx = i
					}
				}
				for _, i := range items {
					if remaining[i] <= 0 {
						continue
					}
					var share int64
					if i == lastIdx {
						share = amt - left
					} else {
						share = mulDivInt64(amt, remaining[i], total)
					}
					if share > remaining[i] {
						share = remaining[i]
					}
					left += share
					ad.ItemDiscounts[i] += share
					remaining[i] -= share
				}
				ad.Amount = left
			case "free_shipping":
				key := a.Params
				_ = key
				ad.FreeShipping = true
			case "bogo":
				applyBogoDiscount(c, items, remaining, a.Params, &ad)
			case "cheapest":
				pct := a.Value
				if pct < 1 || pct > 100 {
					continue
				}
				minIdx := -1
				var minLine int64
				for _, i := range items {
					if minIdx < 0 || remaining[i] < minLine {
						minIdx, minLine = i, remaining[i]
					}
				}
				if minIdx >= 0 {
					d := minLine * pct / 100
					ad.Amount = d
					ad.ItemDiscounts[minIdx] = d
					remaining[minIdx] -= d
				}
			case "set_price":
				price := c.fromBase(a.Value)
				if price < 0 {
					continue
				}
				for _, i := range items {
					if c.Items[i].UnitPrice > price {
						d := (c.Items[i].UnitPrice - price) * int64(c.Items[i].Quantity)
						if d > remaining[i] {
							d = remaining[i]
						}
						if d > 0 {
							ad.ItemDiscounts[i] += d
							ad.Amount += d
							remaining[i] -= d
						}
					}
				}
			default:
				continue
			}
			if ad.Amount > 0 || ad.FreeShipping {
				out = append(out, ad)
				applied = true
			}
		}
		if applied && !r.Stackable {
			break
		}
		if applied && r.StopFurther {
			break
		}
	}
	return out
}

// applyBogoDiscount 按实际赠送件数逐行消耗最低价商品，不把全部赠品挤在一行。
func applyBogoDiscount(c *DiscountContext, items []int, remaining []int64, params json.RawMessage, ad *AppliedDiscount) {
	buy, get, rawPct, valid := discountGiftParams(params)
	if !valid {
		return
	}
	pct := discountGiftPercent(rawPct)
	eligible := make([]int, 0, len(items))
	quantity := new(big.Int)
	for _, i := range items {
		if c.Items[i].Quantity <= 0 || remaining[i] < 0 {
			continue
		}
		eligible = append(eligible, i)
		quantity.Add(quantity, big.NewInt(int64(c.Items[i].Quantity)))
	}
	group := new(big.Int).Add(big.NewInt(buy), big.NewInt(get))
	gifts := new(big.Int).Div(quantity, group)
	gifts.Mul(gifts, big.NewInt(get))
	if gifts.Sign() == 0 {
		return
	}
	// 保持既有按商品单价选赠品的规则；同价时沿用输入顺序。
	sort.SliceStable(eligible, func(i, j int) bool {
		return c.Items[eligible[i]].UnitPrice < c.Items[eligible[j]].UnitPrice
	})
	for _, i := range eligible {
		qty := big.NewInt(int64(c.Items[i].Quantity))
		take := new(big.Int).Set(qty)
		if gifts.Cmp(take) < 0 {
			take.Set(gifts)
		}
		// 以前序动作后的行余额为基数，保持折上折；全程整数计算避免乘法溢出。
		amount := new(big.Int).Mul(big.NewInt(remaining[i]), take)
		amount.Mul(amount, big.NewInt(pct))
		amount.Div(amount, new(big.Int).Mul(qty, big.NewInt(100)))
		discount := amount.Int64() // take <= qty 且 pct <= 100，结果不超过 int64 行余额。
		if discount > 0 {
			if ad.FreeQuantities == nil {
				ad.FreeQuantities = map[int]int{}
			}
			if pct == 100 {
				ad.FreeQuantities[i] = int(take.Int64())
			} else {
				ad.FreeQuantities[i] = 0
			}
			ad.ItemDiscounts[i] = discount
			ad.Amount += discount
			remaining[i] -= discount
		}
		gifts.Sub(gifts, take)
		if gifts.Sign() == 0 {
			break
		}
	}
}

// 未指定比例时赠品全免。BUG-443 要求仅对存量超限值封顶，新增和修改仍拒绝超过 100。
func discountGiftPercent(pct int64) int64 {
	if pct == 0 || pct > 100 {
		return 100
	}
	return pct
}
