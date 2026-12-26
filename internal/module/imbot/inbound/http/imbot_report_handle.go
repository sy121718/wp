package imbothttp

import (
	"strings"

	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) ListReports(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	data, err := h.svc.ReportsPageData(c.Context(), q)
	if err != nil {
		return nil, err
	}

	return data.Jobs, nil
}

func (h *Handle) SaveReport(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.ReportJobFormReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.SaveReportJob(c.Context(), req)
	return err
}

func (h *Handle) DeleteReport(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.ReportJobIDReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteReportJob(c.Context(), req.ProjectID, req.ID)
}

func (h *Handle) RunReportNow(c *web.Ctx) error {
	req, err := binding.Form[imbotdto.ReportJobIDReq](c)
	if err != nil {
		return err
	}
	return h.svc.RunReportJob(c.Context(), req.ProjectID, req.ID)
}

func (h *Handle) ListDeliveries(c *web.Ctx) (any, error) {
	q, err := binding.Query[imbotdto.ReportListQuery](c)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(q.Project) == "" {
		return nil, imbotenums.Err(imbotenums.ErrImProjReq)
	}
	return h.svc.ListDeliveryLogs(c.Context(), q.Project, q.Page, q.Limit)
}
