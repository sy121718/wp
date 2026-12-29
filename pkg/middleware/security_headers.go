package middleware

import (
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/unrolled/secure"
	"go_wp/pkg/csp"
	"go_wp/pkg/web"
)

// securityHeaders 只负责与 CSP 无关的固定安全响应头。
// CSP 按访问面与请求 nonce 动态生成：控制面排除 unsafe-inline，访客面保持既有策略。
var securityHeaders = secure.New(secure.Options{

	CustomFrameOptionsValue: "SAMEORIGIN",

	ContentTypeNosniff: true,

	ReferrerPolicy: "strict-origin-when-cross-origin",
})

// SecurityHeaderOption 是安全头中间件的可选配置。
type SecurityHeaderOption func(*securityHeaderOptions)

type securityHeaderOptions struct {
	turnstile     bool
	cspReportOnly bool
}

// WithCSPReportOnly 开启 Report-Only 灰度：控制面仍下发既有宽松策略，
// 新收紧策略只出现在 Content-Security-Policy-Report-Only 响应头。
func WithCSPReportOnly(enabled bool) SecurityHeaderOption {
	return func(o *securityHeaderOptions) { o.cspReportOnly = enabled }
}

// WithLoginTurnstile 仅为后台登录页放行固定的挑战脚本与帧来源。
func WithLoginTurnstile(enabled bool) SecurityHeaderOption {
	return func(o *securityHeaderOptions) { o.turnstile = enabled }
}

// DebugHeadersEnabled 报告是否输出调试响应头。
//
// 由环境变量显式开启，不读框架的运行模式：生产环境缺省关闭，
// 需要排障时显式打开，不会因为忘改模式而把内部信息带上生产。
func DebugHeadersEnabled() bool {
	return strings.EqualFold(os.Getenv("GOWP_DEBUG_HEADERS"), "1")
}

// IsControlPlanePath 判断请求是否属于后台/工作台控制面页面与片段。
//
// 访客静态页、访客业务端点（/api/site/**、/payments/mock、/_t/p 等）走访客策略；
// 控制面含编辑器预览文档（路径同样位于 /admin 或 /workbench 下）。
func IsControlPlanePath(path string) bool {
	for _, prefix := range []string{"/admin", "/workbench"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// IsPreviewDocumentPath 判断请求是否返回构建器编译的预览文档（iframe / 新标签打开）。
// 这些文档不是控制面界面，直接渲染页面文档与组件模板。
func IsPreviewDocumentPath(path string) bool {
	switch path {
	case "/workbench/preview", "/workbench/block/preview", "/workbench/template/preview":
		return true
	}
	for _, prefix := range []string{
		"/admin/articles/preview-frame",
		"/admin/products/preview-frame",
		"/admin/products/settings/template-preview",
		"/admin/product-taxonomy/preview",
		"/admin/article-categories/preview",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func SecurityHeadersMiddleware(opts ...SecurityHeaderOption) web.Middleware {
	var cfg securityHeaderOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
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

		req := c.Request()
		cleanedPath := path.Clean("/" + strings.TrimPrefix(req.URL.Path, "/"))
		switch {
		case IsPreviewDocumentPath(cleanedPath):
			// 编辑器/后台预览文档与发布产物共用 document.html 与组件模板（内联 style 属性、
			// <style> 与增强脚本内联），改动会破坏确定性产物字节，沿用访客策略。
			c.SetHeader("Content-Security-Policy", csp.VisitorPolicy)
		case cleanedPath == "/admin/mail/templates/editor":
			// 邮件模板编辑器通过 srcdoc 嵌入编译后的邮件 HTML（内联样式为主），
			// 父页样式策略需放宽；脚本仍保持 'self'。
			c.SetHeader("Content-Security-Policy", csp.PreviewParentPolicy)
		case IsControlPlanePath(cleanedPath):
			nonce := csp.NewNonce()
			if nonce != "" {
				req = req.WithContext(csp.WithNonce(req.Context(), nonce))
				c.SetRequest(req)
			}
			strict := csp.ControlPolicy(nonce)
			relaxed := csp.VisitorPolicy
			if cfg.turnstile && c.FullPath() == "/admin/login" && (req.Method == http.MethodGet || req.Method == http.MethodHead) {
				strict = csp.WithTurnstile(strict)
				relaxed = csp.WithTurnstile(relaxed)
			}
			if cfg.cspReportOnly {
				c.SetHeader("Content-Security-Policy", relaxed)
				c.SetHeader("Content-Security-Policy-Report-Only", strict)
			} else {
				c.SetHeader("Content-Security-Policy", strict)
			}
		default:
			c.SetHeader("Content-Security-Policy", csp.VisitorPolicy)
		}

		c.Next()

		c.Writer().Header().Del("X-Powered-By")
	}
}
