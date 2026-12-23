package imbothttp

import (
	"strings"

	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) ListReports(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReportsPageData(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return web.OK(data.Jobs), nil
}

func (h *Handle) SaveReport(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.ReportJobFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SaveReportJob(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImRptSaved, "汇报任务已保存"), nil
}

func (h *Handle) DeleteReport(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.ReportJobIDReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteReportJob(c.Request().Context(), req.ProjectID, req.ID); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImRptDel, "汇报任务已删除"), nil
}

func (h *Handle) RunReportNow(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[imbotdto.ReportJobIDReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RunReportJob(c.Request().Context(), req.ProjectID, req.ID); err != nil {
		return nil, err
	}
	return web.SuccessMessage(imbotenums.MsgImRptSent, "汇报已发送"), nil
}

func (h *Handle) ListDeliveries(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(q.Project) == "" {
		return nil, imbotenums.Err(imbotenums.ErrImProjReq)
	}
	res, err := h.svc.ListDeliveryLogs(c.Request().Context(), q.Project, q.Page, q.Limit)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}
