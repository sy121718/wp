package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go_wp/pkg/web"
)

type deadlineRecorder struct {
	http.ResponseWriter
	mu       sync.Mutex
	deadline *time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.mu.Lock()
	cp := t
	d.deadline = &cp
	d.mu.Unlock()
	return nil
}

func TestRouteWriteDeadlineRespectsNoWriteTimeout(t *testing.T) {
	engine := web.New(nil)
	engine.Use(RouteWriteDeadlineMiddleware(15 * time.Second))
	engine.GET("/normal", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	engine.GET("/stream", NoWriteTimeout, func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })

	recNormal := &deadlineRecorder{ResponseWriter: httptest.NewRecorder()}
	engine.ServeHTTP(recNormal, httptest.NewRequest(http.MethodGet, "/normal", nil))
	if recNormal.deadline == nil || recNormal.deadline.IsZero() {
		t.Fatalf("普通路由应设置非零 WriteDeadline, got=%v", recNormal.deadline)
	}

	recStream := &deadlineRecorder{ResponseWriter: httptest.NewRecorder()}
	engine.ServeHTTP(recStream, httptest.NewRequest(http.MethodGet, "/stream", nil))
	if recStream.deadline == nil || !recStream.deadline.IsZero() {
		t.Fatalf("标记 NoWriteTimeout 的路由应清除 WriteDeadline, got=%v", recStream.deadline)
	}
}
