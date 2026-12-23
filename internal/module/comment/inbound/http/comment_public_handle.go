package commenthttp

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func resolvePublicCommentProjectID(c *web.Ctx, raw string) (string, bool) {
	reqProjectID := strings.TrimSpace(raw)
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if reqProjectID != "" && reqProjectID != trustedProjectID {
			return "", false
		}
		return trustedProjectID, true
	}
	return reqProjectID, true
}

// PublicList 返回指定实体已过审的公开评论列表（访客只读接口）。
func (h *Handle) PublicList(c *web.Ctx) {
	req, err := binding.ParseQuery[commentdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "comment")
		return
	}
	projectID, ok := resolvePublicCommentProjectID(c, req.ProjectID)
	if !ok {
		pageview.FailStatus(c, http.StatusForbidden, "comment", facing.New(commentenums.ErrInvalidParam))
		return
	}
	req.ProjectID = projectID
	res, err := h.svc.ListApproved(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	response.Success(c, res)
}

// PublicSubmit 接收已登录访客提交的评论（需携带访客会话与 CSRF 令牌）。
func (h *Handle) PublicSubmit(c *web.Ctx) {
	req, err := binding.ParseJSON[commentdto.PublicSubmitReq](c)
	if err != nil {
		pageview.FailStatus(c, 400, "comment", facing.New(commentenums.ErrInvalidParam))
		return
	}
	projectID, ok := resolvePublicCommentProjectID(c, req.ProjectID)
	if !ok {
		pageview.FailStatus(c, http.StatusForbidden, "comment", facing.New(commentenums.ErrInvalidParam))
		return
	}
	req.ProjectID = projectID
	res, err := h.svc.Submit(c.Request().Context(), buildPublicSubmitReq(c, req, h.pepper))
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	response.Success(c, res)
}

func buildPublicSubmitReq(c *web.Ctx, req *commentdto.PublicSubmitReq, pepper string) *commentdto.SubmitReq {
	var visitorID uint64
	if raw, exists := c.Get(usercontract.VisitorContextKey); exists {
		if id, ok := raw.(uint64); ok && id != 0 {
			visitorID = id
		}
	}
	locale := strings.TrimSpace(req.Locale)
	if locale == "" && c != nil && c.Request() != nil {
		if al := strings.TrimSpace(c.Request().Header.Get("Accept-Language")); al != "" {
			if idx := strings.IndexAny(al, ",;"); idx > 0 {
				al = al[:idx]
			}
			locale = strings.TrimSpace(al)
		}
	}
	return &commentdto.SubmitReq{
		ProjectID:  strings.TrimSpace(req.ProjectID),
		EntityType: strings.TrimSpace(req.EntityType),
		EntityID:   strings.TrimSpace(req.EntityID),
		UserID:     visitorID,
		ParentID:   req.ParentID,
		Body:       req.Body,
		Rating:     req.Rating,
		Locale:     locale,
		IPHash:     hashClientIP(pepper, c.ClientIP()),
	}
}

func hashClientIP(pepper, ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pepper + "\x00" + ip))
	return hex.EncodeToString(sum[:16])
}
