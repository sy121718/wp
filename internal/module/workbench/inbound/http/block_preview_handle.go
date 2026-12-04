package workbenchhttp

import (
	"net/http"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

func (h *Handle) BlockPreviewDraft(c *gin.Context) {
	req, err := binding.ParseForm[workbenchdto.BlockPreviewDraftReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrDraftDecodeFailed))
		return
	}
	block, err := h.svc.BlockDraftForPreview(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), "workbench", err)
		return
	}
	h.renderPreview(c, json.RawMessage(req.DraftDocument), block.ProjectID, "", true, previewLang(c, req.Lang), workbenchservice.PreviewDocBlock)
}
