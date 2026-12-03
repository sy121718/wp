package orderhttp

import correctioncontract "go_wp/internal/module/correction/contract"

// RegisterOrderCorrections 向更正框架注册订单域的可冻结单据白名单。
// 完结订单只走白名单更正：更正金额/运费后按冻结输入重算利润（AfterCorrect 回调），
// 不改出库单与库存流水。白名单只列真实存在的列。
func RegisterOrderCorrections(svc correctioncontract.Service, recompute ProfitRecomputer) {
	if svc == nil {
		return
	}
	svc.Register(correctioncontract.DocSpec{
		Type: "order", Table: "orders",
		AllowedFields: []string{
			"ship_name", "ship_phone", "ship_province", "ship_city", "ship_district",
			"ship_address", "ship_zip", "remark",
			"customer_shipping_fee", "discount_amount", "base_total",
			"base_customer_shipping_fee", "fee_total", "refund_total",
		},
		AfterCorrect: recompute,
	})
	svc.Register(correctioncontract.DocSpec{
		Type: "outbound_order", Table: "inventory_outbound_orders",
		AllowedFields: []string{"carrier_name", "tracking_no", "shipping_cost", "remark"},
	})
}

// ProfitRecomputer 是更正订单金额后的利润重算回调（由订单服务实现）；
// 直接就是更正框架的 AfterCorrectHook，避免多一层适配。
type ProfitRecomputer interface {
	correctioncontract.AfterCorrectHook
}
