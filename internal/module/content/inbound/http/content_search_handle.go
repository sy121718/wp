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
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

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

func (h *ContentPublicHandle) Search(c *web.Ctx) {
	req, err := binding.ParseQuery[contentdto.PublicSearchReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	projectID, ok := resolvePublicSearchProjectID(c, req.ProjectID)
	if !ok {
		pageview.FailStatus(c, http.StatusForbidden, "content", facing.New(contentenums.ErrInvalidParam))
		return
	}
	req.ProjectID = projectID
	data, err := h.svc.PublicSearch(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, "content", err)
		return
	}
	response.Success(c, data)
}
