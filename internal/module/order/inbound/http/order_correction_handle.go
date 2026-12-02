package orderhttp

import correctioncontract "go_wp/internal/module/correction/contract"

// RegisterOrderCorrections 向更正框架注册订单域的可冻结单据白名单。
// 完结订单只走白名单更正：更正后按本单冻结输入重算利润，不改出库单与库存流水。
func RegisterOrderCorrections(svc correctioncontract.Service) {
	if svc == nil {
		return
	}
	svc.Register(correctioncontract.DocSpec{
		Type: "order", Table: "orders",
		AllowedFields: []string{
			"ship_name", "ship_phone", "ship_province", "ship_city", "ship_district",
			"ship_address", "ship_zip", "remark", "unit_price_note",
			"customer_shipping_fee", "discount_amount", "fee_total", "refund_total",
		},
	})
	svc.Register(correctioncontract.DocSpec{
		Type: "outbound_order", Table: "inventory_outbound_orders",
		AllowedFields: []string{"carrier_name", "tracking_no", "shipping_cost", "remark"},
	})
}
