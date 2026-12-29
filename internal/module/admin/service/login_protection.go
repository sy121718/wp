package adminservice

import (
	"context"
	"errors"

	"go_wp/pkg/auth"
	"go_wp/pkg/captcha"
)

type LoginProtection struct {
	Human *captcha.Turnstile
	OTP   *auth.AdminTOTP
}
type Option func(*Service)

func WithLoginProtection(p LoginProtection) Option {
	return func(s *Service) { s.login = p }
}

// LoginRequirements 只交付公开参数，不暴露单个账号的绑定情况。
func (s *Service) LoginRequirements() (string, bool) {
	return s.login.Human.SiteKey(), s.login.OTP != nil
}

// ValidateLoginProtection 防止空绑定或误配 ID 导致整个平台没有可用的超管。
func (s *Service) ValidateLoginProtection(ctx context.Context) error {
	if s.login.OTP == nil {
		return nil
	}
	admin, err := s.am.FirstActiveSuperAdmin(ctx, "")
	if err != nil {
		return err
	}
	if admin == nil || !s.login.OTP.Has(admin.ID) {
		return errors.New("启用动态码前必须为启用中的超级管理员配置绑定")
	}
	return nil
}
