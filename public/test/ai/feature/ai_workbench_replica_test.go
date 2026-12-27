package feature

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/casbin"
	"go_wp/pkg/httpclient/reference/referencetest"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 全程走原工作台和页面路由，使用本地归档，不启用模型或联网采集。
func TestWorkbenchReplicaHTTP(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "复刻测试"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	site, err := sites.GetDefaultSite(ctx, project.ID)
	if err != nil || site == nil {
		t.Fatal(err)
	}
	tpl := contenttemplateservice.NewService(db, projects, core.NewEntitySourceRegistry())
	projects.Link(projectservice.ProjectLinkDeps{TemplateExistence: tpl})
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	for _, rule := range [][3]string{{"/api/ai/chat", "POST", "ai:chat"}, {"/api/page/create", "POST", "page:create"}, {"/api/project/list", "GET", "project:list"}, {"/api/sites/list", "GET", "sites:list"}} {
		if _, err := e.AddPolicy("51", rule[0], rule[1], rule[2]); err != nil {
			t.Fatal(err)
		}
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) {
		if strings.HasPrefix(c.Request().URL.Path, "/admin/") {
			c.Set("user_id", int64(51))
		}
		c.Next()
	})
	platform := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
	pages := pagehttp.NewPageModule(pagehttp.PageDeps{Platform: platform, Projects: projects, PageLinkDeps: pageservice.PageLinkDeps{Sites: sites, TemplateExistence: tpl}})
	m := aihttp.NewAIModule(aihttp.AIDeps{Platform: platform, Secret: testCipherSecret, AdminStates: &handoffAdminState{active: map[uint64]bool{51: true}}, WorkbenchCtx: businessScope{id: project.ID, site: site.ID}, DraftPreview: pages.Service, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return mw.EnforceForUser(uid, path, method)
	}})
	m.Setup()
	platform.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware(), mw.HTTPIdempotencyMiddleware(m.OpenAPIIdem, false)).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
	pages.Setup()
	m.LinkOpenAPIRuntime(r, r.APIEntries()...)
	rawURL := "https://example.org/"
	source := []byte(`<!doctype html><html><head><title>测试原页</title></head><body><main><section><h1>本地样本标题</h1><p>只作为可编辑文本使用的段落</p><script>ignoredSecret()</script></section><section><h2>第二段</h2><p>完整材料随预演确认。</p></section></main></body></html>`)
	var mobile []byte
	var browserKey string
	serve := func(pid, sid, mode string, status int) *httptest.ResponseRecorder {
		t.Helper()
		var form bytes.Buffer
		w := multipart.NewWriter(&form)
		for k, v := range map[string]string{"browserKey": browserKey, "projectId": pid, "siteId": sid, "executionMode": mode, "url": rawURL, "path": "/test-replica"} {
			if err := w.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		for field, body := range map[string][]byte{"snapshot": source, "mobileSnapshot": mobile} {
			if len(body) == 0 {
				continue
			}
			f, err := w.CreateFormFile(field, "source.mhtml")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write(body); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/ai/workbench/replica", &form)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			var v struct{ Message string }
			_ = json.Unmarshal(rec.Body.Bytes(), &v)
			t.Fatalf("状态码 %d，预期 %d，错误 %.100s", rec.Code, status, v.Message)
		}
		return rec
	}
	serve(project.ID, site.ID, "readonly", 403)
	serve(project.ID, site.ID, "confirm", 409)
	serve(uuid.NewString(), site.ID, "confirm", 403)
	serve(project.ID, uuid.NewString(), "confirm", 403)
	t.Run("截断工具只触发一次新预演", func(t *testing.T) {
		mock := new(replicaRecoveryTransport)
		m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: mock}})
		provider, err := m.Service.SaveProvider(ctx, &aidto.SaveProviderReq{ProviderKey: "native-gateway", DisplayName: "模拟", BaseURL: sessionSendBaseURL, Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = m.Service.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version, Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000}}}); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(aidto.WorkbenchStreamReq{ProjectID: project.ID, SiteID: site.ID, ExecutionMode: "full", AssistMode: "standard", ProviderKey: "native-gateway", Model: "native-model", Input: "请创建页面草稿 /long-test ，含完整内容，不要发布。"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/ai/workbench/stream", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != 200 || mock.calls != 4 || strings.Contains(rec.Body.String(), "bad-content") || strings.Count(rec.Body.String(), `"actionConfirm":`) != 1 {
			t.Fatalf("未完成安全重排，HTTP %d，模型请求 %d，确认卡 %d", rec.Code, mock.calls, strings.Count(rec.Body.String(), `"actionConfirm":`))
		}
		var n int64
		if err := db.Table("pages").Where("project_id=? AND draft_path IN ?", project.ID, []string{"/bad-content", "/long-test"}).Count(&n).Error; err != nil || n != 0 {
			t.Fatal("未确认提前写入", err)
		}
		var pending []string
		if err := db.Table("ai_pending_action").Where("project_id=?", project.ID).Pluck("body_json", &pending).Error; err != nil || len(pending) != 1 || !strings.Contains(pending[0], "首段正文") || !strings.Contains(pending[0], "末段正文") || strings.Contains(pending[0], "bad-content") {
			t.Fatal("待确认草稿不完整", err)
		}
	})
	if os.Getenv("GOWP_CHROME") == "" {
		return
	}
	if file := os.Getenv("GOWP_REPLICA_FIXTURE"); file != "" {
		rawURL = os.Getenv("GOWP_REPLICA_URL")
		if source, err = os.ReadFile(file); err != nil {
			t.Fatal(err)
		}
		if file = os.Getenv("GOWP_REPLICA_MOBILE"); file != "" {
			if mobile, err = os.ReadFile(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	browserKey = strings.Repeat("ab", 32)
	q := aidto.BrowserClaimReq{BrowserKey: browserKey, ProjectID: project.ID}
	var rec *httptest.ResponseRecorder
	frames := mockBrowser(t, r, q, func(job aidto.BrowserJobResp) ([]byte, error) {
		if job.Action != "render" || job.HTML == "" || strings.Contains(job.HTML, "ignoredSecret") || job.Width != 390 && job.Width != 1440 {
			return nil, errors.New("渲染任务未按约定隔离")
		}
		return referencetest.Render(ctx, job.HTML, job.Width, job.Height, job.Limit)
	}, func() { rec = serve(project.ID, "", "full", 200) })
	if frames != 4 && frames != 6 {
		t.Fatalf("双端截图次数异常 %d", frames)
	}
	var res struct{ Data aidto.WorkbenchReplicaResp }
	if err = json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	out := res.Data
	if out.TaskID == "" || out.ActionConfirm.ActionID == "" || out.Sections < 1 || out.Desktop.DraftPreview == "" || out.Mobile.DraftPreview == "" || out.Desktop.MeanError > out.Desktop.InitialError || out.Mobile.MeanError > out.Mobile.InitialError {
		t.Fatal("预演、确认或双端差异无效")
	}
	t.Logf("分区 %d，桌面 %.2f → %.2f，移动 %.2f → %.2f，采用修正 %d", out.Sections, out.Desktop.InitialError, out.Desktop.MeanError, out.Mobile.InitialError, out.Mobile.MeanError, len(out.Corrections))
	turns, err := m.TaskService.TaskTurns(ctx, 51, out.TaskID, m.Sessions)
	if err != nil || len(turns.PendingActions) != 1 || turns.Task.SiteID != site.ID || len(turns.Items) != 0 {
		t.Fatal("未绑定默认站点或未恢复确认卡", err)
	}
	if _, err = m.PendingActions.Confirm(ctx, 52, out.ActionConfirm.ActionID); err == nil {
		t.Fatal("允许他人确认")
	}
	var n int64
	if err = db.Table("pages").Where("project_id=? AND draft_path=?", project.ID, "/test-replica").Count(&n).Error; err != nil || n != 0 {
		t.Fatal("确认前已写入", err)
	}
	confirm := func(status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/admin/ai/actions/"+out.ActionConfirm.ActionID+"/confirm", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("确认状态 %d", rec.Code)
		}
	}
	confirm(200)
	confirm(409)
	var found []struct {
		SiteID        string
		DraftDocument string
		DraftVersion  int64
	}
	if err = db.Table("pages").Select("site_id,draft_document,draft_version").Where("project_id=? AND draft_path=? AND active_artifact_id IS NULL AND published_at IS NULL", project.ID, "/test-replica").Scan(&found).Error; err != nil || len(found) != 1 || found[0].SiteID != site.ID || found[0].DraftVersion != 1 {
		t.Fatal("未产生唯一的未发布草稿", err)
	}
	if strings.Contains(found[0].DraftDocument, "ignoredSecret") || !strings.Contains(found[0].DraftDocument, "core.container") {
		t.Fatal("原始内容未被安全拆解")
	}
}

type replicaRecoveryTransport struct{ calls int }

func (u *replicaRecoveryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err = errors.Join(err, r.Body.Close()); err != nil {
		return nil, err
	}
	u.calls++
	body := ""
	content := "application/json"
	switch u.calls {
	case 1:
		body = "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"broken","function":{"name":"call_api","arguments":"{\"method\":\"POST\",\"path\":\"/api/v1/pages\",\"body\":{\"draftPath\":\"/bad-content"}}]},"finish_reason":"length"}]}` + "\n\ndata: [DONE]\n\n"
		content = "text/event-stream"
	case 2:
		body = `{"choices":[{"message":{"content":"partial"},"finish_reason":"length"}]}`
	case 3, 4:
		if bytes.Contains(raw, []byte("bad-content")) || bytes.Contains(raw, []byte(`"tools":`)) {
			return nil, errors.New("不应重送旧片段或授权工具")
		}
		part := "首段"
		if u.calls == 4 {
			part = "末段"
		}
		payload, _ := json.Marshal(fmt.Sprintf(`{"sections":[{"title":"%s","text":"%s正文"}]}`, part, part))
		body = fmt.Sprintf(`{"choices":[{"message":{"content":%s},"finish_reason":"stop"}]}`, payload)
	default:
		return nil, errors.New("超过重排预算")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {content}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
