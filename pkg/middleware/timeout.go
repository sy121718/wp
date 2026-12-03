package middleware

import (
	"errors"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
)

// NoWriteTimeout 在路由注册处显式声明该端点不受默认路由写超时限制
// （例如 SSE 流式响应、大型媒体文件批量打包下载）。
func NoWriteTimeout(c *gin.Context) { c.Next() }

var noWriteTimeoutHandler = runtime.FuncForPC(reflect.ValueOf(NoWriteTimeout).Pointer()).Name()

// RouteWriteDeadlineMiddleware 按路由声明设置单次 HTTP 响应写截止时间。
//
// 对标 laravel/go 不把 WriteTimeout 一刀切在 http.Server 上的策略：
// 默认端点仍受 defaultTimeout 保护防慢响应挂死；标有 NoWriteTimeout 的端点则清空
// 写截止时间，避免误杀大文件下载与 SSE 长连接。
func RouteWriteDeadlineMiddleware(defaultTimeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		noTimeout := false
		for _, name := range slices.Backward(c.HandlerNames()) {
			if name == noWriteTimeoutHandler {
				noTimeout = true
				break
			}
		}

		rc := http.NewResponseController(c.Writer)
		if noTimeout {
			_ = ignoreUnsupported(rc.SetWriteDeadline(time.Time{}))
		} else if defaultTimeout > 0 {
			_ = ignoreUnsupported(rc.SetWriteDeadline(time.Now().Add(defaultTimeout)))
		}

		c.Next()
	}
}

func ignoreUnsupported(err error) error {
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}
