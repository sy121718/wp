package seohttp

import (
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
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
func (h *ReportHandle) Page(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.ReportRunQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportsPage(c.Request().Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return c.View("admin/traffic/reports.html", data), nil
}

// Run 发起一次报告运行。
func (h *ReportHandle) Run(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.ReportRunReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.StartReport(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Detail 渲染一次报告运行的状态与结果。
func (h *ReportHandle) Detail(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.ReportRunQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportRunDetail(c.Request().Context(), query.Project, query.Run)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/report_run.html", data), nil
}

// Cancel 取消排队或运行中的报告。
func (h *ReportHandle) Cancel(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.ReportCancelReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.CancelReport(c.Request().Context(), req.Project, req.RunID); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
