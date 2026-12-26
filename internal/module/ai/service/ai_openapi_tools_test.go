package aiservice_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	aicontract "go_wp/internal/module/ai/contract"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type stubActingIssuer struct {
	token   string
	calls   int
	revoked []int64
}

func (s *stubActingIssuer) IssueActingAs(_ context.Context, userID int64, projectID string, sessionID int64) (string, *aiservice.TokenIdentity, error) {
	s.calls++
	return s.token, &aiservice.TokenIdentity{
		TokenID:   int64(s.calls),
		UserID:    userID,
		Kind:      "acting_as",
		ProjectID: projectID,
		SessionID: sessionID,
		Scopes:    []string{"*"},
	}, nil
}

func (s *stubActingIssuer) Revoke(_ context.Context, id int64, _ int64) error {
	s.revoked = append(s.revoked, id)
	return nil
}

func TestOpenAPITools_SpecsGuideAndWriteConfirmationLifecycle(t *testing.T) {
	_, db := newChatTestService(t)
	issuer := &stubActingIssuer{token: "acting-secret-123"}
	pendingSvc := aiservice.NewPendingActionService(db, issuer, func(context.Context, int64, string, string) error { return nil })
	tools := aiservice.NewOpenAPIToolProvider(issuer, pendingSvc)

	type capturedReq struct {
		method string
		path   string
		query  string
		auth   string
		idem   string
	}
	var calls []capturedReq

	r := web.New(nil)
	r.GET("/api/v1/capabilities.json", func(c *web.Ctx) {
		calls = append(calls, capturedReq{method: http.MethodGet, path: "/api/v1/capabilities.json", auth: c.Request().Header.Get("Authorization")})
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"domains": []string{"pages"}}})
	})
	r.POST("/api/v1/pages/{id}/nodes/patch", func(c *web.Ctx) {
		dry := c.QueryValue("dryRun")
		calls = append(calls, capturedReq{
			method: http.MethodPost,
			path:   "/api/v1/pages/" + c.Param("id") + "/nodes/patch",
			query:  dry,
			auth:   c.Request().Header.Get("Authorization"),
			idem:   c.Request().Header.Get("Idempotency-Key"),
		})
		if dry == "true" {
			c.JSON(http.StatusOK, map[string]any{
				"code": 200,
				"data": map[string]any{
					"dryRun":     true,
					"summary":    "Patch heading text on home",
					"previewUrl": "/admin/workbench?projectId=p1&pageId=pg1",
				},
			})
			return
		}
		c.JSON(http.StatusOK, map[string]any{
			"code": 200,
			"data": map[string]any{"draftVersion": 2, "nodeId": "h1"},
		})
	})
	tools.SetRouter(r)

	t.Run("exposes only 3 meta-tools", func(t *testing.T) {
		specs := tools.Specs()
		if len(specs) != 3 {
			t.Fatalf("want 3 specs, got %d", len(specs))
		}
		names := map[string]bool{}
		for _, s := range specs {
			names[s.Name] = true
		}
		for _, want := range []string{"discover_capabilities", "call_api", "get_domain_guide"} {
			if !names[want] {
				t.Fatalf("missing tool spec %s", want)
			}
		}
	})

	t.Run("get_domain_guide returns embedded builder_nodes guide", func(t *testing.T) {
		res, err := tools.Run(context.Background(), 1, "get_domain_guide", `{"topic":"builder_nodes"}`)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.Text, "/api/v1/pages/{id}/nodes/insert") {
			t.Fatalf("unexpected guide body: %s", res.Text)
		}
	})

	t.Run("call_api blocks non-/api/v1/ paths", func(t *testing.T) {
		res, err := tools.Run(context.Background(), 1, "call_api", `{"method":"GET","path":"/admin/secret"}`)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != aienums.ToolCallStatusArgsError {
			t.Fatalf("expected args_error, got %s (%s)", res.Status, res.Text)
		}
	})

	t.Run("call_api intercepts writes via dryRun=true and confirms cleanly", func(t *testing.T) {
		calls = nil
		ctx := aiservice.WithToolSessionID(context.Background(), 99)
		args := `{"method":"POST","path":"/api/v1/pages/pg1/nodes/patch","projectId":"p1","body":{"projectId":"p1","expectedVersion":1,"nodeId":"h1","props":{"text":"Hello"}}}`
		res, err := tools.Run(ctx, 10, "call_api", args)
		if err != nil {
			t.Fatal(err)
		}
		if res.ActionConfirm == nil || res.ActionConfirm.ActionID == "" {
			t.Fatalf("expected ActionConfirm card, got %+v", res)
		}
		if res.Preview == nil || res.Preview.PreviewURL != "/admin/workbench?projectId=p1&pageId=pg1" {
			t.Fatalf("expected Preview card, got %+v", res.Preview)
		}
		if len(calls) != 1 || calls[0].query != "true" {
			t.Fatalf("expected strictly 1 dryRun=true call, got %+v", calls)
		}

		actionID := res.ActionConfirm.ActionID

		// Cross-user confirm must fail with 403.
		if _, err := pendingSvc.Confirm(context.Background(), 999, actionID); err == nil {
			t.Fatal("expected cross-user Confirm to fail")
		} else if status, ok := facing.StatusOf(err); !ok || status != http.StatusForbidden {
			t.Fatalf("expected 403 for cross-user Confirm, got %v (status=%d)", err, status)
		}

		// Owner confirm runs real HTTP write with acting-as token + Idempotency-Key.
		confirmed, err := pendingSvc.Confirm(context.Background(), 10, actionID)
		if err != nil {
			t.Fatalf("owner confirm failed: %v", err)
		}
		if confirmed.Status != "executed" || confirmed.StatusCode != http.StatusOK {
			t.Fatalf("expected executed 200, got %+v", confirmed)
		}
		if len(calls) != 2 || calls[1].query != "" || calls[1].auth != "Bearer acting-secret-123" || calls[1].idem == "" {
			t.Fatalf("unexpected real confirm HTTP call: %+v", calls)
		}
		var resultEnv map[string]any
		if err := json.Unmarshal(confirmed.Result, &resultEnv); err != nil {
			t.Fatalf("invalid result json: %v", err)
		}

		// Second confirm must be rejected with 409 Conflict.
		if _, err := pendingSvc.Confirm(context.Background(), 10, actionID); err == nil {
			t.Fatal("expected repeat Confirm to fail")
		} else if status, ok := facing.StatusOf(err); !ok || status != http.StatusConflict {
			t.Fatalf("expected 409 for repeat Confirm, got %v (status=%d)", err, status)
		}
		if len(issuer.revoked) != issuer.calls {
			t.Fatalf("expected every acting_as token to be revoked immediately: issued=%d revoked=%d", issuer.calls, len(issuer.revoked))
		}
	})

	t.Run("cancel blocks subsequent confirm with 409", func(t *testing.T) {
		ctx := aiservice.WithToolSessionID(context.Background(), 100)
		args := `{"method":"POST","path":"/api/v1/pages/pg1/nodes/patch","body":{"projectId":"p1"}}`
		res, err := tools.Run(ctx, 10, "call_api", args)
		if err != nil || res.ActionConfirm == nil {
			t.Fatalf("unexpected tool run: res=%+v err=%v", res, err)
		}
		cancelled, err := pendingSvc.Cancel(context.Background(), 10, res.ActionConfirm.ActionID)
		if err != nil || cancelled.Status != "cancelled" {
			t.Fatalf("cancel failed: cancelled=%+v err=%v", cancelled, err)
		}
		if _, err := pendingSvc.Confirm(context.Background(), 10, res.ActionConfirm.ActionID); err == nil {
			t.Fatal("expected Confirm after Cancel to fail")
		} else if status, ok := facing.StatusOf(err); !ok || status != http.StatusConflict {
			t.Fatalf("expected 409 after Cancel, got %v (status=%d)", err, status)
		}
	})
}

func TestOpenAPITools_DryRunBypassAndPathSecurity(t *testing.T) {
	_, db := newChatTestService(t)
	issuer := &stubActingIssuer{token: "acting-sec-123"}
	pendingSvc := aiservice.NewPendingActionService(db, issuer, func(context.Context, int64, string, string) error { return nil })
	tools := aiservice.NewOpenAPIToolProvider(issuer, pendingSvc)

	writeCount := 0
	noDryPayloadWriteCount := 0
	r := web.New(nil)
	r.Use(func(c *web.Ctx) {
		c.Set("user_id", int64(10))
		c.Next()
	})
	g := r.Group("/api/v1", mw.HTTPIdempotencyMiddleware(nil, true)).JSON()
	g.POST("/themes/activate", func(c *web.Ctx) {
		writeCount++
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"active": true}})
	}).OpenAPI(web.APIMeta{Domain: "projects", SupportsDryRun: false, RequiresIdem: true})
	g.POST("/media/fake-nodry", func(c *web.Ctx) {
		noDryPayloadWriteCount++
		// 即使误设了 SupportsDryRun=true 但响应缺少 data.dryRun=true，AI 侧也不得生成确认卡。
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"uploaded": true}})
	}).OpenAPI(web.APIMeta{Domain: "media", SupportsDryRun: true, RequiresIdem: true})
	g.POST("/pages", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"dryRun": true, "diffPreview": map[string]any{"valid": false, "issues": []string{"DOC_REQUIRED"}}}})
	}).OpenAPI(web.APIMeta{Domain: "pages", SupportsDryRun: true, RequiresIdem: true})
	tools.SetRouter(r)
	tools.SetRoutes(r.APIEntries())

	t.Run("无效文档不生成确认卡", func(t *testing.T) {
		ctx := aiservice.WithToolSessionID(context.Background(), 201)
		res, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/pages","body":{"kind":"home"}}`)
		if err != nil || res.ActionConfirm != nil || res.Status != aienums.ToolCallStatusArgsError || !strings.Contains(res.Text, "DOC_REQUIRED") {
			t.Fatal(err, res)
		}
	})
	t.Run("non-dryRun write endpoint executes zero writes on call_api", func(t *testing.T) {
		ctx := aiservice.WithToolSessionID(context.Background(), 201)
		res, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/themes/activate","body":{"id":1}}`)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != aienums.ToolCallStatusFailed || res.ActionConfirm != nil {
			t.Fatalf("expected failed status and no ActionConfirm, got status=%s card=%+v text=%s", res.Status, res.ActionConfirm, res.Text)
		}
		if writeCount != 0 {
			t.Fatalf("expected 0 writes on non-dryRun endpoint, got %d", writeCount)
		}
	})

	t.Run("response without dryRun=true does not create pending action", func(t *testing.T) {
		ctx := aiservice.WithToolSessionID(context.Background(), 202)
		res, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/media/fake-nodry","body":{}}`)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != aienums.ToolCallStatusFailed || res.ActionConfirm != nil {
			t.Fatalf("expected missing dryRun=true to fail without card, got status=%s card=%+v", res.Status, res.ActionConfirm)
		}
		if noDryPayloadWriteCount != 1 {
			t.Fatalf("unexpected hit count=%d", noDryPayloadWriteCount)
		}
	})

	t.Run("rejects encoded traversal and sensitive domains", func(t *testing.T) {
		blocked := []string{
			`/api/v1/%2e%2e/admin/users`,
			`/api/v1/pages%2f..%2fadmin`,
			`/api/v1/pages/%2e%2e/secrets`,
			`/api/v1/%252e%252e/admin`,
			`/api/v1/pages/..\secret`,
			`//evil.example/api/v1/pages`,
			`/api/v1/permissions`,
			`/api/v1/roles/1`,
			`/api/v1/tokens`,
			`/api/v1/sysconfig/smtp`,
			`/api/v1/system/health`,
			`/api/v1/payments/settings`,
			`/api/v1/payments/keys`,
			`/api/v1/auth/login`,
		}
		for _, p := range blocked {
			args, _ := json.Marshal(map[string]any{"method": "GET", "path": p})
			res, err := tools.Run(context.Background(), 10, "call_api", string(args))
			if err != nil {
				t.Fatalf("path %q returned unexpected err: %v", p, err)
			}
			if res.Status != aienums.ToolCallStatusArgsError {
				t.Fatalf("path %q should be rejected with args_error, got %s (%s)", p, res.Status, res.Text)
			}
		}
	})
}

type stubIdemStore struct {
	claims   int
	finished int
}

func (s *stubIdemStore) Claim(_ context.Context, _ int64, _, _, _, requestHash string) (mw.IdempotencyRecord, bool, error) {
	s.claims++
	return mw.IdempotencyRecord{ID: int64(s.claims), RequestHash: requestHash}, true, nil
}

func (s *stubIdemStore) Finish(_ context.Context, _ int64, _ int, _ []byte) error {
	s.finished++
	return nil
}

func TestExecutionModeFullBypassesDryRunAndExecutesDirectly(t *testing.T) {
	_, db := newChatTestService(t)
	issuer := &stubActingIssuer{token: "acting-full-123"}
	pendingSvc := aiservice.NewPendingActionService(db, issuer, func(context.Context, int64, string, string) error { return nil })
	tools := aiservice.NewOpenAPIToolProvider(issuer, pendingSvc)

	var seenDryRun string
	var seenIdemKey string
	var writeCalls int
	idemStore := &stubIdemStore{}
	r := web.New(nil)
	r.Use(func(c *web.Ctx) {
		c.Set("user_id", int64(10))
		c.Set(mw.CtxKeyOpenAPIIdentity, &mw.OpenAPIIdentity{UserID: 10, TokenID: 1})
		c.Next()
	})
	g := r.Group("/api/v1", mw.HTTPIdempotencyMiddleware(idemStore, true)).JSON()
	g.POST("/products", func(c *web.Ctx) {
		seenDryRun = c.QueryValue("dryRun")
		seenIdemKey = c.Request().Header.Get("Idempotency-Key")
		writeCalls++
		c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"id": "prod-1", "name": "Demo"}})
	}).OpenAPI(web.APIMeta{Domain: "products", SupportsDryRun: true, RequiresIdem: true})
	tools.SetRouter(r)
	tools.SetRoutes(r.APIEntries())

	ctx := aiservice.WithToolExecutionMode(aiservice.WithToolSessionID(context.Background(), 301), aiservice.ExecModeFull)
	res, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/products","body":{"name":"Demo"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != aienums.ToolCallStatusOK {
		t.Fatalf("expected ok status in full mode, got %s (%s)", res.Status, res.Text)
	}
	if res.ActionConfirm != nil {
		t.Fatalf("full mode must not emit ActionConfirm card, got %+v", res.ActionConfirm)
	}
	if seenDryRun != "" {
		t.Fatalf("full mode must not pass dryRun query param, got %q", seenDryRun)
	}
	if seenIdemKey == "" {
		t.Fatalf("full mode must auto-inject Idempotency-Key header for write endpoints")
	}
	if idemStore.claims != 1 || idemStore.finished != 1 {
		t.Fatalf("expected idempotency store claim/finish once, got claims=%d finished=%d", idemStore.claims, idemStore.finished)
	}
	if writeCalls != 1 || !strings.Contains(res.Text, `"prod-1"`) {
		t.Fatalf("expected direct write execution, calls=%d text=%s", writeCalls, res.Text)
	}

	// 黑名单敏感路径在完全权限模式下仍必须被禁止。
	blocked, err := tools.Run(ctx, 10, "call_api", `{"method":"POST","path":"/api/v1/roles","body":{"name":"hack"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if blocked.Status != aienums.ToolCallStatusArgsError {
		t.Fatalf("full mode must still block sensitive path /api/v1/roles, got %s (%s)", blocked.Status, blocked.Text)
	}
}

type testWorkspaceScope struct {
	aicontract.WorkbenchContextPort
}

func (testWorkspaceScope) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: "p"}}, nil
}
func (testWorkspaceScope) GetSite(context.Context, string, string) (*aicontract.WorkbenchSite, error) {
	return &aicontract.WorkbenchSite{ProjectID: "p", ID: "s"}, nil
}

func TestWorkspaceOpenAPIScope(t *testing.T) {
	type filters struct {
		ProjectID string `form:"projectId" json:"projectId"`
		SiteID    string `form:"siteId" json:"siteId"`
	}
	type projectOnly struct {
		ProjectID string `form:"projectId" json:"projectId"`
	}
	issuer := &stubActingIssuer{token: "test-account"}
	tools := aiservice.NewOpenAPIToolProvider(issuer, nil)
	svc := &aiservice.Service{}
	authorized := true
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: testWorkspaceScope{}, Access: func(uid int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: uid == 10, ListProjects: true, ListSites: authorized}, nil
	}}})
	tools.LinkAssistant(svc)
	router := web.New(nil)
	scope := aiservice.WithToolExecutionMode(aiservice.WithOverview(context.Background(), 10, "p", "s"), aiservice.ExecModeFull)
	project := aiservice.WithOverview(context.Background(), 10, "p", "")
	var got filters
	router.GET("/api/v1/pages", func(c *web.Ctx) {
		got = filters{ProjectID: c.QueryValue("projectId"), SiteID: c.QueryValue("siteId")}
		c.JSON(200, map[string]any{})
	}).OpenAPI(web.APIMeta{Query: filters{}})
	router.POST("/api/v1/pages", func(c *web.Ctx) {
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		c.JSON(200, map[string]any{})
	}).OpenAPI(web.APIMeta{Req: filters{}, SupportsDryRun: true})
	for _, path := range []string{"/orders", "/products", "/projects", "/pages/{id}", "/navigations"} {
		meta := web.APIMeta{Query: projectOnly{}}
		if path == "/projects" {
			meta.Query = nil
		}
		router.GET("/api/v1"+path, func(c *web.Ctx) { t.Errorf("越界读取 %s", c.Request().URL) }).OpenAPI(meta)
	}
	router.POST("/api/v1/products", func(c *web.Ctx) { t.Error("越界写入") }).OpenAPI(web.APIMeta{Req: filters{}, SupportsDryRun: true})
	tools.SetRouter(router)
	tools.SetRoutes(router.APIEntries())
	deny := func(ctx context.Context, raw string) {
		t.Helper()
		result, err := tools.Run(ctx, 10, "call_api", raw)
		if err != nil || result.Status != aienums.ToolCallStatusForbidden || result.ActionConfirm != nil {
			t.Fatalf("未拒绝 %s %+v %v", raw, result, err)
		}
	}
	for _, raw := range []string{
		`{"method":"GET","path":"/api/v1/projects"}`,
		`{"method":"GET","path":"/api/v1/projects/other"}`,
		`{"method":"GET","path":"/api/v1/pages?projectId=q"}`,
		`{"method":"GET","path":"/api/v1/pages","projectId":"q"}`,
		`{"method":"POST","path":"/api/v1/pages","body":{"projectId":"q"}}`,
		`{"method":"GET","path":"/api/v1/unknown"}`,
	} {
		deny(project, raw)
	}
	for _, raw := range []string{
		`{"method":"GET","path":"/api/v1/orders"}`,
		`{"method":"GET","path":"/api/v1/overview"}`,
		`{"method":"GET","path":"/api/v1/navigations"}`,
		`{"method":"GET","path":"/api/v1/pages/other"}`,
		`{"method":"GET","path":"/api/v1/pages?siteId=b"}`,
		`{"method":"GET","path":"/api/v1/products"}`,
		`{"method":"POST","path":"/api/v1/products","body":{"siteId":"s"}}`,
		`{"method":"POST","path":"/api/v1/pages","body":{"SITEID":"b"}}`,
		`{"method":"POST","path":"/api/v1/pages","body":{"site_id":"b","siteId":"s"}}`,
		`{"method":"POST","path":"/api/v1/pages","body":{"project-id":"q"}}`,
		`{"method":"POST","path":"/api/v1/pages","body":{"targetSiteIds":["s","b"]}}`,
	} {
		deny(scope, raw)
		deny(aiservice.WithToolExecutionMode(scope, aiservice.ExecModeConfirm), raw)
	}
	if issuer.calls != 0 {
		t.Fatalf("拒绝前不得签发令牌：%d", issuer.calls)
	}
	for _, raw := range []string{`{"method":"GET","path":"/api/v1/pages"}`, `{"method":"POST","path":"/api/v1/pages","body":{}}`} {
		got = filters{}
		result, err := tools.Run(scope, 10, "call_api", raw)
		if err != nil || result.Status != aienums.ToolCallStatusOK || got.ProjectID != "p" || got.SiteID != "s" {
			t.Fatal(result, got, err)
		}
	}
	authorized = false
	deny(scope, `{"method":"GET","path":"/api/v1/pages"}`)
	if issuer.calls != 2 {
		t.Fatalf("撤销权限后仍签发令牌 %d", issuer.calls)
	}
}
