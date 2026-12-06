package middleware

import (
	"net/http"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// CrossOriginConfig 配置 Go 1.25+ 原生 Fetch Metadata 跨站请求防护。
//
// 它基于标准库 net/http.CrossOriginProtection（校验 Sec-Fetch-Site 与 Origin/Host），
// 作为现有 Token CSRF 中间件之前的无状态纵深防线，零外部依赖。
type CrossOriginConfig struct {
	// TrustedOrigins 允许发起跨站写请求的可信源列表（如 "https://admin.example.com"）。
	TrustedOrigins []string
	// BypassPatterns 豁免检查的 ServeMux 路径模式（如外部支付回调、Webhook）。
	BypassPatterns []string
}

// CrossOriginProtectionMiddleware 返回基于 Go 1.25+ net/http.CrossOriginProtection 的中间件。
//
// 拒绝时严格沿用路由声明的失败协议（HTML 错误模板或 JSON 信封）返回 403，
// 绝不因客户端请求头猜测协议。
func CrossOriginProtectionMiddleware(cfg CrossOriginConfig) (web.Middleware, error) {
	cop := http.NewCrossOriginProtection()
	for _, origin := range cfg.TrustedOrigins {
		if origin == "" {
			continue
		}
		if err := cop.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}
	for _, pattern := range cfg.BypassPatterns {
		if pattern == "" {
			continue
		}
		cop.AddInsecureBypassPattern(pattern)
	}
	return func(c *web.Ctx) {
		if err := cop.Check(c.Request()); err != nil {
			view.FailStatus(c, http.StatusForbidden, "csrf", facing.New(enums.ErrPermissionDenied))
			c.Abort()
			return
		}
		c.Next()
	}, nil
}
