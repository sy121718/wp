package workbenchhttp

import (
	"net/http"
	"strings"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// NodePreview 编译单个目标节点子树，返回 HTML 片段与该节点增量样式。
func (h *Handle) NodePreview(c *web.Ctx) {
	req, err := binding.ParseJSON[workbenchdto.NodePreviewReq](c)
	if err != nil || len(req.Node) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, workbenchErrScene, facing.New(workbenchenums.ErrPreviewParamsIncomplete))
		return
	}
	if h.svc == nil {
		pageview.FailStatus(c, http.StatusServiceUnavailable, workbenchErrScene, facing.New(response.InternalKey))
		return
	}
	html, css, cerr := h.svc.CompileNodePreview(c.Request().Context(), req.Node,
		strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.CurrentPath), strings.TrimSpace(req.Lang))
	if cerr != nil {
		pageview.FailStatus(c, http.StatusUnprocessableEntity, workbenchErrScene, workbenchShortError(workbenchenums.ErrPreviewDocumentInvalid))
		return
	}
	response.Success(c, &workbenchdto.NodePreviewResp{HTML: html, CSS: css})
}
