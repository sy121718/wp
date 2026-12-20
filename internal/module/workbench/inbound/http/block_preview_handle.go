package workbenchhttp

import (
	"net/http"
	"strings"

	presentationdto "go_wp/internal/module/presentation/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"go_wp/pkg/web"
)

func (h *Handle) BlockPreviewDraft(c *web.Ctx) {
	req, err := binding.ParseForm[workbenchdto.BlockPreviewDraftReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrDraftDecodeFailed))
		return
	}
	block, err := h.svc.BlockDraftForPreview(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), "workbench", err)
		return
	}
	h.renderBlockPreview(c, block.ID, block.ProjectID, json.RawMessage(req.DraftDocument),
		req.EntityType, req.EntityID, req.ProjectID, previewLang(c, req.Lang), true)
}

func (h *Handle) renderBlockPreview(c *web.Ctx, blockID, blockProjectID string, doc json.RawMessage,
	rawEntityType, rawEntityID, rawProjectID, lang string, withEditorBridge bool) {
	entityType := strings.TrimSpace(rawEntityType)
	entityID := strings.TrimSpace(rawEntityID)
	if entityType != "" && entityID != "" && h.templatePreview != nil {
		projectID := strings.TrimSpace(rawProjectID)
		if projectID == "" {
			projectID = blockProjectID
		}
		h.renderEntityPreview(c, &presentationdto.PreviewInstanceReq{
			EntityType:    entityType,
			EntityID:      entityID,
			ProjectID:     projectID,
			Lang:          lang,
			BlockID:       blockID,
			BlockDocument: doc,
		}, withEditorBridge)
		return
	}
	h.renderPreview(c, doc, blockProjectID, "", withEditorBridge, lang, workbenchservice.PreviewDocBlock)
}
