package view

import (
	"errors"
	"net/http"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// FailureWriter 将失败交给已声明协议的出口；模板与取词由装配方负责。
type FailureWriter func(c *web.Ctx, status int, scene string, err error)

const (
	ctxFailureWriter  = "view.failure.writer"
	ctxFragment       = "view.failure.fragment"
	ctxFailureWritten = "view.failure.written"
)

// FailureMiddleware 必须装在可能提前拒绝的中间件之前。
// Gin 匹配路由后才执行中间件，HandlerNames 包含尚未执行的完整处理链，
// 从端点向外找，最近的显式声明覆盖父组默认，不依赖路径或客户端协商。
func FailureMiddleware(write FailureWriter) web.Middleware {
	return func(c *web.Ctx) {
		// 只有显式声明 HTML 的路由才允许进入 HTML 失败出口；数据端点（JSON/Stream）
		// 即使收到 Accept: text/html 也只能走 JSON。
		if c.ProtocolDeclared() &&
			(c.Protocol == web.ProtocolHTMLPage || c.Protocol == web.ProtocolHTMLFragment) {
			c.Set(ctxFailureWriter, write)
			c.Set(ctxFragment, c.Protocol == web.ProtocolHTMLFragment)
		}
		c.Next()
	}
}

// IsFragment 返回路由声明的局部响应类型，不读取 HX-Request 或 Accept。
func IsFragment(c *web.Ctx) bool {
	if c == nil {
		return false
	}
	return c.GetBool(ctxFragment) || (c.ProtocolDeclared() && c.Protocol == web.ProtocolHTMLFragment)
}

// MachineErrors 供未发布为 OpenAPI 的 JSON 操作显式复用机器错误协议，避免登记到发现目录。
func MachineErrors(c *web.Ctx) {
	if c.Protocol == web.ProtocolJSON {
		c.Set(ctxFailureWriter, FailureWriter(response.OpenAPIFailure))
	}
	c.Next()
}

// FailStatus 保留显式 HTTP 状态，按路由职责选择 HTML 或数据 JSON 失败出口。
func FailStatus(c *web.Ctx, status int, scene string, err error) {
	if errors.Is(err, response.ErrHandled) || c.Written() || c.GetBool(ctxFailureWritten) {
		return
	}
	c.Set(ctxFailureWritten, true)
	if meta, ok := web.APIMetaOf(c); ok && c.Protocol == web.ProtocolJSON {
		if scene == "" {
			scene = meta.Domain
		}
		response.OpenAPIFailure(c, status, scene, err)
		return
	}
	// 原生 binder 可包装 MaxBytesError；在出口统一转为安全事实，不暴露解析上下文。
	var bodyLimit *http.MaxBytesError
	if errors.As(err, &bodyLimit) {
		status = http.StatusRequestEntityTooLarge
		err = facing.New(enums.ErrRequestEntityTooLarge)
	}
	if c.Protocol == web.ProtocolAction {
		response.Action(c, status, response.ResolveFailure(c, status, scene, err))
		return
	}
	if raw, ok := c.Get(ctxFailureWriter); ok {
		if write, ok := raw.(FailureWriter); ok && write != nil {
			write(c, status, scene, err)
			return
		}
	}
	if c.ProtocolDeclared() && (c.Protocol == web.ProtocolHTMLPage || c.Protocol == web.ProtocolHTMLFragment) {
		RenderFailure(c, status, scene, err)
		return
	}
	// 已成句的受控消息不再二次取词：保留调用方按请求语言完成的全句与参数替换。
	if text, ok := facing.MessageTextOf(err); ok {
		response.ErrorWithMessage(c, status, text)
		return
	}
	response.ErrorAuto(c, status, scene, err)
}
