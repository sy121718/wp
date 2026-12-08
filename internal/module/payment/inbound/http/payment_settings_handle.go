package paymenthttp

import (
	"context"
	"strconv"

	"go_wp/internal/middleware/builtin"
	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/service"
	"go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type paymentHandle struct {
	service  *paymentservice.Service
	projects projectcontract.ProjectLister
}

func (h *paymentHandle) page(kind string) web.Middleware {
	return func(c *web.Ctx) { h.render(c, kind) }
}

func (h *paymentHandle) render(c *web.Ctx, kind string) {
	q, err := binding.ParseQuery[paymentdto.AdminQuery](c)
	if err != nil {
		view.FailParam(c, "payment")
		return
	}
	data, err := h.pageData(c.Request().Context(), q, kind)
	if err != nil {
		view.FailScene(c, "payment", err)
		return
	}
	if kind == "form" {
		view.RenderFragment(c, "admin/payment/drawers/channel_config_form.html", data)
		return
	}
	view.RenderPage(c, "admin/payment/"+kind+".html", data)
}

func (h *paymentHandle) pageData(ctx context.Context, q *paymentdto.AdminQuery, kind string) (*paymentservice.AdminData, error) {
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	return h.service.Admin(ctx, q, projects, kind)
}

func (h *paymentHandle) Save(c *web.Ctx) (web.Result, error) {
	in, err := binding.Form[paymentdto.ChannelWriteReq](c)
	if err != nil {
		return nil, err
	}
	in.OperatorID, in.OperatorName = strconv.FormatUint(builtin.CurrentUserID(c), 10), builtin.OperatorName(c)
	if err := h.service.SaveChannel(c.Request().Context(), in); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *paymentHandle) Test(c *web.Ctx) (web.Result, error) {
	r, err := binding.Form[paymentdto.ChannelTestReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.service.TestConnection(c.Request().Context(), r.ProjectID, r.Code); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
