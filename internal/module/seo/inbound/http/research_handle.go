package seohttp

import (
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ResearchHandle 是关键词研究页与批次执行接口。
type ResearchHandle struct {
	svc *seoservice.Service
}

// NewResearchHandle 构造研究页句柄。
func NewResearchHandle(svc *seoservice.Service) *ResearchHandle {
	return &ResearchHandle{svc: svc}
}

// Page 渲染关键词与机会页。
func (h *ResearchHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.ResearchPageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.KeywordsPage(c.Context(), query.Project, query.ID)
}

// Run 复用近期报告或经确认后发起研究。
func (h *ResearchHandle) Run(c *web.Ctx) (any, error) {
	req, err := binding.Form[seodto.ResearchRunReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.RunResearch(c.Context(), req)
}
