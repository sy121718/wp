package blueprinthttp

import (
	"context"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintservice "go_wp/internal/module/blueprint/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	svc    *blueprintservice.Service
	create func(ctx context.Context, req *blueprintdto.CreateReq) (res *blueprintdto.BlueprintResp, err error)
	get    func(ctx context.Context, req *blueprintdto.GetReq) (res *blueprintdto.BlueprintResp, err error)
	list   func(ctx context.Context, req *blueprintdto.ListReq) (list []*blueprintdto.BlueprintResp, err error)
	update func(ctx context.Context, req *blueprintdto.UpdateReq) (res *blueprintdto.BlueprintResp, err error)
}

func NewHandle(svc *blueprintservice.Service) *Handle {
	return &Handle{svc: svc, create: svc.Create, get: svc.Get, list: svc.List, update: svc.Update}
}

func (h *Handle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blueprintdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	return h.create(c.Context(), req)
}

func (h *Handle) Update(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blueprintdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	return h.update(c.Context(), req)
}

func (h *Handle) Publish(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blueprintdto.PublishReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Publish(c.Context(), req)
}

// Get / List / Init 是 GET 读端点：参数在查询串上，不在 body。
// 写成 Form 会把 GET 永远绑成零值（FormPost 只读 body），带 required 的 id
// 直接 400、列表则静默返回空集；这里用显式查询入口声明唯一输入协议。
func (h *Handle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[blueprintdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	return h.get(c.Context(), req)
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[blueprintdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	return h.list(c.Context(), req)
}

func (h *Handle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blueprintdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.Delete(c.Context(), req)
}

func (h *Handle) Init(c *web.Ctx) (any, error) {
	req, err := binding.Query[blueprintdto.GetReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.InitPageDocument(c.Context(), req.ID)
}

func (h *Handle) ListVisible(c *web.Ctx) (any, error) {
	q, err := binding.Query[blueprintdto.VisibleQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListVisibleForProject(c.Context(), q.ProjectID, q.Kind)
}

func (h *Handle) SaveFromPage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blueprintdto.SaveFromPageReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.CreatePrivateFromPage(c.Context(), req.ProjectID, req.Name, req.Kind, req.Document)
}

func (h *Handle) InitForProject(c *web.Ctx) (any, error) {
	q, err := binding.Query[blueprintdto.InitProjectQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.InitPageDocumentForProject(c.Context(), q.ProjectID, q.VersionID)
}
