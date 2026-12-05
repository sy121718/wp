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
		view.RenderBare(c, "admin/payment/drawers/channel_config_form.html", data)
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

var paymentWrite = view.OnScene("payment")

func (h *paymentHandle) Save(c *web.Ctx) {
	paymentWrite.RunFormErr[paymentdto.ChannelWriteReq](c, func(ctx context.Context, in *paymentdto.ChannelWriteReq) error {
		in.OperatorID, in.OperatorName = strconv.FormatUint(builtin.CurrentUserID(c), 10), builtin.OperatorName(c)
		return h.service.SaveChannel(ctx, in)
	}, view.Success)
}

func (h *paymentHandle) Test(c *web.Ctx) {
	paymentWrite.RunFormErr[paymentdto.ChannelTestReq](c, func(ctx context.Context, r *paymentdto.ChannelTestReq) error {
		return h.service.TestConnection(ctx, r.ProjectID, r.Code)
	}, view.Success)
}
