package purchasehttp

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	inventorycontract "go_wp/internal/module/inventory/contract"
	purchasestock "go_wp/internal/module/inventory/outbound/purchasestock"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/wiring"
)

type Handle struct {
	svc purchasecontract.PurchaseService
}

func NewHandle(svc purchasecontract.PurchaseService) *Handle { return &Handle{svc: svc} }

func (h *Handle) CreateSource(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.CreateSourceReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreateSource(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateSource(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.UpdateSourceReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.UpdateSource(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetSource(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.GetSourceReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.GetSource(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusNotFound, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDetailSuccess, res)
}

func (h *Handle) ListSources(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.ListSourceReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	list, err := h.svc.ListSources(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

func (h *Handle) DeleteSource(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.DeleteSourceReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	req.OperatorID = operatorFromContext(c)
	if err := h.svc.DeleteSource(c.Request.Context(), req); err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDeleteSuccess, nil)
}

func (h *Handle) SourceSummary(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.SourceSummaryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.SourceSummary(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, res)
}

func (h *Handle) CreatePurchaseOrder(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.CreatePurchaseOrderReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.CreatePurchaseOrder(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdatePurchaseOrder(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.UpdatePurchaseOrderReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.UpdatePurchaseOrder(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetPurchaseOrder(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.GetPurchaseOrderReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.GetPurchaseOrder(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusNotFound, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDetailSuccess, res)
}

func (h *Handle) ListPurchaseOrders(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.ListPurchaseOrderReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	list, err := h.svc.ListPurchaseOrders(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

func (h *Handle) RegisterReceipt(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.RegisterReceiptReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.RegisterReceipt(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgReceiptSuccess, res)
}

func (h *Handle) RegisterProductionInbound(c *gin.Context) {
	req, err := binding.ParseJSON[purchasedto.ProductionInboundReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.RegisterProductionInbound(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgReceiptSuccess, res)
}

func (h *Handle) ListPurchaseHistory(c *gin.Context) {
	req, err := binding.ParseQuery[purchasedto.ListPurchaseHistoryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	list, err := h.svc.ListPurchaseHistory(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

func init() {
	wiring.Register[purchasecontract.PurchaseService](purchasecontract.CapPurchaseService, SetupPurchaseRoutes)
}

// SetupPurchaseRoutes 是采购模块唯一入口：用库存的库存读模型与批次写入构造采购侧库存
// 端口，挂 API 与后台页面组，交出采购能力。
//
// 采购侧库存端口进货时要用具体的库存 service，因此由库存模块交出只读 / 批次能力，
// 本模块用它们构造 purchasestock 适配器（适配器跟着使用方走）。成本价写回、主数据
// 变更记录与商品变体下拉会反向取用本模块或被本模块取用，延迟到 Resolve 阶段接线。
func SetupPurchaseRoutes(caps *wiring.Caps) purchasecontract.PurchaseService {
	db := wiring.DB(caps)
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	inventory := wiring.Must[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)

	lookup, ok := inventory.(inventorycontract.ProductStockLookup)
	if !ok {
		panic("库存模块未实现库存只读端口（ProductStockLookup）")
	}
	batch, ok := inventory.(inventorycontract.BatchStockWriter)
	if !ok {
		panic("库存模块未实现带批次的库存变动端口（BatchStockWriter）")
	}
	stock := purchasestock.New(inventory, lookup, batch)

	svc := purchaseservice.NewService(purchasemodel.NewModel(db), project)
	if stock != nil {
		svc.SetStock(stock)
	}
	var purchaseSvc purchasecontract.PurchaseService = svc
	handle := NewHandle(purchaseSvc)

	g := wiring.AuthorizedAPI(caps).Group("/inventory")

	g.GET("/source/list", handle.ListSources)
	g.GET("/source/get", handle.GetSource)
	g.GET("/source/summary", handle.SourceSummary)
	g.POST("/source/create", handle.CreateSource)
	g.POST("/source/update", handle.UpdateSource)
	g.POST("/source/delete", handle.DeleteSource)

	g.GET("/purchase/list", handle.ListPurchaseOrders)
	g.GET("/purchase/get", handle.GetPurchaseOrder)
	g.GET("/purchase/history", handle.ListPurchaseHistory)
	g.POST("/purchase/create", handle.CreatePurchaseOrder)
	g.POST("/purchase/update", handle.UpdatePurchaseOrder)
	g.POST("/purchase/receipt", handle.RegisterReceipt)
	g.POST("/purchase/production", handle.RegisterProductionInbound)

	SetupPurchasePages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), purchaseSvc, stock, project)

	// 成本价写回：采购入库把成本价写回商品变体（必需）。
	wiring.Require[productcontract.VariantCostPort](caps, productcontract.CapProductService,
		"采购入库成本价写回商品变体", func(port productcontract.VariantCostPort) error {
			setter, ok := purchaseSvc.(interface {
				SetVariantCost(productcontract.VariantCostPort)
			})
			if !ok {
				return errors.New("采购模块未提供成本价端口注入点（SetVariantCost）")
			}
			setter.SetVariantCost(port)
			return nil
		})

	// 主数据变更记录：采购单据的供应商 / 仓库等主数据引用变更要留痕（必需）。
	wiring.Require[masterdatacontract.MasterDataService](caps, masterdatacontract.CapMasterDataService,
		"采购单据的主数据变更记录", func(changes masterdatacontract.MasterDataService) error {
			setter, ok := purchaseSvc.(interface {
				SetMasterDataChanges(masterdatacontract.MasterDataService)
			})
			if !ok {
				return errors.New("采购模块未提供主数据变更记录注入点（SetMasterDataChanges）")
			}
			setter.SetMasterDataChanges(changes)
			return nil
		})

	// 商品→变体下拉：采购后台页面按它填变体选项（可选，缺了只退化）。
	wiring.Opt[productcontract.ProductService](caps, productcontract.CapProductService,
		"采购后台页面的商品→变体下拉", func(products productcontract.ProductService) error {
			variants, ok := products.(productcontract.VariantOptionsReader)
			if !ok {
				return errors.New("商品契约未实现 VariantOptionsReader（两处接口不同步）")
			}
			bareSKUs, ok := wiring.Try[inventorycontract.StockSKUReader](caps, inventorycontract.CapInventoryService)
			if !ok {
				return errors.New("库存契约未实现 StockSKUReader（两处接口不同步）")
			}
			SetVariantCatalog(purchasestock.NewCatalog(variants, bareSKUs))
			return nil
		})

	caps.Provide(purchasecontract.CapPurchaseService, purchaseSvc)
	return purchaseSvc
}
