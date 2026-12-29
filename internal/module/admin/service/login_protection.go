package adminservice

import (
	"context"
	"errors"

	"go_wp/pkg/auth"
	"go_wp/pkg/captcha"
)

type LoginProtection struct {
	Human    *captcha.Turnstile
	Adaptive bool
	OTP      *auth.AdminTOTP
}
type Option func(*Service)

func WithLoginProtection(p LoginProtection) Option {
	return func(s *Service) { s.login = p }
}

// LoginRequirements 只交付公开参数，不暴露单个账号的绑定情况。
func (s *Service) LoginRequirements() (siteKey string, adaptive, otp bool) {
	return s.login.Human.SiteKey(), s.login.Adaptive, s.login.OTP != nil
}

// ValidateLoginProtection 检查挑战服务与超管绑定，防止错误配置阻断登录。
func (s *Service) ValidateLoginProtection(ctx context.Context) error {
	if s.login.Adaptive && s.login.Human == nil {
		return errors.New("自适应登录挑战需要配置 Turnstile")
	}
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
