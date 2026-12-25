// Package ecb 是默认汇率提供方：从欧洲央行公开汇率接口取 EUR 基准的日汇率。
//
// 为什么默认用 ECB：无需密钥、每日更新、口径公开。它只发布以 EUR 为基准的汇率，
// 所以取任意 A→B 需要先换到 EUR 再换回来（A→EUR→B）；这里做两步换算。
// 失败必须显式返回错误：调用方据此写失败日志并沿用上一条有效汇率，
// 不能静默返回 1。
package ecb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	fxcontract "go_wp/internal/module/fx/contract"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

const endpoint = "https://api.frankfurter.app/latest"

type Provider struct {
	client *http.Client
	url    string
}

var _ fxcontract.RateProvider = (*Provider)(nil)

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		Transport:     httpclient.NewSafeTransport(false, 15*time.Second),
		CheckRedirect: checkRedirect,
	}
}

// checkRedirect 限制重定向跳数、拒绝空目标与非 HTTP(S) 协议，并禁止从 HTTPS 降级到 HTTP。
func checkRedirect(req *http.Request, via []*http.Request) error {
	if req == nil || req.URL == nil {
		return fmt.Errorf("%w: 目标地址为空", httpclient.ErrRedirect)
	}
	if len(via) > httpclient.DefaultMaxRedirects {
		return fmt.Errorf("%w: 超过 %d 跳", httpclient.ErrRedirect, httpclient.DefaultMaxRedirects)
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("%w: 不支持的协议 %s", httpclient.ErrRedirect, req.URL.Scheme)
	}
	for _, prev := range via {
		if prev != nil && prev.URL != nil && strings.EqualFold(prev.URL.Scheme, "https") && scheme != "https" {
			return fmt.Errorf("%w: 禁止 HTTPS 协议降级", httpclient.ErrRedirect)
		}
	}
	return nil
}

func New() *Provider {
	return &Provider{
		client: newHTTPClient(),
		url:    endpoint,
	}
}

// NewWithURL 供测试注入桩地址。
func NewWithURL(url string) *Provider {
	return &Provider{
		client: newHTTPClient(),
		url:    url,
	}
}

func (p *Provider) Name() string { return "ecb" }

type latestResp struct {
	Base  string                 `json:"base"`
	Rates map[string]json.Number `json:"rates"`
}

func (p *Provider) Fetch(ctx context.Context, base, quote string) (string, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	quote = strings.ToUpper(strings.TrimSpace(quote))
	if base == "" || quote == "" {
		return "", errors.New("ecb: 币种代码缺失")
	}
	if base == quote {
		return "1", nil
	}
	rates, err := p.latest(ctx)
	if err != nil {
		return "", err
	}
	// A→B = (A→EUR) * (EUR→B)。A→EUR 是 1 / (EUR→A)。
	toBase, err := perEuro(rates, base)
	if err != nil {
		return "", err
	}
	toQuote, err := perEuro(rates, quote)
	if err != nil {
		return "", err
	}
	// 以字符串小数给出，交由服务端校验正数。
	r := new(big.Rat).Quo(big.NewRat(1, 1), toBase) // 1 单位 base = 1/toBase 单位 EUR
	r.Mul(r, toQuote)
	return strings.TrimRight(strings.TrimRight(r.FloatString(8), "0"), "."), nil
}

// perEuro 取「1 EUR 兑多少 code」。
func perEuro(rates map[string]json.Number, code string) (*big.Rat, error) {
	if code == "EUR" {
		return big.NewRat(1, 1), nil
	}
	v, ok := rates[code]
	if !ok {
		return nil, fmt.Errorf("ecb: 缺少币种 %s 的汇率", code)
	}
	raw := strings.TrimSpace(v.String())
	r, ok := new(big.Rat).SetString(raw)
	if !ok || r.Sign() <= 0 {
		return nil, fmt.Errorf("ecb: 汇率解析失败 %s", code)
	}
	return r, nil
}

func (p *Provider) latest(ctx context.Context) (map[string]json.Number, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ecb: 上游返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out latestResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(out.Base), "EUR") {
		return nil, fmt.Errorf("ecb: 意外的基准币种 %q（期望 EUR）", out.Base)
	}
	if len(out.Rates) == 0 {
		return nil, errors.New("ecb: 上游汇率表为空")
	}
	return out.Rates, nil
}
