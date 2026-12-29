package presentationhttp

import (
	"context"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	svc                            *presentationservice.Service
	formInbox                      func(ctx context.Context, req *presentationdto.SiteFormInboxQuery) (*presentationcontract.SiteFormInbox, error)
	formInboxExport                func(ctx context.Context, req *presentationdto.SiteFormInboxQuery) ([]byte, error)
	bulkUpdateFormSubmissionStatus func(ctx context.Context, req *presentationdto.SiteFormInboxBulkStatusFormReq) error
	bulkDeleteFormSubmissions      func(ctx context.Context, req *presentationdto.SiteFormInboxBulkDeleteFormReq) error
	previewInstance                func(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)
}

func NewHandle(svc *presentationservice.Service) *Handle {
	return &Handle{
		svc:                            svc,
		formInbox:                      svc.FormInbox,
		formInboxExport:                svc.FormInboxExport,
		bulkUpdateFormSubmissionStatus: svc.BulkUpdateFormSubmissionStatus,
		bulkDeleteFormSubmissions:      svc.BulkDeleteFormSubmissions,
		previewInstance:                svc.PreviewInstance,
	}
}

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
	return h.previewInstance(c.Context(), req)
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
