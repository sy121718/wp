package readyz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
)

type staticBacklog struct {
	pending   int64
	oldestAge time.Duration
	lastAt    time.Time
	err       error
}

func (s staticBacklog) PendingReceiptBacklog(context.Context) (int64, time.Duration, time.Time, error) {
	return s.pending, s.oldestAge, s.lastAt, s.err
}

func runReadyz(t *testing.T, dbReady bool, ready func() error, backlog *Registry) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	Handler(func() bool { return dbReady }, ready, backlog)(webtest.Context(req, rec))
	return rec
}

func TestReadyzHidesInternalDetailsWhenCheckFails(t *testing.T) {
	const errText = "pg: connection refused while checking sys_jobs"
	backlog := NewRegistry()
	backlog.Register("billing-receipts", staticBacklog{
		pending: 41, oldestAge: 7 * time.Second, lastAt: time.Unix(1700000000, 0).UTC(),
	})
	backlog.Register("broken-module", staticBacklog{err: errors.New("permission denied for table page_publications")})

	rec := runReadyz(t, true, func() error { return errors.New(errText) }, backlog)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("失败 check 状态码应为 503，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, secret := range []string{errText, "billing-receipts", "broken-module", "pending", "oldestAgeSeconds", "permission denied"} {
		if strings.Contains(body, secret) {
			t.Errorf("匿名响应不应含内部信息 %q：%s", secret, body)
		}
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应应为可解析 JSON：%v", err)
	}
	if payload.Code != http.StatusServiceUnavailable || payload.Message != "服务未就绪" || payload.Data.Status != "not_ready" {
		t.Errorf("失败响应语义不符：%+v", payload)
	}
}

func TestReadyzKeepsReadySemanticsWithoutBacklogDetails(t *testing.T) {
	backlog := NewRegistry()
	backlog.Register("billing-receipts", staticBacklog{pending: 41, oldestAge: 7 * time.Second})

	rec := runReadyz(t, true, func() error { return nil }, backlog)

	if rec.Code != http.StatusOK {
		t.Fatalf("就绪状态码应为 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "billing-receipts") || strings.Contains(body, "pending") {
		t.Errorf("就绪响应不应含模块积压明细：%s", body)
	}
	var payload struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应应为可解析 JSON：%v", err)
	}
	if payload.Code != http.StatusOK || payload.Message != "ok" {
		t.Errorf("就绪响应语义不符：%+v", payload)
	}
	if len(payload.Data) != 1 || payload.Data["status"] != "ready" {
		t.Errorf("data 应只保留 status=ready，实际 %#v", payload.Data)
	}
}

func TestReadyzReturnsNotReadyWhenDatabaseUnavailable(t *testing.T) {
	backlog := NewRegistry()
	backlog.Register("billing-receipts", staticBacklog{pending: 41})

	rec := runReadyz(t, false, nil, backlog)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("数据库未就绪状态码应为 503，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "billing-receipts") || strings.Contains(body, "pending") {
		t.Errorf("数据库未就绪响应不应含模块积压明细：%s", body)
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应应为可解析 JSON：%v", err)
	}
	if payload.Code != http.StatusServiceUnavailable || payload.Message != "数据库未就绪" || payload.Data.Status != "not_ready" {
		t.Errorf("数据库未就绪响应语义不符：%+v", payload)
	}
}
