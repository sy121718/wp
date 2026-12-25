package workbenchdto

import (
	"errors"
	"go_wp/pkg/builder/source"
	"net/url"
	"strings"
)

type PreviewStateReq struct {
	PreviewState source.PreviewState `form:"previewState" binding:"omitempty,oneof=default loading empty unauthenticated validation-error service-error submitting success out-of-stock variant-required forbidden not-found"`
}

// EditorQueryReq 是工作台编辑器页面的查询参数：block / template / instance 三选一。
type EditorQueryReq struct {
	Block      string `form:"block"`
	Template   string `form:"template"`
	Instance   string `form:"instance"`
	ID         string `form:"id"`
	ProjectID  string `form:"projectId"`
	EntityID   string `form:"entityId"`
	EntityType string `form:"entityType"`
	ReturnURL  string `form:"returnUrl"`
	// Lang 是当前编辑语种：非主语言时画布走 Overlay、检查器只解锁可本地化字段。
	Lang string `form:"lang"`
}

// PreviewQueryReq 是页面与全局块预览 GET 端点的查询参数。
type PreviewQueryReq struct {
	ID         string `form:"id"`
	Editor     string `form:"editor"`
	Lang       string `form:"lang"`
	ProjectID  string `form:"projectId"`
	EntityType string `form:"entityType"`
	EntityID   string `form:"entityId"`
}

// TemplatePreviewQueryReq 是模板与实例预览 GET 端点的查询参数。
type TemplatePreviewQueryReq struct {
	Instance   string `form:"instance"`
	Template   string `form:"template"`
	ProjectID  string `form:"projectId"`
	EntityType string `form:"entityType"`
	EntityID   string `form:"entityId"`
	Editor     string `form:"editor"`
}

// DashboardQueryReq 是概览页的时间范围、粒度、项目、站点与双标签查询参数。
type DashboardQueryReq struct {
	Range       string `form:"range"`
	Granularity string `form:"granularity"`
	From        string `form:"from"`
	To          string `form:"to"`
	Project     string `form:"project"`
	Site        string `form:"site"`
	Tab         string `form:"tab"`
	Task        string `form:"task"`
}

// BindQuery 拒绝重复或纯空白工程参数，避免显式选择悄然退回跨工程查询。
func (r *DashboardQueryReq) BindQuery(v url.Values) error {
	if len(v["project"]) > 1 || (r.Project != "" && strings.TrimSpace(r.Project) == "") {
		return errors.New("工程参数无效")
	}
	return nil
}

type MetricsQuery struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	Period    string `form:"period" binding:"required,oneof=today yesterday week month year"`
}
