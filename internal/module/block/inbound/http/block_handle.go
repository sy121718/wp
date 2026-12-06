package blockhttp

import (
	"errors"
	"net/http"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// BlockCreatedTemplate 是新建块成功后的结论片段模板。
const BlockCreatedTemplate = "admin/block/components/block_created.html"

// blockWriteOK 是写操作的统一成功片段。
func blockWriteOK(c *web.Ctx) {
	pageview.Success(c)
}

type Handle struct {
	svc blockcontract.BlockService

	// projects 与 pages 只服务后台区块页面的工程筛选与页面选择。
	projects projectcontract.ProjectReader
	pages    BlockPagePort
}

// NewHandle 构造区块控制器；pages 是可选页面读口，未传时页面选择为空。
func NewHandle(svc blockcontract.BlockService, projects projectcontract.ProjectReader,
	pages ...BlockPagePort) *Handle {
	h := &Handle{svc: svc, projects: projects}
	if len(pages) > 0 {
		h.pages = pages[0]
	}
	return h
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, blockErrorStatus(err), "block", facing.New(blockErrorMessage(err)))
		return
	}
	response.Success(c, res)
}

func (h *Handle) Detail(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.DetailReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.Detail(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, blockErrorStatus(err), "block", facing.New(blockErrorMessage(err)))
		return
	}
	response.Success(c, res)
}

// Create 接收标准表单：普通字段由页面控件提交，成功后由 Jet 返回包含下一步链接的片段。
func (h *Handle) Create(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[blockdto.CreateForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	req, err := form.CreateRequest()
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, err)
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	pageview.RenderFragment(c, BlockCreatedTemplate, web.Data{
		"Name": res.Name,
		"ID":   res.ID,
	})
}

// Update 保留复杂编辑器的明确 JSON 输入，输出仍是 Jet 片段。
func (h *Handle) Update(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseJSON[blockdto.UpdateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	if _, err := h.svc.Update(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	blockWriteOK(c)
}

func (h *Handle) Delete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[blockdto.DeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	if err := h.svc.Delete(c.Request().Context(), &blockdto.DeleteReq{ID: form.ID}); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	blockWriteOK(c)
}

func (h *Handle) BulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[blockdto.BulkDeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	req, err := form.DeleteRequest()
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, err)
		return
	}
	if err := h.svc.BulkDelete(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) CloneAST(c *web.Ctx) {
	req, err := binding.ParseJSON[blockdto.CloneReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.CloneAST(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, blockErrorStatus(err), "block", facing.New(blockErrorMessage(err)))
		return
	}
	response.Success(c, res)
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

func paramBindFail(c *web.Ctx, err error) {
	if err != nil {

		logger.Scene("block").With("path", c.Request().URL.Path).
			With("detail", err.Error()).Warn("block 接口请求绑定失败")
	}
	pageview.FailParam(c, "block")
}
