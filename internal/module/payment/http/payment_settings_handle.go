package paymenthttp

import (
	"strconv"

	"go_wp/internal/middleware/builtin"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	paymentdto "go_wp/internal/module/payment/dto"
	paymentenums "go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/service"
	"go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type paymentHandle struct {
	giftCards giftcardcontract.Reader
	service   *paymentservice.Service
	projects  projectcontract.ProjectLister
}

func (h *paymentHandle) page(kind string) web.ResultHandler {
	return func(c *web.Ctx) (web.Result, error) {
		q, err := binding.Query[paymentdto.AdminQuery](c)
		if err != nil {
			return nil, err
		}
		projects, err := h.projects.List(c.Context())
		if err != nil {
			return nil, err
		}
		data, err := h.service.Admin(c.Context(), q, projects, kind)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "form":
			return c.Fragment("admin/payment/drawers/channel_config_form.html", data), nil
		case "settings":
			return c.View("admin/payment/settings.html", data), nil
		case "transactions":
			return c.View("admin/payment/transactions.html", data), nil
		case "webhooks":
			return c.View("admin/payment/webhooks.html", data), nil
		default:
			return nil, paymentenums.Err(paymentenums.Invalid)
		}
	}
}

// detail 渲染单条流水或回调日志的只读详情抽屉。
func (h *paymentHandle) detail(kind string) web.ResultHandler {
	return func(c *web.Ctx) (web.Result, error) {
		q, err := binding.Query[paymentdto.DetailQuery](c)
		if err != nil {
			return nil, err
		}
		data, err := h.service.Detail(c.Context(), q.ProjectID, kind, q.ID)
		if err != nil {
			return nil, err
		}
		if kind == "transaction" {
			return c.Fragment("admin/payment/drawers/transaction_detail.html", data), nil
		}
		return c.Fragment("admin/payment/drawers/webhook_detail.html", data), nil
	}
}

func (h *paymentHandle) Save(c *web.Ctx) error {
	in, err := binding.Form[paymentdto.ChannelWriteReq](c)
	if err != nil {
		return err
	}

	in.OperatorID = strconv.FormatUint(builtin.CurrentUserID(c), 10)
	in.OperatorName = builtin.OperatorName(c)
	return h.service.SaveChannel(c.Context(), in)
}

func (h *paymentHandle) Test(c *web.Ctx) error {
	r, err := binding.Form[paymentdto.ChannelTestReq](c)
	if err != nil {
		return err
	}

	return h.service.TestConnection(c.Context(), r.ProjectID, r.Code)
}
