package contenthttp

import (
	"context"
	contentcontract "go_wp/internal/module/content/contract"
	"strings"

	"go_wp/internal/middleware/builtin"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type ContentPublicHandle struct {
	search func(context.Context, *contentdto.PublicSearchReq) (*contentcontract.PublicSearchData, error)
}

func NewContentPublicHandle(search func(context.Context, *contentdto.PublicSearchReq) (*contentcontract.PublicSearchData, error)) *ContentPublicHandle {
	return &ContentPublicHandle{search: search}
}
func resolvePublicSearchScope(c *web.Ctx, raw string) (string, string, bool) {
	reqProjectID := strings.TrimSpace(raw)
	if projectID, siteID, _, _, ok := builtin.SiteScopeFromCtx(c); ok && projectID != "" {
		if reqProjectID != "" && reqProjectID != projectID {
			return "", "", false
		}
		return projectID, siteID, true
	}
	return "", "", false
}

func (h *ContentPublicHandle) Search(c *web.Ctx) (any, error) {
	req, err := binding.Query[contentdto.PublicSearchReq](c)
	if err != nil {
		return nil, err
	}

	projectID, siteID, ok := resolvePublicSearchScope(c, req.ProjectID)
	if !ok {
		return nil, contentenums.SiteForbidden()
	}

	req.ProjectID = projectID
	req.SiteID = siteID
	return h.search(c.Context(), req)
}
