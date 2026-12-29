package projecthttp

import (
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// SiteHandle 提供站点详情、创建和外观配置的后台数据接口。
type SiteHandle struct {
	svc *projectservice.SiteService
}

func NewSiteHandle(svc *projectservice.SiteService) *SiteHandle {
	return &SiteHandle{svc: svc}
}

func (h *SiteHandle) Get(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.ProjectIDQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	siteID := strings.TrimSpace(c.Param("id"))
	if projectID == "" || siteID == "" {
		return nil, projectParamErr()
	}

	return h.svc.GetSite(c.Context(), projectID, siteID)
}

func (h *SiteHandle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteCreateReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.CreateSite(c.Context(), req)
}

func (h *SiteHandle) ApplyAppearance(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteAppearanceApplyReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ApplyAppearance(c.Context(), req)
}

func (h *SiteHandle) InstallTheme(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SiteThemeInstallReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.InstallTheme(c.Context(), req)
}
