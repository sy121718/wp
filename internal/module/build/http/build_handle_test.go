package buildhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/web"
)

type buildStubSvc struct {
	called   bool
	retryErr error
}

func (s *buildStubSvc) Stats(context.Context, string) (*builddto.QueueStatsResp, error) {
	s.called = true
	return &builddto.QueueStatsResp{}, nil
}
func (s *buildStubSvc) List(context.Context, *builddto.ListReq) ([]*builddto.Job, error) {
	s.called = true
	return nil, nil
}
func (s *buildStubSvc) Retry(context.Context, string, string) error {
	s.called = true
	return s.retryErr
}

func TestBuildEndpointsRequireValidProjectUUID(t *testing.T) {
	stub := &buildStubSvc{}
	h := (&Handle{stats: stub.Stats, list: stub.List, retry: stub.Retry})
	r := web.New(nil)
	g := r.Group("/api/build").Scene("build").JSON()
	g.GET("/queue", h.Queue).JSON().OnSuccess(buildenums.MsgQueueFound)
	g.GET("/jobs", h.List)
	g.POST("/retry", h.Retry).JSON().OnSuccess(buildenums.MsgJobRetried)

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/build/queue", ""},
		{http.MethodGet, "/api/build/queue?project=bad-uuid", ""},
		{http.MethodGet, "/api/build/jobs", ""},
		{http.MethodGet, "/api/build/jobs?project=bad-uuid", ""},
		{http.MethodPost, "/api/build/retry", `{"id":"1"}`},
		{http.MethodPost, "/api/build/retry", `{"id":"1","projectId":"bad-uuid"}`},
	} {
		stub.called = false
		rec := httptest.NewRecorder()
		var req *http.Request
		if tc.body != "" {
			req = httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(tc.method, tc.path, nil)
		}
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || stub.called {
			t.Fatalf("%s %s body=%s 应返回 400 且不调 service，实际 code=%d called=%v resp=%s",
				tc.method, tc.path, tc.body, rec.Code, stub.called, rec.Body.String())
		}
	}
}

func TestBuildRetryMapsStatusCodes(t *testing.T) {
	pid := uuid.NewString()
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"冲突返回409", buildenums.Err(buildenums.ErrJobPending), http.StatusConflict},
		{"不存在返回404", buildenums.Err(buildenums.ErrJobNotFound), http.StatusNotFound},
		{"请求体过大", &http.MaxBytesError{Limit: 1}, http.StatusRequestEntityTooLarge},
		{"未知错误返回500", errors.New("pq: boom"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &buildStubSvc{retryErr: tc.err}
			r := web.New(nil)
			r.Group("/api/build").Scene("build").JSON().POST("/retry", (&Handle{stats: stub.Stats, list: stub.List, retry: stub.Retry}).Retry).OnSuccess(buildenums.MsgJobRetried)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/build/retry",
				strings.NewReader(`{"id":"1","projectId":"`+pid+`"}`))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("期望 %d，实际 %d body=%s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusInternalServerError && strings.Contains(rec.Body.String(), "boom") {
				t.Fatalf("不应泄漏底层错误原文：%s", rec.Body.String())
			}
		})
	}
}
