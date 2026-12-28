package orderhttp

import (
	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

func (h *Handle) OrderCreatePage(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.OrderCreatePageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.createPage.Load(c.Context(), query, response.RequestLanguage(c))
}
func (h *Handle) OrderCreateSubmit(c *web.Ctx) (any, error) {
	// 代客建单是普通表单写：显式表单入口只读 body，失败交本域 HTML 出口；
	// 扁平地址前缀与明细行的装配由 DTO 的 Normalize 显式完成。
	form, err := binding.Form[orderdto.AdminOrderCreateFormReq](c)
	if err != nil {
		return nil, err
	}
	form.Normalize()
	req, fieldErrs := orderservice.OrderCreateReqFromForm(form)
	if len(fieldErrs) > 0 {
		return nil, orderenums.InvalidOrderFields(fieldErrs)
	}

	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
	req.CreateBy = builtin.CurrentUserID(c)

	res, err := h.svc.CreateAdminOrder(c.Context(), req)
	if err != nil {
		return nil, err
	}

	return map[string]any{"ProjectID": req.ProjectID, "Order": res}, nil
}
