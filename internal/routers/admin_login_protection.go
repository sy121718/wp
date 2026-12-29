package routers

import (
	"errors"
	"os"

	"go_wp/config"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	"go_wp/pkg/captcha"
)

func adminLoginProtection() (adminservice.LoginProtection, error) {
	var p adminservice.LoginProtection
	cfg, err := config.GetServer()
	if err != nil {
		return p, err
	}
	if !cfg.AdminTOTP && cfg.TurnstileSiteKey == "" {
		return p, nil
	}
	client, err := cache.GetRedis()
	if err != nil {
		return p, err
	}
	if cfg.AdminTOTP {
		secrets := os.Getenv("GOWP_ADMIN_TOTP_SECRETS")
		if secrets == "" {
			return p, errors.New("已启用管理员动态码，缺少 GOWP_ADMIN_TOTP_SECRETS")
		}
		p.OTP, err = auth.NewAdminTOTP(secrets, client)
		if err != nil {
			return p, err
		}
	}
	if cfg.TurnstileSiteKey != "" {
		p.Adaptive = cfg.RiskAdaptive
		p.Human, err = captcha.NewTurnstile(cfg.TurnstileSiteKey, os.Getenv("GOWP_TURNSTILE_SECRET"), cfg.TurnstileHostname, client)
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

func visitorLoginProtection(cfg config.ServerConfig) (*captcha.VisitorChallenge, error) {
	if !cfg.RiskSiteLogin && !cfg.RiskRegister {
		return nil, nil
	}
	client, err := cache.GetRedis()
	if err != nil {
		return nil, err
	}
	return captcha.NewVisitorChallenge(cfg.VisitorTurnstileSiteKey, os.Getenv("GOWP_VISITOR_TURNSTILE_SECRET"), cfg.VisitorTurnstileHosts, cfg.RiskSiteLogin, cfg.RiskRegister, client)
}
