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
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

const (
	// ShipFormPageTemplate 是发货表单片段模板。
	ShipFormPageTemplate = "admin/order/drawers/order_ship_form.html"
	// OrderCarriersPageTemplate 是承运商页模板。
	OrderCarriersPageTemplate = "admin/order/order_carriers.html"
	// OrderCarrierFormDrawerTemplate 是承运商新建 / 编辑右抽屉模板。
	OrderCarrierFormDrawerTemplate = "admin/order/drawers/carrier_form.html"
)

// ------------------------------------------------------------ 发货数据接口

// ShipOrder 发货（HTML 片段出口）。
func (h *Handle) ShipOrder(c *web.Ctx) (web.Result, error) {
	req, err := shipOrderForm(c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.ShipOrder(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkShipped, "已发货，库存已按明细扣减。"), nil
}

// shipOrderForm 绑定发货表单：普通字段与三个平行行数组都走显式表单入口，
// 行数组由 ShipOrderReq.BindForm 按出现顺序配对成 []ShipLineReq；
// 操作人身份只从会话取。
func shipOrderForm(c *web.Ctx) (*orderdto.ShipOrderReq, error) {
	req, err := binding.Form[orderdto.ShipOrderReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	id, name := operatorFromContext(c)
	req.OperatorID, req.OperatorName = int64(id), name
	return req, nil
}

// ListShipments 列出发货单（JSON 数据出口）。
func (h *Handle) ListShipments(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.ListShipmentReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListShipments(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(list), nil
}

// ListPendingShip 列出待发货（JSON 数据出口）。
func (h *Handle) ListPendingShip(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.PendingShipReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListPendingShip(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// ShipForm 取发货表单（JSON 数据出口）。
func (h *Handle) ShipForm(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.ListShipmentReq](c)
	if err != nil {
		return nil, err
	}
	form, err := h.svc.BuildShipForm(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(form), nil
}

// ListCarriers 列出承运商（JSON 数据出口）。
func (h *Handle) ListCarriers(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.ListCarrierReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListCarriers(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(list), nil
}

// CreateCarrier 新建承运商（HTML 片段出口）。
func (h *Handle) CreateCarrier(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierCreateReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.CreateCarrier(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCarrierSaved, "承运商已保存。"), nil
}

// UpdateCarrier 更新承运商（HTML 片段出口）。
func (h *Handle) UpdateCarrier(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierUpdateReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.UpdateCarrier(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCarrierSaved, "承运商已保存。"), nil
}

// GetCurrencyRate 取汇率（JSON 数据出口）。
func (h *Handle) GetCurrencyRate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.GetRateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetRate(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}

// SetCurrencyRate 设置汇率（JSON 数据出口）。
func (h *Handle) SetCurrencyRate(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.SetRateReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	// 操作人身份只从会话取，不接受客户端绑定。
	req.OperatorID = strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
	req.OperatorName = builtin.OperatorName(c)
	res, err := h.svc.SetRate(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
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
func (h *Handle) ShipFormFragment(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.ListShipmentReq](c)
	if err != nil {
		return nil, err
	}
	form, err := h.svc.BuildShipForm(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.BareView(ShipFormPageTemplate, &orderdto.ShipFormFragmentResp{
		Form:      form,
		CSRFToken: csrfOf(c),
	}), nil
}

// OrderCarriersPage 渲染承运商页。
func (h *Handle) OrderCarriersPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.ShipmentPageQueryReq](c)
	if err != nil {
		return nil, err
	}
	return c.View(OrderCarriersPageTemplate, h.carrierView(c, query.ProjectID)), nil
}

// OrderCarrierNewDrawer 渲染承运商新建抽屉片段。
func (h *Handle) OrderCarrierNewDrawer(c *web.Ctx) (web.Result, error) {
	return h.renderCarrierFormDrawer(c, false)
}

// OrderCarrierEditDrawer 渲染承运商编辑抽屉片段。
func (h *Handle) OrderCarrierEditDrawer(c *web.Ctx) (web.Result, error) {
	return h.renderCarrierFormDrawer(c, true)
}

// renderCarrierFormDrawer 交付新建 / 编辑抽屉的工程上下文与承运商事实。
func (h *Handle) renderCarrierFormDrawer(c *web.Ctx, edit bool) (web.Result, error) {
	query, err := binding.Query[orderdto.CarrierFormPageQuery](c)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(query.ID)
	if edit && id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, err
	}
	// 抽屉里没有「整页跳回列表」这条路：缺工程就按参数事实失败，由抽屉的错误区显示，
	// 不用 302（后端不发重定向，导航只由发起模板声明）。
	selected := projectcontract.PickSelected(query.Project, projects)
	if selected == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	data := &orderdto.CarrierFormPageResp{
		Projects:        projects,
		SelectedProject: selected,
	}
	if edit {
		list, err := h.svc.ListCarriers(c.Request().Context(), &orderdto.ListCarrierReq{
			ProjectID: selected, IncludeDisabled: true,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range list {
			if item != nil && item.ID == id {
				data.Carrier = item
				break
			}
		}
		if data.Carrier == nil {
			return nil, orderenums.Err(orderenums.ErrCarrierNotFound)
		}
	}
	return c.Fragment(OrderCarrierFormDrawerTemplate, data), nil
}

// OrderCarrierCreatePage 是承运商新建页的写入口。
func (h *Handle) OrderCarrierCreatePage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.CreateCarrier(c.Request().Context(), &orderdto.CarrierCreateReq{
		ProjectID: req.ProjectID, Code: req.Code, Name: req.Name,
		TrackingURLTemplate: req.TrackingURLTemplate, Sort: req.Sort,
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// OrderCarrierUpdatePage 是承运商编辑页的写入口。
func (h *Handle) OrderCarrierUpdatePage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	code, name := req.Code, req.Name
	tracking, sort := req.TrackingURLTemplate, req.Sort
	if _, err := h.svc.UpdateCarrier(c.Request().Context(), &orderdto.CarrierUpdateReq{
		ID: req.ID, ProjectID: req.ProjectID, Code: &code, Name: &name,
		TrackingURLTemplate: &tracking, Sort: &sort,
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// OrderCarrierDeletePage 是承运商删除入口：历史发货单引用过则拒绝（应改为停用）。
func (h *Handle) OrderCarrierDeletePage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierDeleteReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.DeleteCarrier(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// OrderCarriersBulkStatus 批量启用/停用承运商。
func (h *Handle) OrderCarriersBulkStatus(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierBulkStatusReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if _, err := h.svc.BulkUpdateCarrierStatus(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkCarrierSaved, "承运商已保存。"), nil
}

// OrderCarriersBulkDelete 批量删除未被历史发货单引用的承运商（有引用的自动跳过）。
func (h *Handle) OrderCarriersBulkDelete(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[orderdto.CarrierBulkDeleteReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.BulkDeleteCarriers(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// csrfOf 取当前请求的 CSRF token，缺 token 时返回空串交给模板处理。
func csrfOf(c *web.Ctx) string {
	tok, err := builtin.EnsureCSRFToken(c)
	if err != nil {
		return ""
	}
	return tok
}
