package livechathttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	livechatdto "go_wp/internal/module/livechat/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/realtime"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

const visitorCookieName = "gowp_lc_vid"

func (h *Handle) ensureVisitorCookie(c *web.Ctx) string {
	raw := ""
	if ck, err := c.Request().Cookie(visitorCookieName); err == nil && ck != nil {
		raw = ck.Value
	}
	key, signed, changed := h.svc.VerifyOrIssueVisitorKey(raw)
	if changed {
		http.SetCookie(c.Writer(), &http.Cookie{
			Name:     visitorCookieName,
			Value:    signed,
			Path:     "/",
			MaxAge:   30 * 86400,
			HttpOnly: true,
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

func (h *Handle) VisitorConfig(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}
	cfg, err := h.svc.PublicConfig(c.Request().Context(), q.ProjectID)
	if err != nil {
		return nil, err
	}
	return web.OK(cfg), nil
}

func (h *Handle) VisitorOpenSession(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[livechatdto.VisitorSessionReq](c)
	if err != nil {
		return nil, err
	}
	resp, err := h.svc.OpenOrResumeSession(c.Request().Context(), h.ensureVisitorCookie(c), req)
	if err != nil {
		return nil, err
	}
	return web.OK(resp), nil
}

func (h *Handle) VisitorMessages(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[livechatdto.ProjectQuery](c)
	if err != nil {
		return nil, err
	}
	resp, err := h.svc.VisitorListMessages(c.Request().Context(), q.ProjectID, h.readVisitorKey(c.Request()), c.Param("id"))
	if err != nil {
		return nil, err
	}
	return web.OK(resp), nil
}

func (h *Handle) VisitorSendMessage(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[livechatdto.VisitorMessageReq](c)
	if err != nil {
		return nil, err
	}
	resp, err := h.svc.VisitorSendMessage(c.Request().Context(), h.ensureVisitorCookie(c), c.Param("id"), req)
	if err != nil {
		return nil, err
	}
	return web.OK(resp), nil
}

func (h *Handle) VisitorHandoff(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[livechatdto.VisitorHandoffReq](c)
	if err != nil {
		return nil, err
	}
	resp, err := h.svc.VisitorRequestHandoff(c.Request().Context(), req.ProjectID, h.readVisitorKey(c.Request()), c.Param("id"))
	if err != nil {
		return nil, err
	}
	return web.OK(resp), nil
}

func (h *Handle) VisitorStream(c *web.Ctx) (web.Result, error) {
	convID := strings.TrimSpace(c.Param("id"))
	handler := realtime.NewSSEHandler(realtime.StreamConfig{
		Hub: h.hub,
		ScopeOf: func(r *http.Request) (realtime.Scope, error) {
			vKey := h.readVisitorKey(r)
			pid, err := h.svc.VerifyVisitorSessionOwned(r.Context(), r.URL.Query().Get("projectId"), vKey, convID)
			if err != nil {
				return realtime.Scope{}, err
			}
			return realtime.Scope{ProjectID: pid, UserID: vKey}, nil
		},
		ChannelOf: func(_ *http.Request) (string, error) {
			if convID == "" {
				return "", errors.New("missing session id")
			}
			return "livechat-conv-" + convID, nil
		},
	})
	handler.ServeHTTP(c.Writer(), c.Request())
	return nil, response.ErrHandled
}

func (h *Handle) AdminStream(c *web.Ctx) (web.Result, error) {
	adminID := builtin.CurrentUserID(c)
	handler := realtime.NewSSEHandler(realtime.StreamConfig{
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
	})
	handler.ServeHTTP(c.Writer(), c.Request())
	return nil, response.ErrHandled
}
