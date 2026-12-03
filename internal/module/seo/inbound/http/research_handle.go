package seohttp

import (
	"github.com/gin-gonic/gin"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

// ResearchHandle 是关键词研究页与直接拉取接口。
type ResearchHandle struct {
	svc *seoservice.Service
}

// NewResearchHandle 构造研究页句柄。
func NewResearchHandle(svc *seoservice.Service) *ResearchHandle {
	return &ResearchHandle{svc: svc}
}

// Page 渲染关键词与机会页。
func (h *ResearchHandle) Page(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.ResearchPageQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.KeywordsPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, "admin/traffic/keywords.html", data)
}

// Run 直接拉取一次 DataForSEO 结果。
func (h *ResearchHandle) Run(c *gin.Context) {
	req, err := binding.ParseForm[seodto.ResearchRunReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	data, err := h.svc.RunResearch(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.RenderFragment(c, "admin/traffic/components/research_result.html", data)
}
