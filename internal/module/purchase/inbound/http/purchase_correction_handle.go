package purchasehttp

import correctioncontract "go_wp/internal/module/correction/contract"

// RegisterPurchaseCorrections 向更正框架注册采购域的可冻结单据白名单。
// 白名单之外的字段一律拒绝；金额类更正差额进采购差异，不回改库存成本。
func RegisterPurchaseCorrections(svc correctioncontract.Service) {
	if svc == nil {
		return
	}
	svc.Register(correctioncontract.DocSpec{
		Type: "purchase_order", Table: "inventory_purchase_orders",
		AllowedFields: []string{"remark", "shipping_fee", "tax_fee", "other_fee", "expected_at"},
	})
	svc.Register(correctioncontract.DocSpec{
		Type: "purchase_receipt", Table: "inventory_purchase_receipts",
		AllowedFields: []string{"remark"},
	})
	svc.Register(correctioncontract.DocSpec{
		Type: "purchase_bill", Table: "inventory_purchase_bills",
		AllowedFields: []string{"remark"},
	})
	svc.Register(correctioncontract.DocSpec{
		Type: "purchase_payment", Table: "inventory_purchase_payments",
		AllowedFields: []string{"remark", "method"},
	})
}
