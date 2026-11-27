package workbenchhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// OutlineTreeTemplate 是结构树片段模板。
const OutlineTreeTemplate = "fragments/outline_tree"

// InspectorPanelTemplate 是检查器面板片段模板。
const InspectorPanelTemplate = "fragments/inspector_panel"

// InspectorPanel 渲染选中节点的检查器面板片段。
func (h *Handle) InspectorPanel(c *gin.Context) {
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

	tab := strings.TrimSpace(req.Tab)
	projectID := strings.TrimSpace(req.ProjectID)

	sections, err := h.svc.InspectorSections(c.Request.Context(), node, tab, projectID, workbenchTrFunc(c), req.Device)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(response.InternalKey))
		return
	}

	pageview.RenderBare(c, InspectorPanelTemplate, &workbenchdto.InspectorPanelResp{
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
		pageview.FailParam(c, "workbench")
		return
	}
	if doc := req.Document; doc != "" {
		_ = json.Unmarshal([]byte(doc), &page)
	}
	selectedID := strings.TrimSpace(req.SelectedID)
	filter := strings.ToLower(strings.TrimSpace(req.Filter))

	pageview.RenderBare(c, OutlineTreeTemplate, &workbenchdto.OutlineTreeResp{
		HTML: workbenchservice.RenderOutlineHTML(page.Root, selectedID, filter, workbenchTrFunc(c)),
	})
}
