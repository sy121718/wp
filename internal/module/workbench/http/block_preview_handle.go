package workbenchhttp

import (
	"strings"

	presentationcontract "go_wp/internal/module/presentation/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

func (h *Handle) BlockPreviewDraft(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[workbenchdto.BlockPreviewDraftReq](c)
	if err != nil {
		return nil, err
	}
	block, err := h.svc.BlockDraftForPreview(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return h.renderBlockPreview(c, block.ID, block.ProjectID, json.RawMessage(req.DraftDocument),
		req.EntityType, req.EntityID, req.ProjectID, previewLang(c, req.Lang), req.Editor != "0")
}

func (h *Handle) renderBlockPreview(c *web.Ctx, blockID, blockProjectID string, doc json.RawMessage,
	rawEntityType, rawEntityID, rawProjectID, lang string, withEditorBridge bool) (web.Result, error) {
	entityType := strings.TrimSpace(rawEntityType)
	entityID := strings.TrimSpace(rawEntityID)
	if entityType != "" && entityID != "" && h.templatePreview != nil {
		projectID := strings.TrimSpace(rawProjectID)
		if projectID == "" {
			projectID = blockProjectID
		}
		return h.renderEntityPreview(c, &presentationcontract.PreviewInstanceReq{
			EntityType:    entityType,
			EntityID:      entityID,
			ProjectID:     projectID,
			Lang:          lang,
			BlockID:       blockID,
			BlockDocument: doc,
		}, withEditorBridge)
	}
	return h.renderPreview(c, doc, blockProjectID, "", withEditorBridge, lang, workbenchservice.PreviewDocBlock)
}
