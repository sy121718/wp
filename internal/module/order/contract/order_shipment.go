package ordercontract

import (
	"context"

	orderdto "go_wp/internal/module/order/dto"
)

type ShipmentService interface {
	ShipOrder(ctx context.Context, req *orderdto.ShipOrderReq) (res *orderdto.ShipmentResp, err error)

	ListShipments(ctx context.Context, req *orderdto.ListShipmentReq) (list []*orderdto.ShipmentResp, err error)

	ListPendingShip(ctx context.Context, req *orderdto.PendingShipReq) (res *orderdto.PendingShipPageResp, err error)

	BuildShipForm(ctx context.Context, req *orderdto.ListShipmentReq) (form *orderdto.ShipForm, err error)

	ListCarriers(ctx context.Context, req *orderdto.ListCarrierReq) (list []*orderdto.CarrierResp, err error)

	CreateCarrier(ctx context.Context, req *orderdto.CarrierCreateReq) (res *orderdto.CarrierResp, err error)

	UpdateCarrier(ctx context.Context, req *orderdto.CarrierUpdateReq) (res *orderdto.CarrierResp, err error)

	// DeleteCarrier 在历史发货单未引用时删除承运商；有引用则报 ErrCarrierInUse，提示改为停用。
	DeleteCarrier(ctx context.Context, req *orderdto.CarrierDeleteReq) error

	// BulkUpdateCarrierStatus 批量启用/停用承运商。
	BulkUpdateCarrierStatus(ctx context.Context, req *orderdto.CarrierBulkStatusReq) (int64, error)

	// BulkDeleteCarriers 批量删除未被历史发货单引用的承运商，有引用的自动跳过。
	BulkDeleteCarriers(ctx context.Context, req *orderdto.CarrierBulkDeleteReq) (deleted, skipped int, err error)
}
