package aiservice_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

type stubActingIssuer struct {
	token string
	calls int
}

func (s *stubActingIssuer) IssueActingAs(_ context.Context, userID int64, projectID string, sessionID int64) (string, *aiservice.TokenIdentity, error) {
	s.calls++
	return s.token, &aiservice.TokenIdentity{
		UserID:    userID,
		Kind:      "acting_as",
		ProjectID: projectID,
		SessionID: sessionID,
		Scopes:    []string{"*"},
	}, nil
}

func TestOpenAPITools_SpecsGuideAndWriteConfirmationLifecycle(t *testing.T) {
	_, db := newChatTestService(t)
	issuer := &stubActingIssuer{token: "acting-secret-123"}
	pendingSvc := aiservice.NewPendingActionService(db, issuer)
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
