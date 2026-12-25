package blockhttp

import (
	"context"
	"errors"
	"net/http"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)


type Handle struct {
	svc blockcontract.BlockService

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
func NewHandle(svc blockcontract.BlockService, projects projectcontract.ProjectReader,
	callbacks ...BlockPageCallbacks) *Handle {
	h := &Handle{svc: svc, projects: projects}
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

	ctx := c.Request().Context()

	res, err := h.svc.List(ctx, req)
	if err != nil {
		return nil, facing.WithStatus(facing.New(blockErrorMessage(err)), blockErrorStatus(err))
	}

	return res, nil
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[blockdto.DetailReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.Detail(ctx, req)
	if err != nil {
		return nil, facing.WithStatus(facing.New(blockErrorMessage(err)), blockErrorStatus(err))
	}

	return res, nil
}

// Create 接收标准表单：普通字段由页面控件提交，成功后由 Jet 模板头声明返回包含下一步链接的片段。
func (h *Handle) Create(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[blockdto.CreateForm](c)
	if err != nil {
		return nil, facing.WithStatus(blockenums.Err(blockenums.ErrBlockParamRequired), http.StatusBadRequest)
	}

	req, err := form.CreateRequest()
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}

	ctx := c.Request().Context()
	res, err := h.svc.Create(ctx, req)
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
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.JSON[blockdto.UpdateReq](c)
	if err != nil {
		return facing.WithStatus(blockenums.Err(blockenums.ErrBlockParamRequired), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.Update(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) Delete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[blockdto.DeleteForm](c)
	if err != nil {
		return facing.WithStatus(blockenums.Err(blockenums.ErrBlockParamRequired), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	err = h.svc.Delete(ctx, &blockdto.DeleteReq{ID: form.ID})
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) BulkDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[blockdto.BulkDeleteForm](c)
	if err != nil {
		return facing.WithStatus(blockenums.Err(blockenums.ErrBlockParamRequired), http.StatusBadRequest)
	}

	req, err := form.DeleteRequest()
	if err != nil {
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	ctx := c.Request().Context()

	err = h.svc.BulkDelete(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) CloneAST(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blockdto.CloneReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.CloneAST(ctx, req)
	if err != nil {
		return nil, facing.WithStatus(facing.New(blockErrorMessage(err)), blockErrorStatus(err))
	}

	return res, nil
}

func blockErrorStatus(err error) int {

	if status, ok := facing.StatusOf(err); ok {
		return status
	}
	switch {
	case errors.Is(err, blockcontract.ErrNotFound), errors.Is(err, blockcontract.ErrProjectNotFound):
		return http.StatusNotFound
	case errors.Is(err, blockcontract.ErrDuplicate):
		return http.StatusConflict
	case errors.Is(err, blockcontract.ErrBlockInUse):

		return http.StatusConflict
	case errors.Is(err, blockcontract.ErrParamRequired),
		errors.Is(err, blockcontract.ErrNameRequired),
		errors.Is(err, blockcontract.ErrInvalidDoc),
		errors.Is(err, blockcontract.ErrInvalidKind),
		errors.Is(err, blockcontract.ErrInvalidCategory),
		errors.Is(err, blockcontract.ErrInvalidReuseMode):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func blockErrorMessage(err error) string {
	if blockErrorStatus(err) == http.StatusInternalServerError {
		logger.Scene("block").Error(err, "block 接口内部错误")
		return blockenums.MsgInternalError
	}
	return err.Error()
}
