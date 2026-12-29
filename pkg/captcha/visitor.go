package captcha

import (
	"context"
	"errors"
	"strings"

	"github.com/redis/go-redis/v9"
)

// VisitorChallenge 仅接受已由站点解析器核验的规范主机名。各域名独立校验供应商回执。
type VisitorChallenge struct {
	hosts           map[string]*Turnstile
	login, register bool
	siteKey         string
}

func NewVisitorChallenge(siteKey, secret string, hosts []string, login, register bool, client redis.UniversalClient) (*VisitorChallenge, error) {
	if !login && !register {
		return nil, nil
	}
	if len(hosts) == 0 || siteKey == "" || secret == "" {
		return nil, errors.New("访客挑战需要站点公钥、验证密钥和明确的主机名清单")
	}
	v := &VisitorChallenge{hosts: make(map[string]*Turnstile), login: login, register: register, siteKey: siteKey}
	for _, host := range hosts {
		host = strings.ToLower(host)
		if v.hosts[host] != nil {
			return nil, errors.New("访客挑战主机名重复")
		}
		t, err := NewTurnstile(siteKey, secret, host, client)
		if err != nil {
			return nil, err
		}
		v.hosts[host] = t
	}
	return v, nil
}

func (v *VisitorChallenge) SiteKey() string {
	if v == nil {
		return ""
	}
	return v.siteKey
}
func (v *VisitorChallenge) Enabled(host, action string) bool {
	return v != nil && v.hosts[host] != nil && ((action == "site_login" && v.login) || (action == "register" && v.register))
}

func (v *VisitorChallenge) Verify(ctx context.Context, host, action, token, ip string) error {
	if !v.Enabled(host, action) {
		return errHumanBad
	}
	return v.hosts[host].verify(ctx, token, ip, action)
}
