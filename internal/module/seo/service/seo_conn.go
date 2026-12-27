package seoservice

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
)

// TestDataForSEO 用零成本接口（v3/appendix/user_data）验证凭据是否可用。
//
// 为什么不打真实数据接口：一次 keyword_metrics 是计费的，而「配置对不对」这件事
// 用附录接口就能回答 —— 自检按钮不该产生费用。
func (s *Service) TestDataForSEO(ctx context.Context, login, password string) (*seodto.ConnTestResp, error) {
	res := &seodto.ConnTestResp{Provider: "dataforseo"}
	failure := func(reason string) (*seodto.ConnTestResp, error) {
		res.Reason = reason
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	if strings.TrimSpace(login) == "" || strings.TrimSpace(password) == "" {
		return failure("missing")
	}
	endpoint := strings.TrimRight(s.dataForSEOBaseURL, "/") + "/v3/appendix/user_data"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return failure("invalid")
	}
	req.SetBasicAuth(login, password)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return failure(dfsTransportReason(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return failure(dfsStatusReason(resp.StatusCode))
	}
	payload, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return failure(dfsTransportReason(err))
	}
	var body struct {
		StatusCode int `json:"status_code"`
		TasksError int `json:"tasks_error"`
		Tasks      []struct {
			StatusCode int `json:"status_code"`
			Result     []struct {
				Money struct {
					Balance *float64 `json:"balance"`
				} `json:"money"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if len(payload) > 1<<20 || json.Unmarshal(payload, &body) != nil || body.StatusCode == 0 {
		return failure("invalid")
	}
	if body.StatusCode != 20000 {
		return failure(dfsStatusReason(body.StatusCode))
	}
	var balance *float64
	for _, task := range body.Tasks {
		if task.StatusCode != 0 && task.StatusCode != 20000 {
			return failure(dfsStatusReason(task.StatusCode))
		}
		for _, result := range task.Result {
			if result.Money.Balance != nil {
				balance = result.Money.Balance
			}
		}
	}
	if body.TasksError != 0 {
		return failure("provider")
	}
	if len(body.Tasks) == 0 || len(body.Tasks[0].Result) == 0 {
		return failure("invalid")
	}
	res.OK = true
	if balance != nil {
		res.BalanceKnown = true
		res.Balance = *balance
	}
	return res, nil
}

func dfsTransportReason(err error) string {
	if errors.Is(err, ssrf.ErrForbidden) {
		return "blocked"
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	return "network"
}

// HTTP 与上游业务码分别判定，拒绝将供应商错误原文转交页面。
func dfsStatusReason(code int) string {
	switch code {
	case 401, 403, 40100, 40101, 40102:
		return "auth"
	case 429, 40202, 40205, 40209, 42900:
		return "rate"
	case 402, 40200:
		return "balance"
	case 408, 504:
		return "timeout"
	default:
		return "provider"
	}
}

// TestDataForSEOWithSaved 用库里已保存的凭据探活（页面上的自检按钮走这条）。
func (s *Service) TestDataForSEOWithSaved(ctx context.Context) (*seodto.ConnTestResp, error) {
	login, password, err := s.dataForSEOCredentials(ctx)
	if err != nil || login == "" || password == "" {
		reason := "missing"
		if err != nil && !errors.Is(err, seoenums.Err(seoenums.ErrNotConnected)) {
			reason = "invalid"
		}
		return &seodto.ConnTestResp{Provider: "dataforseo", Reason: reason}, seoenums.Err(seoenums.ErrConnectionBad)
	}
	return s.TestDataForSEO(ctx, login, password)
}

// TestGoogleConnection 用现有刷新令牌探活 GSC 与 GA4，返回各自可见的资源数。
func (s *Service) TestGoogleConnection(ctx context.Context) (*seodto.ConnTestResp, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return &seodto.ConnTestResp{Provider: "google"}, seoenums.Err(seoenums.ErrConnectionBad)
	}
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return &seodto.ConnTestResp{Provider: "google"}, seoenums.Err(seoenums.ErrConnectionBad)
	}
	if creds.RefreshToken == "" {
		return &seodto.ConnTestResp{Provider: "google"}, seoenums.Err(seoenums.ErrConnectionBad)
	}
	token, err := s.googleAccessToken(ctx, conn, creds)
	if err != nil {
		return &seodto.ConnTestResp{Provider: "google"}, seoenums.Err(seoenums.ErrConnectionBad)
	}
	return s.probeGoogleWithToken(ctx, token)
}

// probeGoogleWithToken 用给定 access token 数一遍 GSC 站点与 GA4 属性。
func (s *Service) probeGoogleWithToken(ctx context.Context, token string) (*seodto.ConnTestResp, error) {
	res := &seodto.ConnTestResp{Provider: "google"}
	var gsc struct {
		SiteEntry []struct {
			SiteURL string `json:"siteUrl"`
		} `json:"siteEntry"`
	}
	if err := s.googleGetJSON(ctx, s.gscSitesURL, token, &gsc); err != nil {
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	res.GSCCount = len(gsc.SiteEntry)

	var admin struct {
		AccountSummaries []struct {
			PropertySummaries []struct {
				Property string `json:"property"`
			} `json:"propertySummaries"`
		} `json:"accountSummaries"`
	}
	if err := s.googleGetJSON(ctx, s.ga4AdminURL, token, &admin); err == nil {
		for _, a := range admin.AccountSummaries {
			res.GA4Count += len(a.PropertySummaries)
		}
	}
	res.OK = true
	return res, nil
}
