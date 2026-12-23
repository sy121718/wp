package inventoryservice

import (
	correction "go_wp/internal/module/correction/contract"
	inventorymodel "go_wp/internal/module/inventory/model"
)

func RegisterOutboundCorrections(svc correction.Service) {
	svc.Register(correction.DocSpec{Type: "outbound_order", WritePath: "/api/inventory/outbound/ship", Document: inventorymodel.CorrectionDocument{},
		Fields: map[string]correction.Field{"carrier_name": {}, "tracking_no": {}, "shipping_cost": {DecimalDigits: 14}, "remark": {}},
	})
}
