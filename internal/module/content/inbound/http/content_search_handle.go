package contenthttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"

	"go_wp/pkg/web"
)

type ContentPublicHandle struct {
	svc contentcontract.PublicSearchReader
}

func NewContentPublicHandle(svc contentcontract.PublicSearchReader) *ContentPublicHandle {
	return &ContentPublicHandle{svc: svc}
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
		return nil, facing.WithStatus(facing.New(contentenums.ErrInvalidParam), http.StatusForbidden)
	}

	req.ProjectID = projectID
	ctx := c.Request().Context()

	data, err := h.svc.PublicSearch(ctx, req)
	if err != nil {
		return nil, err
	}

	return data, nil
}
