package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestWorkbenchHTTPSessionBinding(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	project, err := projectservice.NewService(db).Create(ctx, &projectdto.CreateReq{Name: "会话隔离"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	first, err := sites.GetDefaultSite(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: project.ID, Code: "second", Name: "站乙", PrimaryDomain: "site-b.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	for _, perm := range [][3]string{{"/api/ai/chat", "POST", "ai:chat"}, {"/api/project/list", "GET", "project:list"}, {"/api/sites/list", "GET", "project:site_list"}} {
		if _, err := enforcer.AddPolicy("101", perm[0], perm[1], perm[2]); err != nil {
			t.Fatal(err)
		}
	}
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { c.Set("user_id", int64(101)); c.Next() })
	mod := aihttp.NewAIModule(aihttp.AIDeps{
		Platform:     &platform.Platform{DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin")},
		WorkbenchCtx: &scopeProjects{sites: sites, rows: []aicontract.WorkbenchProject{{ID: project.ID}}},
		Secret:       testCipherSecret,
	})
	mod.Setup()
	up := new(workbenchTransport)
	mod.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: up}})
	provider, err := mod.Service.SaveProvider(ctx, &aidto.SaveProviderReq{ProviderKey: "native-gateway", DisplayName: "自接网关", BaseURL: sessionSendBaseURL, Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = mod.Service.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version, Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000}}}); err != nil {
		t.Fatal(err)
	}
	form := &aidto.FabAskFormReq{ProjectID: project.ID, SiteID: first.ID}
	fab, _, err := mod.Service.FabInput(ctx, 101, form, "悬浮提问")
	if err != nil {
		t.Fatal(err)
	}
	fabSession, err := mod.Sessions.EnsureSession(ctx, fab.SessionKey, provider.ProviderKey, "native-model", "悬浮助手", 101)
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string, body any, want int) string {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/admin/ai/workbench/"+path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s 返回 %d，期望 %d %s", path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	readTask := func(body string) aidto.TaskResp {
		t.Helper()
		var env struct{ Data aidto.TaskResp }
		if err := json.Unmarshal([]byte(body), &env); err != nil || env.Data.ID == "" {
			t.Fatalf("任务响应错误 %s %v", body, err)
		}
		return env.Data
	}
	create := aidto.TaskCreateReq{ProjectID: project.ID, SiteID: first.ID, SessionID: fabSession.ID, Goal: "检查记忆"}
	post("tasks", create, 400)
	create.SessionID = 0
	task := readTask(post("tasks", create, 200))
	if task.SessionID != 0 {
		t.Fatal("未开始的任务不能绑定已有会话")
	}
	msg := aidto.WorkbenchStreamReq{ProjectID: project.ID, SiteID: first.ID, Input: "列出我的记忆", SessionID: fabSession.ID}
	reject := func(req aidto.WorkbenchStreamReq) {
		t.Helper()
		calls := up.calls
		reply := post("stream", req, 200)
		if !strings.Contains(reply, `"kind":"error"`) || strings.Contains(reply, `"kind":"meta"`) || up.calls != calls {
			t.Fatalf("错误会话绑定不能启动任务或请求模型 %s", reply)
		}
	}
	reject(msg)
	msg.TaskID = task.ID
	reject(msg)
	msg.SessionID = 0
	msg.SiteID = second.ID
	reject(msg)
	msg.SiteID = first.ID
	if reply := post("stream", msg, 200); !strings.Contains(reply, `"kind":"done"`) || up.calls != 2 {
		t.Fatal(reply)
	}
	bound, err := mod.TaskService.Get(ctx, 101, task.ID)
	if err != nil || bound.SessionID == 0 || bound.SessionID == fabSession.ID {
		t.Fatal("首次发送没有生成独立会话", bound, err)
	}
	msg.SessionID = fabSession.ID
	reject(msg)
	msg.SessionID = bound.SessionID
	msg.SiteID = second.ID
	reject(msg)
	msg.TaskID = ""
	reject(msg)
	create.SiteID, create.SessionID = second.ID, bound.SessionID
	post("tasks", create, 400)
	list, err := mod.TaskService.ListWithCounts(ctx, 101, "", "", "", "", 30)
	if err != nil || len(list.Tasks) != 1 {
		t.Fatal("拒绝请求残留任务", list, err)
	}
	fork := readTask(post("tasks/"+task.ID+"/control", aidto.TaskControlReq{Action: "fork"}, 200))
	if fork.ID == task.ID || fork.SessionID != bound.SessionID || fork.SiteID != first.ID || fork.ProjectID != project.ID {
		t.Fatal("复制任务未保留原始范围和会话", fork)
	}
	msg.TaskID, msg.SiteID, msg.SessionID, msg.Input = fork.ID, first.ID, 0, "总结上一轮"
	if reply := post("stream", msg, 200); !strings.Contains(reply, `"kind":"done"`) || up.calls != 3 {
		t.Fatal("省略会话编号后应沿用任务自己的会话", reply)
	}
}
