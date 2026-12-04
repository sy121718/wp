package httpclient

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
)

// RecordedRequest 是测试替身记录的一次出站请求。
type RecordedRequest struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
}

// FakeClient 是出站客户端的测试替身：在 httptest 服务器上按 handler 的
// Method/URL 路由匹配桩响应，并记录全部出站请求供断言。
//
// 它默认允许私网（桩服务器就在 127.0.0.1），因此不能用来验证 SSRF 拦截——
// 安全拦截请直接用 New 与 ssrf 相关测试。
type FakeClient struct {
	*Client

	server *httptest.Server

	mu       sync.Mutex
	requests []RecordedRequest
}

// NewFakeClient 构造桩客户端。handler 通常是 http.ServeMux。
func NewFakeClient(handler http.Handler) *FakeClient {
	f := &FakeClient{}
	recorder := &recordingTransport{next: http.DefaultTransport, sink: f.record}
	f.server = httptest.NewServer(handler)
	f.Client = New(Config{
		AllowPrivateNet: true,
		Transport:       recorder,
		// 桩服务不做重定向，直接用最后响应，避免 CheckRedirect 干扰断言。
		MaxRedirects: -1,
	})
	return f
}

// URL 拼出桩服务的绝对地址。
func (f *FakeClient) URL(path string) string { return f.server.URL + path }

// Requests 返回记录到的请求副本（按发生顺序）。
func (f *FakeClient) Requests() []RecordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]RecordedRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

// LastRequest 返回最后一次请求。
func (f *FakeClient) LastRequest() (RecordedRequest, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return RecordedRequest{}, false
	}
	return f.requests[len(f.requests)-1], true
}

// Count 返回记录的请求数。
func (f *FakeClient) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// Reset 清空记录。
func (f *FakeClient) Reset() {
	f.mu.Lock()
	f.requests = nil
	f.mu.Unlock()
}

// Close 关闭桩服务器。
func (f *FakeClient) Close() {
	if f == nil || f.server == nil {
		return
	}
	f.server.Close()
}

func (f *FakeClient) record(req *RecordedRequest) {
	f.mu.Lock()
	f.requests = append(f.requests, *req)
	f.mu.Unlock()
}

type recordingTransport struct {
	next http.RoundTripper
	sink func(*RecordedRequest)
}

func (t *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	recorded := &RecordedRequest{
		Method: req.Method,
		URL:    req.URL.String(),
		Header: req.Header.Clone(),
	}
	if req.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(req.Body, 1<<20))
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(body))
		recorded.Body = body
	}
	if t.sink != nil {
		t.sink(recorded)
	}
	return t.next.RoundTrip(req)
}
