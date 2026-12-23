package workbenchhttp

import (
	"context"
	"net/http"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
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

// OutlineTreeTemplate 是结构树片段模板。
const OutlineTreeTemplate = "fragments/outline_tree"

// InspectorPanelTemplate 是检查器面板片段模板。
const InspectorPanelTemplate = "fragments/inspector_panel"

// InspectorPanel 渲染选中节点的检查器面板片段。
func (h *Handle) InspectorPanel(c *web.Ctx) {
	req, err := binding.ParseForm[workbenchdto.InspectorPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrPreviewParamsIncomplete))
		return
	}
	nodeID := strings.TrimSpace(req.NodeID)
	node, err := workbenchservice.FindDocNode(json.RawMessage(req.Document), nodeID)
	if err != nil || node == nil {

		pageview.RenderBare(c, InspectorPanelTemplate, &workbenchdto.InspectorPanelResp{NodeID: ""})
		return
	}

	sections, err := h.svc.InspectorSections(c.Request().Context(), node, strings.TrimSpace(req.Tab), strings.TrimSpace(req.ProjectID), req.Device)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(response.InternalKey))
		return
	}

	resp := &workbenchdto.InspectorPanelResp{
		NodeID: nodeID, NodeType: node.Type,
		Sections: sections,
	}
	// 非主语言时检查器只解锁可本地化槽位：事实由 l10n 读口给（含归属与白名单校验），
	// 模板按 FieldKind 渲染控件与保存/清空动作，不再输出整份组件字段。
	h.fillL10nSlots(c.Request().Context(), resp, strings.TrimSpace(req.ProjectID), *req)
	pageview.RenderBare(c, InspectorPanelTemplate, resp)
}

// OutlineTree 渲染草稿文档的结构树片段。
func (h *Handle) OutlineTree(c *web.Ctx) {
	var page struct {
		Root []workbenchservice.OutlineNode `json:"root"`
	}
	req, err := binding.ParseForm[workbenchdto.OutlineTreeReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
		return
	}
	if doc := req.Document; doc != "" {
		_ = json.Unmarshal([]byte(doc), &page)
	}
	selectedID := strings.TrimSpace(req.SelectedID)
	filter := strings.ToLower(strings.TrimSpace(req.Filter))

	pageview.RenderBare(c, OutlineTreeTemplate, &workbenchdto.OutlineTreeResp{
		Nodes: workbenchservice.OutlineView(page.Root, selectedID, filter),
	})
}

// fillL10nSlots 在主语言下保持原面板；非主语言时把槽位事实填进回执。
func (h *Handle) fillL10nSlots(ctx context.Context, resp *workbenchdto.InspectorPanelResp, projectID string, req workbenchdto.InspectorPanelReq) {
	lang, defaultLang := h.svc.NormalizeLang(ctx, projectID, req.Lang)
	entityType, entityID := strings.TrimSpace(req.EntityType), strings.TrimSpace(req.EntityID)
	if lang == "" || lang == defaultLang || entityType == "" || entityID == "" || projectID == "" {
		return
	}
	slots, err := h.svc.L10nSlots(ctx, projectID, entityType, entityID, lang)
	if err != nil {
		return
	}
	resp.L10nEnabled = true
	resp.ProjectID, resp.EntityType, resp.EntityID, resp.Lang = projectID, entityType, entityID, lang
	resp.Rows = l10nSlotViews(slots)
}

// l10nSlotViews 把 l10n 读口事实投影成检查器渲染数据。
func l10nSlotViews(slots []l10ncontract.EditorSlot) []workbenchdto.L10nSlotView {
	out := make([]workbenchdto.L10nSlotView, 0, len(slots))
	for _, slot := range slots {
		var suggestions []workbenchdto.L10nSuggestion
		if len(slot.Suggestions) > 0 {
			suggestions = make([]workbenchdto.L10nSuggestion, 0, len(slot.Suggestions))
			for _, sg := range slot.Suggestions {
				suggestions = append(suggestions, workbenchdto.L10nSuggestion{
					SourceText: sg.SourceText,
					Text:       sg.Text,
				})
			}
		}
		out = append(out, workbenchdto.L10nSlotView{
			Path: slot.Path, Kind: slot.Kind, Source: slot.Source, Approved: slot.Approved,
			ApprovedSource: slot.ApprovedSource,
			Draft:          slot.Draft, DraftEngine: slot.DraftEngine, Version: slot.Version, Missing: slot.Missing,
			Stale: slot.Stale, Synced: slot.Synced, DraftStale: slot.DraftStale,
			Suggestions: suggestions,
		})
	}
	return out
}
