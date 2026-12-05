package middleware

import (
	"net/http"
	"os"
	"strings"

	"github.com/unrolled/secure"
	"go_wp/pkg/web"
)

var securityHeaders = secure.New(secure.Options{

	CustomFrameOptionsValue: "SAMEORIGIN",

	ContentTypeNosniff: true,

	ReferrerPolicy: "strict-origin-when-cross-origin",

	ContentSecurityPolicy: "default-src 'self'; " +
		"script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: https:; " +
		"media-src 'self' blob: https:; " +
		"font-src 'self' data:; " +
		"object-src 'none'; " +
		"frame-ancestors 'self'; " +
		"base-uri 'self'",
})

// DebugHeadersEnabled 报告是否输出调试响应头。
//
// 由环境变量显式开启，不读框架的运行模式：生产环境缺省关闭，
// 需要排障时显式打开，不会因为忘改模式而把内部信息带上生产。
func DebugHeadersEnabled() bool {
	return strings.EqualFold(os.Getenv("GOWP_DEBUG_HEADERS"), "1")
}

func SecurityHeadersMiddleware() web.Middleware {
	return func(c *web.Ctx) {

		c.Writer().Header().Del("X-Powered-By")

		// 调试头只在非生产构建里出现：由显式配置决定，不读运行模式。
		if DebugHeadersEnabled() {
			c.SetHeader("X-GOWP-Debug", "1")
		}

		if err := securityHeaders.Process(c.Writer(), c.Request()); err != nil {
			c.AbortWith(web.Err(http.StatusForbidden, "请求被安全策略拒绝"))
			return
		}

		c.Next()

		c.Writer().Header().Del("X-Powered-By")
	}
}
