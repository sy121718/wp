package middleware

import (
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

// AllowUploadBody 在路由注册处显式声明该端点允许使用上传体积上限（uploadBodyLimit）。
//
// 与 pkg/view.HTMLFragment 同构：通过 c.HandlerNames() 在外层请求体限流中间件执行时即可识别，
// 避免根据客户端可伪造的 Content-Type: multipart/form-data 放宽普通表单端点的请求体上限。
func AllowUploadBody(c *gin.Context) { c.Next() }

var allowUploadBodyHandler = runtime.FuncForPC(reflect.ValueOf(AllowUploadBody).Pointer()).Name()

func RequestBodyLimitMiddleware(requestBodyLimit int64, uploadBodyLimit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := resolveRequestBodyLimit(c, requestBodyLimit, uploadBodyLimit)
		if limit <= 0 {
			c.Next()
			return
		}

		if c.Request.ContentLength > limit {
			view.FailStatus(c, http.StatusRequestEntityTooLarge, "body-limit", facing.New(enums.ErrRequestEntityTooLarge))
			c.Abort()
			return
		}

		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}

		c.Next()
	}
}

func resolveRequestBodyLimit(c *gin.Context, requestBodyLimit int64, uploadBodyLimit int64) int64 {
	if c == nil || c.Request == nil {
		return requestBodyLimit
	}
	for _, name := range slices.Backward(c.HandlerNames()) {
		if name == allowUploadBodyHandler {
			return uploadBodyLimit
		}
	}
	path := strings.ToLower(strings.TrimSpace(c.Request.URL.Path))
	if strings.Contains(path, "/upload") {
		return uploadBodyLimit
	}
	return requestBodyLimit
}
