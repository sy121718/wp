package test

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"

	json "go_wp/pkg/jsonx"
)

// Response 是一次测试请求的结果快照。
type Response struct {
	tb     testingT
	Status int
	Header http.Header
	Body   []byte
}

// Text 返回响应正文。
func (r *Response) Text() string { return string(r.Body) }

// JSON 把响应正文解析到 v；失败立即终止测试。
func (r *Response) JSON(v any) *Response {
	if err := json.Unmarshal(r.Body, v); err != nil {
		r.tb.Fatalf("解析 JSON 响应失败: %v (Content-Type=%s, body=%s)", err, r.Header.Get("Content-Type"), r.Text())
	}
	return r
}

// ExpectStatus 断言状态码属于 want；不在其中时终止测试。
func (r *Response) ExpectStatus(want ...int) *Response {
	r.tb.Helper()
	for _, code := range want {
		if r.Status == code {
			return r
		}
	}
	r.tb.Fatalf("状态码不符: 期望 %v, 实际 %d, body=%s", want, r.Status, r.Text())
	return r
}

// Contains 断言正文包含子串。
func (r *Response) Contains(sub string) *Response {
	r.tb.Helper()
	if !strings.Contains(r.Text(), sub) {
		r.tb.Fatalf("响应不含 %q: %s", sub, r.Text())
	}
	return r
}

// NotContains 断言正文不含子串（常用于内部错误泄漏）。
func (r *Response) NotContains(sub string) *Response {
	r.tb.Helper()
	if strings.Contains(r.Text(), sub) {
		r.tb.Fatalf("响应意外包含 %q: %s", sub, r.Text())
	}
	return r
}

type testingT interface {
	Helper()
	Fatalf(format string, args ...any)
}

// RequestOption 调整单次请求。
type RequestOption func(*requestSpec)

type requestSpec struct {
	header http.Header
	query  url.Values
	body   any
	form   url.Values
	raw    []byte
}

// WithHeader 追加请求头。
func WithHeader(key, value string) RequestOption {
	return func(s *requestSpec) { s.header.Set(key, value) }
}

// WithQuery 追加查询参数。
func WithQuery(key, value string) RequestOption {
	return func(s *requestSpec) { s.query.Add(key, value) }
}

// WithBody 以 JSON 编码请求体。
func WithBody(body any) RequestOption {
	return func(s *requestSpec) { s.body = body }
}

// WithRawBody 直接发送原始字节（表单编码、上传等）。
func WithRawBody(raw []byte) RequestOption {
	return func(s *requestSpec) { s.raw = raw }
}

// WithForm 使用表单编码发送字段，可在同一字段名下传多个值。
func WithForm(values url.Values) RequestOption {
	return func(s *requestSpec) { s.form = values }
}

// Request 发送一次请求并返回完整响应。
func (h *Harness) Request(method, path string, opts ...RequestOption) *Response {
	h.tb.Helper()
	if h.client == nil {
		h.tb.Fatalf("发送请求 %s %s 需要装配 HTTP handler", method, path)
	}
	spec := requestSpec{header: http.Header{}, query: make(url.Values)}
	for _, opt := range opts {
		if opt != nil {
			opt(&spec)
		}
	}

	var body io.Reader
	switch {
	case spec.raw != nil:
		body = bytes.NewReader(spec.raw)
	case spec.form != nil:
		body = strings.NewReader(spec.form.Encode())
		spec.header.Set("Content-Type", "application/x-www-form-urlencoded")
	case spec.body != nil:
		encoded, err := json.Marshal(spec.body)
		if err != nil {
			h.tb.Fatalf("序列化请求体: %v", err)
		}
		body = bytes.NewReader(encoded)
		spec.header.Set("Content-Type", "application/json")
	}

	endpoint, err := url.Parse(h.BaseURL() + normalizePath(path))
	if err != nil {
		h.tb.Fatalf("解析请求地址：%v", err)
	}
	if len(spec.query) != 0 {
		query := endpoint.Query()
		for key, values := range spec.query {
			for _, value := range values {
				query.Add(key, value)
			}
		}
		endpoint.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(h.tb.Context(), method, endpoint.String(), body)
	if err != nil {
		h.tb.Fatalf("构造请求: %v", err)
	}
	req.Header = spec.header

	resp, err := h.client.Do(req)
	if err != nil {
		h.tb.Fatalf("发送请求 %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		h.tb.Fatalf("读取响应: %v", err)
	}
	return &Response{tb: h.tb, Status: resp.StatusCode, Header: resp.Header, Body: payload}
}

// Get 发送 GET 请求。
func (h *Harness) Get(path string, opts ...RequestOption) *Response {
	return h.Request(http.MethodGet, path, opts...)
}

// PostJSON 发送 JSON POST 请求。
func (h *Harness) PostJSON(path string, body any, opts ...RequestOption) *Response {
	return h.Request(http.MethodPost, path, append(opts, WithBody(body))...)
}

func normalizePath(path string) string {
	if path == "" {
		return "/"
	}
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "/" + path
}
