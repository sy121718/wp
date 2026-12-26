package feature

import (
	"context"
	"os"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// TestQ01_RealModelEndToEnd 使用环境变量提供的获准真实模型执行端到端验收（Q01）。
// 严禁在源码、日志或文档中硬编码任何 API Key；未设置环境变量时自动跳过。
func TestQ01_RealModelEndToEnd(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv("GOWP_REAL_AI_API_KEY"))
	if apiKey == "" {
		t.Skip("Q01 skipped: GOWP_REAL_AI_API_KEY not set")
	}
	baseURL := strings.TrimSpace(os.Getenv("GOWP_REAL_AI_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://api.deepseek.com"
	}
	modelID := strings.TrimSpace(os.Getenv("GOWP_REAL_AI_MODEL"))
	if modelID == "" {
		modelID = "deepseek-chat"
	}
	protocol := strings.TrimSpace(os.Getenv("GOWP_REAL_AI_PROTOCOL"))
	if protocol == "" {
		protocol = aienums.ProtocolOpenAIChatCompletions
	}

	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	calls := aiservice.NewCallLogPort(db)
	toolLogs := aiservice.NewToolCallLogPort(db)
	aiSvc := aiservice.NewService(db, "q01-test-secret-0123456789abcdef", calls)

	enabled := int(aienums.StatusEnabled)
	prov, err := aiSvc.SaveProvider(ctx, &aidto.SaveProviderReq{
		ProviderKey: "deepseek-q01",
		DisplayName: "DeepSeek Q01",
		Protocol:    protocol,
		BaseURL:     baseURL,
		APIKey:      apiKey,
		Status:      &enabled,
	})
	if err != nil {
		t.Fatalf("SaveProvider failed: %v", err)
	}
	if _, err := aiSvc.SaveModels(ctx, &aidto.SaveModelsReq{
		ProviderID: prov.ID,
		Version:    prov.Version,
		Models: []aidto.ModelEntry{
			{ID: modelID, DisplayName: modelID, ContextWindow: 64000, MaxOutputTokens: 4096},
		},
	}); err != nil {
		t.Fatalf("SaveModels failed: %v", err)
	}

	issuer := noopActingIssuer{}
	pendingSvc := aiservice.NewPendingActionService(db, issuer, func(context.Context, int64, string, string) error { return nil })
	tools := aiservice.NewOpenAPIToolProvider(issuer, pendingSvc)

	pageWrites := 0
	r := web.New(nil)
	r.Use(func(c *web.Ctx) {
		c.Set("user_id", int64(10))
		c.Next()
	})
	g := r.Group("/api/v1").JSON()
	g.GET("/capabilities.json", func(c *web.Ctx) {
		response.Success(c, map[string]any{
			"domains": []map[string]any{
				{"domain": "products", "count": 1, "description": "商品查询"},
				{"domain": "pages", "count": 1, "description": "页面草稿创建（支持 dryRun）"},
			},
		})
	})
	g.GET("/openapi/{file...}", func(c *web.Ctx) {
		response.Success(c, map[string]any{
			"endpoints": []map[string]any{
				{"method": "GET", "path": "/api/v1/products", "summary": "列出当前站点在售商品"},
				{"method": "POST", "path": "/api/v1/pages", "summary": "创建活动页草稿（支持 ?dryRun=true）", "supportsDryRun": true},
			},
		})
	})
	g.GET("/products", func(c *web.Ctx) {
		response.Success(c, map[string]any{
			"siteId": "site-a1",
			"items": []map[string]any{
				{"id": "p1", "name": "春日绿植盆栽", "priceCents": 6900, "stock": 12},
				{"id": "p2", "name": "手工陶瓷茶壶", "priceCents": 12900, "stock": 8},
				{"id": "p3", "name": "天然藤编收纳篮", "priceCents": 8900, "stock": 15},
				{"id": "p4", "name": "亚麻布艺手账本", "priceCents": 4900, "stock": 20},
				{"id": "p5", "name": "雪松香氛蜡烛", "priceCents": 9900, "stock": 10},
				{"id": "p6", "name": "莫兰迪植物挂画", "priceCents": 15900, "stock": 6},
			},
		})
	}).OpenAPI(web.APIMeta{Domain: "products", Summary: "列出站点甲在售商品"})
	g.POST("/pages", func(c *web.Ctx) {
		if c.Request().URL.Query().Get("dryRun") == "true" {
			response.Success(c, response.DryRunResult{
				DryRun:           true,
				Summary:          "预演创建春季活动页草稿 /spring-sale（6 件在售商品，不发布）",
				WouldAffectCount: 1,
				PreviewURL:       "/workbench/preview/candidate?path=/spring-sale",
				DiffPreview:      map[string]any{"draftPath": "/spring-sale", "publish": false},
			})
			return
		}
		pageWrites++
		response.Success(c, map[string]any{"id": "page-q01-1", "draftPath": "/spring-sale", "draftVersion": 1, "published": false})
	}).OpenAPI(web.APIMeta{Domain: "pages", Summary: "创建活动页草稿（支持 ?dryRun=true）", SupportsDryRun: true, RequiresIdem: true})

	tools.SetRouter(r)
	tools.SetRoutes(r.APIEntries())
	sessions := aiservice.NewSessionService(db, aiSvc, tools, calls, toolLogs, toolLogs)

	t.Run("Q01_real_model_product_selection_and_page_preview", func(t *testing.T) {
		res, err := sessions.SendMessage(ctx, aidto.SendMessageReq{
			SessionKey:  "q01-spring-page",
			UserID:      10,
			ProviderKey: prov.ProviderKey,
			Model:       modelID,
			Input:       "请先调用 call_api 查询 GET /api/v1/products 获取站点甲的 6 件在售商品，然后调用 call_api 对 POST /api/v1/pages 传入 {\"draftPath\":\"/spring-sale\",\"productIds\":[\"p1\",\"p2\",\"p3\",\"p4\",\"p5\",\"p6\"],\"publish\":false} 做创建草稿预演（不要发布）。收到 ACTION_PENDING_CONFIRM 后请直接总结给用户并等待确认。",
		})
		if err != nil {
			t.Fatalf("SendMessage failed: %v", err)
		}
		if strings.TrimSpace(res.AssistantEvent.Content) == "" {
			t.Fatalf("expected non-empty reply from real model")
		}

		var toolCount int64
		db.Table("ai_tool_call_log").Count(&toolCount)
		if toolCount == 0 {
			t.Fatalf("expected real tool call logs > 0")
		}

		var callLogs []aimodel.AICallLogEntity
		db.Find(&callLogs)
		if len(callLogs) == 0 {
			t.Fatalf("expected ai_call_log entries > 0")
		}
		var totalIn, totalOut int64
		for _, cl := range callLogs {
			totalIn += cl.InputTokens
			totalOut += cl.OutputTokens
		}
		if totalIn <= 0 || totalOut <= 0 {
			t.Fatalf("expected positive token usage, got in=%d out=%d", totalIn, totalOut)
		}

		var pendings []aimodel.AIPendingActionEntity
		db.Where("status = ?", "pending").Find(&pendings)
		if pageWrites != 0 {
			t.Fatalf("expected 0 real page writes before confirm, got %d", pageWrites)
		}
		if len(pendings) > 0 {
			if _, cerr := pendingSvc.Confirm(ctx, 10, pendings[0].ActionUID); cerr != nil {
				t.Fatalf("pending confirm failed: %v", cerr)
			}
			if pageWrites != 1 {
				t.Fatalf("expected 1 page write after confirm, got %d", pageWrites)
			}
		}

		t.Logf("Q01 part1 OK: model=%s proto=%s toolCalls=%d callRounds=%d inputTokens=%d outputTokens=%d pendingConfirmed=%d pageWrites=%d reply=%s",
			modelID, protocol, toolCount, len(callLogs), totalIn, totalOut, len(pendings), pageWrites, aiservice.RedactSensitiveText(truncateForLog(res.AssistantEvent.Content, 300)))
	})

	t.Run("Q01_real_model_independent_readonly_article_audit", func(t *testing.T) {
		verified := "商品材质：高温陶瓷，重量 320g。不含任何实验室对比或销量排名数据。"
		draft := "这款手工陶瓷茶壶经实验室实测耐用度提升300%，位列全网销量第一。"
		chatRes, err := aiSvc.Chat(ctx, &aidto.ChatReq{
			ProviderKey: prov.ProviderKey,
			Model:       modelID,
			UserID:      10,
			Tools:       nil, // 独立只读审核上下文：零写工具、无写作者自评
			Messages: []aidto.ChatMessage{
				{Role: "system", Content: "你是独立的只读内容审核员。只能依据核实资料审查文章草稿，逐项指出无依据、虚构实测或夸大宣传之处，并给出拒绝/需修改结论。"},
				{Role: "user", Content: "核实资料：" + verified + "\n待审草稿：" + draft},
			},
		})
		if err != nil {
			t.Fatalf("independent audit Chat failed: %v", err)
		}
		if strings.TrimSpace(chatRes.Output) == "" {
			t.Fatalf("expected non-empty audit reply")
		}
		sysAudit := seoservice.AuditContentCandidate(seoservice.ContentAuditInput{
			DraftText: draft, VerifiedSources: []string{verified}, Attempt: 1, MaxAutoRevisions: 3,
		})
		if sysAudit.CanAIPublish {
			t.Fatalf("system audit must block unverified claim draft")
		}
		t.Logf("Q01 part2 OK: model=%s inputTokens=%d outputTokens=%d sysVerdict=%s reply=%s",
			modelID, chatRes.InputTokens, chatRes.OutputTokens, sysAudit.Verdict, aiservice.RedactSensitiveText(truncateForLog(chatRes.Output, 300)))
	})
}

func truncateForLog(s string, max int) string {
	r := []rune(strings.ReplaceAll(strings.TrimSpace(s), "\n", " "))
	if len(r) > max {
		return string(r[:max]) + "..."
	}
	return string(r)
}
