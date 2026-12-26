package workbenchhttp

import (
	"context"
	"net/http"
	"strings"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/editor"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// InspectorPanel 渲染选中节点的检查器面板片段。
func (h *Handle) InspectorPanel(c *web.Ctx) (any, error) {
	req, err := binding.Form[workbenchdto.InspectorPanelReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPreviewParamsIncomplete), http.StatusBadRequest)
	}
	nodeID := strings.TrimSpace(req.NodeID)
	node, err := editor.FindDocNode(json.RawMessage(req.Document), nodeID)
	if err != nil || node == nil {
		return &workbenchdto.InspectorPanelResp{NodeID: ""}, nil
	}

	ctx := c.Request().Context()
	sections, err := h.svc.InspectorSections(ctx, node, strings.TrimSpace(req.Tab), strings.TrimSpace(req.ProjectID), req.Device)
	if err != nil {
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusInternalServerError)
	}

	resp := &workbenchdto.InspectorPanelResp{
		NodeID: nodeID, NodeType: node.Type,
		Sections: sections,
	}
	// 非主语言时检查器只解锁可本地化槽位：事实由 l10n 读口给（含归属与白名单校验），
	// 模板按 FieldKind 渲染控件与保存/清空动作，不再输出整份组件字段。
	if err := h.fillL10nSlots(ctx, resp, strings.TrimSpace(req.ProjectID), *req); err != nil {
		return nil, err
	}
	return resp, nil
}

// OutlineTree 渲染草稿文档的结构树片段。
func (h *Handle) OutlineTree(c *web.Ctx) (any, error) {
	var page struct {
		Root []workbenchservice.OutlineNode `json:"root"`
	}
	req, err := binding.Form[workbenchdto.OutlineTreeReq](c)
	if err != nil {
		return nil, err
	}
	if doc := req.Document; doc != "" {
		_ = json.Unmarshal([]byte(doc), &page)
	}
	selectedID := strings.TrimSpace(req.SelectedID)
	filter := strings.ToLower(strings.TrimSpace(req.Filter))

	return &workbenchdto.OutlineTreeResp{
		Nodes: editor.BuildOutlineView(page.Root, selectedID, filter),
	}, nil
}

// fillL10nSlots 在主语言下保持原面板；非主语言时把槽位事实填进回执。
func (h *Handle) fillL10nSlots(ctx context.Context, resp *workbenchdto.InspectorPanelResp, projectID string, req workbenchdto.InspectorPanelReq) error {
	lang, defaultLang, err := h.svc.NormalizeLang(ctx, projectID, req.Lang)
	if err != nil {
		return err
	}
	entityType, entityID := strings.TrimSpace(req.EntityType), strings.TrimSpace(req.EntityID)
	if lang == "" || lang == defaultLang || entityType == "" || entityID == "" || projectID == "" {
		return nil
	}
	slots, err := h.svc.L10nSlots(ctx, projectID, entityType, entityID, lang)
	if err != nil {
		return nil
	}
	resp.L10nEnabled = true
	resp.ProjectID, resp.EntityType, resp.EntityID, resp.Lang = projectID, entityType, entityID, lang
	resp.Slots = slots
	return nil
}
