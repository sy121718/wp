package orderhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	// PendingShipPageTemplate 是待发货页模板。
	PendingShipPageTemplate = "admin/order/order_pending_ship.html"
	// ShipFormPageTemplate 是发货表单片段模板。
	ShipFormPageTemplate = "admin/order/order_ship_form.html"
	// OrderCarriersPageTemplate 是承运商页模板。
	OrderCarriersPageTemplate = "admin/order/order_carriers.html"

	pendingShipPath   = "/admin/orders/pending-ship"
	shipFormPath      = "/admin/orders/ship-form"
	orderCarriersPath = "/admin/order-carriers"
)

// ------------------------------------------------------------ 发货数据接口

// ShipOrder 发货（HTML 片段出口）。
func (h *Handle) ShipOrder(c *gin.Context) {
	req, ok := shipOrderForm(c)
	if !ok {
		return
	}
	if _, err := h.svc.ShipOrder(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordShipped")
}

// shipOrderForm 绑定发货表单：普通字段与三个平行行数组都走显式表单入口，
// 行数组由 ShipOrderReq.BindForm 按出现顺序配对成 []ShipLineReq；
// 操作人身份只从会话取。
func shipOrderForm(c *gin.Context) (*orderdto.ShipOrderReq, bool) {
	req, err := binding.ParseForm[orderdto.ShipOrderReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return nil, false
	}
	id, name := operatorFromContext(c)
	req.OperatorID, req.OperatorName = int64(id), name
	return req, true
}

// ListShipments 列出发货单（JSON 数据出口）。
func (h *Handle) ListShipments(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	list, err := h.svc.ListShipments(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, list)
}

// ListPendingShip 列出待发货（JSON 数据出口）。
func (h *Handle) ListPendingShip(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.PendingShipReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.ListPendingShip(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ShipForm 取发货表单（JSON 数据出口）。
func (h *Handle) ShipForm(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	form, err := h.svc.BuildShipForm(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, form)
}

// ListCarriers 列出承运商（JSON 数据出口）。
func (h *Handle) ListCarriers(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ListCarrierReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	list, err := h.svc.ListCarriers(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, list)
}

// CreateCarrier 新建承运商（HTML 片段出口）。
func (h *Handle) CreateCarrier(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierCreateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.CreateCarrier(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordCarrierSaved")
}

// UpdateCarrier 更新承运商（HTML 片段出口）。
func (h *Handle) UpdateCarrier(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierUpdateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.UpdateCarrier(c.Request.Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	orderWriteOK(c, "ordCarrierSaved")
}

// GetCurrencyRate 取汇率（JSON 数据出口）。
func (h *Handle) GetCurrencyRate(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.GetRateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.GetRate(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, 400, "order", err)
		return
	}
	response.Success(c, res)
}

// SetCurrencyRate 设置汇率（HTML 片段出口）。
func (h *Handle) SetCurrencyRate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.SetRateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	res, err := h.svc.SetRate(c.Request.Context(), req)
	if err != nil {
		response.ErrorAuto(c, 400, "order", err)
		return
	}
	response.Success(c, res)
}

// ------------------------------------------------------------ 发货后台页面

// PendingShipPageView 是待发货页的渲染数据。
type PendingShipPageView struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Rows  []*orderdto.PendingShipRow
	Total int64

	FilterKeyword string

	LoadFailed bool
	LoadError  string

	Page  int
	Limit int

	Base string
}

func (v PendingShipPageView) Paging() pagination.Page {
	return pagination.Page{Total: v.Total, Page: v.Page, Limit: v.Limit, Base: v.Base}
}

// CarrierListPageView 是承运商页的渲染数据。
type CarrierListPageView struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Carriers []*orderdto.CarrierResp

	LoadFailed bool
	LoadError  string
}

// ShipFormFragmentView 是发货表单片段（抽屉内容）的视图形状。
//
// 这里不往 data 里塞 "t"：RenderBare 已经注入 t/tf/tn/lang，重复接线会让
// 「取词从哪来」出现第二个答案。
type ShipFormFragmentView struct {
	Form      *orderdto.ShipForm
	CSRFToken string
}

type orderShipmentPageHandle struct {
	svc      ordercontract.OrderService
	projects projectcontract.ProjectService
}

// NewOrderShipmentPageHandle 构造发货页面控制器。
func NewOrderShipmentPageHandle(svc ordercontract.OrderService, projects projectcontract.ProjectService) *orderShipmentPageHandle {
	return &orderShipmentPageHandle{svc: svc, projects: projects}
}

// PendingShipPage 渲染待发货页。
func (h *orderShipmentPageHandle) PendingShipPage(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.ShipmentPageQueryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	data, _ := h.pendingShipView(c, query)
	pageview.RenderPage(c, PendingShipPageTemplate, data)
}

func pendingShipWindow(query *orderdto.ShipmentPageQueryReq) (page, limit int) {
	page, limit = query.Page, query.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

func (h *orderShipmentPageHandle) pendingShipView(c *gin.Context, query *orderdto.ShipmentPageQueryReq) (*PendingShipPageView, bool) {
	ctx := c.Request.Context()
	page, limit := pendingShipWindow(query)
	projects, loadErr := h.projects.List(ctx)
	loadFailed := loadErr != nil
	if loadFailed {
		projects = nil
	}
	selected := strings.TrimSpace(query.ProjectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	rows := []*orderdto.PendingShipRow{}
	total := int64(0)
	pageErr := ""
	if loadFailed {
		pageErr = orderFacingError(c, loadErr)
	} else if selected != "" {
		res, err := h.svc.ListPendingShip(ctx, &orderdto.PendingShipReq{
			ProjectID: selected,
			Keyword:   strings.TrimSpace(query.Keyword),
			Offset:    pagination.PageOffset(page, limit),
			Limit:     limit,
		})
		if err != nil {
			loadFailed = true
			pageErr = orderFacingError(c, err)
		} else if res != nil {
			rows, total = res.List, res.Total
			if rows == nil {
				rows = []*orderdto.PendingShipRow{}
			}
		}
	}
	return &PendingShipPageView{
		Menu:            "orders-pending-ship",
		Projects:        projects,
		SelectedProject: selected,
		Rows:            rows,
		Total:           total,
		FilterKeyword:   strings.TrimSpace(query.Keyword),
		LoadFailed:      loadFailed,
		LoadError:       pageErr,
		Page:            page,
		Limit:           limit,
		Base: reqparams.FilterBaseURL(pendingShipPath,
			map[string]string{"project": selected, "keyword": strings.TrimSpace(query.Keyword)}),
	}, loadFailed
}

func (h *orderShipmentPageHandle) carrierView(c *gin.Context, requested string) *CarrierListPageView {
	ctx := c.Request.Context()
	projects, loadErr := h.projects.List(ctx)
	loadFailed := loadErr != nil
	if loadFailed {
		projects = nil
	}
	selected := strings.TrimSpace(requested)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	list := []*orderdto.CarrierResp{}
	pageErr := ""
	if loadFailed {
		pageErr = orderFacingError(c, loadErr)
	} else if selected != "" {
		got, err := h.svc.ListCarriers(ctx, &orderdto.ListCarrierReq{
			ProjectID: selected, IncludeDisabled: true,
		})
		if err != nil {
			loadFailed = true
			pageErr = orderFacingError(c, err)
		} else {
			list = got
		}
	}
	return &CarrierListPageView{
		Menu:            "order-carriers",
		Projects:        projects,
		SelectedProject: selected,
		Carriers:        list,
		LoadFailed:      loadFailed,
		LoadError:       pageErr,
	}
}

// ShipFormFragment 渲染发货表单片段。
func (h *orderShipmentPageHandle) ShipFormFragment(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	form, err := h.svc.BuildShipForm(c.Request.Context(), req)
	if err != nil {
		// 页面 GET 失败交真实状态码：这一处原来是硬写 400。
		response.ErrorStatusAuto(c, "order", err)
		return
	}
	pageview.RenderBare(c, ShipFormPageTemplate, &ShipFormFragmentView{
		Form:      form,
		CSRFToken: csrfOf(c),
	})
}

// OrderCarriersPage 渲染承运商页。
func (h *orderShipmentPageHandle) OrderCarriersPage(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.ShipmentPageQueryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	pageview.RenderPage(c, OrderCarriersPageTemplate, h.carrierView(c, query.ProjectID))
}

// csrfOf 取当前请求的 CSRF token，缺 token 时返回空串交给模板处理。
func csrfOf(c *gin.Context) string {
	tok, err := builtin.EnsureCSRFToken(c)
	if err != nil {
		return ""
	}
	return tok
}
