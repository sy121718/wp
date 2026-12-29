package captcha

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"go_wp/pkg/facing"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

const turnstileSiteverify = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var (
	// 公开演示凭据产生的回执无法证明真实域名和动作，启动即拒绝误配。
	turnstileDemo  = regexp.MustCompile(`^(1x0{20}(AA|BB)|2x0{20}(AB|BB)|3x0{20}FF|[123]x0{31}AA)$`)
	turnstileKey   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)
	turnstileLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	errHumanBad    = facing.WithStatus(facing.New("secHumanBad"), http.StatusForbidden)
	errHumanBusy   = facing.WithStatus(facing.New("secHumanBusy"), http.StatusServiceUnavailable)
)

// Turnstile 只向固定的 Cloudflare 全球验证端点提交令牌。密钥不交付页面。
type Turnstile struct {
	siteKey, secret, hostname string
	client                    *httpclient.Client
	redis                     redis.UniversalClient
}

// NewTurnstile 全空时关闭。仅接受单个 ASCII 主机名（国际化域名提供 Punycode）。
func NewTurnstile(siteKey, secret, hostname string, client redis.UniversalClient) (*Turnstile, error) {
	if siteKey == "" && secret == "" && hostname == "" {
		return nil, nil
	}
	if turnstileDemo.MatchString(siteKey) || turnstileDemo.MatchString(secret) {
		return nil, errors.New("Turnstile 公开测试凭据不能用于应用登录或注册")
	}
	if !turnstileKey.MatchString(siteKey) || !turnstileKey.MatchString(secret) || siteKey == secret {
		return nil, errors.New("Turnstile 需要独立的站点键和验证密钥")
	}
	if client == nil {
		return nil, errors.New("Turnstile 防重放需要 Redis")
	}
	if len(hostname) > 253 {
		return nil, errors.New("Turnstile 主机名过长")
	}
	for label := range strings.SplitSeq(hostname, ".") {
		if !turnstileLabel.MatchString(label) {
			return nil, errors.New("Turnstile 需要单个主机名")
		}
	}
	return &Turnstile{siteKey: siteKey, secret: secret, hostname: strings.ToLower(hostname), redis: client, client: turnstileClient(nil)}, nil
}

func turnstileClient(transport http.RoundTripper) *httpclient.Client {
	return httpclient.New(httpclient.Config{
		Timeout: 3 * time.Second, MaxRedirects: -1, MaxBodyBytes: 16 << 10,
		Retry: httpclient.RetryPolicy{MaxAttempts: 1}, Transport: transport,
		Breaker: httpclient.NewBreaker(httpclient.BreakerConfig{Threshold: 5, Cooldown: 10 * time.Second}),
	})
}

func (t *Turnstile) SiteKey() string {
	if t == nil {
		return ""
	}
	return t.siteKey
}

type turnstileResponse struct {
	Success  *bool    `json:"success"`
	Codes    []string `json:"error-codes"`
	Hostname string   `json:"hostname"`
	Action   string   `json:"action"`
}

// Verify 令牌只证明本次人机挑战通过，后续认证和授权仍需单独执行。
func (t *Turnstile) Verify(ctx context.Context, token, ip string) error {
	return t.verify(ctx, token, ip, "admin_login")
}

func (t *Turnstile) verify(ctx context.Context, token, ip, action string) error {
	if t == nil || t.client == nil || t.redis == nil {
		return errHumanBusy
	}
	if len(token) == 0 || len(token) > 2048 || strings.TrimSpace(token) != token {
		return errHumanBad
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	if addr, err := netip.ParseAddr(ip); err == nil && addr.Zone() == "" {
		form.Set("remoteip", addr.Unmap().String())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, turnstileSiteverify, strings.NewReader(form.Encode()))
	if err != nil {
		return errHumanBusy
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(ctx, req)
	if err != nil {
		return errHumanBusy
	}
	body, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil || closeErr != nil || resp.StatusCode != http.StatusOK || !json.Valid(body) {
		return errHumanBusy
	}
	var result turnstileResponse
	if json.Unmarshal(body, &result) != nil {
		return errHumanBusy
	}
	if err := result.check(t.hostname, action); err != nil {
		return err
	}

	// Siteverify 的单次消费信息在边缘最终一致。仅对有效令牌占位，避免无效输入撑大 Redis。
	digest := sha256.Sum256([]byte(token))
	replayCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	claimed, err := t.redis.SetNX(replayCtx, "gowp:turnstile:"+hex.EncodeToString(digest[:]), "1", 5*time.Minute).Result()
	if err != nil {
		return errHumanBusy
	}
	if !claimed {
		return errHumanBad
	}
	return nil
}

func (result turnstileResponse) check(hostname, action string) error {
	if result.Success == nil {
		return errHumanBusy
	}
	if !*result.Success || len(result.Codes) > 0 {
		if *result.Success || len(result.Codes) == 0 {
			return errHumanBusy
		}
		for _, code := range result.Codes {
			switch code {
			case "invalid-input-response", "missing-input-response", "timeout-or-duplicate":
			default:
				return errHumanBusy
			}
		}
		return errHumanBad
	}
	if !strings.EqualFold(result.Hostname, hostname) || result.Action != action {
		return errHumanBad
	}

	return nil
}
