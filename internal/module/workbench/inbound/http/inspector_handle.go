package workbenchhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// OutlineTreeTemplate 是结构树片段模板。
const OutlineTreeTemplate = "fragments/outline_tree"

// OutlineTreeResp 是结构树片段的渲染数据。
type OutlineTreeResp struct {
	HTML string
}

// InspectorPanelTemplate 是检查器面板片段模板。
const InspectorPanelTemplate = "fragments/inspector_panel"

// InspectorPanelResp 是检查器面板片段的渲染数据。
type InspectorPanelResp struct {
	NodeID   string
	NodeType string

	Sections any
}

// InspectorPanel 渲染选中节点的检查器面板片段。
func (h *Handle) InspectorPanel(c *gin.Context) {
	req, err := binding.ParseForm[workbenchdto.InspectorPanelReq](c)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, workbenchenums.ErrPreviewParamsIncomplete)
		return
	}
	nodeID := strings.TrimSpace(req.NodeID)
	node, err := workbenchservice.FindDocNode(json.RawMessage(req.Document), nodeID)
	if err != nil || node == nil {

		pageview.RenderBare(c, InspectorPanelTemplate, &InspectorPanelResp{NodeID: ""})
		return
	}

	tab := strings.TrimSpace(req.Tab)
	projectID := strings.TrimSpace(req.ProjectID)

	sections, err := h.svc.InspectorSections(c.Request.Context(), node, tab, projectID, workbenchTrFunc(c))
	if err != nil {
		response.ErrorWithMessage(c, http.StatusInternalServerError, response.InternalKey)
		return
	}

	pageview.RenderBare(c, InspectorPanelTemplate, &InspectorPanelResp{
		NodeID: nodeID, NodeType: node.Type,
		Sections: sections,
	})
}

// OutlineTree 渲染草稿文档的结构树片段。
func (h *Handle) OutlineTree(c *gin.Context) {
	var page struct {
		Root []workbenchservice.OutlineNode `json:"root"`
	}
	req, err := binding.ParseForm[workbenchdto.OutlineTreeReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if doc := req.Document; doc != "" {
		_ = json.Unmarshal([]byte(doc), &page)
	}
	selectedID := strings.TrimSpace(req.SelectedID)
	filter := strings.ToLower(strings.TrimSpace(req.Filter))

	pageview.RenderBare(c, OutlineTreeTemplate, &OutlineTreeResp{
		HTML: workbenchservice.RenderOutlineHTML(page.Root, selectedID, filter, workbenchTrFunc(c)),
	})
}
