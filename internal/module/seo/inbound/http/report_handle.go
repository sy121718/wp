package seohttp

import (
	"github.com/gin-gonic/gin"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

// ReportHandle 是流量报告目录、运行与结果片段。
type ReportHandle struct {
	svc *seoservice.Service
}

// NewReportHandle 构造报告页句柄。
func NewReportHandle(svc *seoservice.Service) *ReportHandle {
	return &ReportHandle{svc: svc}
}

// Page 渲染报告目录页。
func (h *ReportHandle) Page(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.ReportRunQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.ReportsPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, "admin/traffic/reports.html", data)
}

// Run 发起一次报告运行。
func (h *ReportHandle) Run(c *gin.Context) {
	req, err := binding.ParseForm[seodto.ReportRunReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	if _, err := h.svc.StartReport(c.Request.Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// Detail 渲染一次报告运行的状态与结果。
func (h *ReportHandle) Detail(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.ReportRunQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.ReportRunDetail(c.Request.Context(), query.Project, query.Run)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderFragment(c, "admin/traffic/components/report_run.html", data)
}

// Cancel 取消排队或运行中的报告。
func (h *ReportHandle) Cancel(c *gin.Context) {
	req, err := binding.ParseForm[seodto.ReportCancelReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	if err := h.svc.CancelReport(c.Request.Context(), req.Project, req.RunID); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}
