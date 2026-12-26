package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go_wp/pkg/casbin"
	"go_wp/pkg/web"
)

type memIdemStore struct {
	mu   sync.Mutex
	rows map[string]IdempotencyRecord
	save int
}

func newMemIdemStore() *memIdemStore {
	return &memIdemStore{rows: map[string]IdempotencyRecord{}}
}

func (s *memIdemStore) key(actor int64, method, route, k string) string {
	return strings.Join([]string{method, route, k, strconv.FormatInt(actor, 10)}, "|")
}

func (s *memIdemStore) Claim(_ context.Context, actor int64, method, route, key, hash string) (IdempotencyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.key(actor, method, route, key)
	if rec, ok := s.rows[k]; ok {
		return rec, false, nil
	}
	rec := IdempotencyRecord{ID: int64(len(s.rows) + 1), RequestHash: hash}
	s.rows[k] = rec
	return rec, true, nil
}

func (s *memIdemStore) Finish(_ context.Context, id int64, status int, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, r := range s.rows {
		if r.ID == id {
			r.StatusCode = status
			r.ResponseBody = append([]byte(nil), body...)
			s.rows[k] = r
			s.save++
			return nil
		}
	}
	return errors.New("missing claim")
}

func withUserID(uid int64) web.Middleware {
	return func(c *web.Ctx) {
		c.Set("user_id", uid)
		c.Set(CtxKeyOpenAPIIdentity, &OpenAPIIdentity{UserID: uid, TokenID: 10})
		c.Next()
	}
}

func TestHTTPIdempotencyRequiredReplayAndConflict(t *testing.T) {
	store := newMemIdemStore()
	calls := 0
	r := web.New(nil)
	r.Use(withUserID(7))
	g := r.Group("/api/v1", HTTPIdempotencyMiddleware(store, true)).JSON()
	g.POST("/products", func(c *web.Ctx) {
		calls++
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "ok", "data": map[string]any{"n": calls}})
	})

	req := func(body, key string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader(body))
		rq.Header.Set("Content-Type", "application/json")
		if key != "" {
			rq.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		return rec
	}

	if rec := req(`{"name":"a"}`, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 Idempotency-Key 应 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
	first := req(`{"name":"a"}`, "k1")
	if first.Code != http.StatusOK || calls != 1 {
		t.Fatalf("首次应 200 且执行 1 次，实际 %d calls=%d", first.Code, calls)
	}
	replay := req(`{"name":"a"}`, "k1")
	if replay.Code != http.StatusOK || calls != 1 {
		t.Fatalf("同 key 同摘要应回放不再执行，实际 %d calls=%d", replay.Code, calls)
	}
	if replay.Header().Get(HeaderIdempotencyReplayed) != "true" {
		t.Fatalf("回放响应应带 Idempotency-Replayed: true，实际 %q", replay.Header().Get(HeaderIdempotencyReplayed))
	}
	if replay.Body.String() != first.Body.String() {
		t.Fatalf("回放响应体应与首次一致：%s vs %s", first.Body.String(), replay.Body.String())
	}
	if conflict := req(`{"name":"b"}`, "k1"); conflict.Code != http.StatusConflict {
		t.Fatalf("同 key 异摘要应 409，实际 %d: %s", conflict.Code, conflict.Body.String())
	}
	if store.save != 1 {
		t.Fatalf("只应落一次台账，实际 %d", store.save)
	}
}

func TestHTTPIdempotencyOptionalKeySkipsWhenAbsent(t *testing.T) {
	store := newMemIdemStore()
	r := web.New(nil)
	r.Use(withUserID(7))
	g := r.Group("/api/v1", HTTPIdempotencyMiddleware(store, false)).JSON()
	g.POST("/pages", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200})
	})
	rq := httptest.NewRequest(http.MethodPost, "/api/v1/pages", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, rq)
	if rec.Code != http.StatusOK {
		t.Fatalf("未强制端点缺键应放行，实际 %d", rec.Code)
	}
}

func TestOpenAPIAuthMiddleware(t *testing.T) {
	tokenOK := &OpenAPIIdentity{TokenID: 1, UserID: 42, Scopes: []string{"product:list"}, ProjectID: "proj-1"}
	verifier := stubVerifier{
		tokens: map[string]*OpenAPIIdentity{"good": tokenOK, "scoped": {TokenID: 2, UserID: 42, Scopes: []string{"other:perm"}}},
		perms:  []string{"product:list"},
	}
	r := web.New(nil)
	r.Group("/api/v1", OpenAPIAuthMiddleware(verifier)).JSON().GET("/products", func(c *web.Ctx) {
		id := OpenAPIIdentityOf(c)
		gotUser := GetUserID(c)
		if id == nil || id.UserID != 42 || gotUser != 42 {
			t.Errorf("身份未注入：id=%+v user=%d", id, gotUser)
		}
		if OpenAPIProjectScope(c) != "proj-1" {
			t.Errorf("工程范围未注入：%q", OpenAPIProjectScope(c))
		}
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "ok"})
	})

	call := func(token string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		if token != "" {
			rq.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		return rec
	}
	if rec := call(""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("缺令牌应 401，实际 %d", rec.Code)
	}
	if rec := call("what"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("无效令牌应 401，实际 %d", rec.Code)
	}
	if rec := call("bad"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("错误令牌应 401，实际 %d", rec.Code)
	}
	if rec := call("scoped"); rec.Code != http.StatusForbidden {
		t.Fatalf("scope 不覆盖路由权限码应 403，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call("good"); rec.Code != http.StatusOK {
		t.Fatalf("有效令牌应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

type stubVerifier struct {
	tokens map[string]*OpenAPIIdentity
	perms  []string
}

func (v stubVerifier) VerifyToken(_ context.Context, plain string) (*OpenAPIIdentity, error) {
	id, ok := v.tokens[plain]
	if !ok {
		return nil, errors.New("invalid token")
	}
	return id, nil
}

func (v stubVerifier) RoutePerms(_, _ string) []string { return v.perms }

func TestOpenAPIDiscoveryFiltersByPermission(t *testing.T) {
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	if _, err := e.AddPolicy("42", "/api/v1/products", "GET", "product:list"); err != nil {
		t.Fatal(err)
	}

	tokenOK := &OpenAPIIdentity{TokenID: 1, UserID: 42, Scopes: []string{"product:list"}}
	verifier := stubVerifier{tokens: map[string]*OpenAPIIdentity{"good": tokenOK}, perms: nil}
	entries := []web.APIRoute{
		{Method: "GET", Pattern: "/api/v1/products", Meta: web.APIMeta{Domain: "products", Summary: "商品列表"}},
		{Method: "GET", Pattern: "/api/v1/orders", Meta: web.APIMeta{Domain: "orders", Summary: "订单列表"}},
	}
	capH, openH := OpenAPIDiscoveryHandlers(entries)
	r := web.New(nil)
	r.Group("/api/v1", OpenAPIAuthMiddleware(verifier)).JSON().
		GET("/capabilities.json", capH).Name("openapi.capabilities")
	r.Group("/api/v1", OpenAPIAuthMiddleware(verifier)).JSON().
		GET("/openapi/{file...}", openH)

	req := func(path string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, path, nil)
		rq.Header.Set("Authorization", "Bearer good")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		return rec
	}
	caps := req("/api/v1/capabilities.json")
	if caps.Code != http.StatusOK {
		t.Fatalf("capabilities 应 200，实际 %d", caps.Code)
	}
	if !strings.Contains(caps.Body.String(), `"products"`) || strings.Contains(caps.Body.String(), `"orders"`) {
		t.Fatalf("capabilities 应按权限裁剪：%s", caps.Body.String())
	}
	domain := req("/api/v1/openapi/products.json")
	if domain.Code != http.StatusOK || !strings.Contains(domain.Body.String(), "/api/v1/products") {
		t.Fatalf("products openapi 应返回可访问端点，实际 %d: %s", domain.Code, domain.Body.String())
	}
	denied := req("/api/v1/openapi/orders.json")
	if denied.Code != http.StatusNotFound {
		t.Fatalf("orders 无权限应 404，实际 %d: %s", denied.Code, denied.Body.String())
	}
}

func TestHTTPIdempotencySkipsDryRun(t *testing.T) {
	store := newMemIdemStore()
	calls := 0
	noDryCalls := 0
	r := web.New(nil)
	r.Use(withUserID(7))
	g := r.Group("/api/v1", HTTPIdempotencyMiddleware(store, true)).JSON()
	g.POST("/products/bulk-price", func(c *web.Ctx) {
		calls++
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"dryRun": true}})
	}).OpenAPI(web.APIMeta{Domain: "products", SupportsDryRun: true, RequiresIdem: true})
	g.POST("/themes/activate", func(c *web.Ctx) {
		noDryCalls++
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"active": true}})
	}).OpenAPI(web.APIMeta{Domain: "projects", SupportsDryRun: false, RequiresIdem: true})

	// 预演：支持 dryRun 的端点即使 required=true 也不要求 Idempotency-Key，不写台账；大小写不敏感。
	for _, q := range []string{"?dryRun=true", "?DRYRUN=TRUE"} {
		rq := httptest.NewRequest(http.MethodPost, "/api/v1/products/bulk-price"+q, strings.NewReader(`{}`))
		rq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		if rec.Code != http.StatusOK {
			t.Fatalf("dryRun 预演 %s 应放行，实际 %d: %s", q, rec.Code, rec.Body.String())
		}
	}
	if calls != 2 || store.save != 0 {
		t.Fatalf("预演应执行但不落幂等台账，calls=%d save=%d", calls, store.save)
	}

	// 不支持 dryRun 的写端点带 ?dryRun=true 必须在中间件层拦截返回 400，零写入。
	for _, q := range []string{"?dryRun=true", "?DRYRUN=TRUE"} {
		rq := httptest.NewRequest(http.MethodPost, "/api/v1/themes/activate"+q, strings.NewReader(`{"id":1}`))
		rq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("不支持 dryRun 的写端点携带 %s 应返回 400，实际 %d: %s", q, rec.Code, rec.Body.String())
		}
	}
	if noDryCalls != 0 {
		t.Fatalf("不支持 dryRun 的写端点不应被执行，实际执行 %d 次", noDryCalls)
	}
}

func TestOpenAPIProjectOwnershipAndRequestScope(t *testing.T) {
	verifier := stubVerifier{
		tokens: map[string]*OpenAPIIdentity{
			"scoped":   {TokenID: 1, UserID: 42, Scopes: []string{"*"}, ProjectID: "proj-1"},
			"unscoped": {TokenID: 2, UserID: 42, Scopes: []string{"*"}},
		},
	}
	r := web.New(nil)
	r.Group("/api/v1", OpenAPIAuthMiddleware(verifier)).JSON().GET("/check", func(c *web.Ctx) {
		pid := c.QueryValue("projectId")
		resolved := pid
		err := OpenAPIApplyProject(c, &resolved)
		if err != nil && (web.ErrorStatus(err) != 403 || resolved != pid) {
			t.Fatalf("拒绝时状态或原值有误: %v %q", err, resolved)
		}
		c.JSON(http.StatusOK, map[string]any{
			"allowedRaw": RequireOpenAPIProject(OpenAPIProjectScope(c), pid) == nil,
			"resolved":   resolved,
			"resolveOK":  err == nil,
		})
	})

	call := func(tok, q string) string {
		rq := httptest.NewRequest(http.MethodGet, "/api/v1/check"+q, nil)
		rq.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		return rec.Body.String()
	}

	// 已绑定工程的令牌：空 projectId 不得被 Allowed 放行，Resolve 应自动收窄为 proj-1。
	if got := call("scoped", ""); !strings.Contains(got, `"allowedRaw":false`) || !strings.Contains(got, `"resolved":"proj-1"`) || !strings.Contains(got, `"resolveOK":true`) {
		t.Fatalf("scoped 空 projectId 处理错误: %s", got)
	}
	// 跨工程必须双双拒绝。
	if got := call("scoped", "?projectId=proj-2"); !strings.Contains(got, `"allowedRaw":false`) || !strings.Contains(got, `"resolveOK":false`) {
		t.Fatalf("scoped 跨工程未拒绝: %s", got)
	}
	// 同工程通过。
	if got := call("scoped", "?projectId=proj-1"); !strings.Contains(got, `"allowedRaw":true`) || !strings.Contains(got, `"resolveOK":true`) {
		t.Fatalf("scoped 同工程应放行: %s", got)
	}
	// 未绑定工程的令牌：原样通过。
	if got := call("unscoped", "?projectId=proj-2"); !strings.Contains(got, `"allowedRaw":true`) || !strings.Contains(got, `"resolved":"proj-2"`) {
		t.Fatalf("unscoped 应按请求原样通过: %s", got)
	}
}
