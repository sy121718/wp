package routers

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/risk"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestSecurityRiskChecksActualResponse(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	view.InstallOnRouter(r)
	svc := securityservice.NewService(nil, a.securityEngine, nil, nil, risk.LoginOnly, nil)
	if err := a.securityObserver.Link(svc); err != nil {
		t.Fatal(err)
	}
	writes := 0
	check := func(c *web.Ctx) error {
		if err := risk.Check(c.Context(), risk.SiteLogin, risk.Subject{Site: "one", Account: "example"}); err != nil {
			return err
		}
		writes++
		return facing.WithStatus(facing.New("ErrUnauthorized"), 401)
	}
	r.JSON().POST("/entry", func(c *web.Ctx) (any, error) { return nil, check(c) })
	r.POST("/action", check).Action()
	r.POST("/fragment", func(c *web.Ctx) (web.Result, error) { return nil, check(c) }).Fragment("demo.html")
	send := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	for _, path := range []string{"/entry", "/action", "/fragment"} {
		before := writes
		var rec *httptest.ResponseRecorder
		// 若自然分钟恰好切换，重新累积该窗口的失败次数。
		start := time.Now().Unix() / 60
		for i := 0; i < 12; i++ {
			before = writes
			rec = send(path)
			if rec.Code == 429 {
				break
			}
			if rec.Code != 401 || writes != before+1 {
				t.Fatal(rec.Code, rec.Body.String())
			}
		}
		if writes < 5 || (time.Now().Unix()/60 == start && writes > 5 && path == "/entry") {
			t.Fatal(writes)
		}
		if rec.Code != 429 || writes != before || strings.Contains(rec.Body.String(), "actor_failures") {
			t.Fatal(path, rec.Code, rec.Body.String(), writes)
		}
		if path == "/action" && rec.Header().Get("X-UI-Action") != "1" {
			t.Fatal("丢失操作回执")
		}
		if path == "/fragment" && !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatal("丢失片段协议")
		}
	}
}

func TestSecurityStaticFastPath(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	detector := risk.NewSharedDetector(make([]byte, 32), forbiddenReadStore{})
	detector.Configure(risk.Features{Reputation: true, ReputationDays: 30, Windows: true, Correlation: true, Scoring: true})
	svc := securityservice.NewService(nil, a.securityEngine, nil, nil, risk.Enforce, detector)
	svc.ConfigureRisk(true, true, true)
	svc.ConfigureReviewRetention(90)
	svc.ConfigureVisitorChallenge(true, true)
	if err := a.securityObserver.Link(svc); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/static/{path...}", "/storage/{path...}", "/livez", "/readyz"} {
		r.GET(path, func(c *web.Ctx) { c.AbortWithStatus(204) })
	}
	for _, path := range []string{"/static/asset.js", "/storage/image", "/livez", "/readyz"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 204 {
			t.Fatal(path, rec.Code)
		}
	}
	if a.securityEngine.Snapshot().Requests != 0 {
		t.Fatal("静态资源或探针进入了 CRS")
	}
}

func TestSecurityEdgeAndBusinessRemainIndependent(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	if err := r.SetTrustedEdges([]string{"192.0.2.1/32"}, []string{"192.0.2.2/32"}); err != nil {
		t.Fatal(err)
	}
	svc := securityservice.NewService(nil, a.securityEngine, nil, nil, risk.Enforce, nil)
	if err := a.securityObserver.Link(svc); err != nil {
		t.Fatal(err)
	}
	r.JSON().POST("/order", func(c *web.Ctx) (any, error) {
		if err := risk.Check(c.Context(), risk.Checkout, risk.Subject{Project: "p", Site: "s", Session: "guest"}); err != nil {
			return nil, err
		}
		return nil, nil
	})
	for _, remote := range []string{"192.0.2.1:8000", "192.0.2.2:8000", "192.0.2.3:8000"} {
		limited := false
		for i := range 24 {
			req := httptest.NewRequest("POST", "/order", nil)
			req.RemoteAddr = remote
			req.Header.Set("CF-Connecting-IP", "198.51.100.5")
			req.Header.Set("EO-Connecting-IP", "198.51.100.5")
			req.Header.Set("X-Gowp-Bot-Score", "1")
			req.Header.Set("EO-Bot-Intelligence", `bot_rating="evil_bot"`)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code == 429 {
				if i < 11 {
					t.Fatal("未累积足够行为证据", i)
				}
				limited = true
				break
			}
			if rec.Code != 200 {
				t.Fatal(rec.Code, rec.Body.String())
			}
		}
		if limited != (remote != "192.0.2.3:8000") {
			t.Fatal("可信边缘与直连未分开", remote, limited)
		}
	}
}

func TestSecurityEdgeOffloadPreservesAccessGuard(t *testing.T) {
	t.Setenv("GOWP_SERVER_EDGE_STATIC_OFFLOAD", "true")
	t.Setenv("GOWP_SERVER_CLOUDFLARE_PEERS", "192.0.2.1/32")
	r, a := newSecurityObservationRouter(t)
	linkSecurityObservationService(t, a)
	guard := func(c *web.Ctx) { c.AbortWithStatus(403) }
	r.GET("/site/{path...}", guard)
	r.GET("/catalog/{path...}", guard)
	r.NoRoute(guard)
	for _, tc := range []struct {
		path          string
		trusted, skip bool
	}{
		{"/site/page", true, true}, {"/page", true, true}, {"/page", false, false}, {"/site/page?foo=1", true, false}, {"/catalog/app.js", true, false}, {"/admin/unknown", true, false},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		if !tc.trusted {
			req.RemoteAddr = "192.0.2.22:123"
		}
		req.Header.Set("CF-Connecting-IP", "198.51.100.7")
		rec := httptest.NewRecorder()
		before := a.securityEngine.Snapshot().Requests
		r.ServeHTTP(rec, req)
		if rec.Code != 403 || tc.skip != (a.securityEngine.Snapshot().Requests == before) {
			t.Fatal(tc, rec.Code)
		}
	}
}
