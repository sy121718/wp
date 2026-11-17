package purchasehttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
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

// SetupPurchaseRoutes 挂采购 API：服务由应用启动层构造（库表、工程、库存批次端口、
// 成本价写回与主数据变更都在构造函数里给齐），这里只建句柄、声明路由。
func SetupPurchaseRoutes(api *mw.RouteGroup, svc purchasecontract.PurchaseService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/inventory")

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

// PurchaseConfig 是 purchase 模块构造自身所需的依赖。
type PurchaseConfig struct {
	DB *gorm.DB

	Projects    projectcontract.ProjectService
	Stock       purchasecontract.StockPort
	VariantCost productcontract.VariantCostPort
	MasterData  masterdatacontract.MasterDataService
}

// PurchaseModule 是 purchase 模块的装配结果。
type PurchaseModule struct {
	Service *purchaseservice.Service
}

// NewPurchaseModule 构造 purchase 服务。
func NewPurchaseModule(c PurchaseConfig) *PurchaseModule {
	return &PurchaseModule{
		Service: purchaseservice.NewService(c.DB, c.Projects, c.Stock, c.VariantCost, c.MasterData),
	}
}

// PurchaseSetupDeps 是挂载 purchase 入口时需要的平台句柄与页面读口。
type PurchaseSetupDeps struct {
	API        *mw.RouteGroup
	Registry   *mw.Registry
	AdminPages *gin.RouterGroup
	Stock      purchasecontract.StockPort
	Projects   projectcontract.ProjectService
	Catalog    purchasecontract.VariantCatalog
}

// Setup 挂载 purchase 的 API 与后台页面。
func (m *PurchaseModule) Setup(d PurchaseSetupDeps) {
	SetupPurchaseRoutes(d.API, m.Service)
	SetupPurchasePages(d.Registry, d.AdminPages, m.Service, d.Stock, d.Projects, d.Catalog)
}
