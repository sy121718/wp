package presentationhttp

import (
	"net/http"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

type Handle struct {
	svc presentationcontract.PresentationService
}

func NewHandle(svc presentationcontract.PresentationService) *Handle { return &Handle{svc: svc} }

func (h *Handle) CreateInstance(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[presentationdto.CreateInstanceReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CreateInstance(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgCreateSuccess, res), nil
}

func (h *Handle) Rebuild(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[presentationdto.RebuildReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Rebuild(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgRebuildSuccess, res), nil
}

// GetByEntity / Get / List 是 GET 读端点：参数在查询串上，不在 body。
// 用 Form 会把 GET 绑成零值（带 required 的 400、列表静默空集），
// 这里用显式查询入口声明唯一输入协议。
func (h *Handle) GetByEntity(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[presentationdto.GetByEntityReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetByEntity(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusNotFound)
	}
	return web.OKMsg(presentationenums.MsgDetailSuccess, res), nil
}

func (h *Handle) Preview(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[presentationdto.PreviewInstanceReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.PreviewInstance(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgPreviewSuccess, res), nil
}

func (h *Handle) UpdateURL(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[presentationdto.UpdateURLReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.UpdateURL(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgUpdateURLSuccess, res), nil
}

func (h *Handle) Get(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[presentationdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusNotFound)
	}
	return web.OKMsg(presentationenums.MsgDetailSuccess, res), nil
}

func (h *Handle) List(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[presentationdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgListSuccess, list), nil
}

func (h *Handle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[presentationdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(presentationenums.MsgDeleteSuccess, nil), nil
}
