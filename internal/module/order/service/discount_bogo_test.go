package orderservice

import (
	"math"
	"testing"
	"time"

	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
)

func TestBogoAllocatesActualGiftQuantities(t *testing.T) {
	cases := []struct {
		name       string
		items      []DiscountItem
		params     string
		conditions []*ordermodel.DiscountConditionEntity
		prefix     []*ordermodel.DiscountActionEntity
		want       int64
		lines      map[int]int64
	}{
		{name: "合法零比例按默认全免", items: []DiscountItem{{Quantity: 2, UnitPrice: 100, LineTotal: 200}}, params: `{"buy_qty":1,"get_qty":1,"get_percent":0}`, want: 100, lines: map[int]int64{0: 100}},
		{name: "负比例不能全免", items: []DiscountItem{{Quantity: 2, UnitPrice: 100, LineTotal: 200}}, params: `{"buy_qty":1,"get_qty":1,"get_percent":-1}`},
		{name: "损坏的比例不能全免", items: []DiscountItem{{Quantity: 2, UnitPrice: 100, LineTotal: 200}}, params: `{"buy_qty":1,"get_qty":1,"get_percent":"1x"}`},
		{name: "最低价行数量不足时继续选择下一行", items: []DiscountItem{{Quantity: 1, UnitPrice: 100, LineTotal: 100}, {Quantity: 2, UnitPrice: 200, LineTotal: 400}}, params: `{"buy_qty":1,"get_qty":2}`, want: 300, lines: map[int]int64{0: 100, 1: 200}},
		{name: "同价多行多轮", items: []DiscountItem{{Quantity: 1, UnitPrice: 100, LineTotal: 100}, {Quantity: 3, UnitPrice: 100, LineTotal: 300}}, params: `{"buy_qty":1,"get_qty":1}`, want: 200, lines: map[int]int64{0: 100, 1: 100}},
		{name: "按单价而非行总额选赠品", items: []DiscountItem{{Quantity: 4, UnitPrice: 100, LineTotal: 400}, {Quantity: 2, UnitPrice: 200, LineTotal: 400}}, params: `{"buy_qty":1,"get_qty":1}`, want: 300, lines: map[int]int64{0: 300}},
		{name: "未满足整组不赠送", items: []DiscountItem{{Quantity: 2, UnitPrice: 100, LineTotal: 200}}, params: `{"buy_qty":2,"get_qty":1}`, want: 0},
		{name: "商品范围以外不凑件数", items: []DiscountItem{{ProductID: "eligible", Quantity: 2, UnitPrice: 100, LineTotal: 200}, {ProductID: "other", Quantity: 4, UnitPrice: 1, LineTotal: 4}}, params: `{"buy_qty":1,"get_qty":1}`, conditions: []*ordermodel.DiscountConditionEntity{{Kind: "products", Values: json.RawMessage(`["eligible"]`)}}, want: 100, lines: map[int]int64{0: 100}},
		{name: "赠品百分比按整数分取整", items: []DiscountItem{{Quantity: 1, UnitPrice: 101, LineTotal: 101}, {Quantity: 2, UnitPrice: 203, LineTotal: 406}}, params: `{"buy_qty":1,"get_qty":2,"get_percent":50}`, want: 151, lines: map[int]int64{0: 50, 1: 101}},
		{name: "前序折扣后按剩余金额赠送", items: []DiscountItem{{Quantity: 1, UnitPrice: 100, LineTotal: 100}, {Quantity: 2, UnitPrice: 200, LineTotal: 400}}, params: `{"buy_qty":1,"get_qty":2}`, prefix: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 50}}, want: 150, lines: map[int]int64{0: 50, 1: 100}},
		{name: "已有全免不追加折扣", items: []DiscountItem{{Quantity: 1, UnitPrice: 100, LineTotal: 100}, {Quantity: 2, UnitPrice: 200, LineTotal: 400}}, params: `{"buy_qty":1,"get_qty":2}`, prefix: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 100}}, want: 0},
		{name: "最大整数分不经浮点或溢出", items: []DiscountItem{{Quantity: 2, UnitPrice: math.MaxInt64 / 2, LineTotal: math.MaxInt64 - 1}}, params: `{"buy_qty":1,"get_qty":1,"get_percent":99}`, want: 4565569158243114023, lines: map[int]int64{0: 4565569158243114023}},
		{name: "大买赠件数相加不溢出", items: []DiscountItem{{Quantity: 2, UnitPrice: 100, LineTotal: 200}}, params: `{"buy_qty":9223372036854775807,"get_qty":9223372036854775807}`, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actions := append([]*ordermodel.DiscountActionEntity{}, tc.prefix...)
			actions = append(actions, &ordermodel.DiscountActionEntity{Kind: "bogo", Params: json.RawMessage(tc.params)})
			rules := []*ordermodel.DiscountRuleEntity{{ID: "r", Status: 1, Stackable: true, Conditions: tc.conditions, Actions: actions}}
			out := EvaluateDiscountRules(rules, &DiscountContext{Now: time.Now(), Items: tc.items})
			var bogo *AppliedDiscount
			for i := range out {
				if out[i].Kind == "bogo" {
					bogo = &out[i]
				}
			}
			if tc.want == 0 {
				if bogo != nil {
					t.Fatalf("不应产生赠品折扣: %+v", bogo)
				}
				return
			}
			if bogo == nil || bogo.Amount != tc.want {
				t.Fatalf("赠品折扣=%+v，期望金额=%d", bogo, tc.want)
			}
			var total int64
			for i, amount := range bogo.ItemDiscounts {
				if amount != tc.lines[i] || amount < 0 || amount > tc.items[i].LineTotal {
					t.Fatalf("第 %d 行折扣=%d，期望=%d", i, amount, tc.lines[i])
				}
				total += amount
			}
			for i, want := range tc.lines {
				if bogo.ItemDiscounts[i] != want {
					t.Fatalf("缺少第 %d 行折扣=%d", i, want)
				}
			}
			if total != bogo.Amount {
				t.Fatalf("行折扣合计 %d != 总折扣 %d", total, bogo.Amount)
			}
		})
	}
}
