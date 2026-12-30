package waf

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	json "go_wp/pkg/jsonx"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	engine, err := New(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestObserveRealCRSAndPreserveEditorBody(t *testing.T) {
	engine := newTestEngine(t)
	for _, tc := range []struct {
		name, contentType, body string
	}{
		{"编辑器JSON", "application/json", `{"html":"<article><h1>Hello</h1></article>","css":"body {color:red}","password":"secret-value"}`},
		{"原生表单", "application/x-www-form-urlencoded", url.Values{"html": {"<p>可编辑正文</p>"}, "title": {"原生表单"}}.Encode()},
		{"JSON后缀", "application/problem+json", `{"title":"document"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/workbench/save", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			result := engine.Inspect(req, Metadata{Route: "/workbench/save"})
			actual, err := io.ReadAll(req.Body)
			if err != nil || string(actual) != tc.body || result.Error || result.BodyInspection != BodyInspectionFull {
				t.Fatalf("观察不得改变编辑器正文: coverage=%s error=%v read=%v body=%q", result.BodyInspection, result.Error, err, actual)
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/search?q="+url.QueryEscape("1' OR '1'='1"), nil)
	result := engine.Inspect(req, Metadata{Route: "/search"})
	found := false
	for _, match := range result.Matches {
		if match.ID == 942100 {
			found = true
		}
	}
	if !found || result.Error {
		t.Fatalf("真实 CRS SQLi 规则应命中: %+v", result)
	}
	if s := engine.Snapshot(); s.Requests != 4 || s.Matched < 1 || s.EngineVersion == "" || s.CRSVersion != "v4.30.0" {
		t.Fatalf("版本与观测计数不符: %+v", s)
	}
}

func TestWrappedEmptyRequestBodyUsesHTTPFraming(t *testing.T) {
	engine := newTestEngine(t)
	req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	// 复现生产 RequestBodyLimitMiddleware 的实际包装，不能靠 NoBody 指针识别。
	req.Body = http.MaxBytesReader(httptest.NewRecorder(), req.Body, 2<<20)
	result := engine.Inspect(req, Metadata{Route: "/"})
	if result.BodyInspection != BodyInspectionNone || result.Error || engine.Snapshot().Skipped != 0 {
		t.Fatalf("无正文GET不得因上游包装而变成跳过事件: %+v", result)
	}
}

func TestNormalRequestDoesNotCountCRSControlRules(t *testing.T) {
	engine := newTestEngine(t)
	result := engine.Inspect(httptest.NewRequest(http.MethodGet, "https://example.com/", nil), Metadata{Route: "/"})
	if result.Error || len(result.Matches) != 0 || engine.Snapshot().Matched != 0 {
		t.Fatalf("初始化/跳转规则不应算安全事件: %+v", result)
	}
}

type watchedBody struct {
	io.Reader
	reads, closes int
}

func (b *watchedBody) Read(p []byte) (int, error) {
	b.reads++
	return b.Reader.Read(p)
}

func (b *watchedBody) Close() error {
	b.closes++
	return nil
}

func TestMultipartAndUnsupportedBodiesAreNotRead(t *testing.T) {
	engine := newTestEngine(t)
	for _, tc := range []struct{ contentType, coverage string }{
		{"multipart/form-data; boundary=example", BodyInspectionMultipart},
		{"application/octet-stream", BodyInspectionUnsupported},
	} {
		body := &watchedBody{Reader: strings.NewReader("uploaded-private-bytes")}
		req := httptest.NewRequest(http.MethodPost, "/upload?q="+url.QueryEscape("1' OR '1'='1"), nil)
		req.Body = body
		req.ContentLength = -1
		req.Header.Set("Content-Type", tc.contentType)
		result := engine.Inspect(req, Metadata{Route: "/upload"})
		if body.reads != 0 || body.closes != 0 || result.BodyInspection != tc.coverage || len(result.Matches) == 0 {
			t.Fatalf("上传正文不应被观察引擎消费，query仍检查: reads=%d %+v", body.reads, result)
		}
	}
}

func TestSharedRulesKeepBodyScopePerTransaction(t *testing.T) {
	engine := newTestEngine(t)
	const payload = "1' OR '1'='1"
	form := url.Values{"q": {payload}}.Encode()
	// 同一套规则交替处理完整表单、没有正文和不能读取正文的请求。
	// 仅检查元数据时仍应运行第二阶段的查询参数规则。
	for range 3 {
		for _, tc := range []struct {
			path, media, coverage string
			wantMatch             bool
		}{
			{"/form", "application/x-www-form-urlencoded", BodyInspectionFull, true},
			{"/form", "", BodyInspectionNone, false},
			{"/upload", "application/octet-stream", BodyInspectionUnsupported, false},
			{"/upload?" + form, "multipart/form-data; boundary=test", BodyInspectionMultipart, true},
		} {
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			body := &watchedBody{Reader: strings.NewReader(form)}
			if tc.media != "" {
				req.Body, req.ContentLength = body, int64(len(form))
				req.Header.Set("Content-Type", tc.media)
			}
			got := engine.Inspect(req, Metadata{})
			hit := slices.ContainsFunc(got.Matches, func(m Match) bool { return m.ID == 942100 })
			if got.Error || got.BodyInspection != tc.coverage || hit != tc.wantMatch || (body.reads > 0) != (tc.coverage == BodyInspectionFull) {
				t.Fatalf("正文范围 %s，命中 %v，读取 %d 次，结果 %+v", tc.coverage, hit, body.reads, got)
			}
		}
	}
}

func TestBodyLimitAndUnknownLengthReplay(t *testing.T) {
	engine := newTestEngine(t)
	cfg := DefaultConfig()
	cfg.BodyLimit = MinBodyLimit
	if err := engine.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	for _, length := range []int64{MinBodyLimit + 2, -1} {
		source := bytes.Repeat([]byte("x"), int(MinBodyLimit+2))
		body := &watchedBody{Reader: bytes.NewReader(source)}
		req := httptest.NewRequest(http.MethodPost, "/editor", nil)
		req.Body, req.ContentLength = body, length
		req.Header.Set("Content-Type", "application/json")
		result := engine.Inspect(req, Metadata{Route: "/editor"})
		if result.BodyInspection != BodyInspectionTooLarge || result.Error {
			t.Fatalf("超限应仅记录覆盖范围: %+v", result)
		}
		if length > 0 && body.reads != 0 {
			t.Fatal("已知超限正文不应提前读取")
		}
		actual, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(actual, source) {
			t.Fatalf("超限正文必须完整回放: len=%d err=%v", len(actual), err)
		}
		if err := req.Body.Close(); err != nil || body.closes != 1 {
			t.Fatalf("应保留原始 Close: count=%d err=%v", body.closes, err)
		}
	}
}

type oneReadError struct{ used bool }

var errOriginalBody = errors.New("原始读取错误")

func (r *oneReadError) Read(p []byte) (int, error) {
	if r.used {
		return 0, io.EOF
	}
	r.used = true
	return copy(p, "{\"private\":"), errOriginalBody
}

func TestOriginalBodyErrorIsReplayed(t *testing.T) {
	engine := newTestEngine(t)
	body := &watchedBody{Reader: &oneReadError{}}
	req := httptest.NewRequest(http.MethodPost, "/editor", nil)
	req.Body, req.ContentLength = body, -1
	req.Header.Set("Content-Type", "application/json")
	result := engine.Inspect(req, Metadata{Route: "/editor"})
	actual, err := io.ReadAll(req.Body)
	if !result.Error || result.BodyInspection != BodyInspectionReadError || !errors.Is(err, errOriginalBody) || string(actual) != "{\"private\":" {
		t.Fatalf("不得吞掉原始读取错误: result=%+v body=%q err=%v", result, actual, err)
	}
	if err := req.Body.Close(); err != nil || body.closes != 1 {
		t.Fatalf("读取失败后仍应关闭原正文: count=%d err=%v", body.closes, err)
	}
}

func TestResultContainsNoRequestSecrets(t *testing.T) {
	engine := newTestEngine(t)
	const secret = "do-not-record-this-value"
	req := httptest.NewRequest(http.MethodPost, "/editor?token="+secret, strings.NewReader(`{"password":"`+secret+`","html":"<script>alert(1)</script>"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Cookie", "session="+secret)
	result := engine.Inspect(req, Metadata{Route: "/editor", RequestID: "request-id"})
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "alert(1)") {
		t.Fatalf("事件不应包含请求敏感值: %s err=%v", encoded, err)
	}
	if len(result.Matches) == 0 {
		t.Fatal("正文检查应保留脱敏后的规则命中")
	}
}

func TestMetadataBudgetDoesNotConsumeBody(t *testing.T) {
	engine := newTestEngine(t)
	body := &watchedBody{Reader: strings.NewReader("{}")}
	req := httptest.NewRequest(http.MethodPost, "/editor", nil)
	req.Body = body
	req.Header.Set("X-Long", strings.Repeat("x", maxMetadataBytes))
	result := engine.Inspect(req, Metadata{Route: "/editor"})
	if result.BodyInspection != BodyInspectionMetadataLimit || body.reads != 0 || len(result.Matches) != 0 {
		t.Fatalf("超大元信息应有界跳过: %+v reads=%d", result, body.reads)
	}
}

func TestPrepareInstallAndConcurrentObservation(t *testing.T) {
	engine := newTestEngine(t)
	before := engine.Snapshot()
	bad := DefaultConfig()
	bad.BodyLimit = MaxBodyLimit + 1
	if _, err := Prepare(bad); err == nil || engine.Snapshot().Config != before.Config {
		t.Fatal("准备失败不得改变当前策略")
	}
	disabled := DefaultConfig()
	disabled.Enabled = false
	prepared, err := Prepare(disabled)
	if err != nil {
		t.Fatal(err)
	}
	active := engine.current.Load()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 8 {
				engine.Install(prepared)
				engine.Inspect(httptest.NewRequest(http.MethodGet, "/", nil), Metadata{Route: "/"})
				engine.Install(active)
				engine.Inspect(httptest.NewRequest(http.MethodGet, "/", nil), Metadata{Route: "/"})
			}
		})
	}
	wg.Wait()
	engine.Install(prepared)
	body := &watchedBody{Reader: strings.NewReader("{}")}
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Body = body
	result := engine.Inspect(req, Metadata{Route: "/"})
	if result.BodyInspection != BodyInspectionDisabled || body.reads != 0 {
		t.Fatalf("禁用时不检测、不读正文: %+v", result)
	}
}
