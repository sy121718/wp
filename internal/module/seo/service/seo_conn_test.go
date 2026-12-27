package seoservice

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	json "go_wp/pkg/jsonx"
)

// connTestService 只装探活需要的那几件：HTTP 客户端与两个上行地址。
func connTestService(client *http.Client, dfsURL, gscURL, ga4URL string) *Service {
	return &Service{httpClient: client, dataForSEOBaseURL: dfsURL, gscSitesURL: gscURL, ga4AdminURL: ga4URL}
}

func TestDataForSEOProbeReadsBalance(t *testing.T) {
	svc := connTestService(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/v3/appendix/user_data") {
			t.Fatalf("探活应打 user_data（零成本接口），实际 %s", r.URL.Path)
		}
		if user, pass, ok := r.BasicAuth(); !ok || user != "u" || pass != "p" {
			t.Fatalf("探活必须带 Basic Auth，实际 %q/%q", user, pass)
		}
		body := `{"status_code":20000,"tasks":[{"result":[{"money":{"balance":12.34}}]}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}, "https://dfs.example/", "", "")

	res, err := svc.TestDataForSEO(context.Background(), "u", "p")
	if err != nil {
		t.Fatalf("探活失败：%v", err)
	}
	if !res.OK || res.Provider != "dataforseo" {
		t.Fatalf("应判为连通：%+v", res)
	}
	if res.Balance != 12.34 {
		t.Fatalf("余额应解析为 12.34，实际 %v", res.Balance)
	}
}

func TestDataForSEOProbeReportsFailure(t *testing.T) {
	svc := connTestService(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(`{"status_code":40100}`)), Header: http.Header{}}, nil
	})}, "https://dfs.example", "", "")

	res, err := svc.TestDataForSEO(context.Background(), "u", "bad")
	if err == nil {
		t.Fatal("401 应返回错误，不能静默当作连通")
	}
	if res == nil || res.OK {
		t.Fatalf("失败结果必须 OK=false：%+v", res)
	}
}

func TestGoogleProbeCountsBothSources(t *testing.T) {
	gsc := `{"siteEntry":[{"siteUrl":"https://a/"},{"siteUrl":"sc-domain:b"}]}`
	ga4 := `{"accountSummaries":[{"propertySummaries":[{"property":"properties/42","displayName":"主站"}]}]}`
	svc := connTestService(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := gsc
		if strings.Contains(r.URL.Host, "analytics") {
			body = ga4
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}, "", "https://searchconsole.example/sites", "https://analytics.example/admin")

	token, err := svc.probeGoogleWithToken(context.Background(), "tok")
	if err != nil {
		t.Fatalf("探活失败：%v", err)
	}
	if token.GSCCount != 2 || token.GA4Count != 1 || !token.OK {
		raw, _ := json.Marshal(token)
		t.Fatalf("应数出 GSC 2 / GA4 1，实际 %s", raw)
	}
}

// roundTripFunc 让用例不必起真实网络。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var _ seodto.ConnTestResp

func TestDataForSEOProbeDiagnosis(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		reason string
		known  bool
	}{
		{"零余额", 200, `{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"money":{"balance":0}}]}]}`, "", true},
		{"余额缺失", 200, `{"status_code":20000,"tasks":[{"result":[{}]}]}`, "", false},
		{"业务鉴权", 200, `{"status_code":40100,"status_message":"sensitive"}`, "auth", false},
		{"任务失败", 200, `{"status_code":20000,"tasks_error":1,"tasks":[{"status_code":40200}]}`, "balance", false},
		{"任务异常", 200, `{"status_code":20000,"tasks_error":1}`, "provider", false},
		{"乱码", 200, "<bad>", "invalid", false},
		{"无任务", 200, `{"status_code":20000}`, "invalid", false},
		{"限流", 429, "", "rate", false},
		{"网络超时", 0, "", "timeout", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := connTestService(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				if tc.status == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{}}, nil
			})}, "https://dfs.example", "", "")
			res, err := svc.TestDataForSEO(context.Background(), "u", "p")
			if res == nil || res.Reason != tc.reason || res.BalanceKnown != tc.known || res.OK != (tc.reason == "") || (err == nil) != res.OK {
				t.Fatalf("诊断不符：%+v err=%v", res, err)
			}
		})
	}
}

func TestDataForSEOProbeBlockedBySafeDial(t *testing.T) {
	// 使用生产传输。保留地址字面量在解析阶段被拒绝，无需解析外部域名或建立连接。
	svc := NewServiceWithOptions(nil, "", nil, ServiceOptions{DataForSEOBaseURL: "https://198.18.1.77"})
	result, err := svc.TestDataForSEO(context.Background(), "probe", "not-a-credential")
	if err == nil || result == nil || result.OK || result.Reason != "blocked" || strings.Contains(err.Error(), "198.18.1.77") {
		t.Fatalf("安全策略未单独分类或泄露地址：%+v err=%v", result, err)
	}
}

func TestDataForSEOProbeHTTPStatus(t *testing.T) {
	for _, tc := range []struct {
		code   int
		reason string
	}{
		{401, "auth"}, {403, "auth"}, {402, "balance"}, {429, "rate"}, {408, "timeout"}, {504, "timeout"}, {503, "provider"},
	} {
		t.Run(strconv.Itoa(tc.code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				// 上游非成功 HTTP 响应不能因为正文看似成功就误判。
				_, _ = io.WriteString(w, `{"status_code":20000,"tasks":[{"result":[{"money":{"balance":17}}]}]}`)
			}))
			defer server.Close()
			svc := connTestService(server.Client(), server.URL, "", "")
			result, err := svc.TestDataForSEO(context.Background(), "probe", "test")
			if result == nil || err == nil || result.OK || result.Reason != tc.reason || result.BalanceKnown {
				t.Fatalf("HTTP %d 诊断不符：%+v %v", tc.code, result, err)
			}
		})
	}
}
