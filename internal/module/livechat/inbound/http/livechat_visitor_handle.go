package livechathttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/realtime"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/sitehttps"

	"github.com/google/uuid"
)

func resolveLivechatSiteProject(c *web.Ctx, raw string) (string, error) {
	pid := strings.TrimSpace(raw)
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if pid != "" && pid != trustedProjectID {
			return "", livechatenums.SiteForbidden()
		}
		return trustedProjectID, nil
	}
	return pid, nil
}

const visitorCookieName = "gowp_lc_vid"

func (h *Handle) ensureVisitorCookie(c *web.Ctx) string {
	raw, _ := c.Cookie(visitorCookieName)
	key, signed, changed := h.svc.VerifyOrIssueVisitorKey(raw)
	if changed {
		http.SetCookie(c.Writer(), &http.Cookie{
			Name:     visitorCookieName,
			Value:    signed,
			Path:     "/",
			MaxAge:   30 * 86400,
			HttpOnly: true,
			Secure:   sitehttps.Enabled(),
			SameSite: http.SameSiteLaxMode,
		})
	}
	return key
}

func (h *Handle) readVisitorKey(r *http.Request) string {
	if r == nil {
		return ""
	}
	ck, err := r.Cookie(visitorCookieName)
	if err != nil || ck == nil {
		return ""
	}
	key, _, changed := h.svc.VerifyOrIssueVisitorKey(ck.Value)
	if changed {
		return ""
	}
	return key
}

func (h *Handle) VisitorConfig(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}

	pid, err := resolveLivechatSiteProject(c, q.ProjectID)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicConfig(c.Context(), pid)
}

func (h *Handle) VisitorOpenSession(c *web.Ctx) (any, error) {
	req, err := binding.JSON[livechatdto.VisitorSessionReq](c)
	if err != nil {
		return nil, err
	}

	req.ProjectID, err = resolveLivechatSiteProject(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	return h.svc.OpenOrResumeSession(c.Context(), h.ensureVisitorCookie(c), req)
}

func (h *Handle) VisitorMessages(c *web.Ctx) (any, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}

	pid, err := resolveLivechatSiteProject(c, q.ProjectID)
	if err != nil {
		return nil, err
	}
	return h.svc.VisitorListMessages(c.Context(), pid, h.readVisitorKey(c.Request()), c.Param("id"))
}

func (h *Handle) VisitorSendMessage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[livechatdto.VisitorMessageReq](c)
	if err != nil {
		return nil, err
	}

	req.ProjectID, err = resolveLivechatSiteProject(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	return h.svc.VisitorSendMessage(c.Context(), h.ensureVisitorCookie(c), c.Param("id"), req)
}

func (h *Handle) VisitorHandoff(c *web.Ctx) (any, error) {
	req, err := binding.JSON[livechatdto.VisitorHandoffReq](c)
	if err != nil {
		return nil, err
	}

	pid, err := resolveLivechatSiteProject(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	return h.svc.VisitorRequestHandoff(c.Context(), pid, h.readVisitorKey(c.Request()), c.Param("id"))
}

func (h *Handle) VisitorStream(c *web.Ctx) (web.Result, error) {
	convID := strings.TrimSpace(c.Param("id"))
	if _, err := uuid.Parse(convID); err != nil {
		return nil, livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	scopedPID, scopeErr := resolveLivechatSiteProject(c, c.QueryValue("projectId"))
	realtime.NewSSEHandler(realtime.StreamConfig{
		Hub: h.hub,
		ScopeOf: func(r *http.Request) (realtime.Scope, error) {
			if scopeErr != nil {
				return realtime.Scope{}, scopeErr
			}
			vKey := h.readVisitorKey(r)
			pid, err := h.svc.VerifyVisitorSessionOwned(r.Context(), scopedPID, vKey, convID)
			if err != nil {
				return realtime.Scope{}, err
			}
			return realtime.Scope{ProjectID: pid, UserID: vKey}, nil
		},
		ChannelOf: func(_ *http.Request) (string, error) {
			return "livechat-conv-" + convID, nil
		},
	}).ServeHTTP(c.Writer(), c.Request())
	return nil, response.ErrHandled
}

func (h *Handle) AdminStream(c *web.Ctx) (web.Result, error) {
	adminID := builtin.CurrentUserID(c)
	realtime.NewSSEHandler(realtime.StreamConfig{
		Hub: h.hub,
		ScopeOf: func(r *http.Request) (realtime.Scope, error) {
			pid, err := h.svc.ResolveAdminProject(r.Context(), r.URL.Query().Get("projectId"))
			if err != nil || adminID == 0 {
				return realtime.Scope{}, errors.New("unauthorized")
			}
			return realtime.Scope{ProjectID: pid, UserID: "admin-" + strconv.FormatUint(adminID, 10)}, nil
		},
		ChannelOf: func(_ *http.Request) (string, error) {
			return "livechat-admin", nil
		},
	}).ServeHTTP(c.Writer(), c.Request())
	return nil, response.ErrHandled
}
