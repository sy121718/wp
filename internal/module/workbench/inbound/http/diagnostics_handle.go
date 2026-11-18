package workbenchhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
)

// DiagnosticsTemplate 是检查面板片段模板。
const DiagnosticsTemplate = "fragments/diagnostics_list"

// Diagnostics 渲染当前编辑器文档的只读诊断清单。
//
// 输入是与保存 / 预览同一形状的编辑器文档；诊断在 builder 的工作副本上进行，
// 不写库、不改页面版本，也不改变编译与发布的校验出口 —— 它只是成功响应的一部分。
func (h *Handle) Diagnostics(c *gin.Context) {
	req, err := binding.ParseJSON[workbenchdto.DiagnosticsReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, workbenchErrScene, facing.New(workbenchenums.ErrDraftDecodeFailed))
		return
	}
	page, err := diagnosticsPageOf(req.Document)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, workbenchErrScene, err)
		return
	}
	pageview.RenderBare(c, DiagnosticsTemplate, diagnosticsViewOf(builder.DiagnosePage(page)))
}

// diagnosticsPageOf 解析编辑器文档：缺文档与坏 JSON 都是可对外说明的参数错误。
func diagnosticsPageOf(raw json.RawMessage) (*builder.Page, error) {
	if len(raw) == 0 {
		return nil, workbenchShortError(workbenchenums.ErrDraftDocumentEmpty)
	}
	page, err := builder.ParsePage(json.RawMessage(raw))
	if err != nil || page == nil {
		return nil, facing.New(workbenchenums.ErrDraftDecodeFailed)
	}
	return page, nil
}

// diagnosticsViewOf 把诊断事实投影成模板数据；展示结构只在 DTO 里定义一次。
func diagnosticsViewOf(issues []builder.NodeIssue) *workbenchdto.DiagnosticsResp {
	rows := make([]workbenchdto.DiagnosticsIssueResp, 0, len(issues))
	for _, issue := range issues {
		rows = append(rows, workbenchdto.DiagnosticsIssueResp{
			NodeID: issue.NodeID, NodeType: issue.NodeType,
			Path: issue.Path, Severity: issue.Severity, Message: issue.Message,
		})
	}
	return &workbenchdto.DiagnosticsResp{Issues: rows}
}
