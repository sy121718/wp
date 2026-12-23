package pubhttp

import (
	"context"

	pubdto "go_wp/internal/module/publication/dto"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/binding"

	"go_wp/pkg/web"
)

type SeoAuditHandle struct {
	run func(context.Context, *pubdto.SeoAuditReq) (pubservice.AuditResult, error)
}

func NewSeoAuditHandle(run func(context.Context, *pubdto.SeoAuditReq) (pubservice.AuditResult, error)) *SeoAuditHandle {
	return &SeoAuditHandle{run: run}
}

// SeoAudit 仅从表单体读取工程及站点，响应为 Jet 片段。
func (h *SeoAuditHandle) SeoAudit(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[pubdto.SeoAuditReq](c)
	if err != nil {
		return nil, err
	}
	result, err := h.run(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	c.Assign("Result", result)
	return c.Fragment("admin/analytics/components/seo_audit_result.html"), nil
}
