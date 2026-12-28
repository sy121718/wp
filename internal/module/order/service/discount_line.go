package orderservice

import (
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
	"math"
	"sort"
)

// remainingDiscountShares 只分配仍有应付金额的行，复用精确分摊且不改变商品基价。
func remainingDiscountShares(items []*ordermodel.OrderItemEntity, amount int64) []int64 {
	copies := make([]*ordermodel.OrderItemEntity, 0, len(items))
	var total int64
	for _, item := range items {
		copies = append(copies, &ordermodel.OrderItemEntity{LineSubtotal: item.LineSubtotal - item.LineDiscount})
		total += item.LineSubtotal - item.LineDiscount
	}
	allocateLineDiscounts(copies, total, amount)
	result := make([]int64, len(items))
	for i, item := range copies {
		result[i] = item.LineDiscount
	}
	return result
}
func allocateFrozenOrderDiscounts(d *orderDraft, membership int64) (int64, error) {
	if d.couponAssessment != nil {
		if err := allocateCouponDiscounts(d.items, d.couponAssessment, d.couponDiscount); err != nil {
			return 0, err
		}
	} else {
		allocateLineDiscounts(d.items, d.subtotal, d.couponDiscount)
		for _, item := range d.items {
			item.CouponDiscount = item.LineDiscount
			item.CouponSnapshot = json.RawMessage("{}")
		}
	}
	members := remainingDiscountShares(d.items, membership)
	rules := make([][]orderdto.RuleLineDiscount, len(d.items))
	for i, item := range d.items {
		item.MembershipDiscount = members[i]
		item.RuleDiscount = 0
		item.LineDiscount += members[i]
	}
	var ruleTotal int64
	for n := range d.rulesApplied {
		applied := &d.rulesApplied[n]
		applied.Amount = 0
		actual := map[int]int64{}
		for i, value := range applied.ItemDiscounts {
			if i < 0 || i >= len(d.items) || value < 0 {
				return 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			item := d.items[i]
			amount := min64(value, item.LineSubtotal-item.LineDiscount)
			if amount <= 0 {
				continue
			}
			item.LineDiscount += amount
			item.RuleDiscount += amount
			applied.Amount += amount
			actual[i] = amount
			fact := orderdto.RuleLineDiscount{RuleID: applied.RuleID, RuleName: applied.RuleName, Kind: applied.Kind, Amount: amount}
			if free, ok := applied.FreeQuantities[i]; ok {
				fact.FreeQuantity = &free
			}
			rules[i] = append(rules[i], fact)
		}
		applied.ItemDiscounts = actual
		ruleTotal += applied.Amount
	}
	for i, item := range d.items {
		item.LineTotal = item.LineSubtotal - item.LineDiscount
		fact := orderdto.DiscountLineSnapshot{Quantity: item.Quantity, UnitPrice: item.UnitPrice, CouponDiscount: item.CouponDiscount, MembershipDiscount: item.MembershipDiscount, Rules: rules[i]}
		raw, err := json.Marshal(fact)
		if err != nil {
			return 0, err
		}
		item.DiscountSnapshot = raw
	}
	return ruleTotal, nil
}

func frozenLineDiscounts(item *ordermodel.OrderItemEntity, quantity int, unitPrice int64) (coupon, member, rule int64, details []orderdto.RuleLineDiscount, err error) {
	bad := func() error { return orderenums.Err(orderenums.ErrDiscountFrozen) }
	if quantity < 1 || unitPrice < 0 || item.LineSubtotal < 0 || item.CouponDiscount < 0 || item.MembershipDiscount < 0 || item.RuleDiscount < 0 || item.LineDiscount < 0 || item.LineDiscount > item.LineSubtotal {
		err = bad()
		return
	}
	if item.LineDiscount == 0 {
		return
	}
	if len(item.DiscountSnapshot) == 0 || quantity > item.Quantity || unitPrice != item.UnitPrice {
		err = bad()
		return
	}
	var fact orderdto.DiscountLineSnapshot
	if json.Unmarshal(item.DiscountSnapshot, &fact) != nil || fact.Quantity < 1 || fact.Quantity < item.Quantity || fact.UnitPrice != item.UnitPrice || fact.CouponDiscount < 0 || fact.MembershipDiscount < 0 {
		err = bad()
		return
	}
	originalSubtotal, ok := checkedMulInt64(fact.UnitPrice, int64(fact.Quantity))
	if !ok || fact.CouponDiscount > originalSubtotal || fact.MembershipDiscount > originalSubtotal-fact.CouponDiscount {
		err = bad()
		return
	}
	originalDiscount := fact.CouponDiscount + fact.MembershipDiscount
	for _, value := range fact.Rules {
		if value.Amount < 0 || value.Amount > originalSubtotal-originalDiscount {
			err = bad()
			return
		}
		originalDiscount += value.Amount
	}
	// 按累计边界分配缩量后的尾分，总额沿冻结总优惠缩放，避免原零元行减量后出现应付一分。
	coupon = mulDivInt64(fact.CouponDiscount, int64(quantity), int64(fact.Quantity))
	cumulative := fact.CouponDiscount + fact.MembershipDiscount
	allocated := mulDivInt64(cumulative, int64(quantity), int64(fact.Quantity))
	member = allocated - coupon
	for _, value := range fact.Rules {
		cumulative += value.Amount
		next := mulDivInt64(cumulative, int64(quantity), int64(fact.Quantity))
		value.Amount = next - allocated
		allocated = next
		rule += value.Amount
		if value.Amount > 0 {
			details = append(details, value)
		}
	}

	return
}
func validateFrozenOrderDiscounts(head *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity) error {
	var coupon, member, rules int64
	for _, item := range items {
		c, m, r, _, err := frozenLineDiscounts(item, item.Quantity, item.UnitPrice)
		if err != nil {
			return err
		}
		if c > math.MaxInt64-m || c+m > math.MaxInt64-r || c != item.CouponDiscount || m != item.MembershipDiscount || r != item.RuleDiscount || c+m+r != item.LineDiscount {
			return orderenums.Err(orderenums.ErrDiscountFrozen)
		}
		if c > math.MaxInt64-coupon || m > math.MaxInt64-member || r > math.MaxInt64-rules {
			return orderenums.Err(orderenums.ErrDiscountFrozen)
		}
		coupon += c
		member += m
		rules += r
	}
	if coupon > math.MaxInt64-member || coupon+member > math.MaxInt64-rules || coupon != head.DiscountTotal || member != head.MembershipDiscountTotal || coupon+member+rules != head.DiscountAmount {
		return orderenums.Err(orderenums.ErrDiscountFrozen)
	}
	return nil
}
func summarizeFrozenDiscounts(items []*ordermodel.OrderItemEntity) (coupon, member, rules int64, raw json.RawMessage, err error) {
	values := map[string]*ordermodel.OrderDiscountDetailEntity{}
	for _, item := range items {
		if item.CouponDiscount > math.MaxInt64-coupon || item.MembershipDiscount > math.MaxInt64-member || item.RuleDiscount > math.MaxInt64-rules {
			err = orderenums.Err(orderenums.ErrDiscountFrozen)
			return
		}
		coupon += item.CouponDiscount
		member += item.MembershipDiscount
		rules += item.RuleDiscount
		_, _, _, details, e := frozenLineDiscounts(item, item.Quantity, item.UnitPrice)
		if e != nil {
			err = e
			return
		}
		for _, line := range details {
			key := line.RuleID + ":" + line.Kind
			fact := values[key]
			if fact == nil {
				fact = &ordermodel.OrderDiscountDetailEntity{RuleID: line.RuleID, RuleName: line.RuleName, Kind: line.Kind}
				values[key] = fact
			}
			fact.Amount += line.Amount
		}
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	list := make([]*ordermodel.OrderDiscountDetailEntity, 0, len(keys))
	for _, key := range keys {
		list = append(list, values[key])
	}
	raw, err = json.Marshal(list)
	return
}
