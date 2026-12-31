package feature

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 首个实例已持久化业务行但客户端未收到响应。另一实例先并发重试，再在断线后重试。
func TestAdminIdempotencyAcrossInstances(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	inserted, finished := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	const path = "/admin/session/save"
	const body = `{"title":"首条记录","projectId":"one","siteId":"x"}`
	const key = "retry-after-disconnect"
	newRouter := func(actor int64) *web.Router {
		r := web.New(nil)
		view.InstallOnRouter(r)
		sessions := aimodel.NewSessionModel(db)
		r.POST(path, func(c *web.Ctx) { c.Set("user_id", actor); c.Next() }, mw.AdminIdempotencyMiddleware(aiservice.NewOpenAPIIdempotencyStore(db)), func(c *web.Ctx) error {
			payload, err := c.BindJSON[struct {
				Title string `json:"title"`
			}]()
			if err != nil {
				return err
			}
			n := calls.Add(1)
			// 每次都生成不同编号，避免业务唯一索引掩盖重复执行。
			if err := sessions.CreateSession(c.Context(), &aimodel.AISessionEntity{SessionKey: uuid.NewString(), Title: payload.Title, CreateBy: actor}); err != nil {
				return err
			}
			if n == 1 {
				close(inserted)
				select {
				case <-c.Request().Context().Done():
				case <-time.After(10 * time.Second):
					return errors.New("未观察到客户端断线")
				}
			}
			return nil
		})
		return r
	}
	first, second := newRouter(7), newRouter(7)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(finished)
		first.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	request := func(req *http.Request) {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(mw.IdempotencyKeyHeader, key)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request(req)
	result := make(chan error, 1)
	go func() {
		resp, err := server.Client().Do(req)
		if resp != nil {
			err = errors.Join(err, resp.Body.Close())
		}
		result <- err
	}()
	select {
	case <-inserted:
	case err := <-result:
		t.Fatalf("业务写入之前客户端结束 %v", err)
	case <-ctx.Done():
		t.Fatal("等待首次写入超时")
	}
	retry := func(r *web.Router, content string, code int, status string, replayed bool) {
		t.Helper()
		req := httptest.NewRequest("POST", server.URL+path, strings.NewReader(content))
		request(req)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		h := rec.Result().Header
		if rec.Code != code || h.Get("X-UI-Action") != "1" || h.Get(mw.HeaderIdempotencyStatus) != status || (h.Get(mw.HeaderIdempotencyReplayed) == "true") != replayed {
			t.Fatalf("状态 %d %s 回放 %t，实际 %d %v %s", code, status, replayed, rec.Code, h, rec.Body.String())
		}
	}
	retry(second, body, 409, "pending", false)
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("首次请求未中断 %v", err)
	}
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("服务端未结束")
	}
	retry(second, body, 200, "accepted", true)
	retry(second, strings.Replace(body, "one", "two", 1), 409, "conflict", false)
	retry(second, strings.Replace(body, `"x"`, `"y"`, 1), 409, "conflict", false)
	retry(second, strings.Replace(body, "首条记录", "其他内容", 1), 409, "conflict", false)
	if calls.Load() != 1 {
		t.Fatalf("同一意图实际执行 %d 次", calls.Load())
	}
	retry(newRouter(8), body, 200, "accepted", false)
	var rows []aimodel.AISessionEntity
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || len(rows) != 2 || rows[0].CreateBy != 7 || rows[1].CreateBy != 8 || rows[0].Title != "首条记录" || rows[1].Title != "首条记录" {
		t.Fatalf("账号隔离或写入次数不符 %+v", rows)
	}
}
