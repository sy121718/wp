package seoservice

import (
	"context"
	"io"
	"net/http"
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
