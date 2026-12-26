package feature

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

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
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type workflowTransport struct {
	mu           sync.Mutex
	messages     []string
	advisorCalls int
	experts      []string
	forceTool    bool
	truncate     bool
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
	if !b.Stream {
		up.advisorCalls++
		up.experts = append(up.experts, string(raw))
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"规划与验收建议"}}]}`))}, nil
	}
	up.messages = append(up.messages, string(raw))
	delta := `{"content":"已生成报告"}`
	if up.forceTool {
		delta = `{"tool_calls":[{"index":0,"id":"bad","type":"function","function":{"name":"personal_memory","arguments":"{}"}}]}`
	}
	stream := "data: " + `{"choices":[{"delta":` + delta + `}]}` + "\n\ndata: [DONE]\n\n"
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
	mod := aihttp.NewAIModule(aihttp.AIDeps{
		Platform:     &platform.Platform{DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin")},
		WorkbenchCtx: workflowContext{&scopeProjects{sites: sites, rows: []aicontract.WorkbenchProject{{ID: project.ID}}}},
		Secret:       testCipherSecret,
	})
	mod.Setup()
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || q.Get("projectId") != project.ID {
			t.Error("请求缺少范围或代调凭据")
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/v1/orders":
			if q.Get("sourceSiteId") != site.ID || q.Get("limit") != "1" {
				t.Errorf("订单范围 %v", q)
			}
			_, _ = io.WriteString(w, `{"code":200,"data":{"total":765431122335,"counts":{"paid":5},"countsAll":765431122335,"list":[{"email":"private@invalid.test"}]}}`)
		case "/api/v1/analytics/summary":
			if q.Get("siteId") != site.ID {
				t.Errorf("流量范围 %v", q)
			}
			_, _ = io.WriteString(w, `{"code":200,"data":{"visitors":678911234567,"total":80000,"referrers":[{"value":"不得外发"}]}}`)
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
	mod.LinkOpenAPIRuntime(gateway, web.APIRoute{Method: "GET", Pattern: "/api/v1/orders", Meta: web.APIMeta{Query: orderdto.ListOrderReq{}}},
		web.APIRoute{Method: "GET", Pattern: "/api/v1/analytics/summary", Meta: web.APIMeta{Query: analyticsdto.SummaryReq{}}},
		web.APIRoute{Method: "GET", Pattern: "/api/v1/pages", Meta: web.APIMeta{Query: pagedto.ListReq{}}})
	up := new(workflowTransport)
	mod.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: up}})
	provider, err := mod.Service.SaveProvider(ctx, &aidto.SaveProviderReq{ProviderKey: "native-gateway", DisplayName: "自接网关", BaseURL: sessionSendBaseURL, Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = mod.Service.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version, Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000}}}); err != nil {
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
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != want || strings.Contains(body, "只准本轮使用") || strings.Contains(body, "765431122335") || strings.Contains(body, "private@") {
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
		if !strings.Contains(expert, "765431122335") || !strings.Contains(expert, "678911234567") || strings.Contains(expert, `"tools":`) || strings.Contains(expert, "private@") || strings.Contains(expert, "不得外发") {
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
}
