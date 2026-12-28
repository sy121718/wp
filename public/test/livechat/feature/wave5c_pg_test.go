package feature

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechathttp "go_wp/internal/module/livechat/inbound/http"
	livechatmodel "go_wp/internal/module/livechat/model"
	livechatservice "go_wp/internal/module/livechat/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type stubWave5CProjects struct{ projectcontract.ProjectReader }

func (stubWave5CProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return nil, nil
}
func (stubWave5CProjects) ResolveProjectID(_ context.Context, explicit string) (string, error) {
	return explicit, nil
}

func TestWave5C_LivechatPG_LatestMessagesTokensAndUniqueOpenSession(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	pid := uuid.NewString()
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'lc-w5c', '{}'::jsonb, ?, ?)`, pid, now, now).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}

	convs := livechatmodel.NewConversationModel(db)
	msgs := livechatmodel.NewMessageModel(db)
	svc := livechatservice.NewService(livechatservice.ServiceDeps{DB: db, Projects: stubWave5CProjects{}})
	if _, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{ProjectID: pid, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	// BUG-400: 并发 OpenOrResumeSession 只产生 1 条活跃会话
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := svc.OpenOrResumeSession(ctx, "vis-concurrent", &livechatdto.VisitorSessionReq{ProjectID: pid})
			if err != nil {
				errs <- err
				return
			}
			ids <- resp.SessionID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("BUG-400 并发建会话不应失败: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Fatalf("BUG-400 并发建会话应复用同一活跃会话，实际 %d 个: %v", len(seen), seen)
	}
	var convID string
	for id := range seen {
		convID = id
	}

	t.Run("VisitorStream", func(t *testing.T) {
		testVisitorStream(t, svc, pid, convID, "vis-concurrent")
	})

	// BUG-183: 写入 15 条消息，ListByConversation(limit=12) 必须返回最新的 12 条（#4..#15）且时间正序
	_ = convs.InProjectTx(ctx, pid, func(tx *gorm.DB) error {
		for i := 1; i <= 15; i++ {
			tok := 0
			created := now.Add(-48 * time.Hour)
			if i == 1 {
				tok = 99999
			}
			if i == 15 {
				tok = 150
				created = now
			}
			if err := msgs.CreateTx(ctx, tx, &livechatmodel.MessageEntity{
				ProjectID: pid, ConversationID: convID, SenderType: "visitor",
				Content: fmt.Sprintf("msg-%d", i), AITokensUsed: tok, CreatedAt: created,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	for _, canRead := range []bool{false, true} {
		page, err := svc.ConversationsPageData(ctx, 1, &livechatdto.ConvListQuery{ProjectID: pid, ConversationID: convID}, livechatservice.PermissionsSnapshot{CanDetail: canRead})
		if err != nil {
			t.Fatal(err)
		}
		if page.CanDetail != canRead || (page.Selected != nil) != canRead || len(page.Conversations.Items) != 1 {
			t.Fatalf("详情权限 %v，列表或会话范围错误", canRead)
		}
		if canRead && len(page.Selected.Messages) < 15 {
			t.Fatal("有详情权限未读取会话消息")
		}
	}
	latest, err := msgs.ListByConversation(ctx, pid, convID, 12)
	if err != nil || len(latest) != 12 {
		t.Fatalf("BUG-183 应返回 12 条消息，实际 len=%d err=%v", len(latest), err)
	}
	if latest[len(latest)-1].Content != "msg-15" || latest[0].Content != "msg-4" {
		t.Fatalf("BUG-183 应按时间正序返回最新 12 条（msg-4..msg-15），实际首=%q 尾=%q", latest[0].Content, latest[len(latest)-1].Content)
	}

	// BUG-186: 今日 token 汇总应仅统计今天的消息（150），不含昨天的 99999
	y, m, d := now.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	todayTokens, err := msgs.SumTodayAITokens(ctx, pid, dayStart)
	if err != nil || todayTokens != 150 {
		t.Fatalf("BUG-186 期望今日 token=150，实际=%d err=%v", todayTokens, err)
	}
}

// 复用已建会话，验证只有本站的会话所有人可以完成 SSE 握手。
func testVisitorStream(t *testing.T, svc *livechatservice.Service, pid, convID, owner string) {
	hub, err := realtime.New(realtime.Config{Authorizer: realtime.AuthorizerFunc(func(_ context.Context, scope realtime.Scope, channel string, _ realtime.Visibility) error {
		if scope.ProjectID != pid || scope.UserID != owner || channel != "livechat-conv-"+convID {
			return realtime.ErrNotAuthorized
		}
		return nil
	})})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	defer hub.Close()
	h := livechathttp.NewHandle(svc, hub)
	r := web.New(nil)
	siteID := uuid.NewString()
	r.Use(func(c *web.Ctx) { c.Set(builtin.SiteProjectIDKey, pid); c.Set(builtin.SiteIDKey, siteID); c.Next() })
	r.Stream().GET("/sessions/:id/stream", h.VisitorStream)
	srv := httptest.NewServer(r)
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second
	signed := svc.SignVisitorCookie(owner)
	for _, tc := range []struct {
		name, id, cookie, project string
		status                    int
	}{
		{"badID", "invalid", signed, pid, http.StatusBadRequest},
		{"wrongProject", convID, signed, uuid.NewString(), http.StatusUnauthorized},
		{"missingCookie", convID, "", pid, http.StatusUnauthorized},
		{"badSignature", convID, signed + "x", pid, http.StatusUnauthorized},
		{"wrongVisitor", convID, svc.SignVisitorCookie("other"), pid, http.StatusUnauthorized},
		{"missingSession", uuid.NewString(), signed, pid, http.StatusUnauthorized},
		{"owner", convID, signed, "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+"/sessions/"+tc.id+"/stream?projectId="+tc.project, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "gowp_lc_vid", Value: tc.cookie})
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status || len(res.Cookies()) != 0 {
				t.Fatalf("status=%d cookies=%d", res.StatusCode, len(res.Cookies()))
			}
			stream := res.Header.Get("Content-Type") == "text/event-stream; charset=utf-8"
			if stream != (tc.status == http.StatusOK) {
				t.Fatalf("错误的 SSE 协议：%s", res.Header.Get("Content-Type"))
			}
			if stream {
				line, err := bufio.NewReader(res.Body).ReadString('\n')
				if err != nil || line != ": connected\n" {
					t.Fatalf("握手失败：%q err=%v", line, err)
				}
			}
		})
	}
}
