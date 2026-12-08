package seoservice

import (
	"context"
	"io"
	"net/http"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	json "go_wp/pkg/jsonx"
	seoenums "go_wp/internal/module/seo/enums"
)

// connTestTimeout 是探活的整体上限：上游慢就直说「不通」，别让页面转圈。
const connTestTimeout = 8

// TestDataForSEO 用零成本接口（v3/appendix/user_data）验证凭据是否可用。
//
// 为什么不打真实数据接口：一次 keyword_metrics 是计费的，而「配置对不对」这件事
// 用附录接口就能回答 —— 自检按钮不该产生费用。
func (s *Service) TestDataForSEO(ctx context.Context, login, password string) (*seodto.ConnTestResp, error) {
	res := &seodto.ConnTestResp{Provider: "dataforseo"}
	if strings.TrimSpace(login) == "" || strings.TrimSpace(password) == "" {
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	endpoint := strings.TrimRight(s.dataForSEOBaseURL, "/") + "/v3/appendix/user_data"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return res, err
	}
	req.SetBasicAuth(login, password)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	defer resp.Body.Close()
	payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	if resp.StatusCode != http.StatusOK || dfsStatus(payload) >= 40000 {
		return res, seoenums.Err(seoenums.ErrConnectionBad)
	}
	res.OK = true
	res.Balance = dfsBalance(payload)
	return res, nil
}

// dfsStatus 取 DataForSEO 的业务状态码（HTTP 200 也可能是业务失败）。
func dfsStatus(payload []byte) int {
	var body struct {
		StatusCode int `json:"status_code"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return 0
	}
	return body.StatusCode
}

// dfsBalance 从 user_data 结果里取账户余额；结构不认识就返回 0（不报错，余额只是附注）。
func dfsBalance(payload []byte) float64 {
	var body struct {
		Tasks []struct {
			Result []struct {
				Money struct {
					Balance float64 `json:"balance"`
				} `json:"money"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return 0
	}
	for _, task := range body.Tasks {
		for _, r := range task.Result {
			return r.Money.Balance
		}
	}
	return 0
}

// TestDataForSEOWithSaved 用库里已保存的凭据探活（页面上的自检按钮走这条）。
func (s *Service) TestDataForSEOWithSaved(ctx context.Context) (*seodto.ConnTestResp, error) {
	login, password, err := s.dataForSEOCredentials(ctx)
	if err != nil || login == "" || password == "" {
		return &seodto.ConnTestResp{Provider: "dataforseo"}, seoenums.Err(seoenums.ErrConnectionBad)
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
