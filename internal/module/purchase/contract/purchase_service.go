package purchasecontract

import (
	"context"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/module/purchase/dto"
)

type PurchaseService interface {
	CreateSource(ctx context.Context, req *purchasedto.CreateSourceReq) (res *purchasedto.SourceResp, err error)
	UpdateSource(ctx context.Context, req *purchasedto.UpdateSourceReq) (res *purchasedto.SourceResp, err error)
	GetSource(ctx context.Context, req *purchasedto.GetSourceReq) (res *purchasedto.SourceResp, err error)
	ListSources(ctx context.Context, req *purchasedto.ListSourceReq) (list []*purchasedto.SourceResp, err error)
	CountSources(ctx context.Context, req *purchasedto.ListSourceReq) (n int64, err error)
	ListSourcesPage(ctx context.Context, req *purchasedto.ListSourceReq) (res *purchasedto.SourcePageResp, err error)
	DeleteSource(ctx context.Context, req *purchasedto.DeleteSourceReq) (err error)

	// BulkDeleteSources 在一个事务里删除多个货源：任一失败整批回滚。
	BulkDeleteSources(ctx context.Context, req *purchasedto.BulkDeleteSourceReq) error
	SourceSummary(ctx context.Context, req *purchasedto.SourceSummaryReq) (res *purchasedto.SourceSummaryResp, err error)

	CreatePurchaseOrder(ctx context.Context, req *purchasedto.CreatePurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error)
	UpdatePurchaseOrder(ctx context.Context, req *purchasedto.UpdatePurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error)
	GetPurchaseOrder(ctx context.Context, req *purchasedto.GetPurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error)

	// ThreeWayCompare 返回订购 / 到货 / 账单数对照（超容差仅提示不拦截）。
	ThreeWayCompare(ctx context.Context, projectID, orderID string) (*purchasedto.ThreeWayMatchView, error)

	// PurchaseDetailPage / PurchaseReceiptPage 聚合详情页与收货抽屉所需的页面数据：
	// 控制器只做绑定 → 调这里 → 出口，状态判定与取数不在控制器。
	PurchaseDetailPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq, projectID string,
		projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseDetailPageResp, error)
	// OrderFinancePanel 单次校验归属并返回关联非冲销账单与付款（按需页签加载）。
	OrderFinancePanel(ctx context.Context, projectID, orderID string) (*purchasedto.OrderFinancePanelResp, error)
	// OrderFinanceRecords 精确返回某采购单关联的非冲销账单与付款（按需页签加载）。
	OrderFinanceRecords(ctx context.Context, projectID, orderID string) ([]purchasedto.OrderBillView, []purchasedto.OrderPaymentView, error)
	// OrderReturnViews 返回某采购单关联的退货记录（按需页签加载）。
	OrderReturnViews(ctx context.Context, projectID, orderID string) ([]purchasedto.OrderReturnView, error)
	PurchaseReceiptPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq, projectID string,
		projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseReceiptPageResp, error)
	ListPurchaseOrders(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (list []*purchasedto.PurchaseOrderResp, err error)
	CountPurchaseOrders(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (n int64, err error)
	ListPurchaseOrdersPage(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (res *purchasedto.PurchaseOrderPageResp, err error)
	RegisterReceipt(ctx context.Context, req *purchasedto.RegisterReceiptReq) (res *purchasedto.ReceiptResp, err error)

	PlacePurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error)
	MarkPurchaseOrderException(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error)
	ResumePurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error)
	FinishPurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error)
	CancelPurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error)
	BulkCancelPurchaseOrders(ctx context.Context, req *purchasedto.PurchaseBulkCancelReq) error
	RegisterProductionInbound(ctx context.Context, req *purchasedto.ProductionInboundReq) (res *purchasedto.ReceiptResp, err error)

	// 采购退货：冻结单录错走更正，质量退回走退货（按原收货成本出库、冲减应付）。
	PurchaseReturnPage(ctx context.Context, req *purchasedto.PurchaseReturnQuery, projectID string) (*purchasedto.PurchaseReturnPageResp, error)
	SubmitPurchaseReturn(ctx context.Context, form *purchasedto.PurchaseReturnForm, operatorID, operatorName string) (string, error)
	ListPurchaseHistory(ctx context.Context, req *purchasedto.ListPurchaseHistoryReq) (list []*purchasedto.PurchaseHistoryResp, err error)
}
