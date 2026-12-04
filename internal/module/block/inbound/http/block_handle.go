package blockhttp

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// BlockCreatedTemplate 是新建块成功后的结论片段模板。
const BlockCreatedTemplate = "admin/block/components/block_created.html"

// blockWriteOK 是写操作的统一成功片段。
func blockWriteOK(c *gin.Context) {
	pageview.Success(c)
}

type Handle struct {
	svc blockcontract.BlockService
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[blockdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, blockErrorStatus(err), "block", facing.New(blockErrorMessage(err)))
		return
	}
	response.Success(c, res)
}

func (h *Handle) Detail(c *gin.Context) {
	req, err := binding.ParseQuery[blockdto.DetailReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.Detail(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, blockErrorStatus(err), "block", facing.New(blockErrorMessage(err)))
		return
	}
	response.Success(c, res)
}

// Create 接收标准表单：普通字段由页面控件提交，成功后由 Jet 返回包含下一步链接的片段。
func (h *Handle) Create(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	pageview.RenderFragment(c, BlockCreatedTemplate, pageview.Objects(
		pageview.Object("Name", res.Name),
		pageview.Object("ID", res.ID),
	))
}

// Update 保留复杂编辑器的明确 JSON 输入，输出仍是 Jet 片段。
func (h *Handle) Update(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseJSON[blockdto.UpdateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	if _, err := h.svc.Update(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	blockWriteOK(c)
}

func (h *Handle) Delete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[blockdto.DeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	if err := h.svc.Delete(c.Request.Context(), &blockdto.DeleteReq{ID: form.ID}); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	blockWriteOK(c)
}

func (h *Handle) BulkDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if err := h.svc.BulkDelete(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) CloneAST(c *gin.Context) {
	req, err := binding.ParseJSON[blockdto.CloneReq](c)
	if err != nil {
		pageview.FailParam(c, "block")
		return
	}
	res, err := h.svc.CloneAST(c.Request.Context(), req)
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

func paramBindFail(c *gin.Context, err error) {
	if err != nil {

		logger.Scene("block").With("path", c.Request.URL.Path).
			With("detail", err.Error()).Warn("block 接口请求绑定失败")
	}
	pageview.FailParam(c, "block")
}
