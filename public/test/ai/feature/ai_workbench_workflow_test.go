package feature

import (
	"context"
	"errors"
	"go_wp/pkg/i18n"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	analyticsdto "go_wp/internal/module/analytics/dto"
	orderdto "go_wp/internal/module/order/dto"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	seodto "go_wp/internal/module/seo/dto"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type workflowRecorder struct {
	*httptest.ResponseRecorder
	flushed string
}

func (r *workflowRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.flushed = r.Body.String()
}

type workflowTransport struct {
	beforeAdvisor   func()
	mu              sync.Mutex
	messages        []string
	advisorCalls    int
	experts         []string
	forceTool       bool
	fakeProtocol    bool
	truncate        bool
	truncateAdvisor string
	cutStream       bool
}

func (up *workflowTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err = errors.Join(err, r.Body.Close()); err != nil {
		return nil, err
	}
	var b struct {
		Stream bool
		Model  string
	}
	if err = json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	if b.Model != "native-model" || r.Header.Get("Authorization") != "Bearer "+testPlainKey {
		return nil, errors.New("模型或凭据不匹配")
	}
	up.mu.Lock()
	defer up.mu.Unlock()
	if strings.Contains(string(raw), "你是只读") && (strings.Contains(string(raw), "主责提案。") || strings.Contains(string(raw), "独立复核。先从")) {
		if !b.Stream {
			return nil, errors.New("顾问必须使用流式传输")
		}
		if up.beforeAdvisor != nil {
			up.beforeAdvisor()
		}
		up.advisorCalls++
		up.experts = append(up.experts, string(raw))
		if up.truncateAdvisor != "" && strings.Contains(string(raw), up.truncateAdvisor) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + `{"choices":[{"delta":{"reasoning_content":"顾问内部推理"},"finish_reason":"length"}],"usage":{"completion_tokens":8192}}` + "\n\ndata: [DONE]\n\n"))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + `{"choices":[{"delta":{"reasoning_content":"顾问内部推理","content":"规划与验收建议"}}]}` + "\n\ndata: [DONE]\n\n"))}, nil
	}
	up.messages = append(up.messages, string(raw))
	delta := `{"content":"已生成报告"}`
	if up.truncateAdvisor != "" || strings.Contains(string(raw), "商品 SEO 标题：") && strings.Contains(string(raw), "商品 SEO 描述：") {
		delta = `{"content":"模型自报 SEO #123，供审核。\n商品 SEO 标题：Blue Copper\n商品 SEO 描述：Explore blue copper."}`
	}
	if up.forceTool {
		delta = `{"tool_calls":[{"index":0,"id":"bad","type":"function","function":{"name":"personal_memory","arguments":"{}"}}]}`
	}
	stream := "data: " + `{"choices":[{"delta":` + delta + `}]}` + "\n\ndata: [DONE]\n\n"
	if up.fakeProtocol {
		stream = "data: " + `{"choices":[{"delta":{"content":"<｜｜DS"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"ML｜｜ calls><invoke name=\"knowledge_search\">"}}]}` + "\n\ndata: [DONE]\n\n"
	}
	if up.cutStream {
		stream = strings.TrimSuffix(stream, "data: [DONE]\n\n")
	}
	if up.truncate {
		stream = "data: " + `{"choices":[{"delta":{"content":"半段报告"},"finish_reason":"length"}]}` + "\n\ndata: " + `{"choices":[],"usage":{"prompt_tokens":131,"completion_tokens":16384,"total_tokens":16515}}` + "\n\ndata: [DONE]\n\n"
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
}

type workflowContext struct{ *scopeProjects }

func (p workflowContext) SearchKnowledge(ctx context.Context, projectID, siteID, query string, limit int) ([]aicontract.WorkbenchKnowledge, error) {
	return []aicontract.WorkbenchKnowledge{{SiteID: siteID, Title: "品牌指南", Snippet: "只准本轮使用的品牌证据", VersionNo: 3}}, nil
}

func TestWorkbenchWorkflowHTTP(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	project, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "巡检工程"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	site, err := sites.GetDefaultSite(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	for _, p := range [][4]string{{"101", "/api/ai/chat", "POST", "ai:chat"}, {"101", "/api/ai/session/events", "GET", "ai:history"}, {"102", "/api/ai/session/events", "GET", "ai:history"}, {"101", "/api/project/list", "GET", "project:list"}, {"101", "/api/sites/list", "GET", "project:site_list"}, {"101", "/admin/knowledge", "GET", "kb:read"}} {
		if _, err := enforcer.AddPolicy(p[0], p[1], p[2], p[3]); err != nil {
			t.Fatal(err)
		}
	}
	uid := int64(101)
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { c.Set("user_id", uid); c.Next() })
	canResearch := true
	mod := aihttp.NewAIModule(aihttp.AIDeps{
		CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
			return uid == 101 && method == "GET" && path == "/admin/traffic/keywords" && canResearch, nil
		},
		Platform:     &platform.Platform{DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin")},
		WorkbenchCtx: workflowContext{&scopeProjects{sites: sites, rows: []aicontract.WorkbenchProject{{ID: project.ID}}}},
		Secret:       testCipherSecret,
	})
	mod.Setup()
	reportReads := 0
	today := time.Now().UTC()
	from, to := today.AddDate(0, 0, -7).Format(time.DateOnly), today.AddDate(0, 0, -1).Format(time.DateOnly)
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || q.Get("projectId") != project.ID {
			t.Error("请求缺少范围或代调凭据")
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/v1/seo/research":
			reportReads++
			if q.Has("id") || q.Has("siteId") {
				t.Errorf("报告查询越界 %v", q)
			}
			if !canResearch {
				w.WriteHeader(403)
				return
			}
			_, _ = io.WriteString(w, `{"code":200,"data":{"projectId":"`+project.ID+`","id":92,"action":"keyword_metrics","status":"completed","country":"United States","language":"en","device":"","observedAt":"2026-01-10T00:00:00Z","currency":"USD","cost":"0.02","costKnown":true,"total":1,"truncated":false,"rows":[{"keyword":"blue copper","volume":"18100","difficulty":"50","competition":"1","updated":"2026-01-07","secret":"private@invalid.test"}]}}`)
		case "/api/v1/orders/metrics/daily":
			if q.Get("sourceSiteId") != site.ID || q.Get("from") != from || q.Get("to") != to || q.Has("siteId") {
				t.Errorf("团队订单范围 %v", q)
			}
			data := orderdto.OrderDailySeriesResp{ProjectID: project.ID, SourceSiteID: site.ID, From: from, To: to, Currency: "USD"}
			for i := 7; i > 0; i-- {
				data.Points = append(data.Points, orderdto.OrderDailyPointDTO{Day: today.AddDate(0, 0, -i).Format(time.DateOnly)})
			}
			data.Points[0].OrderCount = 765431122335
			data.Points[0].PaidOrderCount = 5
			raw, err := json.Marshal(map[string]any{"code": 200, "data": data})
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = w.Write(raw)
		case "/api/v1/orders":
			if q.Get("sourceSiteId") != site.ID || q.Get("limit") != "1" {
				t.Errorf("订单范围 %v", q)
			}
			_, _ = io.WriteString(w, `{"code":200,"data":{"total":765431122335,"counts":{"paid":5},"countsAll":765431122335,"list":[{"email":"private@invalid.test"}]}}`)
		case "/api/v1/analytics/summary":
			if q.Get("siteId") != site.ID {
				t.Errorf("流量范围 %v", q)
			}
			if q.Has("from") || q.Has("to") {
				if q.Get("from") != from || q.Get("to") != to || q.Has("sourceSiteId") {
					t.Errorf("团队流量范围 %v", q)
				}
				_, _ = io.WriteString(w, `{"code":200,"data":{"projectId":"`+project.ID+`","siteId":"`+site.ID+`","from":"`+from+`","to":"`+to+`","visitorsMetric":"unique","visitors":678911234567,"total":800000000000,"daily":[{"day":"`+from+`","views":800000000000,"visitors":678911234567}],"referrers":[{"value":"不得外发"}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"code":200,"data":{"visitors":678911234567,"total":800000000000,"referrers":[{"value":"不得外发"}]}}`)
		case "/api/v1/pages":
			if q.Get("siteId") != site.ID {
				t.Errorf("页面范围 %v", q)
			}
			w.WriteHeader(403)
		default:
			t.Errorf("意外范围或路由 %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	mod.LinkOpenAPIRuntime(gateway, web.APIRoute{Method: "GET", Pattern: "/api/v1/seo/research", Meta: web.APIMeta{ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/admin/traffic/keywords", Method: "GET"}}, Query: seodto.OpenAPIResearchQuery{}}}, web.APIRoute{Method: "GET", Pattern: "/api/v1/orders", Meta: web.APIMeta{Query: orderdto.ListOrderReq{}}},
		web.APIRoute{Method: "GET", Pattern: "/api/v1/orders/metrics/daily", Meta: web.APIMeta{ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/admin/orders", Method: "GET"}}, Query: orderdto.OrderDailySeriesReq{}}},
		web.APIRoute{Method: "GET", Pattern: "/api/v1/analytics/summary", Meta: web.APIMeta{ActingAs: []web.APITarget{{Path: "/api/analytics/summary", Method: "GET"}}, Query: analyticsdto.SummaryReq{}}},
		web.APIRoute{Method: "GET", Pattern: "/api/v1/pages", Meta: web.APIMeta{Query: pagedto.ListReq{}}})
	up := new(workflowTransport)
	mod.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: up}})
	provider, err := mod.Service.SaveProvider(ctx, &aidto.SaveProviderReq{ProviderKey: "native-gateway", DisplayName: "自接网关", BaseURL: sessionSendBaseURL, Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = mod.Service.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version, Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000, MaxOutputTokens: 32768}}}); err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string, payload any, want int) string {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/admin/ai/workbench/"+path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		rec := &workflowRecorder{ResponseRecorder: httptest.NewRecorder()}
		if team, ok := payload.(aidto.WorkbenchStreamReq); ok && team.ResearchID != "" {
			n := 0
			up.beforeAdvisor = func() {
				role := "strategy_seo"
				if n > 0 {
					role = "quality"
				}
				n++
				if !strings.Contains(rec.flushed, `"source":"seo_research","status":"success"`) || !strings.Contains(rec.flushed, `"source":"`+role+`","status":"running"`) {
					t.Errorf("调用 %s 前未刷新取证和工作流进度", role)
				}
			}
			defer func() { up.beforeAdvisor = nil }()
		}
		router.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != want || strings.Contains(body, "只准本轮使用") || strings.Contains(body, "765431122335") || strings.Contains(body, "private@") || strings.Contains(body, "顾问内部推理") {
			t.Fatalf("响应错误 %d %s", rec.Code, body)
		}
		return body
	}
	req := aidto.WorkbenchStreamReq{Input: "给出改进计划", ProjectID: project.ID, SiteID: site.ID, Workflow: "operations", ExecutionMode: "full", AssistMode: "team"}
	first := serve("POST", "stream", req, 200)
	var done aidto.WorkbenchStreamChunk
	var run string
	statuses := map[string]string{}
	for _, frame := range strings.Split(strings.TrimSpace(first), "\n\n") {
		var ev aidto.WorkbenchStreamChunk
		if err := json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "workflow_step" {
			step := ev.WorkflowStep
			if step == nil || step.TurnSeq <= 0 || step.RunID == "" || (run != "" && step.RunID != run) || step.Workflow != "operations" {
				t.Fatal(frame)
			}
			run = step.RunID
			if step.Status == "success" && statuses[step.Source] != "running" {
				t.Fatalf("没有开始步骤 %s", frame)
			}
			statuses[step.Source] = step.Status
		}
		if ev.Kind == "done" {
			done = ev
		}
	}
	if statuses["overview"] != "skipped" || statuses["analytics"] != "success" || statuses["orders"] != "success" || statuses["analyst"] != "success" || statuses["quality"] != "success" || statuses["report"] != "success" || done.TaskID == "" || len(up.messages) != 1 || up.advisorCalls != 2 {
		t.Fatalf("步骤或调用次数不符 %s", first)
	}
	for _, expert := range up.experts {
		if !strings.Contains(expert, from) || !strings.Contains(expert, to) || !strings.Contains(expert, "visitorsMetric") || !strings.Contains(expert, "paidOrderCount") || strings.Contains(expert, "countsAll") || !strings.Contains(expert, "765431122335") || !strings.Contains(expert, "678911234567") || strings.Contains(expert, `"tools":`) || strings.Contains(expert, "private@") || strings.Contains(expert, "不得外发") {
			t.Fatal("专业顾问缺少证据或超出可用范围")
		}
	}
	wire := up.messages[0]
	if !strings.Contains(wire, "765431122335") || !strings.Contains(wire, "678911234567") || strings.Contains(wire, "private@") || strings.Contains(wire, "不得外发") || strings.Contains(wire, `"tools":`) || !strings.Contains(wire, "仅查询") {
		t.Fatalf("巡检输入不符合约束 %s", wire)
	}
	req.TaskID, req.SessionID = done.TaskID, done.SessionID
	path := "tasks/" + done.TaskID + "/turns"
	var history struct{ Data aidto.WorkbenchTurnsResp }
	if err := json.Unmarshal([]byte(serve("GET", path, nil, 200)), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Data.WorkflowSteps) != len(statuses) || history.Data.Task.Usage.ModelRounds != 3 || history.Data.Task.Usage.ToolCalls != 2 {
		t.Fatal(history.Data.WorkflowSteps, history.Data.Task.Usage)
	}
	for _, step := range history.Data.WorkflowSteps {
		if step.RunID != run || statuses[step.Source] != step.Status {
			t.Fatal(step)
		}
	}
	uid = 102
	serve("GET", path, nil, 403)
	uid = 101
	req.Workflow, req.AssistMode = "seo", "standard"
	second := serve("POST", "stream", req, 200)
	if !strings.Contains(second, `"kind":"done"`) || !strings.Contains(second, `"status":"forbidden"`) || len(up.messages) != 2 || !strings.Contains(up.messages[1], "只准本轮使用") || strings.Contains(up.messages[1], "765431122335") {
		t.Fatal(second)
	}
	if ok, err := enforcer.RemovePolicy("101", "/admin/knowledge", "GET", "kb:read"); err != nil || !ok {
		t.Fatal("撤权失败", err)
	}
	third := serve("POST", "stream", req, 200)
	if !strings.Contains(third, `"source":"knowledge","status":"forbidden"`) || len(up.messages) != 3 || strings.Contains(up.messages[2], "只准本轮使用") {
		t.Fatal(third)
	}
	req.Workflow = ""
	follow := serve("POST", "stream", req, 200)
	if !strings.Contains(follow, `"kind":"done"`) || len(up.messages) != 4 || strings.Contains(up.messages[3], "只准本轮使用") || !strings.Contains(up.messages[3], `"tools":`) || up.advisorCalls != 2 {
		t.Fatal(follow)
	}
	req.Workflow = "reference"
	noLink := serve("POST", "stream", req, 200)
	if !strings.Contains(noLink, `"kind":"error"`) || len(up.messages) != 4 {
		t.Fatal(noLink)
	}
	req.Input = "参考 https://127.0.0.1/private，结合这张截图给建议"
	req.Images = []string{"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/j1sAAAAASUVORK5CYII="}
	reference := serve("POST", "stream", req, 200)
	if !strings.Contains(reference, `"source":"reference","status":"failed"`) || !strings.Contains(reference, `"source":"screenshot","status":"success"`) || !strings.Contains(reference, `"kind":"done"`) || len(up.messages) != 5 || !strings.Contains(up.messages[4], "data:image/png;base64,") || !strings.Contains(up.messages[4], "品牌建站方案") {
		t.Fatal(reference)
	}
	req.Input = "改进建议"
	req.Images = nil
	up.forceTool = true
	req.Workflow = "operations"
	failed := serve("POST", "stream", req, 200)
	if !strings.Contains(failed, `"source":"report","status":"failed"`) || !strings.Contains(failed, `"kind":"error"`) || strings.Contains(failed, `"kind":"tool"`) || len(up.messages) != 6 {
		t.Fatal(failed)
	}
	up.forceTool = false
	team := aidto.WorkbenchStreamReq{ProjectID: project.ID, Input: "分析报告中的关键词研究，给出一组商品 SEO 标题和描述草案", AssistMode: "team", ResearchID: "latest", ExecutionMode: "full", ReasoningEffort: "high"}
	reviewed := serve("POST", "stream", team, 200)
	if !strings.Contains(reviewed, `"kind":"done"`) || !strings.Contains(reviewed, "月搜索量 18100 次 | 自然难度 50 | 广告竞争 1") || !strings.Contains(reviewed, "SEO #92") || !strings.Contains(reviewed, "2026-01-10 00:00:00 UTC") || reportReads != 1 || len(up.experts) != 4 || len(up.messages) != 7 {
		t.Fatalf("历史研究没有完成交接 %s", reviewed)
	}
	for _, source := range []string{"seo_research", "strategy_seo", "quality", "handoff", "report"} {
		if !strings.Contains(reviewed, `"source":"`+source+`","status":"success"`) {
			t.Fatalf("缺少步骤 %s %s", source, reviewed)
		}
	}
	for _, wire := range []string{up.experts[2], up.experts[3], up.messages[6]} {
		if !strings.Contains(wire, "blue copper") || !strings.Contains(wire, "2026-01-07") || strings.Contains(wire, `"tools":`) || strings.Contains(wire, "private@") {
			t.Fatal("证据不完整或下发未授权数据")
		}
	}
	if !strings.Contains(up.messages[6], `"max_tokens":8192`) || !strings.Contains(up.messages[6], `"reasoning_effort":"high"`) || !strings.Contains(up.messages[0], `"max_tokens":4096`) {
		t.Fatal("报告预算、用户推理偏好或普通对话预算不符")
	}
	if !strings.Contains(up.experts[2], `"max_tokens":8192`) || strings.Contains(up.experts[2], "规划与验收建议") || !strings.Contains(up.experts[3], "规划与验收建议") || !strings.Contains(up.experts[3], "独立复核") {
		t.Fatal("复核缺少独立上下文或主责提案")
	}
	var finished aidto.WorkbenchStreamChunk
	for _, frame := range strings.Split(strings.TrimSpace(reviewed), "\n\n") {
		var ev aidto.WorkbenchStreamChunk
		if err := json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "done" {
			finished = ev
		}
	}
	expected := aidto.WorkbenchSEOSuggestion{ProjectID: project.ID, ReportID: "92", Title: "Blue Copper", Description: "Explore blue copper."}
	if finished.SEOSuggestion == nil || *finished.SEOSuggestion != expected || strings.Count(reviewed, `"seoSuggestion":`) != 1 || !strings.Contains(finished.Text, "SEO #123") {
		t.Fatalf("未绑定实际报告及最终回答 %s", reviewed)
	}
	past := "tasks/" + finished.TaskID + "/turns"
	if old := serve("GET", past, nil, 200); !strings.Contains(old, "SEO #92") || !strings.Contains(old, "月搜索量 18100 次 | 自然难度 50 | 广告竞争 1") {
		t.Fatal("有权限时未恢复历史", old)
	} else if err := json.Unmarshal([]byte(old), &history); err != nil {
		t.Fatal(err)
	}
	checkSuggestions := func(items []aidto.SessionEventItem) {
		t.Helper()
		if len(items) != 2 {
			t.Fatalf("消息数量 %d", len(items))
		}
		for _, event := range items {
			if event.Kind == "assistant" {
				if event.Content != finished.Text || event.SEOSuggestion == nil || *event.SEOSuggestion != expected {
					t.Fatalf("历史建议与实时回答不一致 %+v", event)
				}
			} else if event.SEOSuggestion != nil {
				t.Fatal("用户事件不得携带建议")
			}
		}
	}
	checkSuggestions(history.Data.Items)
	visible, err := mod.Sessions.VisibleEvents(ctx, finished.SessionID, uid)
	if err != nil {
		t.Fatal(err)
	}
	checkSuggestions(visible)
	page, _, err := mod.Sessions.ListEvents(ctx, finished.SessionID, 1, 50, uid)
	if err != nil {
		t.Fatal(err)
	}
	checkSuggestions(page)
	export, err := mod.Sessions.ExportSession(ctx, finished.SessionID, uid, history.Data.Task, 128000)
	if err != nil {
		t.Fatal(err)
	}
	checkSuggestions(export.Events)
	if _, err := mod.Sessions.AppendEvent(ctx, aidto.AppendEventReq{SessionID: finished.SessionID, UserID: uid, Kind: "assistant", Content: finished.Text, Meta: map[string]any{"seoSuggestion": expected}}); !errors.Is(err, aiservice.ErrInvalidParam) {
		t.Fatal("不得从追加事件冒充服务端建议", err)
	}
	if _, err := mod.TaskService.EventsAfter(ctx, uid, finished.TaskID, 0, 100); err != nil {
		t.Fatalf("授权事件回放失败 %v", err)
	}
	canResearch = false
	if _, err := mod.Sessions.VisibleEvents(ctx, finished.SessionID, uid); err == nil {
		t.Fatal("撤权后仍能查看建议")
	}
	if _, err := mod.TaskService.EventsAfter(ctx, uid, finished.TaskID, 0, 100); err == nil {
		t.Fatal("撤权后任务事件仍回放了报告摘要")
	}
	serve("GET", past, nil, 403)
	resume := aidto.WorkbenchStreamReq{ProjectID: project.ID, SessionID: finished.SessionID, TaskID: finished.TaskID, Input: "复述上次报告"}
	if denied := serve("POST", "stream", resume, 200); !strings.Contains(denied, `"kind":"error"`) || strings.Contains(denied, "SEO #92") || len(up.messages) != 7 {
		t.Fatal("撤权后继续访问报告", denied)
	}
	revoked := serve("POST", "stream", team, 200)
	if !strings.Contains(revoked, `"source":"seo_research","status":"forbidden"`) || !strings.Contains(revoked, `"kind":"error"`) || reportReads != 2 || len(up.experts) != 4 || len(up.messages) != 7 {
		t.Fatalf("撤权后不得沿用旧报告或请求模型 %s", revoked)
	}
	team.SiteID = site.ID
	if cross := serve("POST", "stream", team, 200); !strings.Contains(cross, `"kind":"error"`) || reportReads != 2 || len(up.experts) != 4 {
		t.Fatalf("工程报告越过所选站点 %s", cross)
	}

	standalone := aidto.WorkbenchStreamReq{ProjectID: project.ID, SiteID: site.ID, Input: "关键词研究之前先核实订单和访问量", AssistMode: "team", Specialist: "analyst", ExecutionMode: "full"}
	active := serve("POST", "stream", standalone, 200)
	if !strings.Contains(active, `"kind":"done"`) || len(up.experts) != 6 || len(up.messages) != 8 || reportReads != 2 || strings.Contains(up.messages[7], `"tools":`) || strings.Contains(up.messages[7], "blue copper") {
		t.Fatal("主动指定专家未隔离会话证据和操作范围", active)
	}
	for _, source := range []string{"orders", "analytics", "analyst", "quality", "handoff", "report"} {
		if !strings.Contains(active, `"source":"`+source+`","status":"success"`) {
			t.Fatalf("指定专家取证和交接缺少 %s", source)
		}
	}

	canResearch = true
	team.SiteID = ""
	for _, tc := range []struct {
		marker, source string
		calls          int
	}{{"主责提案。", "strategy_seo", 1}, {"独立复核。先从", "quality", 2}} {
		up.truncateAdvisor = tc.marker
		n, m := up.advisorCalls, len(up.messages)
		result := serve("POST", "stream", team, 200)
		if up.advisorCalls != n+tc.calls || len(up.messages) != m+1 || !strings.Contains(up.messages[m], "本轮无法带入商品 SEO 建议") ||
			!strings.Contains(result, `"source":"`+tc.source+`","status":"failed"`) || !strings.Contains(result, `"source":"handoff","status":"failed"`) ||
			!strings.Contains(result, `"kind":"done"`) || strings.Contains(result, `"seoSuggestion"`) {
			t.Fatalf("顾问截断后误重试或声称复核成功 %s", result)
		}
	}
	up.truncateAdvisor = ""
	up.cutStream = true
	if result := serve("POST", "stream", team, 200); strings.Contains(result, `"seoSuggestion"`) || !strings.Contains(result, "商品 SEO 标题：Blue Copper") {
		t.Fatal("截断主答不应形成建议", result)
	}
	up.cutStream = false
	n, m := up.advisorCalls, len(up.messages)
	solo := aidto.WorkbenchStreamReq{ProjectID: project.ID, AssistMode: "standard", Specialist: "market_gb", Input: "整理商品文案，记住本轮标记 LONDON", ExecutionMode: "full"}
	reply := serve("POST", "stream", solo, 200)
	if !strings.Contains(reply, `"kind":"done"`) || len(up.messages) != m+1 || up.advisorCalls != n ||
		!strings.Contains(up.messages[m], "英国市场编辑") || strings.Contains(up.messages[m], `"tools":`) {
		t.Fatalf("日常预设未执行单次只读模型请求 %s", reply)
	}
	var start aidto.WorkbenchStreamChunk
	for _, frame := range strings.Split(strings.TrimSpace(reply), "\n\n") {
		if err := json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &start); err != nil {
			t.Fatal(err)
		}
		if start.Kind == "done" {
			break
		}
	}
	if start.TaskID == "" || start.SessionID <= 0 {
		t.Fatal("缺少预设会话")
	}
	review := aidto.WorkbenchStreamReq{ProjectID: project.ID, TaskID: start.TaskID, SessionID: start.SessionID, AssistMode: "team",
		Input: "安全审计，核对最小权限", FileName: "roles.txt", FileText: "仅本轮的权限矩阵 password=LEAK", ExecutionMode: "full"}
	checked := serve("POST", "stream", review, 200)
	if len(up.messages) != m+2 || up.advisorCalls != n+2 || !strings.Contains(checked, `"source":"security","status":"success"`) ||
		!strings.Contains(checked, `"source":"privacy","status":"success"`) || strings.Contains(checked, `"source":"knowledge"`) {
		t.Fatal("安全审阅没有独立进行", checked)
	}
	for _, wire := range []string{up.experts[n], up.experts[n+1], up.messages[m+1]} {
		if !strings.Contains(wire, "仅本轮的权限矩阵") || strings.Contains(wire, "LEAK") || strings.Contains(wire, "LONDON") ||
			strings.Contains(wire, "英国市场编辑") || strings.Contains(wire, `"tools":`) {
			t.Fatal("安全审阅范围错误")
		}
	}
	up.forceTool = true
	refused := serve("POST", "stream", solo, 200)
	up.forceTool = false
	if !strings.Contains(refused, `"kind":"error"`) || strings.Contains(refused, `"kind":"tool"`) || len(up.messages) != m+3 {
		t.Fatal("只读预设仍执行了模型返回的工具", refused)
	}
	mismatch := team
	mismatch.Specialist = "market_gb"
	if result := serve("POST", "stream", mismatch, 200); !strings.Contains(result, `"source":"seo_research","status":"failed"`) ||
		!strings.Contains(result, `"kind":"error"`) || len(up.messages) != m+3 || up.advisorCalls != n+2 {
		t.Fatal("美国报告被带入英国市场", result)
	}
	i18n.InjectForTest(map[string]map[string]string{aienums.ErrNoBalance: {"zh-CN": "供应商余额不足", "en-US": "供应商余额不足"}}, map[string]int{aienums.ErrNoBalance: 402})
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	var requests atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = io.WriteString(w, `{"error":{"message":"Insufficient Balance private@invalid.test"}}`)
	}))
	t.Cleanup(srv.Close)
	client := srv.Client()
	transport := client.Transport.(*http.Transport)
	transport.TLSClientConfig.ServerName = "example.com"
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	mod.Service.Link(aiservice.AILinkDeps{HTTPClient: client})
	low := serve("POST", "stream", standalone, 200)
	if requests.Load() != 1 || !strings.Contains(low, "供应商余额不足") || strings.Contains(low, `"source":"quality"`) || strings.Contains(low, `"source":"report"`) || !strings.Contains(low, `"source":"analyst","status":"failed"`) {
		t.Fatalf("余额不足未及时结束，调用 %d 次 %s", requests.Load(), low)
	}

}
