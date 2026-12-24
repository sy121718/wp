package webhookhttp

import (
	"net/http"
	"strconv"

	webhookcontract "go_wp/internal/module/webhook/contract"
	webhookdto "go_wp/internal/module/webhook/dto"
	webhookenums "go_wp/internal/module/webhook/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type Handle struct {
	svc webhookcontract.EndpointService
}

func NewHandle(svc webhookcontract.EndpointService) *Handle { return &Handle{svc: svc} }

func (h *Handle) EndpointList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[webhookdto.EndpointListReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListEndpoints(c.Request().Context(), req.EventType)
	if err != nil {
		return nil, err
	}
	return web.OK(list), nil
}

func (h *Handle) EndpointSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[webhookdto.SaveEndpointReq](c)
	if err != nil {
		return nil, err
	}
	var item *webhookdto.EndpointItem
	if req.ID > 0 {
		item, err = h.svc.UpdateEndpoint(c.Request().Context(), req)
	} else {
		item, err = h.svc.CreateEndpoint(c.Request().Context(), req)
	}
	if err != nil {
		return nil, err
	}
	return web.OKMsg(webhookenums.MsgSaveSuccess, item), nil
}

func (h *Handle) EndpointDelete(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[webhookdto.EndpointIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, facing.WithStatus(facing.New(webhookenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.DeleteEndpoint(c.Request().Context(), id); err != nil {
		return nil, err
	}
	return web.OKMsg(webhookenums.MsgDeleteSuccess, nil), nil
}

func (h *Handle) EndpointStatus(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[webhookdto.SetEndpointStatusReq](c)
	if err != nil {
		return nil, err
	}
	if req.ID == 0 {
		return nil, facing.WithStatus(facing.New(webhookenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.SetEndpointStatus(c.Request().Context(), req.ID, req.Status); err != nil {
		return nil, err
	}
	return web.OKMsg(webhookenums.MsgStatusSuccess, nil), nil
}

func (h *Handle) DeliveryList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[webhookdto.DeliveryListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListDeliveries(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}

	webhookDeliveryTexts(c, res.Items)
	return web.OK(res), nil
}

func (h *Handle) DeliveryRetry(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[webhookdto.EndpointIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, facing.WithStatus(facing.New(webhookenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.RetryDelivery(c.Request().Context(), id); err != nil {
		return nil, err
	}
	return web.OKMsg(webhookenums.MsgRetryQueued, nil), nil
}

func parseID(raw string) uint64 {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// webhookDeliveryTexts 给投递记录的错误说明取词。
//
// 这是 JSON 出口（response.Success 直接把 DeliveryItem 交给调用方），
// 因此取词走 pkg/response 的正式口，不在这里拿 i18n 包自建闭包。
func webhookDeliveryTexts(c *web.Ctx, items []*webhookdto.DeliveryItem) {
	tr := func(key, fallback string) string {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
	}
	for _, it := range items {
		if it == nil {
			continue
		}
		it.LastError = webhookenums.FormatDeliveryErr(tr, it.LastError)
	}
}
