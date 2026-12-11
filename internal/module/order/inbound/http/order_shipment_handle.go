package orderhttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// ShipFormPageTemplate 是发货表单片段模板。
	ShipFormPageTemplate = "admin/order/drawers/order_ship_form.html"
	// OrderCarriersPageTemplate 是承运商页模板。
	OrderCarriersPageTemplate = "admin/order/order_carriers.html"
	// OrderCarrierFormDrawerTemplate 是承运商新建 / 编辑右抽屉模板。
	OrderCarrierFormDrawerTemplate = "admin/order/drawers/carrier_form.html"

	shipFormPath      = "/admin/orders/ship-form"
	orderCarriersPath = "/admin/order-carriers"
)

// ------------------------------------------------------------ 发货数据接口

// ShipOrder 发货（HTML 片段出口）。
func (h *Handle) ShipOrder(c *web.Ctx) {
	req, ok := shipOrderForm(c)
	if !ok {
		return
	}
	if _, err := h.svc.ShipOrder(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.SuccessMessage(c, orderenums.OkShipped, "已发货，库存已按明细扣减。")
}

// shipOrderForm 绑定发货表单：普通字段与三个平行行数组都走显式表单入口，
// 行数组由 ShipOrderReq.BindForm 按出现顺序配对成 []ShipLineReq；
// 操作人身份只从会话取。
func shipOrderForm(c *web.Ctx) (*orderdto.ShipOrderReq, bool) {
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
func (h *Handle) ListShipments(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	list, err := h.svc.ListShipments(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, list)
}

// ListPendingShip 列出待发货（JSON 数据出口）。
func (h *Handle) ListPendingShip(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.PendingShipReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.ListPendingShip(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, res)
}

// ShipForm 取发货表单（JSON 数据出口）。
func (h *Handle) ShipForm(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	form, err := h.svc.BuildShipForm(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, form)
}

// ListCarriers 列出承运商（JSON 数据出口）。
func (h *Handle) ListCarriers(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ListCarrierReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	list, err := h.svc.ListCarriers(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "order", err)
		return
	}
	response.Success(c, list)
}

// CreateCarrier 新建承运商（HTML 片段出口）。
func (h *Handle) CreateCarrier(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierCreateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.CreateCarrier(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.SuccessMessage(c, orderenums.OkCarrierSaved, "承运商已保存。")
}

// UpdateCarrier 更新承运商（HTML 片段出口）。
func (h *Handle) UpdateCarrier(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierUpdateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.UpdateCarrier(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.SuccessMessage(c, orderenums.OkCarrierSaved, "承运商已保存。")
}

// GetCurrencyRate 取汇率（JSON 数据出口）。
func (h *Handle) GetCurrencyRate(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.GetRateReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	res, err := h.svc.GetRate(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, 400, "order", err)
		return
	}
	response.Success(c, res)
}

// SetCurrencyRate 设置汇率（HTML 片段出口）。
func (h *Handle) SetCurrencyRate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.SetRateReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	// 操作人身份只从会话取，不接受客户端绑定。
	req.OperatorID = strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
	req.OperatorName = builtin.OperatorName(c)
	res, err := h.svc.SetRate(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, 400, "order", err)
		return
	}
	response.Success(c, res)
}

// ------------------------------------------------------------ 发货后台页面

func (h *Handle) carrierView(c *web.Ctx, requested string) *orderdto.CarrierListPageResp {
	ctx := c.Request().Context()
	projects, loadErr := h.projects.List(ctx)
	loadFailed := loadErr != nil
	if loadFailed {
		projects = nil
	}
	selected := projectcontract.PickSelected(requested, projects)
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
	return &orderdto.CarrierListPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Carriers:        list,
		LoadFailed:      loadFailed,
		LoadError:       pageErr,
	}
}

// ShipFormFragment 渲染发货表单片段。
func (h *Handle) ShipFormFragment(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ListShipmentReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	form, err := h.svc.BuildShipForm(c.Request().Context(), req)
	if err != nil {
		// 页面 GET 失败交真实状态码：这一处原来是硬写 400。
		pageview.FailScene(c, "order", err)
		return
	}
	pageview.RenderBare(c, ShipFormPageTemplate, &orderdto.ShipFormFragmentResp{
		Form:      form,
		CSRFToken: csrfOf(c),
	})
}

// OrderCarriersPage 渲染承运商页。
func (h *Handle) OrderCarriersPage(c *web.Ctx) {
	query, err := binding.ParseQuery[orderdto.ShipmentPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	pageview.RenderPage(c, OrderCarriersPageTemplate, h.carrierView(c, query.ProjectID))
}

// OrderCarrierNewDrawer 渲染承运商新建抽屉片段。
func (h *Handle) OrderCarrierNewDrawer(c *web.Ctx) {
	h.renderCarrierFormDrawer(c, false)
}

// OrderCarrierEditDrawer 渲染承运商编辑抽屉片段。
func (h *Handle) OrderCarrierEditDrawer(c *web.Ctx) {
	h.renderCarrierFormDrawer(c, true)
}

// renderCarrierFormDrawer 交付新建 / 编辑抽屉的工程上下文与承运商事实。
func (h *Handle) renderCarrierFormDrawer(c *web.Ctx, edit bool) {
	query, err := binding.ParseQuery[orderdto.CarrierFormPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	id := strings.TrimSpace(query.ID)
	if edit && id == "" {
		pageview.FailParam(c, "order")
		return
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	// 抽屉里没有「整页跳回列表」这条路：缺工程就按参数事实失败，由抽屉的错误区显示，
	// 不用 302（后端不发重定向，导航只由发起模板声明）。
	selected := projectcontract.PickSelected(query.Project, projects)
	if selected == "" {
		pageview.FailParam(c, "order")
		return
	}
	data := &orderdto.CarrierFormPageResp{
		Projects:        projects,
		SelectedProject: selected,
	}
	if edit {
		list, lerr := h.svc.ListCarriers(c.Request().Context(), &orderdto.ListCarrierReq{
			ProjectID: selected, IncludeDisabled: true,
		})
		if lerr != nil {
			pageview.FailScene(c, "order", lerr)
			return
		}
		for _, item := range list {
			if item != nil && item.ID == id {
				data.Carrier = item
				break
			}
		}
		if data.Carrier == nil {
			pageview.FailScene(c, "order", orderenums.Err(orderenums.ErrCarrierNotFound))
			return
		}
	}
	pageview.RenderFragment(c, OrderCarrierFormDrawerTemplate, data)
}

// OrderCarrierCreatePage 是承运商新建页的写入口。
func (h *Handle) OrderCarrierCreatePage(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierFormReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.CreateCarrier(c.Request().Context(), &orderdto.CarrierCreateReq{
		ProjectID: req.ProjectID, Code: req.Code, Name: req.Name,
		TrackingURLTemplate: req.TrackingURLTemplate, Sort: req.Sort,
	}); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.Success(c)
}

// OrderCarrierUpdatePage 是承运商编辑页的写入口。
func (h *Handle) OrderCarrierUpdatePage(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierFormReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	code, name := req.Code, req.Name
	tracking, sort := req.TrackingURLTemplate, req.Sort
	if _, err := h.svc.UpdateCarrier(c.Request().Context(), &orderdto.CarrierUpdateReq{
		ID: req.ID, ProjectID: req.ProjectID, Code: &code, Name: &name,
		TrackingURLTemplate: &tracking, Sort: &sort,
	}); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.Success(c)
}

// OrderCarrierDeletePage 是承运商删除入口：历史发货单引用过则拒绝（应改为停用）。
func (h *Handle) OrderCarrierDeletePage(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierDeleteReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if err := h.svc.DeleteCarrier(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.Success(c)
}

// OrderCarriersBulkStatus 批量启用/停用承运商。
func (h *Handle) OrderCarriersBulkStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierBulkStatusReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, err := h.svc.BulkUpdateCarrierStatus(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.SuccessMessage(c, orderenums.OkCarrierSaved, "承运商已保存。")
}

// OrderCarriersBulkDelete 批量删除未被历史发货单引用的承运商（有引用的自动跳过）。
func (h *Handle) OrderCarriersBulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[orderdto.CarrierBulkDeleteReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	if _, _, err := h.svc.BulkDeleteCarriers(c.Request().Context(), req); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.Success(c)
}

// csrfOf 取当前请求的 CSRF token，缺 token 时返回空串交给模板处理。
func csrfOf(c *web.Ctx) string {
	tok, err := builtin.EnsureCSRFToken(c)
	if err != nil {
		return ""
	}
	return tok
}
