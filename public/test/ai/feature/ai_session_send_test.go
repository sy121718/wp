package feature

import (
	"context"
	"crypto/tls"
	"errors"
	pageview "go_wp/pkg/view"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"strconv"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/pkg/response"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
)

// 与供应商地址校验测试采用同一公网示例。请求由 DialContext 固定发往本地测试服务。
const sessionSendBaseURL = "https://93.184.216.34"

// newSessionSendServices 按显式构造形态装一遍「供应商服务 + 会话服务」：
// 口令、对话端口与两类流水端口都是构造参数，装配期不再有 Set* 接线。
func newSessionSendServices(t *testing.T) (*aiservice.SessionService, *aiservice.Service, *gorm.DB) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	applyProductionSchema(t, db)
	calls := aiservice.NewCallLogPort(db)
	svc := aiservice.NewService(db, testCipherSecret, calls)
	sess := aiservice.NewSessionService(db, svc, nil, calls, nil, nil)
	return sess, svc, db
}

func newSessionSendEnv(t *testing.T) (*aihttp.SessionHandle, *aiservice.SessionService, *aiservice.Service, *gorm.DB) {
	t.Helper()
	sess, svc, db := newSessionSendServices(t)
	// 续写已有会话只有一个入口：POST /api/ai/session/send（页面侧的 /admin 写路由已清退）。
	return aihttp.NewSessionHandle(sess), sess, svc, db
}

func sessionSendUpstream(t *testing.T, svc *aiservice.Service, reply string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"object":"response","output_text":"` + reply + `"}`))
	}))
	t.Cleanup(srv.Close)

	addr := srv.Listener.Addr().String()
	svc.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}})
}

func newSessionSendProvider(t *testing.T, svc *aiservice.Service) {
	t.Helper()
	if _, err := svc.SaveProvider(context.Background(), &aidto.SaveProviderReq{
		ProviderKey: "sess-page",
		DisplayName: "会话页测试供应商",
		BaseURL:     sessionSendBaseURL,
		Protocol:    aienums.ProtocolOpenAIResponses,
		APIKey:      "sk-session-page-0123456789abcdef",
	}); err != nil {
		t.Fatalf("建供应商失败：%v", err)
	}
}

const sessionSendUserID int64 = 1

func serveSessionSend(t *testing.T, h *aihttp.SessionHandle, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) {
		c.Set("user_id", sessionSendUserID)
		c.Next()
	})
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	aihttp.RegisterSessionSendRoute(engine.Group("/api/ai"), h)
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAISessionSendPageRedirectsAndAppendsTwoEvents(t *testing.T) {
	ph, sess, svc, _ := newSessionSendEnv(t)
	sessionSendUpstream(t, svc, "模型回复")
	newSessionSendProvider(t, svc)

	head, err := sess.EnsureSession(context.Background(), "send-key-1", "sess-page", "muse", "会话", sessionSendUserID)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}

	rec := serveSessionSend(t, ph, "/api/ai/session/send",
		"csrf_token=test-token&sessionId="+strconv.FormatInt(head.ID, 10)+"&providerKey=sess-page&model=muse&input=你好")
	assertAIOK(t, rec, "消息已发送，模型已回复")

	events, _, err := sess.ListEvents(context.Background(), head.ID, 1, 100, 0)
	if err != nil {
		t.Fatalf("读事件失败：%v", err)
	}
	if len(events) != 2 {
		t.Fatalf("事件条数 = %d，想要 2", len(events))
	}
}

func sessionSendUpstreamJSON(t *testing.T, svc *aiservice.Service, status int, body string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	addr := srv.Listener.Addr().String()
	svc.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}})
}

func awaitCallLog(t *testing.T, db *gorm.DB, sessionID int64) aimodel.AICallLogEntity {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		var row aimodel.AICallLogEntity
		last = db.WithContext(context.Background()).Model(&aimodel.AICallLogEntity{}).
			Where("session_id = ?", sessionID).Order("id DESC").Take(&row).Error
		if last == nil {
			return row
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("5 秒内没有等到调用流水落库：%v", last)
	return aimodel.AICallLogEntity{}
}

func TestAISessionSendWritesCallLog(t *testing.T) {
	ph, sess, svc, db := newSessionSendEnv(t)
	sessionSendUpstreamJSON(t, svc, http.StatusOK,
		`{"object":"response","output_text":"模型回复","usage":{"input_tokens":11,"output_tokens":7,"total_tokens":18}}`)
	newSessionSendProvider(t, svc)

	head, err := sess.EnsureSession(context.Background(), "send-log-1", "sess-page", "muse", "会话", sessionSendUserID)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}

	rec := serveSessionSend(t, ph, "/api/ai/session/send",
		"csrf_token=test-token&sessionId="+strconv.FormatInt(head.ID, 10)+"&providerKey=sess-page&model=muse&input=你好")
	assertAIOK(t, rec, "消息已发送，模型已回复")

	row := awaitCallLog(t, db, head.ID)
	if row.Status != string(aienums.CallStatusOK) {
		t.Fatalf("status = %q，想要 ok（error_key=%q）", row.Status, row.ErrorKey)
	}
	if row.UserID != sessionSendUserID {
		t.Fatalf("user_id = %d，想要 %d —— 「谁调用的」必须落库", row.UserID, sessionSendUserID)
	}
	if row.SessionID != head.ID {
		t.Fatalf("session_id = %d，想要 %d", row.SessionID, head.ID)
	}
	if row.ProviderKey != "sess-page" || row.ModelID != "muse" {
		t.Fatalf("来源不对：%s / %s", row.ProviderKey, row.ModelID)
	}
	if !row.UsageReported || row.InputTokens != 11 || row.OutputTokens != 7 || row.TotalTokens != 18 {
		t.Fatalf("用量不对：%+v", row)
	}
	if row.LatencyMs < 0 {
		t.Fatalf("耗时不该为负：%d", row.LatencyMs)
	}
}

func serveSessionsPage(t *testing.T, ph *aihttp.Handle) *httptest.ResponseRecorder {
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool { return method == "GET" && path == "/api/ai/session/list" }})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	t.Helper()
	engine := web.New(nil)
	engine.Use(func(c *web.Ctx) {
		c.Set("user_id", sessionSendUserID)

		c.Next()
	})
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.GET("/admin/ai/sessions", ph.SessionsPage)
	if err := engine.Group("/admin/ai").BindViews(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/ai/sessions", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAISessionSendPageShowsRecentCalls(t *testing.T) {
	ph, sess, svc, db := newSessionSendEnv(t)
	sessionSendUpstreamJSON(t, svc, http.StatusOK,
		`{"object":"response","output_text":"模型回复","usage":{"input_tokens":11,"output_tokens":7,"total_tokens":18}}`)
	newSessionSendProvider(t, svc)

	head, err := sess.EnsureSession(context.Background(), "send-log-3", "sess-page", "muse", "会话", sessionSendUserID)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}
	rec := serveSessionSend(t, ph, "/api/ai/session/send",
		"csrf_token=test-token&sessionId="+strconv.FormatInt(head.ID, 10)+"&providerKey=sess-page&model=muse&input=你好")
	assertAIOK(t, rec, "消息已发送，模型已回复")

	awaitCallLog(t, db, head.ID)

	// 页面句柄必须复用本用例的 sess/svc/db：另建一套环境会连到另一份测试库，
	// 页面就看不到刚写进去的事件与调用流水。
	page := serveSessionsPage(t, aihttp.NewHandle(svc, aihttp.AIPagePorts{Sessions: sess, SessionPort: sess, Providers: svc}))
	if page.Code != http.StatusOK {
		t.Fatalf("会话页状态码 = %d，想要 200；body=%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, want := range []string{"最近调用", "次调用", "muse", "成功"} {
		if !strings.Contains(body, want) {
			t.Fatalf("会话页的悬浮卡缺少 %q", want)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
		t.Fatal("整页没有渲染完（缺 </html>）：模板在某一行中断了")
	}
}

func TestAISessionSendWritesFailedCallLog(t *testing.T) {
	ph, sess, svc, db := newSessionSendEnv(t)
	sessionSendUpstreamJSON(t, svc, http.StatusInternalServerError, `{"error":"boom"}`)
	newSessionSendProvider(t, svc)

	head, err := sess.EnsureSession(context.Background(), "send-log-2", "sess-page", "muse", "会话", sessionSendUserID)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}

	rec := serveSessionSend(t, ph, "/api/ai/session/send",
		"csrf_token=test-token&sessionId="+strconv.FormatInt(head.ID, 10)+"&providerKey=sess-page&model=muse&input=会失败")
	// 上游 500：服务端不把上游原文交给前端，只给归口文案 + 500。
	// 归口文案就是共享出口那一句（pkg/response.InternalFallback），逐字断言。
	failed := assertAIFail(t, rec, http.StatusInternalServerError, "")
	wantMessage := i18n.Translate(aienums.ErrInternal, response.InternalFallback, "zh-CN")
	if failed.Message != wantMessage {
		t.Fatalf("失败应给生产词库归口文案 %q，实际 %q", wantMessage, failed.Message)
	}

	row := awaitCallLog(t, db, head.ID)
	if row.Status != string(aienums.CallStatusError) {
		t.Fatalf("status = %q，想要 error", row.Status)
	}
	if row.ErrorKey != aienums.ErrInternal {
		t.Fatalf("error_key = %q，想要 %q（底层原文只进日志，不进表）", row.ErrorKey, aienums.ErrInternal)
	}
	if row.UsageReported {
		t.Fatalf("失败的调用不该有用量：%+v", row)
	}
	if events, _, err := sess.ListEvents(context.Background(), head.ID, 1, 100, 0); err != nil || len(events) != 1 {
		t.Fatalf("失败时只该留 user 事件：n=%d err=%v", len(events), err)
	}
}

func TestAISessionSendPageRedirectsErrOnEmptyInput(t *testing.T) {
	ph, sess, svc, _ := newSessionSendEnv(t)
	newSessionSendProvider(t, svc)

	head, err := sess.EnsureSession(context.Background(), "send-key-2", "sess-page", "muse", "会话", sessionSendUserID)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}

	rec := serveSessionSend(t, ph, "/api/ai/session/send",
		"csrf_token=test-token&sessionId="+strconv.FormatInt(head.ID, 10)+"&providerKey=sess-page&model=muse&input=")
	assertAIFail(t, rec, http.StatusBadRequest, "请输入消息内容")
	if events, _, err := sess.ListEvents(context.Background(), head.ID, 1, 100, 0); err != nil || len(events) != 0 {
		t.Fatalf("空输入不该落事件：n=%d err=%v", len(events), err)
	}
}

// 只连本地 TLS 服务，实际返回 HTTP 402。覆盖普通、流式和移除不兼容参数后的重试。
func TestAIProviderBalance(t *testing.T) {
	sess, svc, db := newSessionSendServices(t)
	newSessionSendProvider(t, svc)
	ctx := context.Background()
	for _, stream := range []bool{false, true} {
		for _, retry := range []bool{false, true} {
			var count atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := count.Add(1)
				if retry && n == 1 {
					w.WriteHeader(400)
					_, _ = w.Write([]byte(`{"error":{"message":"unsupported reasoning_effort"}}`))
					return
				}
				w.WriteHeader(http.StatusPaymentRequired)
				_, _ = w.Write([]byte(`{"error":{"message":"Insufficient Balance private upstream"}}`))
			}))
			t.Cleanup(server.Close)
			client := server.Client()
			transport := client.Transport.(*http.Transport)
			transport.TLSClientConfig.ServerName = "example.com"
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			svc.Link(aiservice.AILinkDeps{HTTPClient: client})
			id := strconv.FormatBool(stream) + strconv.FormatBool(retry)
			head, err := sess.EnsureSession(ctx, id, "sess-page", "muse", "余额测试", sessionSendUserID)
			if err != nil {
				t.Fatal(err)
			}
			req := &aidto.ChatReq{SessionID: head.ID, UserID: sessionSendUserID, ProviderKey: "sess-page", Model: "muse", Input: "测试", ReasoningEffort: "high"}
			if stream {
				_, err = svc.ChatStream(ctx, req, func(aiservice.StreamDelta) { t.Error("失败正文被当作回复") })
			} else {
				_, err = svc.Chat(ctx, req)
			}
			if !errors.Is(err, aiservice.ErrNoBalance) || strings.Contains(err.Error(), "private") || retry && count.Load() != 2 || !retry && count.Load() != 1 {
				t.Fatalf("供应商余额错误未安全识别 %s 次数 %d err=%v", id, count.Load(), err)
			}
			if row := awaitCallLog(t, db, head.ID); row.ErrorKey != aienums.ErrNoBalance || row.Status != string(aienums.CallStatusError) {
				t.Fatal("流水未分类", row.ErrorKey)
			}
		}
	}
}
