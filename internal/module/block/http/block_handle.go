package blockhttp

import (
	"context"
	blockservice "go_wp/internal/module/block/service"

	blockdto "go_wp/internal/module/block/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type blockCloner interface {
	CloneAST(ctx context.Context, req *blockdto.CloneReq) (res *blockdto.CloneResp, err error)
}

type Handle struct {
	create     func(ctx context.Context, req *blockdto.CreateReq) (res *blockdto.BlockResp, err error)
	update     func(ctx context.Context, req *blockdto.UpdateReq) (res *blockdto.BlockResp, err error)
	delete     func(ctx context.Context, req *blockdto.DeleteReq) (err error)
	bulkDelete func(ctx context.Context, req *blockdto.BulkDeleteReq) error
	list       func(ctx context.Context, req *blockdto.ListReq) (res []blockdto.BlockResp, err error)
	detail     func(ctx context.Context, req *blockdto.DetailReq) (res *blockdto.BlockResp, err error)
	cloner     blockCloner

	// projects 与两个页面回调只服务后台区块页面的工程筛选、引用计数与待重建影响面。
	projects       projectcontract.ProjectReader
	countBlockRefs func(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error)
	listStalePages func(ctx context.Context, limit int) (*StalePageSummary, error)
}

// BlockPageCallbacks 是块后台页面所需的最小回调集合。
type BlockPageCallbacks struct {
	CountBlockReferences func(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error)
	ListStalePages       func(ctx context.Context, limit int) (*StalePageSummary, error)
}

// NewHandle 构造区块控制器；callbacks 是可选页面回调，未传时影响面与引用数按未装配处理。
func NewHandle(svc *blockservice.Service, projects projectcontract.ProjectReader,
	callbacks ...BlockPageCallbacks) *Handle {
	h := &Handle{
		create:     svc.Create,
		update:     svc.Update,
		delete:     svc.Delete,
		bulkDelete: svc.BulkDelete,
		list:       svc.List,
		detail:     svc.Detail,
		cloner:     svc,
		projects:   projects}
	if len(callbacks) > 0 {
		h.countBlockRefs = callbacks[0].CountBlockReferences
		h.listStalePages = callbacks[0].ListStalePages
	}
	return h
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[blockdto.ListReq](c)
	if err != nil {
		return nil, err
	}

	return h.list(c.Context(), req)
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[blockdto.DetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.detail(c.Context(), req)
}

// Create 接收标准表单：普通字段由页面控件提交，成功后由 Jet 模板头声明返回包含下一步链接的片段。
func (h *Handle) Create(c *web.Ctx) (any, error) {
	form, err := binding.Form[blockdto.CreateForm](c)
	if err != nil {
		return nil, err
	}

	req, err := form.CreateRequest()
	if err != nil {
		return nil, err
	}

	res, err := h.create(c.Context(), req)
	if err != nil {
		return nil, err
	}

	return web.Data{
		"Name": res.Name,
		"ID":   res.ID,
	}, nil
}

// Update 保留复杂编辑器的明确 JSON 输入，成功后走 Action 协议。
func (h *Handle) Update(c *web.Ctx) error {
	req, err := binding.JSON[blockdto.UpdateReq](c)
	if err != nil {
		return err
	}

	_, err = h.update(c.Context(), req)
	return err
}

func (h *Handle) Delete(c *web.Ctx) error {
	form, err := binding.Form[blockdto.DeleteForm](c)
	if err != nil {
		return err
	}

	return h.delete(c.Context(), &blockdto.DeleteReq{ID: form.ID})
}

func (h *Handle) BulkDelete(c *web.Ctx) error {
	form, err := binding.Form[blockdto.BulkDeleteForm](c)
	if err != nil {
		return err
	}

	req, err := form.DeleteRequest()
	if err != nil {
		return err
	}
	return h.bulkDelete(c.Context(), req)
}

func (h *Handle) CloneAST(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blockdto.CloneReq](c)
	if err != nil {
		return nil, err
	}

	return h.cloner.CloneAST(c.Context(), req)
}
