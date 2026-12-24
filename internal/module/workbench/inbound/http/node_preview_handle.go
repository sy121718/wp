package workbenchhttp

import (
	"net/http"
	"strings"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchrender "go_wp/internal/module/workbench/render"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// NodePreview 编译单个目标节点子树，返回 HTML 片段与该节点增量样式。
func (h *Handle) NodePreview(c *web.Ctx) (any, error) {
	req, err := binding.JSON[workbenchdto.NodePreviewReq](c)
	if err != nil || len(req.Node) == 0 {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPreviewParamsIncomplete), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	var resolver core.CollectionResolver
	if h != nil {
		resolver = h.collection
	}

	html, css, cerr := workbenchrender.CompileNodePreview(ctx, req.Node,
		strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.CurrentPath), strings.TrimSpace(req.Lang), resolver)
	if cerr != nil {
		return nil, facing.WithStatus(workbenchShortError(workbenchenums.ErrPreviewDocumentInvalid), http.StatusUnprocessableEntity)
	}

	return &workbenchdto.NodePreviewResp{HTML: html, CSS: css}, nil
}
