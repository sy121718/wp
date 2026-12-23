package purchaseservice

import (
	correction "go_wp/internal/module/correction/contract"
	model "go_wp/internal/module/purchase/model"
)

func RegisterPurchaseCorrections(svc correction.Service) {
	const update = "/api/inventory/purchase/update"
	money := correction.Field{DecimalDigits: 12}
	svc.Register(correction.DocSpec{Type: "purchase_order", WritePath: update, Document: model.CorrectionDocument(model.PurchaseOrderEntity{}.TableName()),
		Fields: map[string]correction.Field{"remark": {}, "shipping_fee": money, "tax_fee": money, "other_fee": money, "expected_at": {Timestamp: true}},
	})
	svc.Register(correction.DocSpec{Type: "purchase_receipt", WritePath: "/api/inventory/purchase/receipt", Document: model.CorrectionDocument(model.ReceiptEntity{}.TableName()),
		Fields: map[string]correction.Field{"remark": {}},
	})
	svc.Register(correction.DocSpec{Type: "purchase_bill", WritePath: update, Document: model.CorrectionDocument(model.BillEntity{}.TableName()),
		Fields: map[string]correction.Field{"remark": {}},
	})
	svc.Register(correction.DocSpec{Type: "purchase_payment", WritePath: update, Document: model.CorrectionDocument(model.PaymentEntity{}.TableName()),
		Fields: map[string]correction.Field{"remark": {}, "method": {}},
	})
}
