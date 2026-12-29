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
func resolvePublicSearchProjectID(c *web.Ctx, raw string) (string, bool) {
	reqProjectID := strings.TrimSpace(raw)
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if reqProjectID != "" && reqProjectID != trustedProjectID {
			return "", false
		}
		return trustedProjectID, true
	}
	return reqProjectID, true
}

func (h *ContentPublicHandle) Search(c *web.Ctx) (any, error) {
	req, err := binding.Query[contentdto.PublicSearchReq](c)
	if err != nil {
		return nil, err
	}

	projectID, ok := resolvePublicSearchProjectID(c, req.ProjectID)
	if !ok {
		return nil, contentenums.SiteForbidden()
	}

	req.ProjectID = projectID
	return h.search(c.Context(), req)
}
