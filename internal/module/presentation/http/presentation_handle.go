package presentationhttp

import (
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	svc presentationcontract.PresentationService
}

func NewHandle(svc presentationcontract.PresentationService) *Handle { return &Handle{svc: svc} }

func (h *Handle) CreateInstance(c *web.Ctx) (any, error) {
	req, err := binding.JSON[presentationdto.CreateInstanceReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.CreateInstance(c.Context(), req)
}

func (h *Handle) Rebuild(c *web.Ctx) (any, error) {
	req, err := binding.JSON[presentationdto.RebuildReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Rebuild(c.Context(), req)
}

// GetByEntity / Get / List 是 GET 读端点：参数在查询串上，不在 body。
// 用 Form 会把 GET 绑成零值（带 required 的 400、列表静默空集），
// 这里用显式查询入口声明唯一输入协议。
func (h *Handle) GetByEntity(c *web.Ctx) (any, error) {
	req, err := binding.Query[presentationdto.GetByEntityReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetByEntity(c.Context(), req)
}

func (h *Handle) Preview(c *web.Ctx) (any, error) {
	req, err := binding.JSON[presentationdto.PreviewInstanceReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewInstance(c.Context(), req)
}

func (h *Handle) UpdateURL(c *web.Ctx) (any, error) {
	req, err := binding.Form[presentationdto.UpdateURLReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.UpdateURL(c.Context(), req)
}

func (h *Handle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[presentationdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Get(c.Context(), req)
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[presentationdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *Handle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.Form[presentationdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.Delete(c.Context(), req)
}
