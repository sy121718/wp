package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestOpenAPIClaimAcrossInstances(t *testing.T) {
	_, tokens, db := newTokenPanelEnv(t)
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	if _, err := e.AddPolicy("7", "/api/ai/chat", "POST", "ai:chat"); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	issue := func(project string) (string, int64) {
		token, identity, err := tokens.IssueActingAs(ctx, 7, project, 12)
		if err != nil {
			t.Fatal(err)
		}
		return token, identity.TokenID
	}
	a, aid := issue("one")
	b, _ := issue("one")
	entered, resume := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	newGateway := func() *web.Router {
		r := web.New(nil)
		group := r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(tokens)), mw.HTTPIdempotencyMiddleware(aiservice.NewOpenAPIIdempotencyStore(db), true)).JSON()
		group.PATCH("/products/{id}", func(c *web.Ctx) {
			n := calls.Add(1)
			if n == 1 {
				close(entered)
				<-resume
			}
			code := 200
			switch c.Param("id") {
			case "bad":
				code = 422
			case "unknown":
				code = 500
			case "timeout":
				code = 408
			}
			c.JSON(code, map[string]any{"n": n, "project": mw.OpenAPIProjectScope(c)})
		}).OpenAPI(web.APIMeta{Domain: "products", RequiresIdem: true})
		return r
	}
	first, second := newGateway(), newGateway()
	const target = "42?project=one&v=1&v=2"
	const key = "operation-A"
	call := func(gw *web.Router, credential, id, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/products/"+path, strings.NewReader(`{"active":true}`))
		req.Header.Set("Authorization", "Bearer "+credential)
		req.Header.Set("Idempotency-Key", id)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, req)
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, status int, replayed bool) {
		t.Helper()
		if rec.Code != status || (rec.Header().Get(mw.HeaderIdempotencyReplayed) == "true") != replayed {
			t.Fatalf("预期 %d 回放 %v，实际 %d %s", status, replayed, rec.Code, rec.Body.String())
		}
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(first, a, key, target) }()
	select {
	case <-entered:
	case r := <-done:
		t.Fatalf("未执行首次请求 %d %s", r.Code, r.Body.String())
	case <-time.After(10 * time.Second):
		t.Fatal("等待首次请求超时")
	}
	concurrent := call(second, a, key, target)
	close(resume)
	check(<-done, 200, false)
	check(concurrent, 409, false)
	check(call(second, a, key, target), 200, true)
	check(call(first, a, key, "43?project=one&v=1&v=2"), 409, false)
	check(call(first, a, key, "42?project=one&v=1&v=3"), 409, false)
	if calls.Load() != 1 {
		t.Fatal("重复执行")
	}
	var initial aimodel.APIIdempotencyRow
	if err := db.First(&initial).Error; err != nil || initial.IdemKey == key || len(initial.IdemKey) != 64 {
		t.Fatalf("幂等记录未按身份隔离 %v", err)
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := db.Model(&initial).Update("create_time", old).Error; err != nil {
		t.Fatal(err)
	}
	check(call(second, a, key, target), 200, false)
	check(call(first, a, key, target), 200, true)
	if err := aiservice.NewOpenAPIIdempotencyStore(db).Finish(ctx, initial.ID, 200, []byte("{}")); err == nil {
		t.Fatal("旧请求不能覆盖换代后的结果")
	}
	check(call(second, b, key, target), 200, false)
	if err := db.Model(&aimodel.AIAccessTokenEntity{}).Where("id=?", aid).Update("project_id", "two").Error; err != nil {
		t.Fatal(err)
	}
	rec := call(first, a, key, target)
	check(rec, 200, false)
	if !strings.Contains(rec.Body.String(), "two") || calls.Load() != 4 {
		t.Fatal("同一令牌的工程变化必须隔离")
	}
	check(call(second, a, "bad", "bad"), 422, false)
	check(call(first, a, "bad", "bad"), 422, true)
	for _, item := range []struct {
		id     string
		status int
	}{{"unknown", 500}, {"timeout", 408}} {
		check(call(first, a, item.id, item.id), item.status, false)
		check(call(second, a, item.id, item.id), 409, false)
	}
	if err := db.Model(&aimodel.APIIdempotencyRow{}).Where("actor=?", 7).Update("create_time", old).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&aimodel.AIAccessTokenEntity{}).Where("id=?", aid).Update("expires_at", old).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.Create(ctx, &aidto.TokenCreateReq{UserID: 7, Name: "pat", Scopes: []string{"order:list"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&aimodel.AIAccessTokenEntity{}).Where("kind=?", "pat").Update("expires_at", old).Error; err != nil {
		t.Fatal(err)
	}
	module := aihttp.AIModule{Tokens: tokens, OpenAPIIdem: aiservice.NewOpenAPIIdempotencyStore(db)}
	task := module.Tasks()[0]
	stop := task.Start(ctx)
	defer stop()
	for deadline := time.Now().Add(5 * time.Second); ; {
		var rows, creds int64
		if err := db.Model(&aimodel.APIIdempotencyRow{}).Count(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&aimodel.AIAccessTokenEntity{}).Count(&creds).Error; err != nil {
			t.Fatal(err)
		}
		if rows == 2 && creds == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("回收后应有 2 笔待核、1 个有效代调和 1 个个人令牌，实际 %d/%d", rows, creds)
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(call(first, a, key, target), 401, false)
	check(call(second, b, key, target), 200, false)
	var pending int64
	if err := db.Model(&aimodel.APIIdempotencyRow{}).Where("status_code=0").Count(&pending).Error; err != nil || pending != 2 {
		t.Fatalf("未知结果被自动回收 %v %d", err, pending)
	}
}

func TestAISessionPagesTrustAuthenticatedOwner(t *testing.T) {
	sessions, _ := newAISessionService(t)
	appendFor := func(id int64, body string) *aidto.AppendEventResult {
		return appendEvent(t, sessions, aidto.AppendEventReq{UserID: id, SessionKey: fmt.Sprintf("session-%d", id), Content: body, Kind: string(aienums.EventKindUser)})
	}
	a := appendFor(101, "alice-message")
	b := appendFor(202, "bob-message")
	h := aihttp.NewHandle(nil, aihttp.AIPagePorts{SessionPort: sessions})
	api := aihttp.NewSessionHandle(sessions)
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	var uid int64 = 101
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", uid); c.Next() })
	view.SetAdminPort(view.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool { return path == "/admin/ai/sessions" && method == "GET" }})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	r.GET("/admin/ai/sessions", h.SessionsPage)
	r.GET("/admin/ai/sessions/detail", h.SessionDetailPage)
	r.GET("/admin/my/ai-sessions/detail", h.MySessionDetailPage)
	if err := r.Group("/admin/ai").BindViews(); err != nil {
		t.Fatal(err)
	}
	if err := r.Group("/admin/my").BindViews(); err != nil {
		t.Fatal(err)
	}

	r.JSON().GET("/api/ai/session/events", api.Events)
	r.JSON().GET("/api/ai/session/get", api.Get)
	get := func(path string, id int64, code int) string {
		t.Helper()
		req := httptest.NewRequest("GET", fmt.Sprintf("%s?id=%d&user=202&user=101", path, id), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s 应为 %d，实际 %d: %.250s", path, code, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	const detail = "/admin/ai/sessions/detail"
	for _, path := range []string{detail, "/api/ai/session/events", "/api/ai/session/get"} {
		if strings.Contains(get(path, b.Session.ID, 404), "bob-message") {
			t.Fatal("跨账号响应泄漏")
		}
		if !strings.Contains(get(path, a.Session.ID, 200), "alice-message") {
			t.Fatalf("%s 缺本人会话", path)
		}
	}
	list := get("/admin/ai/sessions", a.Session.ID, 200)
	if !strings.Contains(list, "session-101") || strings.Contains(list, "session-202") {
		t.Fatal("会话列表未隔离")
	}
	filter := aiservice.SessionFilter(&aidto.SessionListReq{Users: []int64{202}}, 101)
	usage, err := sessions.SessionUsageOf(t.Context(), filter)
	if err != nil || usage.Sessions != 1 {
		t.Fatalf("汇总未隔离 %+v %v", usage, err)
	}
	opts, err := sessions.SessionFilterOptions(t.Context(), 101)
	if err != nil || len(opts.Creators) != 1 {
		t.Fatalf("创建人未隔离 %+v %v", opts, err)
	}
	uid = 0
	get(detail, b.Session.ID, 401)
	t.Run("super", func(t *testing.T) {
		addr := os.Getenv("TEST_REDIS_ADDR")
		if addr == "" {
			t.Skip("需要专用 TEST_REDIS_ADDR")
		}
		if err := support.SetupRedisForTestAt(t, addr); err != nil {
			t.Fatal(err)
		}
		uid = 101
		if err := auth.SaveUserSession(context.Background(), &auth.UserSession{ID: 101, IsAdmin: 1, Status: 1, SessionID: "ai-owner"}, time.Minute); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(get(detail, b.Session.ID, 200), "bob-message") {
			t.Fatal("超管详情缺失")
		}
		get("/admin/my/ai-sessions/detail", b.Session.ID, 404)
	})
}
